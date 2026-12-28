package library

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestMCPItemSchemaPreservesReferences(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","properties":{"length":{"$ref":"#/$defs/Length"}},"required":["length"],"additionalProperties":false,"$defs":{"Length":{"type":"number","minimum":1}}}`)
	schema := mcpItemSchema(raw)
	if e := mcpCheckArgs(schema, json.RawMessage(`{"items":[{"length":4}]}`)); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{`{"items":[]}`, `{"items":[{"length":0}]}`, `{"items":[{"length":4,"invented":1}]}`, `{"items":[{}]}`} {
		if mcpCheckArgs(schema, json.RawMessage(bad)) == nil {
			t.Fatal(bad)
		}
	}
}
func TestMCPRetrySchemaUsesActualFields(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","properties":{"size":{"type":["number","null"]},"other":{"type":"string"}},"additionalProperties":false}`)
	schema := mcpRetrySchema(raw, "invalid parameters: `size` must be a number; `invented` is unknown")
	if e := mcpCheckArgs(schema, json.RawMessage(`{"size":5}`)); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{`{}`, `{"size":null}`, `{"size":5,"invented":1}`} {
		if mcpCheckArgs(schema, json.RawMessage(bad)) == nil {
			t.Fatal(bad)
		}
	}
	if got := mcpErrorText(`{"ok":false,"error":"{\"failed\":{\"error\":\"missing size\"}}"}`); got != "missing size" {
		t.Fatal(got)
	}
}

func TestMCPContinuationBinding(t *testing.T) {
	token := "test-private-continuation"
	mcpWorks.Lock()
	mcpWorks.items[token] = &mcpWork{session: "owner", expires: time.Now().Add(time.Minute)}
	mcpWorks.Unlock()
	defer func() { mcpWorks.Lock(); delete(mcpWorks.items, token); mcpWorks.Unlock() }()
	var w Kiwix
	if _, e := w.continueMCPSteps(context.Background(), "different", MCPPlanRequest{Continue: token}); e == nil {
		t.Fatal("wrong session accepted")
	}
	if _, e := w.continueMCPSteps(context.Background(), "owner", MCPPlanRequest{Continue: "unknown"}); e == nil {
		t.Fatal("unknown token accepted")
	}
	mcpWorks.items[token].expires = time.Now().Add(-time.Minute)
	if _, e := w.continueMCPSteps(context.Background(), "owner", MCPPlanRequest{Continue: token}); e == nil {
		t.Fatal("expired token accepted")
	}
}

func TestMCPReplanPreservesCompletedWork(t *testing.T) {
	done := mcpCommandStep{ID: "shape.done", Task: "Existing feature"}
	work := &mcpWork{at: 1, steps: []mcpCommandStep{done, {ID: "shape.failed"}, {ID: "shape.finish"}}, history: []json.RawMessage{json.RawMessage(`{"executed":true}`)}}
	replacement := []mcpCommandStep{{ID: "sketch.prerequisite"}, {ID: "shape.alternative"}}
	if e := mcpReplaceRemaining(work, replacement); e != nil {
		t.Fatal(e)
	}
	if len(work.steps) != 3 || work.steps[0] != done || work.steps[1].ID != "sketch.prerequisite" || work.steps[2].ID != "shape.alternative" {
		t.Fatal(work.steps)
	}
	if work.at != 1 || len(work.history) != 1 || string(work.history[0]) != `{"executed":true}` {
		t.Fatal("completed history changed")
	}
	for _, next := range [][]mcpCommandStep{nil, make([]mcpCommandStep, 24)} {
		if mcpReplaceRemaining(work, next) == nil {
			t.Fatal("invalid plan accepted")
		}
	}
}
func TestMCPDistinguishesParameterAndPrerequisiteFailure(t *testing.T) {
	schema := json.RawMessage(`{"properties":{"width":{"type":"number"}}}`)
	if !mcpErrorNamesField(schema, "`width` must be a number") {
		t.Fatal("parameter failure not detected")
	}
	if mcpErrorNamesField(schema, "operation needs an existing selected face") {
		t.Fatal("missing prerequisite misclassified")
	}
	if mcpErrorNamesField(schema, "`madeup` must be a number") {
		t.Fatal("invented property accepted")
	}
}

func TestMCPUnsupportedFieldIsNotRequired(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","properties":{"size":{"type":"number"}},"additionalProperties":false}`)
	got := mcpRetrySchema(raw, "invalid parameters: \x60size\x60 is only available in another mode")
	if e := mcpCheckArgs(got, json.RawMessage(`{}`)); e != nil {
		t.Fatal(e)
	}
}
