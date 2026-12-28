package library

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPConnectViaChat(t *testing.T) {
	r := mcpRoute{Name: "Atlas", Port: 28113}
	s := r.connection("Gebruik Atlas op poort 28113")
	if s == nil || s.ID != "" || s.URL != "http://127.0.0.1:28113" || !s.Enabled {
		t.Fatalf("%+v", s)
	}
	if r.connection("poort 281134") != nil || r.connection("gebruik Atlas") != nil {
		t.Fatal("unconfirmed port")
	}
}
func TestMCPToolSchemaOffline(t *testing.T) {
	schema := []byte(`{"type":"object","required":["id"],"properties":{"id":{"type":"number"}}}`)
	if mcpCheckArgs(schema, []byte(`{"id":42}`)) != nil || mcpCheckArgs(schema, []byte(`{"id":"x"}`)) == nil || mcpCheckArgs([]byte(`{"$ref":"https://example.invalid/x"}`), []byte("{}")) == nil {
		t.Fatal("schema validation")
	}
}
func TestMCPSkillsOffline(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	srv.AddResource(&mcp.Resource{Name: "Atlas", URI: "skill://atlas"}, func(ctx context.Context, r *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: "skill://atlas", Text: "atlas-docs"}}}, nil
	})
	srv.AddPrompt(&mcp.Prompt{Name: "skill-print"}, func(ctx context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: "print-docs"}}}}, nil
	})
	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	defer ts.Close()
	docs := mcpSkills(t.Context(), ts.URL, "atlas")
	if !strings.Contains(docs, "atlas-docs") || !strings.Contains(docs, "print-docs") {
		t.Fatalf("missing skills: %s", docs)
	}
}
func TestMCPOnlyPortWithMCPPath(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	ts := httptest.NewServer(mux)
	defer ts.Close()
	client, e := mcpConnect(t.Context(), ts.URL)
	if e != nil {
		t.Fatal(e)
	}
	client.Close()
}

func TestMCPDynamicCommandSchemas(t *testing.T) {
	registry := map[string]json.RawMessage{"custom.create": json.RawMessage(`{"type":"object","properties":{"data":{"type":"string"}},"additionalProperties":false}`)}
	if e := mcpValidateCommands(registry, json.RawMessage(`{"commands":[{"command":"custom.create","params":{"data":"value"}}],"rollback":true}`)); e != nil {
		t.Fatal(e)
	}
	for _, item := range []string{`{"command":"other","params":{}}`, `{"command":"custom.create","params":{"extra":0}}`} {
		if mcpValidateCommands(registry, json.RawMessage(`{"commands":[`+item+`],"rollback":true}`)) == nil {
			t.Fatal("unexpected acceptance", item)
		}
	}
}
