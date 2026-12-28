package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNativeToolTransports(t *testing.T) {
	for _, ollama := range []bool{false, true} {
		t.Run(fmt.Sprintf("ollama=%t", ollama), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Model    string
					Tools    []nativeTool
					Stream   bool
					Think    *bool
					Messages []ollamaMessage
				}
				if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "qwen" || body.Stream || len(body.Messages) != 2 || body.Messages[1].Content != "3 boxes of 12 plus 5" || len(body.Tools) != 1 || body.Tools[0].Type != "function" || body.Tools[0].Function.Name != "calculate" || body.Tools[0].Function.Parameters["additionalProperties"] != false {
					t.Error("wrong native payload")
					w.WriteHeader(400)
					return
				}
				if ollama {
					if r.URL.Path != "/api/chat" || body.Think == nil || *body.Think {
						t.Error("wrong Ollama route")
					}
					io.WriteString(w, `{"done":true,"done_reason":"stop","message":{"role":"assistant","content":"","tool_calls":[{"function":{"index":0,"name":"calculate","arguments":{"expression":"3*12+5"}}}]}}`)
				} else {
					if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test" {
						t.Error("wrong llama.cpp route")
					}
					io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"call-1","type":"function","function":{"name":"calculate","arguments":"{\"expression\":\"3*12+5\"}"}}]}}]}`)
				}
			}))
			defer srv.Close()
			client := srv.Client()
			if !ollama {
				client = &http.Client{Transport: ggufBearer("test")}
			}
			name, args, e := nativeProposal(t.Context(), srv.URL, client, "qwen", "3 boxes of 12 plus 5", ollama)
			if e != nil || name != "calculate" || string(args) != `{"expression":"3*12+5"}` {
				t.Fatal(name, string(args), e)
			}
		})
	}
}
func TestNativeToolRejectAmbiguity(t *testing.T) {
	tools := []nativeTool{{"function", nativeToolSpec{Name: "calculate"}}}
	call := `{"function":{"name":"calculate","arguments":{"expression":"3+4"}}}`
	wrap := func(s string) string { return `{"done":true,"message":{"role":"assistant","tool_calls":[` + s + `]}}` }
	for _, s := range []string{
		wrap(call + "," + call),
		wrap(strings.Replace(call, "calculate", "write", 1)),
		wrap(strings.Replace(call, `"name"`, `"Name":"write","name"`, 1)),
		wrap(strings.Replace(call, `"expression"`, `"expres\u0073ion":"4","expression"`, 1)),
		strings.Replace(wrap(call), `"done":true`, `"done":false`, 1),
		strings.Replace(wrap(call), `"done":true`, `"done":true,"done_reason":"length"`, 1),
		strings.Replace(wrap(call), "assistant", "user", 1),
		wrap(call) + "{}",
	} {
		if n, a, e := parseNativeProposal([]byte(s), true, tools); e == nil || n != "" || a != nil {
			t.Errorf("accepted %s", s)
		}
	}
	duplicated := `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"type":"function","function":{"name":"calculate","arguments":"{\"expression\":\"1\",\"expression\":\"4\"}"}}]}}]}`
	if _, _, e := parseNativeProposal([]byte(duplicated), false, tools); e == nil {
		t.Error("duplicate escaped arguments")
	}
	plain := `{"done":true,"message":{"role":"assistant","content":"<tool_call>calculate(2+2)</tool_call>"}}`
	if n, a, e := parseNativeProposal([]byte(plain), true, tools); n != "" || a != nil || e != nil {
		t.Error("ordinary text must not trigger tools")
	}
}
func TestNativeToolTransportBounds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, strings.Repeat(" ", 65536)+`{"done":true,"message":{"role":"assistant"}}`)
	}))
	defer srv.Close()
	if _, _, e := nativeProposal(t.Context(), srv.URL, srv.Client(), "qwen", "2+2", true); e == nil {
		t.Error("oversized response accepted")
	}
	if _, _, e := nativeProposal(t.Context(), "https://example.invalid", srv.Client(), "qwen", "2+2", true); !errors.Is(e, os.ErrInvalid) {
		t.Error("remote endpoint not rejected")
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, _, e := nativeProposal(ctx, srv.URL, srv.Client(), "qwen", "2+2", true); !errors.Is(e, context.Canceled) {
		t.Error("cancellation lost")
	}
}
func TestNativeToolMissingGGUFServerRestoresFile(t *testing.T) {
	dir := t.TempDir()
	f, e := os.CreateTemp(dir, "weights")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, e = f.WriteString("example"); e != nil {
		t.Fatal(e)
	}
	if _, _, e := ggufProposal(t.Context(), dir, f, f.Name(), "qwen", "7+4"); e == nil {
		t.Fatal("missing server accepted")
	}
	if offset, e := f.Seek(0, io.SeekCurrent); offset != 0 || e != nil {
		t.Error("cannot resume fallback")
	}
	if _, e := os.Stat(dir + "/tool-auth"); !os.IsNotExist(e) {
		t.Error("leftover credentials")
	}
}
