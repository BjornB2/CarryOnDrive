package library

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
)

// Schema constraints are passed to runtimes that support them. The same schema
// validates the returned object on every runtime before any tool is called.
func (w *Kiwix) mcpStructured(ctx context.Context, instruction, input string, schema json.RawMessage, out any) error {
	if !json.Valid(schema) {
		return errors.New("invalid output schema")
	}
	raw, e := w.askStream(ctx, Question{Question: cadClip(input, 5600), Mode: "chat", internalPrompt: metadataPrompt(instruction+" Return one JSON object that matches this schema: "+string(schema), input), cadPlan: true, jsonSchema: mcpGrammarSchema(schema)}, nil)
	if e != nil {
		return e
	}
	a, b := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}')
	if a < 0 || b < a {
		return errors.New("missing JSON object")
	}
	obj := json.RawMessage(raw[a : b+1])
	if e = mcpCheckArgs(schema, obj); e != nil {
		return e
	}
	return json.Unmarshal(obj, out)
}

// Some tool schemas use full uint64 bounds. Ollama's grammar compiler accepts
// signed int64 only. Omit those bounds in grammar and validate the original
// schema after generation, before execution.
func mcpGrammarSchema(schema json.RawMessage) json.RawMessage {
	var tree any
	if json.Unmarshal(schema, &tree) != nil {
		return schema
	}
	var walk func(any)
	walk = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			for k, val := range node {
				if k == "maximum" || k == "minimum" || k == "exclusiveMaximum" || k == "exclusiveMinimum" || k == "maxItems" || k == "maxLength" {
					if n, ok := val.(float64); ok && math.Abs(n) >= 9223372036854775807 {
						delete(node, k)
						continue
					}
				}
				walk(val)
			}
		case []any:
			for _, val := range node {
				walk(val)
			}
		}
	}
	walk(tree)
	b, e := json.Marshal(tree)
	if e != nil {
		return schema
	}
	return b
}
