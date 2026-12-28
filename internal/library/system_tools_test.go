package library

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSystemToolBoundary(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	for _, kind := range []string{"clock", "storage", "system"} {
		text, route, e := w.ReadSystem(t.Context(), SystemRequest{Kind: kind, Language: "nl"})
		if e != nil || text == "" || route != "direct" {
			t.Fatal(kind, text, route, e)
		}
		if allowedFact(kind, json.RawMessage(`{"Path":"/tmp"}`)) || allowedFact(kind, json.RawMessage("null")) {
			t.Fatal("unexpected argument accepted")
		}
	}
	for _, r := range []SystemRequest{{Kind: "calculate", Language: "nl"}, {Kind: "write", Language: "nl"}, {Kind: "storage", Language: "zz"}, {Kind: "clock", Question: "extra", Language: "nl"}} {
		if _, _, e := w.ReadSystem(t.Context(), r); e == nil {
			t.Fatal(r)
		}
	}
	if err := l.SetAI(AIOptions{Automatic: true, DisableSystemFacts: true}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"clock", "storage", "system", "auto"} {
		if _, _, e := w.ReadSystem(t.Context(), SystemRequest{Kind: kind, Language: "nl"}); e == nil {
			t.Fatal("disabled", kind)
		}
	}
}
func TestNativeSystemProposal(t *testing.T) {
	for _, c := range []struct{ name, args, want string }{
		{"clock", "{}", "clock"}, {"system", "{}", "system"}, {"storage", "{}", "storage"},
		{"storage", `{"Path":"/tmp"}`, "NONE"}, {"calculate", `{"expression":"1+1"}`, "NONE"}, {"delete", "{}", "NONE"},
	} {
		q := Question{Mode: "chat", systemTools: true}
		got, ok := q.propose(t.Context(), func(context.Context) (string, json.RawMessage, error) { return c.name, json.RawMessage(c.args), nil })
		if !ok || got != c.want {
			t.Fatal(c, got)
		}
	}
}
