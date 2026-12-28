package library

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestMCPDiscoveryProgressHasNoTotalCallLimit(t *testing.T) {
	var p mcpProgress
	for i := 0; i < 200; i++ {
		if got := p.observe(fmt.Sprintf("call-result-%d", i)); got != mcpAdvancing {
			t.Fatal(i, got)
		}
	}
	if len(p.Recent) > 12 {
		t.Fatal("history is not bounded")
	}
}
func TestMCPDiscoveryReplansBeforeStoppingRepeatedCall(t *testing.T) {
	var p mcpProgress
	for i, want := range []mcpProgressState{mcpAdvancing, mcpAdvancing, mcpReplan, mcpStalled} {
		if got := p.observe("unchanged"); got != want {
			t.Fatal(i, got, want)
		}
	}
}
func TestMCPDiscoveryAcceptsProgressAfterWarning(t *testing.T) {
	var p mcpProgress
	p.observe("old")
	p.observe("old")
	if p.observe("old") != mcpReplan {
		t.Fatal("missing warning")
	}
	if p.observe("new measured result") != mcpAdvancing || p.Warned {
		t.Fatal("progress did not reset warning")
	}
}
func TestMCPDiscoveryDetectsRepeatedCycle(t *testing.T) {
	var p mcpProgress
	for _, call := range []string{"a", "b", "a", "b"} {
		if p.observe(call) != mcpAdvancing {
			t.Fatal("early stop")
		}
	}
	if p.observe("a") != mcpReplan {
		t.Fatal("missing cycle warning")
	}
	if p.observe("b") != mcpStalled {
		t.Fatal("cycle not detected after replan chance")
	}
}
func TestMCPDiscoveryFingerprintUsesCallAndResult(t *testing.T) {
	a := mcpCallFingerprint("inspect", json.RawMessage(`{"b":2,"a":1}`), `{"ok":true}`)
	if a != mcpCallFingerprint("inspect", json.RawMessage(`{ "a":1, "b":2 }`), `{ "ok": true }`) {
		t.Fatal("JSON formatting counted as progress")
	}
	for _, b := range []string{mcpCallFingerprint("measure", json.RawMessage(`{"a":1,"b":2}`), `{"ok":true}`), mcpCallFingerprint("inspect", json.RawMessage(`{"a":2,"b":2}`), `{"ok":true}`), mcpCallFingerprint("inspect", json.RawMessage(`{"a":1,"b":2}`), `{"ok":false}`)} {
		if a == b {
			t.Fatal("distinct tool, arguments or result collapsed")
		}
	}
	if mcpCanonicalJSON(`{} garbage`) == `{}` {
		t.Fatal("invalid trailing data discarded")
	}
}
