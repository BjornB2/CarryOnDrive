package library

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Only compiled, server-selected tools may be advertised. Neither a model nor
// a document can register a tool, select an endpoint, or grant permission.
type nativeToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}
type nativeTool struct {
	Type     string         `json:"type"`
	Function nativeToolSpec `json:"function"`
}

func nativeProposal(ctx context.Context, endpoint string, client *http.Client, model, question string, ollama bool) (string, json.RawMessage, error) {
	return nativeProposalFor(ctx, endpoint, client, model, question, ollama, calculatorGroup)
}
func nativeProposalFor(ctx context.Context, endpoint string, client *http.Client, model, question string, ollama bool, group proposalGroup) (string, json.RawMessage, error) {
	if group == libraryGroup {
		return requestNativeProposal(ctx, endpoint, client, model, question, ollama, librarySearchSpec())
	}
	if group == factsGroup {
		return requestNativeProposal(ctx, endpoint, client, model, question, ollama, systemTools())
	}
	calc := nativeToolSpec{
		Name:        "calculate",
		Description: "Evaluate one arithmetic expression. Use only numbers copied from the question, parentheses and + - * /. Preserve decimal separators. Do not include an equals sign or result.",
		Parameters:  map[string]any{"type": "object", "required": []string{"expression"}, "additionalProperties": false, "properties": map[string]any{"expression": map[string]string{"type": "string", "description": "Example: 3 boxes of 12 plus 5 extra -> 3*12+5"}}},
	}
	return requestNativeProposal(ctx, endpoint, client, model, question, ollama, []nativeTool{{"function", calc}})
}

// The only output is a proposal. Validation and authorization happen before
// dispatch in the host, never through an assistant message or a second model.
func requestNativeProposal(ctx context.Context, endpoint string, client *http.Client, model, question string, ollama bool, tools []nativeTool) (string, json.RawMessage, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || u.RequestURI() != "/" || u.Fragment != "" || client == nil || model == "" || len(tools) == 0 || len(question) > 2048 || strings.TrimSpace(question) == "" {
		return "", nil, fs.ErrInvalid
	}
	instruction := "For a calculation propose one tool call. Use only the numbers in the question. Otherwise reply NONE. Never compute the result yourself."
	if tools[0].Function.Name == "search_library" {
		instruction = "Use search_library once. Extract the requested topic or article title from the question. Preserve an exact title, otherwise use English keywords. Never supply paths or identifiers."
	} else if tools[0].Function.Name != "calculate" {
		instruction = "Select exactly one local tool only if it answers this question about the current computer, local time or CarryOn drive. Use empty arguments. Otherwise reply NONE. Do not invent values."
	}
	payload := map[string]any{
		"model": model, "tools": tools, "stream": false,
		"messages": []ollamaMessage{
			{Role: "system", Content: instruction},
			{Role: "user", Content: cleanPrompt(question)},
		},
	}
	path := "/v1/chat/completions"
	if ollama {
		path = "/api/chat"
		payload["think"] = false
		payload["keep_alive"] = "10m"
		payload["options"] = map[string]int{"temperature": 0, "num_predict": 192, "num_ctx": 8192, "num_thread": 2}
	} else {
		payload["temperature"] = 0
		payload["max_tokens"] = 192
		payload["tool_choice"] = "auto"
		payload["parallel_tool_calls"] = false
		payload["chat_template_kwargs"] = map[string]bool{"enable_thinking": false}
	}
	data, e := json.Marshal(payload)
	if e != nil {
		return "", nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(endpoint, "/")+path, bytes.NewReader(data))
	if e != nil {
		return "", nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	// Preserve the launcher's private loopback transport; never follow redirects.
	local := &http.Client{Transport: client.Transport, Timeout: client.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := local.Do(req)
	if e != nil {
		return "", nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", nil, fs.ErrInvalid
	}
	const maxReply = 64 << 10
	raw, e := io.ReadAll(io.LimitReader(res.Body, maxReply+1))
	if e != nil {
		return "", nil, e
	}
	if len(raw) > maxReply {
		return "", nil, fs.ErrInvalid
	}
	return parseNativeProposal(raw, ollama, tools)
}

type nativeReplyMessage struct {
	Role  string `json:"role"`
	Calls []struct {
		Type     string `json:"type"`
		Function struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

func parseNativeProposal(raw []byte, ollama bool, tools []nativeTool) (string, json.RawMessage, error) {
	return parseNativeProposalBounded(raw, ollama, tools, 4096)
}
func parseNativeProposalBounded(raw []byte, ollama bool, tools []nativeTool, argumentLimit int) (string, json.RawMessage, error) {
	var r struct {
		Error   json.RawMessage    `json:"error"`
		Done    bool               `json:"done"`
		Reason  string             `json:"done_reason"`
		Message nativeReplyMessage `json:"message"`
		Choices []struct {
			Reason  string             `json:"finish_reason"`
			Message nativeReplyMessage `json:"message"`
		} `json:"choices"`
	}
	invalid := fs.ErrInvalid
	if !nativeUniqueJSON(raw) || json.Unmarshal(raw, &r) != nil || len(r.Error) > 0 {
		return "", nil, invalid
	}
	m, reason := r.Message, r.Reason
	if ollama {
		if !r.Done || len(r.Choices) > 0 {
			return "", nil, invalid
		}
	} else {
		if len(r.Choices) != 1 || len(m.Calls) > 0 {
			return "", nil, invalid
		}
		m, reason = r.Choices[0].Message, r.Choices[0].Reason
	}
	if m.Role != "assistant" || !(reason == "stop" || reason == "tool_calls" || ollama && reason == "") {
		return "", nil, invalid
	}
	if len(m.Calls) == 0 {
		return "", nil, nil
	}
	if len(m.Calls) != 1 {
		return "", nil, invalid
	}
	call := m.Calls[0]
	if call.Type != "function" && !(ollama && call.Type == "") {
		return "", nil, invalid
	}
	args := call.Function.Arguments
	if !ollama {
		var encoded string
		if json.Unmarshal(args, &encoded) != nil {
			return "", nil, invalid
		}
		args = bytes.TrimSpace([]byte(encoded))
	}
	if len(args) == 0 || len(args) > argumentLimit || args[0] != '{' || !nativeUniqueJSON(args) {
		return "", nil, invalid
	}
	for _, tool := range tools {
		if tool.Function.Name == call.Function.Name {
			return call.Function.Name, args, nil
		}
	}
	return "", nil, invalid
}

// encoding/json normally accepts duplicate keys (including case aliases).
// Reject ambiguous envelopes and the nested JSON string used by llama.cpp.
func nativeUniqueJSON(raw []byte) bool {
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value func(int) bool
	value = func(depth int) bool {
		if depth > 16 {
			return false
		}
		tok, e := dec.Token()
		if e != nil {
			return false
		}
		delim, ok := tok.(json.Delim)
		if !ok {
			return true
		}
		keys := map[string]bool{}
		for dec.More() {
			if delim == '{' {
				k, e := dec.Token()
				name, ok := k.(string)
				name = strings.ToUpper(name)
				if e != nil || !ok || keys[name] {
					return false
				}
				keys[name] = true
			}
			if !value(depth + 1) {
				return false
			}
		}
		_, e = dec.Token()
		return e == nil
	}
	return value(0)
}
