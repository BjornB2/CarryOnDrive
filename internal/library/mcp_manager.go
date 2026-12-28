package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"
	"unicode"
)

const mcpConfig = "Config/mcp.json"

type MCPServer struct {
	ID, Name, URL string
	Enabled       bool
}
type MCPRequest struct {
	Action, ID, Name string
	Server           *MCPServer
	Arguments        json.RawMessage
	Review           *toolReview
	Approved         *bool
}
type mcpInvocation struct {
	Server    MCPServer
	Name      string
	Arguments json.RawMessage
}

// Session-local state. Only server settings are written to the drive.
type MCPManager struct {
	mu       sync.Mutex
	policy   toolPolicy
	pending  *mcpInvocation
	known    map[MCPServer]map[string]bool
	revision uint64
}

func validMCPServer(s MCPServer) bool {
	return s.ID != "" && len(s.ID) <= 64 && strings.TrimSpace(s.Name) != "" && len(s.Name) <= 120 &&
		len(s.URL) <= 1024 && !strings.ContainsFunc(s.Name, unicode.IsControl) && mcpValidateURL(s.URL) == nil
}
func (l *Library) mcpServers() ([]MCPServer, error) {
	rows := []MCPServer{}
	data, err := l.read(mcpConfig)
	if errors.Is(err, fs.ErrNotExist) {
		return rows, nil
	}
	if err != nil || json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > 24 {
		return nil, fs.ErrInvalid
	}
	seen := map[string]bool{}
	for _, s := range rows {
		if !validMCPServer(s) || seen[s.ID] {
			return nil, fs.ErrInvalid
		}
		seen[s.ID] = true
	}
	return rows, nil
}

func (m *MCPManager) Handle(ctx context.Context, l *Library, session string, r MCPRequest) (any, error) {
	if session == "" {
		return nil, fs.ErrPermission
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rows, err := l.mcpServers()
	if err != nil {
		return nil, err
	}
	index := func(id string) int {
		for i, s := range rows {
			if id == s.ID {
				return i
			}
		}
		return -1
	}
	switch r.Action {
	case "list":
		return map[string]any{"Servers": rows}, nil
	case "save", "remove":
		if r.Action == "remove" {
			i := index(r.ID)
			if i < 0 {
				return nil, fs.ErrInvalid
			}
			rows = append(rows[:i], rows[i+1:]...)
		} else {
			if r.Server == nil {
				return nil, fs.ErrInvalid
			}
			s := *r.Server
			s.Name = strings.TrimSpace(s.Name)
			s.URL = strings.TrimSpace(s.URL)
			if s.ID == "" {
				if len(rows) >= 24 {
					return nil, fs.ErrInvalid
				}
				s.ID = rand.Text()
				rows = append(rows, s)
			} else {
				i := index(s.ID)
				if i < 0 {
					return nil, fs.ErrInvalid
				}
				rows[i] = s
			}
			if !validMCPServer(s) {
				return nil, fs.ErrInvalid
			}
		}
		b, err := json.Marshal(rows)
		if err != nil || len(b) > 65536 {
			return nil, fs.ErrInvalid
		}
		if err = l.save(mcpConfig, b); err != nil {
			return nil, err
		}
		m.revision++
		m.known = nil
		m.pending = nil
		return map[string]any{"Servers": rows}, nil
	case "tools", "prepare":
		i := index(r.ID)
		if i < 0 || !rows[i].Enabled {
			return nil, fs.ErrPermission
		}
		s := rows[i]
		if r.Action == "tools" {
			rev := m.revision
			delete(m.known, s)
			m.mu.Unlock()
			tools, e := mcpList(ctx, s.URL)
			m.mu.Lock()
			if e != nil {
				return nil, e
			}
			if rev != m.revision {
				return nil, fs.ErrPermission
			}
			names := map[string]bool{}
			for _, t := range tools {
				if t.Name == "" || len(t.Name) > 128 || strings.ContainsFunc(t.Name, unicode.IsControl) || names[t.Name] {
					return nil, fs.ErrInvalid
				}
				names[t.Name] = true
			}
			if m.known == nil {
				m.known = map[MCPServer]map[string]bool{}
			}
			m.known[s] = names
			if tools == nil {
				tools = []MCPTool{}
			}
			return map[string]any{"Tools": tools}, nil
		}
		if !m.known[s][r.Name] || len(r.Arguments) > 32768 || len(r.Arguments) == 0 || r.Arguments[0] != '{' || !json.Valid(r.Arguments) {
			return nil, fs.ErrInvalid
		}
		inv := mcpInvocation{s, r.Name, bytes.Clone(r.Arguments)}
		// Bind the existing consent mechanism to the exact snapshot, without
		// copying file contents into the review token or persistent chat history.
		data, err := json.Marshal(inv)
		if err != nil {
			return nil, err
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		m.policy.rules = map[string]toolRule{"mcp_call": {effect: toolShare, validate: func(_ string, _ json.RawMessage) (string, error) { return digest, nil }}}
		_, review, err := m.policy.prepare(session, "", "mcp_call", json.RawMessage("{}"))
		if err != nil {
			return nil, err
		}
		m.pending = &inv
		m.clearAfter(review.ID)

		return map[string]any{"Review": review, "Server": s}, nil
	case "resolve":
		if r.Review == nil || r.Approved == nil || r.Server != nil || r.ID != "" || r.Name != "" || r.Arguments != nil {
			return nil, fs.ErrInvalid
		}
		_, err := m.policy.resolve(session, *r.Review, *r.Approved)
		inv := m.pending
		m.pending = nil
		if !*r.Approved {
			return map[string]string{"Result": ""}, nil
		}
		if err != nil || inv == nil {
			return nil, fs.ErrPermission
		}
		i := index(inv.Server.ID)
		if i < 0 || rows[i] != inv.Server || !m.known[inv.Server][inv.Name] {
			return nil, fs.ErrPermission
		}
		m.mu.Unlock()
		result, e := mcpCall(ctx, inv.Server.URL, inv.Name, inv.Arguments)
		m.mu.Lock()
		var toolError *mcpToolError
		if errors.As(e, &toolError) {
			failure, _ := json.Marshal(map[string]any{"ok": false, "error": toolError.detail})
			return map[string]string{"Result": string(failure)}, nil
		}
		if e != nil {
			return nil, e
		}
		return map[string]string{"Result": result}, nil
	}
	return nil, fs.ErrInvalid
}

func (m *MCPManager) clearAfter(id string) {
	time.AfterFunc(2*time.Minute, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.policy.pending != nil && m.policy.pending.ID == id {
			m.pending = nil
		}
	})
}
