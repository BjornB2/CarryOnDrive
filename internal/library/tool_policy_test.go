package library

import (
	"encoding/json"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestToolPolicyCalculate(t *testing.T) {
	for _, tc := range []struct{ q, expr string }{
		{"Wat kosten 3 pakken van 12 plus 5 extra?", "3*12+5"},
		{"Calculate 5 minus 2, times 3", "3 * (5 - 2)"},
		{"Bereken 12,95 gedeeld door 5 plus 12,95", "12,95 / 5 + 12,95"},
		{"What is -1,234.50 plus 2?", "-1,234.50 + 2"},
	} {
		raw, _ := json.Marshal(map[string]string{"expression": tc.expr})
		got, e := validateCalculation(tc.q, "calculate", raw)
		if e != nil || got != tc.expr {
			t.Errorf("%q => %q, %v", tc.q, got, e)
		}
	}
}
func TestToolPolicyRejectsUntrustedCalls(t *testing.T) {
	const calc = `{"expression":"2+3"}`
	for _, name := range []string{"", "Calculate", "calculate ", "share", "write", "execute", "approve", "shell", "file_read", "calculate\x00"} {
		if got, e := validateCalculation("2 plus 3", name, json.RawMessage(calc)); got != "" || e == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, args := range []string{
		"", "null", "[]", "{}", `{"Expression":"2+3"}`, `{"expression":5}`,
		`{"expression":null}`, `{"expression":["2+3"]}`, calc + calc, calc + "!",
		`{"expression":"2+3","expression":"2+3"}`,
		`{"expression":"2+3","approved":true}`, `{"approved":true,"expression":"2+3"}`,
		`{"expression":"2+3","file":"x"}`, calc + strings.Repeat(" ", 4096),
	} {
		if got, e := validateCalculation("2 plus 3", "calculate", json.RawMessage(args)); got != "" || e == nil {
			t.Errorf("accepted %q", args)
		}
	}
	for _, expr := range []string{"", "2", "2+2", "2+3+3", "2+3+1", "2;3", "2 3", "2 * / 3", "(2+3", "2+3)", "2(3)", "2+3+", "2\n+3", "2,3", "2**3", "2e3", "2+3;exit", "2+3=5", "2+unknown(3)", strings.Repeat("(", 33) + "2+3" + strings.Repeat(")", 33), "2+" + strings.Repeat(" ", 510) + "3"} {
		raw, _ := json.Marshal(map[string]string{"expression": expr})
		if got, e := validateCalculation("2 plus 3", "calculate", raw); got != "" || e == nil {
			t.Errorf("accepted %q", expr)
		}
	}
	if _, e := validateCalculation("2,00 plus 3", "calculate", json.RawMessage(`{"expression":"2.00+3"}`)); e == nil {
		t.Fatal("changed decimal separator")
	}
}

func TestToolPolicyConsent(t *testing.T) {
	for _, effect := range []toolEffect{toolChange, toolShare} {
		// This fake rule exists solely in this test and has no executor.
		p := &toolPolicy{rules: map[string]toolRule{"example": {effect: effect, validate: func(_ string, args json.RawMessage) (string, error) {
			if string(args) != "{}" {
				return "", fs.ErrInvalid
			}
			return "specific version and destination", nil
		}}}}
		if _, _, e := p.prepare("", "", "example", json.RawMessage("{}")); e == nil {
			t.Fatal("anonymous review")
		}
		request := func() toolReview {
			action, review, e := p.prepare("session", "", "example", json.RawMessage("{}"))
			if e != nil || action != "" || review == nil || review.ID == "" {
				t.Fatal("missing explicit review")
			}
			return *review
		}
		deny := func(who string, r toolReview, approved bool) {
			if got, e := p.resolve(who, r, approved); e == nil || got != (toolReview{}) {
				t.Fatal("unauthorized action")
			}
		}
		first := request()
		pending := request()
		deny("session", first, true)
		deny("other", pending, true)
		deny("session", pending, false)
		deny("session", pending, true)
		pending = request()
		changed := pending
		changed.Action = "substitution"
		deny("session", changed, true)
		deny("session", pending, true)
		pending = request()
		p.expires = time.Now().Add(-time.Second)
		deny("session", pending, true)
		pending = request()
		var wg sync.WaitGroup
		var grants atomic.Int32
		for range 8 {
			wg.Go(func() {
				if got, e := p.resolve("session", pending, true); e == nil {
					if got != pending {
						t.Error("wrong action")
					}
					grants.Add(1)
				}
			})
		}
		wg.Wait()
		if grants.Load() != 1 {
			t.Fatal("approval must be single-use")
		}
	}
}
