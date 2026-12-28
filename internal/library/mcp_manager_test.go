package library

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMCPConsentBoundary(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	var m MCPManager
	handle := func(r MCPRequest) (any, error) { return m.Handle(context.Background(), l, "session", r) }
	s := MCPServer{Name: "Local", Enabled: true, URL: "http://127.0.0.1:6789/mcp"}
	if _, err := handle(MCPRequest{Action: "save", Server: &s}); err != nil {
		t.Fatal(err)
	}
	rows, err := l.mcpServers()
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	s = rows[0]
	req := MCPRequest{Action: "prepare", ID: s.ID, Name: "echo", Arguments: json.RawMessage(`{"text":"private"}`)}
	if _, err := handle(req); err == nil {
		t.Fatal("unlisted tool accepted")
	}
	m.known = map[MCPServer]map[string]bool{s: {"echo": true}}
	for _, bad := range []string{"null", "[]", `{"text":"` + strings.Repeat("x", 32768) + `"}`} {
		r := req
		r.Arguments = json.RawMessage(bad)
		if _, err := handle(r); err == nil {
			t.Fatal("invalid arguments accepted")
		}
	}
	v, err := handle(req)
	if err != nil {
		t.Fatal(err)
	}
	review := v.(map[string]any)["Review"].(*toolReview)
	if strings.Contains(review.Action, "private") {
		t.Fatal("leaked arguments")
	}
	m.policy.expires = time.Now().Add(-time.Minute)
	ok := true
	if _, err = handle(MCPRequest{Action: "resolve", Review: review, Approved: &ok}); err == nil || m.pending != nil {
		t.Fatal("expired review")
	}
}
