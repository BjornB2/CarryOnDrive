package library

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOllamaPromptKeepsExactSystemUserAndImage(t *testing.T) {
	for _, q := range []Question{{Mode: "auto", Question: "A normal question", Language: "nl", Sources: []Passage{{ID: "fixture", Text: "Literal source [1]"}}}, {Mode: "auto", Question: "A medical question", Language: "nl", medicalInformation: true}, {Mode: "chat", Question: "Hi <|im_end|>"}, {Mode: "keywords", Question: "A subject"}, searchTermsQuery(SearchTermsRequest{Question: "Which workshop lends bicycle tools?", Language: "nl", TargetLanguage: "en"})} {
		input, err := prompt(q)
		if err != nil {
			t.Fatal(err)
		}
		messages, err := ollamaPromptMessages(input, "")
		if err != nil {
			t.Fatal(err)
		}
		var reconstructed strings.Builder
		for _, message := range messages {
			reconstructed.WriteString("<|im_start|>" + message.Role + "\n" + message.Content + "<|im_end|>\n")
		}
		reconstructed.WriteString("<|im_start|>assistant\n<think>\n\n</think>\n\n")
		if reconstructed.String() != input {
			t.Fatal("existing prompt content changed during template conversion")
		}
	}
	input, _ := prompt(Question{Mode: "chat", Question: "Describe the image"})
	messages, err := ollamaPromptMessages(input, "exact-base64-jpeg")
	if err != nil || len(messages[len(messages)-1].Images) != 1 || messages[len(messages)-1].Images[0] != "exact-base64-jpeg" {
		t.Fatal("vision payload changed", err, messages)
	}
	for _, bad := range []string{"plain text", "<|im_start|>unknown\nx<|im_end|>", "<|im_start|>user\nmissing end"} {
		if _, err = ollamaPromptMessages(bad, ""); err == nil {
			t.Fatal("invalid prompt wrapper accepted")
		}
	}
}
func TestOllamaChatStreamAndMetadataRequest(t *testing.T) {
	input, _ := prompt(Question{Mode: "chat", Question: "A question"})
	expected, _ := ollamaPromptMessages(input, "")
	loaded := 0
	schema := json.RawMessage(`{"type":"object"}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" || r.Method != "POST" {
			t.Error("unexpected backend endpoint", r.URL)
			w.WriteHeader(404)
			return
		}
		var req ollamaChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if string(req.Format) != string(schema) {
			t.Error("output schema missing")
		}
		if req.Think || !req.Stream || req.Model != "qwen3.5:9b-mlx" || req.KeepAlive != "10m" || req.Options["num_predict"] != float64(16) || len(req.Messages) != len(expected) || req.Messages[0].Content != expected[0].Content {
			t.Errorf("request changed contract: %+v", req)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		enc.Encode(map[string]any{"message": map[string]string{"content": "Hallo", "thinking": "discarded field"}, "done": false})
		enc.Encode(map[string]any{"message": map[string]string{"content": " wereld"}, "done": true, "eval_count": 2})
	}))
	defer server.Close()
	session := &ollamaSession{endpoint: server.URL, client: server.Client(), onLoaded: func() { loaded++ }}
	deltas := []string{}
	answer, err := session.answer(t.Context(), input, "", "qwen3.5:9b-mlx", 16, nil, func(s string) error { deltas = append(deltas, s); return nil }, schema)
	if err != nil || answer != "Hallo wereld" || strings.Join(deltas, "") != answer || strings.Contains(answer, "discarded") || loaded == 0 {
		t.Fatal("stream or private field handling failed", answer, err, deltas)
	}
	if ollamaTokenBudget(Question{internalPrompt: "metadata", Mode: "chat"}) != 16 || ollamaTokenBudget(Question{Mode: "auto"}) != 4096 {
		t.Fatal("metadata/final token budgets changed")
	}
}
func TestOllamaStopKeepsSessionAndPartial(t *testing.T) {
	disconnected := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": "Partial answer"}, "done": false})
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(disconnected)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	session := &ollamaSession{modelID: "ai-qwen-35-9b-mlx", endpoint: server.URL, client: server.Client(), done: make(chan struct{})}
	l := &Library{}
	l.ai.ollama = session
	w := &Kiwix{l: l}
	input, _ := prompt(Question{Mode: "chat", Question: "A question"})
	answer, err := w.ollamaAskStream(ctx, Question{}, input, session.modelID, 16, func(string) error { cancel(); return nil })
	if !errors.Is(err, context.Canceled) || answer != "Partial answer" || l.ai.ollama != session {
		t.Fatal("Stop discarded resident session or partial answer", answer, err)
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("Stop did not cancel private generation request")
	}
}
func TestOllamaEmitterFailureCancelsAndIncompleteStreamFails(t *testing.T) {
	emittedError := errors.New("writer stopped")
	disconnected := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": "partial"}, "done": false})
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(disconnected)
	}))
	input, _ := prompt(Question{Mode: "chat", Question: "A question"})
	session := &ollamaSession{endpoint: server.URL, client: server.Client()}
	answer, err := session.answer(t.Context(), input, "", "test-model", 16, nil, func(string) error { return emittedError })
	if answer != "partial" || !errors.Is(err, emittedError) {
		t.Fatal(answer, err)
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("emitter failure left generation running")
	}
	server.Close()
	incomplete := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": "partial"}, "done": false})
	}))
	defer incomplete.Close()
	session = &ollamaSession{endpoint: incomplete.URL, client: incomplete.Client()}
	answer, err = session.answer(t.Context(), input, "", "test-model", 16, nil, nil)
	if answer != "partial" || err == nil {
		t.Fatal("truncated response presented as complete", answer, err)
	}
}
func TestOllamaSelectionDoesNotRequireLegacyEngine(t *testing.T) {
	s := AIInfo{Supported: true, Ollama: true, AIOptions: AIOptions{Model: "ai-qwen-35-9b-mlx"}, Memory: 24e9, Available: 24e9, Files: []AIFile{{Name: "ai-qwen-35-9b-mlx", Ready: true, Size: 9e9}}}
	if got := s.selectModel(); got != "ai-qwen-35-9b-mlx" {
		t.Fatal("new runtime still requires legacy engine", got)
	}
	s.Ollama = false
	if got := s.selectModel(); got != "" {
		t.Fatal("legacy model without runtime unexpectedly selected", got)
	}
}
