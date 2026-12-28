package library

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPNativeUsesActualToolConversation(t *testing.T) {
	messages := []mcpNativeMessage{{Role: "system", Content: "Use local tools"}, {Role: "user", Content: "Inspect the current design"}, {Role: "assistant", Calls: json.RawMessage(`[{"function":{"name":"inspect_design","arguments":{"measure":true}}}]`)}, {Role: "tool", ToolName: "inspect_design", Content: `{"body_count":2}`}}
	tools := []nativeTool{{Type: "function", Function: nativeToolSpec{Name: "measure", Description: "Measure current geometry", Parameters: map[string]any{"type": "object"}}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Error(r.URL.Path)
		}
		var req struct {
			Messages []mcpNativeMessage
			Tools    []nativeTool
			Format   any
			Stream   bool
		}
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		if len(req.Messages) != 4 || req.Messages[2].Role != "assistant" || len(req.Messages[2].Calls) == 0 || req.Messages[3].Role != "tool" || req.Messages[3].ToolName != "inspect_design" || req.Messages[3].Content != `{"body_count":2}` {
			t.Error("native tool role history changed", req.Messages)
		}
		if req.Format != nil || len(req.Tools) != 1 || req.Stream {
			t.Error("tools were forced through a JSON format")
		}
		io.WriteString(w, `{"done":true,"done_reason":"stop","message":{"role":"assistant","tool_calls":[{"function":{"name":"measure","arguments":{}}}]}}`)
	}))
	defer server.Close()
	raw, e := mcpNativeHTTP(context.Background(), server.URL, server.Client(), "model", messages, tools)
	if e != nil {
		t.Fatal(e)
	}
	name, args, e := parseNativeProposal(raw, true, tools)
	if e != nil || name != "measure" || string(args) != "{}" {
		t.Fatal(name, string(args), e)
	}
}
func TestMCPNativeDoesNotHideRuntimeFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "runtime failed", 500) }))
	defer server.Close()
	_, e := mcpNativeHTTP(context.Background(), server.URL, server.Client(), "model", nil, nil)
	if e == nil || !strings.Contains(e.Error(), "500") {
		t.Fatal(e)
	}
}
func TestMCPNativeContinuationRejectsOtherSession(t *testing.T) {
	mcpNativeWorks.Lock()
	mcpNativeWorks.items["n-test"] = &mcpNativeWork{session: "owner"}
	mcpNativeWorks.Unlock()
	defer func() { mcpNativeWorks.Lock(); delete(mcpNativeWorks.items, "n-test"); mcpNativeWorks.Unlock() }()
	var w Kiwix
	if _, e := w.continueMCPNative(context.Background(), "different", MCPPlanRequest{Continue: "n-test"}); e == nil {
		t.Fatal("wrong session accepted")
	}
}

func TestMCPNativeHistoryRetainsCompleteToolExchange(t *testing.T) {
	messages := []mcpNativeMessage{{Role: "system", Content: "skill"}, {Role: "user", Content: "original task"}}
	for i := 0; i < 8; i++ {
		messages = append(messages, mcpNativeMessage{Role: "assistant", Calls: json.RawMessage(`[{"function":{"name":"inspect","arguments":{}}}]`)}, mcpNativeMessage{Role: "tool", ToolName: "inspect", Content: strings.Repeat("x", 12000)})
	}
	got := mcpNativeTrimHistory(messages)
	if got[0].Role != "system" || got[1].Content != "original task" || got[2].Role != "assistant" {
		t.Fatal("task or exchange lost")
	}
	for i := 2; i < len(got); i += 2 {
		if i+1 >= len(got) || len(got[i].Calls) == 0 || got[i+1].Role != "tool" {
			t.Fatal("orphan tool message")
		}
	}
	if len(got) >= len(messages) {
		t.Fatal("history did not compact")
	}
}

func TestNativeMCPLargeArguments(t *testing.T) {
	tools := []nativeTool{{Type: "function", Function: nativeToolSpec{Name: "script", Parameters: map[string]any{"type": "object"}}}}
	args := map[string]any{"source": strings.Repeat("x", 5000)}
	raw, _ := json.Marshal(map[string]any{"done": true, "done_reason": "stop", "message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"function": map[string]any{"name": "script", "arguments": args}}}}})
	if _, _, e := parseNativeProposal(raw, true, tools); e == nil {
		t.Fatal("legacy budget changed")
	}
	name, got, e := parseNativeProposalBounded(raw, true, tools, 32768)
	if e != nil || name != "script" || len(got) < 5000 {
		t.Fatal(name, len(got), e)
	}
}
