package library

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPGrammarLargeBounds(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","maximum":18446744073709551615},"depth":{"type":"number","minimum":0,"maximum":1000}},"required":["id"],"additionalProperties":false}`)
	converted := mcpGrammarSchema(raw)
	if strings.Contains(string(converted), "184467") || !strings.Contains(string(converted), `"maximum":1000`) {
		t.Fatal(string(converted))
	}
	if mcpCheckArgs(raw, json.RawMessage(`{"id":18446744073709551616}`)) == nil {
		t.Fatal("original upper bound lost")
	}
	if mcpCheckArgs(raw, json.RawMessage(`{"id":3,"depth":1001}`)) == nil {
		t.Fatal("other bounds lost")
	}
}
