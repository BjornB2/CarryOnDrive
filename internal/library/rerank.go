package library

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

//go:embed rerank.py
var rerankScript string

// Optional native helper; platforms without the helper retain existing retrieval.
func (l *Library) rerankerDir() string {
	return filepath.Join(l.state.Path, "Apps", "AI", "reranker-"+runtime.GOOS+"-"+runtime.GOARCH)
}
func (l *Library) RerankerReady() bool {
	if l.root == nil {
		return false
	}
	if ollamaModelTag(usbOllamaModelID) != "" {
		_, _, _, _, ok := (&Kiwix{l: l}).indexRuntime()
		return ok
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return false
	}
	dir := l.rerankerDir()
	for _, name := range []string{"python/bin/python3.12", "model/model.safetensors", "deps/torch/__init__.py", "deps/langchain/retrievers/document_compressors/cross_encoder_rerank.py"} {
		s, e := os.Stat(filepath.Join(dir, name))
		if e != nil || !s.Mode().IsRegular() {
			return false
		}
	}
	return true
}

type RerankRequest struct {
	Query string
	Texts []string
	TopN  int
}
type RerankResult struct{ Indices []int }

func validRerank(q RerankRequest) bool {
	if q.Query == "" || len(q.Query) > 1600 || len(q.Texts) < 1 || len(q.Texts) > 64 || q.TopN < 1 || q.TopN > len(q.Texts) {
		return false
	}
	for _, s := range q.Texts {
		if s == "" || len(s) > 8000 {
			return false
		}
	}
	return true
}

type rankControl struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Reader
	done   chan struct{}
	expiry *time.Timer
	temp   string
	closed bool
}

func (c *rankControl) stopLocked() {
	if c.expiry != nil {
		c.expiry.Stop()
		c.expiry = nil
	}
	if c.cmd != nil {
		c.cmd.Process.Kill()
		<-c.done
		c.cmd = nil
		c.input = nil
		c.output = nil
	}
	if c.temp != "" {
		os.RemoveAll(c.temp)
		c.temp = ""
	}
}

// Keep only one retrieval helper resident alongside the chat model.
func (c *rankControl) pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
}
func (c *rankControl) close() { c.mu.Lock(); defer c.mu.Unlock(); c.closed = true; c.stopLocked() }
func (l *Library) Rerank(ctx context.Context, q RerankRequest) (RerankResult, error) {
	if !validRerank(q) {
		return RerankResult{}, fs.ErrInvalid
	}
	if ollamaModelTag(usbOllamaModelID) != "" {
		return l.ollamaRank(ctx, q)
	}
	if !l.RerankerReady() {
		return RerankResult{}, fs.ErrNotExist
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	l.semantic.Lock()
	defer l.semantic.Unlock()
	l.semantic.stop()
	c := &l.rank
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return RerankResult{}, fs.ErrClosed
	}
	if e := ctx.Err(); e != nil {
		return RerankResult{}, e
	}
	if c.expiry != nil {
		c.expiry.Stop()
		c.expiry = nil
	}
	if c.cmd != nil {
		select {
		case <-c.done:
			c.stopLocked()
		default:
		}
	}
	if c.cmd == nil {
		temp, e := os.MkdirTemp("", "carryon-rerank-")
		if e != nil {
			return RerankResult{}, e
		}
		c.temp = temp
		dir := l.rerankerDir()
		cmd := exec.Command("/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)(deny network*)", filepath.Join(dir, "python/bin/python3.12"), "-I", "-B", "-c", rerankScript)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + temp, "TMPDIR=" + temp, "PATH=/usr/bin:/bin", "OMP_NUM_THREADS=2", "OPENBLAS_NUM_THREADS=2", "MKL_NUM_THREADS=2", "VECLIB_MAXIMUM_THREADS=2", "TOKENIZERS_PARALLELISM=false", "HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1", "HF_HUB_DISABLE_TELEMETRY=1", "DO_NOT_TRACK=1"}
		input, e := cmd.StdinPipe()
		if e != nil {
			c.stopLocked()
			return RerankResult{}, e
		}
		output, e := cmd.StdoutPipe()
		if e != nil {
			input.Close()
			c.stopLocked()
			return RerankResult{}, e
		}
		if e = cmd.Start(); e != nil {
			input.Close()
			output.Close()
			c.stopLocked()
			return RerankResult{}, e
		}
		c.cmd = cmd
		c.input = input
		c.output = bufio.NewReader(output)
		c.done = make(chan struct{})
		done := c.done
		go func() { cmd.Wait(); close(done) }()
	}
	data, _ := json.Marshal(q)
	data = append(data, '\n')
	type reply struct {
		data []byte
		err  error
	}
	ch := make(chan reply, 1)
	input, output := c.input, c.output
	go func() {
		_, e := input.Write(data)
		var b []byte
		if e == nil {
			b, e = output.ReadBytes('\n')
		}
		ch <- reply{b, e}
	}()
	var b []byte
	select {
	case <-ctx.Done():
		c.stopLocked()
		return RerankResult{}, ctx.Err()
	case r := <-ch:
		if r.err != nil {
			c.stopLocked()
			return RerankResult{}, r.err
		}
		b = r.data
	}
	var result RerankResult
	if json.Unmarshal(b, &result) != nil || len(result.Indices) != q.TopN {
		c.stopLocked()
		return RerankResult{}, fs.ErrInvalid
	}
	seen := map[int]bool{}
	for _, i := range result.Indices {
		if i < 0 || i >= len(q.Texts) || seen[i] {
			c.stopLocked()
			return RerankResult{}, fs.ErrInvalid
		}
		seen[i] = true
	}
	var expiry *time.Timer
	expiry = time.AfterFunc(time.Minute, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.expiry == expiry {
			c.stopLocked()
		}
	})
	c.expiry = expiry
	return result, nil
}
