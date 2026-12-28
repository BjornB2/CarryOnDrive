package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type MCPTool struct {
	Name, Description string
	InputSchema       json.RawMessage
}

var mcpNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)

func mcpValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err == nil && len(raw) <= 1024 && u.Scheme == "http" && u.User == nil && !strings.ContainsAny(raw, "?#") {
		addr, e := netip.ParseAddr(u.Hostname())
		port, ep := strconv.ParseUint(u.Port(), 10, 16)
		if e == nil && addr.Zone() == "" && addr.IsLoopback() && ep == nil && port != 0 {
			return nil
		}
	}
	return errors.New("MCP requires an HTTP loopback address and explicit port")
}

type boundedMCPTransport struct {
	http.Transport
	endpoint string
}
type mcpResponseBody struct {
	io.Reader
	io.Closer
}

func (t *boundedMCPTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.String() != t.endpoint {
		return nil, errors.New("MCP endpoint changed")
	}
	res, err := t.Transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	// Bound both JSON and SSE streams without buffering an open event stream.
	const limit = 1 << 20
	if res.ContentLength > limit {
		res.Body.Close()
		return nil, errors.New("MCP response too large")
	}
	res.Body = mcpResponseBody{io.LimitReader(res.Body, limit), res.Body}
	return res, nil
}

func isSolidEndpoint(endpoint string) bool {
	u, _ := url.Parse(endpoint)
	if runtime.GOOS == "darwin" && u.Hostname() == "127.0.0.1" && (u.Path == "" || u.Path == "/") {
		home, e := os.UserHomeDir()
		if e == nil {
			marker := filepath.Join(home, "Library", "Application Support", "SolidCraft", "control", u.Port()+".token")
			if info, e := os.Lstat(marker); e == nil && info.Mode().IsRegular() {
				return true
			}
		}
	}
	return false
}

// Each operation owns its own session. The SDK handles negotiation, stream
// framing, JSON-RPC IDs and shutdown. No sampling, roots or user prompts.
func mcpConnect(ctx context.Context, endpoint string) (*mcp.ClientSession, error) {
	if err := mcpValidateURL(endpoint); err != nil {
		return nil, err
	}
	// SolidCraft publishes a local control socket. Only the installed CLI
	// handles authentication. Never accept a command from a server setting.
	if isSolidEndpoint(endpoint) {
		u, _ := url.Parse(endpoint)
		cmd, err := solidCommand(ctx, "mcp", "--connect", u.Host)
		if err != nil {
			return nil, err
		}
		client := mcp.NewClient(&mcp.Implementation{Name: "CarryOnDrive", Version: "1.0"}, nil)
		return client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	}
	session, err := mcpHTTPConnect(ctx, endpoint)
	if err != nil && !strings.Contains(strings.TrimPrefix(endpoint, "http://"), "/") && ctx.Err() == nil {
		return mcpHTTPConnect(ctx, endpoint+"/mcp")
	}
	return session, err
}

func mcpHTTPConnect(ctx context.Context, endpoint string) (*mcp.ClientSession, error) {
	tr := &boundedMCPTransport{endpoint: endpoint}
	tr.DialContext = (&net.Dialer{Timeout: 2 * time.Second}).DialContext
	tr.MaxResponseHeaderBytes = 32 << 10
	tr.DisableKeepAlives = true
	tr.DisableCompression = true
	hc := &http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	client := mcp.NewClient(&mcp.Implementation{Name: "CarryOnDrive", Version: "1.0"}, nil)
	return client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: hc, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
}

func mcpList(parent context.Context, endpoint string) ([]MCPTool, error) {
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	session, err := mcpConnect(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	tools := []MCPTool{}
	seen := map[string]bool{}
	params := &mcp.ListToolsParams{}
	size := 0
	for page := 0; page < 16; page++ {
		result, err := session.ListTools(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, t := range result.Tools {
			if t == nil || !mcpNamePattern.MatchString(t.Name) || seen[t.Name] || len(tools) >= 256 || len(t.Description) > 16384 {
				return nil, errors.New("invalid or oversized MCP tool list")
			}
			schema, err := json.Marshal(t.InputSchema)
			size += len(schema) + len(t.Description)
			if err != nil || len(schema) > 65536 || schema[0] != '{' || size > 1<<20 {
				return nil, errors.New("invalid or oversized MCP schema")
			}
			seen[t.Name] = true
			tools = append(tools, MCPTool{t.Name, t.Description, schema})
		}
		if result.NextCursor == "" {
			return tools, nil
		}
		params.Cursor = result.NextCursor
	}
	return nil, errors.New("MCP tool pagination limit reached")
}

type mcpToolError struct{ detail string }

func (e *mcpToolError) Error() string { return e.detail }

func mcpCall(parent context.Context, endpoint, name string, args json.RawMessage) (string, error) {
	args = bytes.TrimSpace(args)
	if !mcpNamePattern.MatchString(name) || len(args) > 1<<20 || !json.Valid(args) || args[0] != '{' {
		return "", errors.New("invalid MCP tool request")
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	session, err := mcpConnect(ctx, endpoint)
	if err != nil {
		return "", err
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	var text []string
	for _, item := range result.Content {
		if t, ok := item.(*mcp.TextContent); ok {
			text = append(text, t.Text)
		}
	}
	if result.IsError || result.NeedsInput() {
		detail := cadClip(strings.Join(text, "\n"), 6000)
		if detail == "" && result.StructuredContent != nil {
			b, _ := json.Marshal(result.StructuredContent)
			detail = cadClip(string(b), 6000)
		}
		if detail == "" {
			detail = "MCP tool reported failure or needs additional input"
		}
		return "", &mcpToolError{detail: detail}
	}
	if len(text) == 0 && result.StructuredContent != nil {
		b, err := json.Marshal(result.StructuredContent)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	if len(text) == 0 && len(result.Content) > 0 {
		return "", errors.New("MCP returned non-text content")
	}
	return strings.Join(text, "\n"), nil
}
