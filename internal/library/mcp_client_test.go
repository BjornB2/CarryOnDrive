package library

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPTransportEndpoint(t *testing.T) {
	for _, valid := range []string{"http://127.0.0.1:8123/mcp", "http://[::1]:8000"} {
		if err := mcpValidateURL(valid); err != nil {
			t.Errorf("%s: %v", valid, err)
		}
	}
	for _, invalid := range []string{"http://localhost:80", "http://127.0.0.1", "http://127.0.0.1:0", "http://127.0.0.1:65536", "http://192.168.1.1:443", "https://127.0.0.1:443", "http://u:p@127.0.0.1:80", "http://127.0.0.1:80?key=x", "http://[::1%25lo]:9999", "http://127.0.0.1:80#x", "file:///tmp"} {
		if mcpValidateURL(invalid) == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestMCPTransportRejectRedirect(t *testing.T) {
	var reached atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer destination.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	if _, err := mcpList(t.Context(), origin.URL); err == nil || reached.Load() {
		t.Fatal("unexpected redirect")
	}
}

func TestMCPTransportOfficialServer(t *testing.T) {
	for _, asJSON := range []bool{false, true} {
		t.Run(map[bool]string{true: "JSON", false: "SSE"}[asJSON], func(t *testing.T) {
			srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
			type Input struct {
				Text string `json:"text"`
			}
			var calls atomic.Int32
			mcp.AddTool(srv, &mcp.Tool{Name: "echo", Description: "Echo text"}, func(ctx context.Context, r *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
				calls.Add(1)
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: in.Text}}}, nil, nil
			})
			ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{JSONResponse: asJSON}))
			defer ts.Close()
			tools, err := mcpList(t.Context(), ts.URL)
			if err != nil || len(tools) != 1 || tools[0].Name != "echo" || !json.Valid(tools[0].InputSchema) || calls.Load() != 0 {
				t.Fatalf("tools %v, %v", tools, err)
			}
			got, err := mcpCall(t.Context(), ts.URL, "echo", json.RawMessage(`{"text":"offline"}`))
			if err != nil || got != "offline" || calls.Load() != 1 {
				t.Fatalf("got %q, %v, calls=%d", got, err, calls.Load())
			}
		})
	}
}

func TestMCPToolFailureContent(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "reject", Description: "Reject invalid inputs"}, func(ctx context.Context, r *mcp.CallToolRequest, in struct {
		Text string `json:"text"`
	}) (*mcp.CallToolResult, any, error) { return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "missing required diameter"}}}, nil, nil })
	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	defer ts.Close()
	got, e := mcpCall(t.Context(), ts.URL, "reject", json.RawMessage(`{"text":"test"}`))
	detail, ok := e.(*mcpToolError)
	if got != "" || !ok || detail.detail != "missing required diameter" {
		t.Fatal(got, e)
	}
}
