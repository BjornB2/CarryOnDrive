package library

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ollamaSession struct {
	modelID     string
	endpoint    string
	client      *http.Client
	cmd         *exec.Cmd
	done        chan struct{}
	dir         string
	loadedUntil time.Time // guarded by the owning AIControl.mu
	onLoaded    func()
	once        sync.Once
	logs        limitedIndexLog
}
type ollamaMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}
type ollamaChatRequest struct {
	Format    json.RawMessage `json:"format,omitempty"`
	Model     string          `json:"model"`
	Messages  []ollamaMessage `json:"messages"`
	Stream    bool            `json:"stream"`
	Think     bool            `json:"think"`
	KeepAlive string          `json:"keep_alive"`
	Options   map[string]any  `json:"options"`
}

func ollamaTokenBudget(q Question) int {
	if q.Mode == "keywords" {
		return 20
	}
	if q.Mode == "arithmetic" {
		return 96
	}
	if q.internalPrompt != "" && !q.cadPlan {
		return 16
	}
	return 4096
}

// Keep the exact existing system/user contents, removing only the Qwen role
// framing and its empty assistant-thinking prefill. Ollama applies its official
// model template; sending a second template would change instruction priority.
func ollamaPromptMessages(input, image string) ([]ollamaMessage, error) {
	messages := []ollamaMessage{}
	for input != "" {
		if !strings.HasPrefix(input, "<|im_start|>") {
			return nil, errors.New("Ongeldige promptomslag")
		}
		input = strings.TrimPrefix(input, "<|im_start|>")
		role, rest, ok := strings.Cut(input, "\n")
		if !ok {
			return nil, errors.New("Promptrol ontbreekt")
		}
		if role == "assistant" && rest == "<think>\n\n</think>\n\n" {
			input = ""
			break
		}
		if role != "system" && role != "user" && role != "assistant" {
			return nil, errors.New("Onbekende promptrol")
		}
		content, tail, ok := strings.Cut(rest, "<|im_end|>")
		if !ok {
			return nil, errors.New("Onvolledige prompt")
		}
		messages = append(messages, ollamaMessage{Role: role, Content: content})
		input = strings.TrimPrefix(tail, "\n")
	}
	if len(messages) == 0 {
		return nil, errors.New("Lege prompt")
	}
	if image != "" {
		found := false
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Role == "user" {
				messages[i].Images = []string{image}
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("Afbeelding zonder gebruikersvraag")
		}
	}
	return messages, nil
}
func (w *Kiwix) ollamaAskStream(ctx context.Context, q Question, input, id string, limit int, emit func(string) error) (string, error) {
	session, err := w.ensureOllamaSession(ctx, id)
	if err != nil {
		return "", err
	}
	turn, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	answer, err := session.answer(turn, input, q.Image, ollamaModelTag(id), limit, w.l.ai.report, emit, q.jsonSchema)
	if err != nil && !errors.Is(err, context.Canceled) {
		c := &w.l.ai
		c.mu.Lock()
		if c.ollama == session {
			c.ollama = nil
		}
		c.mu.Unlock()
		session.close()
	}
	return answer, err
}
func (w *Kiwix) ensureOllamaSession(ctx context.Context, id string) (*ollamaSession, error) {
	c := &w.l.ai
	c.mu.Lock()
	existing := c.ollama
	if existing != nil && existing.modelID == id {
		select {
		case <-existing.done:
			c.ollama = nil
		default:
			c.mu.Unlock()
			return existing, nil
		}
	}
	if c.ollama == existing {
		c.ollama = nil
	}
	closed := c.closed
	c.mu.Unlock()
	if existing != nil {
		existing.close()
	}
	if closed {
		return nil, errors.New("closed")
	}
	if err := w.verifyOllamaModel(ctx, id); err != nil {
		return nil, err
	}
	_, _, _, models, supported := w.indexRuntime()
	if !supported {
		return nil, errors.New("Gebundelde offline Ollama-runtime ontbreekt")
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	executable := filepath.Join(w.l.state.Path, "Apps", "AI", "indexer-"+runtime.GOOS+"-"+runtime.GOARCH, "ollama", "ollama"+suffix)
	session, err := startBundledOllama(ctx, executable, models, id)
	if err != nil {
		return nil, err
	}
	session.onLoaded = func() {
		c.mu.Lock()
		if c.ollama == session {
			session.loadedUntil = time.Now().Add(10 * time.Minute)
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	if c.closed || ctx.Err() != nil {
		c.mu.Unlock()
		session.close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("closed")
	}
	c.ollama = session
	c.mu.Unlock()
	return session, nil
}
func startBundledOllama(ctx context.Context, executable, models, id string) (*ollamaSession, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host := listener.Addr().String()
	listener.Close()
	dir, err := os.MkdirTemp("", "carryon-ollama-chat-")
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: false, MaxIdleConnsPerHost: 2, ResponseHeaderTimeout: 10 * time.Minute}
	s := &ollamaSession{modelID: id, endpoint: "http://" + host, client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, done: make(chan struct{}), dir: dir}
	cmd := exec.Command(executable, "serve")
	cmd.Dir = filepath.Dir(executable)
	// Isolate only this child's settings/key/temp files. Never adopt host11434,
	// mutate the parent environment, pull a model or write host Ollama settings.
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "OLLAMA_") || key == "HOME" || key == "TMPDIR" || key == "TEMP" || key == "TMP" || key == "HTTP_PROXY" || key == "HTTPS_PROXY" || key == "ALL_PROXY" {
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	cmd.Env = append(cmd.Env, "HOME="+dir, "TMPDIR="+dir, "TEMP="+dir, "TMP="+dir, "OLLAMA_HOST="+host, "OLLAMA_MODELS="+models, "OLLAMA_NO_CLOUD=1", "OLLAMA_NOPRUNE=1", "OLLAMA_NUM_PARALLEL=1", "OLLAMA_MAX_LOADED_MODELS=1", "OLLAMA_MAX_QUEUE=1", "OLLAMA_KEEP_ALIVE=10m", "OLLAMA_LOAD_TIMEOUT=10m", "GOMAXPROCS=2", "OMP_NUM_THREADS=2", "OPENBLAS_NUM_THREADS=2", "VECLIB_MAXIMUM_THREADS=2")
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	group := reflect.ValueOf(cmd.SysProcAttr).Elem().FieldByName("Setpgid")
	if group.IsValid() && group.CanSet() {
		group.SetBool(true)
	}
	cmd.Stdout = &s.logs
	cmd.Stderr = &s.logs
	s.cmd = cmd
	if err = cmd.Start(); err != nil {
		transport.CloseIdleConnections()
		os.RemoveAll(dir)
		return nil, err
	}
	go func() { _ = cmd.Wait(); close(s.done) }()
	ready, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ready.Done():
			s.close()
			return nil, ready.Err()
		case <-s.done:
			s.close()
			return nil, fmt.Errorf("Offline Ollama kon niet starten: %s", boundedIndexText(s.logs.String(), 300))
		case <-ticker.C:
			health, hCancel := context.WithTimeout(ready, 750*time.Millisecond)
			request, _ := http.NewRequestWithContext(health, "GET", s.endpoint+"/api/version", nil)
			response, e := s.client.Do(request)
			if e == nil {
				io.Copy(io.Discard, io.LimitReader(response.Body, 65536))
				response.Body.Close()
			}
			hCancel()
			if e == nil && response.StatusCode == http.StatusOK {
				select {
				case <-s.done:
					s.close()
					return nil, errors.New("Offline Ollama stopte tijdens starten")
				default:
					return s, nil
				}
			}
		}
	}
}
func (s *ollamaSession) close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Signal(syscall.Signal(15))
			select {
			case <-s.done:
			case <-time.After(5 * time.Second):
				killIndexProcess(s.cmd)
				select {
				case <-s.done:
				case <-time.After(time.Second):
				}
			}
		}
		if s.client != nil {
			s.client.CloseIdleConnections()
		}
		if s.dir != "" {
			_ = os.RemoveAll(s.dir)
		}
	})
}
func (s *ollamaSession) answer(ctx context.Context, input, image, tag string, limit int, report func(AIProgress), emit func(string) error, format ...json.RawMessage) (string, error) {
	messages, err := ollamaPromptMessages(input, image)
	if err != nil {
		return "", err
	}
	payload := ollamaChatRequest{Model: tag, Messages: messages, Stream: true, Think: false, KeepAlive: "10m", Options: map[string]any{"temperature": 0, "num_predict": limit, "num_ctx": 8192, "num_thread": 2}}
	if len(format) > 0 {
		payload.Format = format[0]
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, "POST", s.endpoint+"/api/chat", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	if report != nil {
		report(AIProgress{Stage: "load"})
	}
	response, err := s.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &failure)
		return "", fmt.Errorf("Offline Ollama HTTP%d: %s", response.StatusCode, boundedIndexText(failure.Error, 300))
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 8192), 4<<20)
	var answer strings.Builder
	for scanner.Scan() {
		var part struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Done      bool   `json:"done"`
			Error     string `json:"error"`
			EvalCount int    `json:"eval_count"`
		}
		if err = json.Unmarshal(scanner.Bytes(), &part); err != nil {
			return answer.String(), errors.New("Ongeldig Ollama-streambericht")
		}
		if part.Error != "" {
			return answer.String(), errors.New(boundedIndexText(part.Error, 300))
		}
		if ctx.Err() != nil {
			return answer.String(), ctx.Err()
		}
		if part.Message.Content != "" {
			if answer.Len()+len(part.Message.Content) > 1<<20 {
				return answer.String(), errors.New("Antwoord overschrijdt limiet")
			}
			if s.onLoaded != nil {
				s.onLoaded()
			}
			answer.WriteString(part.Message.Content)
			if report != nil {
				report(AIProgress{Stage: "generate", Tokens: part.EvalCount})
			}
			if emit != nil {
				if err = emit(part.Message.Content); err != nil {
					return answer.String(), err
				}
			}
		}
		if part.Done {
			if s.onLoaded != nil {
				s.onLoaded()
			}
			if strings.TrimSpace(answer.String()) == "" {
				return "", errors.New("Leeg Ollama-antwoord")
			}
			return answer.String(), nil
		}
	}
	if ctx.Err() != nil {
		return answer.String(), ctx.Err()
	}
	if err = scanner.Err(); err != nil {
		return answer.String(), err
	}
	return answer.String(), errors.New("Onvolledige Ollama-stream")
}

// AIPageInfo checks residency separately from model eligibility. Never start a model to check it.
func (w *Kiwix) AIPageInfo(ctx context.Context) AIInfo {
	s := w.AIInfo()
	c := &w.l.ai
	c.mu.Lock()
	server := c.ollama
	if m := c.resident; m != nil {
		s.Loaded = m.name
	}
	c.mu.Unlock()
	if server == nil {
		return s
	}
	s.Loaded = "unknown"
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", server.endpoint+"/api/ps", nil)
	if e != nil {
		return s
	}
	res, e := server.client.Do(req)
	if e != nil {
		return s
	}
	defer res.Body.Close()
	var list struct {
		Models []struct{ Name, Model string }
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&list) != nil || list.Models == nil {
		return s
	}
	s.Loaded = ""
	for _, m := range list.Models {
		tag := ollamaModelTag(server.modelID)
		if tag != "" && (m.Name == tag || m.Model == tag) {
			s.Loaded = server.modelID
		}
	}
	return s
}
