package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// Only document vectors are cached. Queries and temporary conversations never enter the index.
const embedID = "ai-embed-qwen3"
const vectorPath = "Indexes/AI/passages-v1.json"

type semanticEngine struct {
	sync.Mutex
	cmd                *exec.Cmd
	ready              chan struct{}
	endpoint, key, dir string
	expiry             *time.Timer
	closed             bool
	vectors            map[string][]byte
}

func (s *semanticEngine) stop() {
	if s.expiry != nil {
		s.expiry.Stop()
	}
	if s.cmd != nil {
		_ = s.cmd.Process.Kill()
		<-s.ready
		s.cmd = nil
	}
	if s.dir != "" {
		os.RemoveAll(s.dir)
		s.dir = ""
	}
}
func (s *semanticEngine) close() { s.Lock(); defer s.Unlock(); s.closed = true; s.stop() }
func (l *Library) startSearch(ctx context.Context) error {
	s := &l.semantic
	if s.closed {
		return fs.ErrClosed
	}
	if s.cmd != nil {
		select {
		case <-s.ready:
			s.stop()
		default:
			return nil
		}
	}
	pkgs := aiPackages()
	model := pkgs[embedID]
	mf, e := l.verified(model)
	if e != nil {
		return e
	}
	defer mf.Close()
	engine, e := l.verified(pkgs[engineID(false)])
	if e != nil {
		return e
	}
	defer engine.Close()
	dir, e := os.MkdirTemp("", "carryon-semantic-")
	if e != nil {
		return e
	}
	s.dir = dir
	if e = unpackAI(engine, dir); e != nil {
		return e
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	s.key = rand.Text()
	if e = os.WriteFile(filepath.Join(dir, "auth"), []byte(s.key+"\n"), 0600); e != nil {
		return e
	}
	s.endpoint = fmt.Sprintf("http://127.0.0.1:%d", port)
	exe := filepath.Join(dir, "llama-server")
	if filepath.Separator == '\\' {
		exe += ".exe"
	}
	cmd := exec.Command(exe, "--offline", "--no-webui", "--no-warmup", "--api-key-file", "auth", "--host", "127.0.0.1", "--port", fmt.Sprint(port), "-m", filepath.Join(l.state.Path, model.Path()), "--embedding", "--pooling", "last", "-c", "4096", "-b", "4096", "-ub", "512", "-np", "1")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LD_LIBRARY_PATH=" + dir, "PATH=/usr/bin:/bin", "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + dir, "TMP=" + dir}
	if e = cmd.Start(); e != nil {
		return e
	}
	done := make(chan struct{})
	s.ready = done
	s.cmd = cmd
	go func() { cmd.Wait(); close(done) }()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return fs.ErrInvalid
		case <-time.After(60 * time.Millisecond):
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", s.endpoint+"/health", nil)
		res, e := semanticClient.Do(req)
		if e == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				return nil
			}
		}
	}
}

var semanticClient = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type SemanticRequest struct {
	ReleaseAfter bool
	Query        string
	Texts        []string
	Temporary    bool
}

func (l *Library) Similarity(ctx context.Context, q SemanticRequest) ([]float64, error) {
	if q.Query == "" || len(q.Query) > 1600 || len(q.Texts) > 64 || len(q.Texts) == 0 {
		return nil, fs.ErrInvalid
	}
	for _, t := range q.Texts {
		if len(t) > 2400 || t == "" {
			return nil, fs.ErrInvalid
		}
	}
	if ollamaModelTag(usbOllamaModelID) != "" {
		return l.ollamaScores(ctx, q.Query, q.Texts)
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	s := &l.semantic
	s.Lock()
	defer s.Unlock()
	l.rank.pause()
	if q.ReleaseAfter {
		defer s.stop()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := l.startSearch(ctx); err != nil {
		s.stop()
		return nil, err
	}
	if s.expiry != nil {
		s.expiry.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(90*time.Second, func() {
		s.Lock()
		defer s.Unlock()
		if timer == s.expiry {
			s.stop()
		}
	})
	s.expiry = timer
	if s.vectors == nil {
		s.vectors = make(map[string][]byte)
		if l.safe(vectorPath, false) == nil {
			if f, e := l.root.Open(vectorPath); e == nil {
				var cache map[string][]byte
				if json.NewDecoder(io.LimitReader(f, 5<<20)).Decode(&cache) == nil && len(cache) <= 3072 && cache != nil {
					s.vectors = cache
				}
				f.Close()
			}
		}
	}
	inputs := append([]string{q.Query}, q.Texts...)
	keys := make([]string, len(inputs))
	vec := make([][]byte, len(inputs))
	missing := []int{0}
	for i, t := range inputs[1:] {
		k := fmt.Sprintf("%x", sha256.Sum256([]byte(t)))
		keys[i+1] = k
		if v := s.vectors[k]; len(v) == 1024 {
			vec[i+1] = v
		} else {
			missing = append(missing, i+1)
		}
	}
	changed := len(missing) > 1
	for len(missing) > 0 {
		ids := missing[:min(4, len(missing))]
		missing = missing[len(ids):]
		texts := []string{}
		for _, id := range ids {
			texts = append(texts, string([]rune(inputs[id])[:min(420, len([]rune(inputs[id])))]))
		}
		body, _ := json.Marshal(map[string]any{"input": texts, "model": "local"})
		req, _ := http.NewRequestWithContext(ctx, "POST", s.endpoint+"/v1/embeddings", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.key)
		req.Header.Set("Content-Type", "application/json")
		res, e := semanticClient.Do(req)
		if e != nil {
			return nil, e
		}
		var result struct {
			Data []struct {
				Embedding []float64
				Index     int
			}
		}
		e = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result)
		res.Body.Close()
		if e != nil || len(result.Data) != len(ids) {
			return nil, fs.ErrInvalid
		}
		for _, item := range result.Data {
			if len(item.Embedding) != 1024 || item.Index < 0 || item.Index >= len(ids) {
				return nil, fs.ErrInvalid
			}
			id := ids[item.Index]
			v := make([]byte, 1024)
			peak := 0.0
			for _, x := range item.Embedding {
				peak = max(peak, math.Abs(x))
			}
			if peak == 0 {
				return nil, fs.ErrInvalid
			}
			for j, x := range item.Embedding {
				v[j] = byte(int8(math.Round(127 * x / peak)))
			}
			vec[id] = v
			if id != 0 && !q.Temporary {
				if len(s.vectors) >= 3072 {
					for k := range s.vectors {
						delete(s.vectors, k)
						break
					}
				}
				s.vectors[keys[id]] = v
			}
		}
	}
	scores := make([]float64, len(q.Texts))
	for i, v := range vec[1:] {
		if len(v) != 1024 || len(vec[0]) != 1024 {
			return nil, fs.ErrInvalid
		}
		var dot, a, b float64
		for j, x := range v {
			u, w := float64(int8(x)), float64(int8(vec[0][j]))
			dot += u * w
			a += u * u
			b += w * w
		}
		if a*b > 0 {
			scores[i] = dot / math.Sqrt(a*b)
		}
	}
	if changed && !q.Temporary && l.writer() == nil {
		if data, e := json.Marshal(s.vectors); e == nil {
			_ = l.save(vectorPath, data)
		}
	}
	return scores, nil
}
