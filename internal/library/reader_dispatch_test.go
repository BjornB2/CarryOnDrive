package library

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestReaderNativePermissions(t *testing.T) {
	for _, c := range []struct{ name, args, want string }{
		{"search_library", `{"query":"Bone fracture"}`, "Bone fracture"},
		{"search_library", `{"query":"a","query":"b"}`, "NONE"},
		{"search_library", `{"query":"../Config/settings.json"}`, "NONE"},
		{"search_library", `{"query":"text","Path":"p"}`, "NONE"},
		{"open", `{"query":"article"}`, "NONE"},
		{"system", "{}", "NONE"},
	} {
		q := Question{Mode: "chat", readerTools: true}
		got, ok := q.propose(t.Context(), func(context.Context) (string, json.RawMessage, error) { return c.name, json.RawMessage(c.args), nil })
		if !ok || got != c.want {
			t.Fatal(c, got)
		}
	}
}
func TestReaderDisabled(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	if err := l.SetAI(AIOptions{Automatic: true, DisableReaderTools: true}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"catalog", "read", "search", "auto"} {
		if _, _, e := w.ReaderAction(t.Context(), ReaderRequest{Kind: kind, Language: "nl", Query: "fracture"}); e == nil {
			t.Fatal(kind)
		}
	}
}

func TestReaderKeepsIntroAndFindsHeading(t *testing.T) {
	intro := "Introductory facts. " + strings.Repeat("a ", 520)
	article := intro + "passing mention.\n## Overview\n" + strings.Repeat("b ", 1250) + "\n## Later topic\nSpecific details."
	if got := readerArticleExcerpt(article, "passing"); !strings.HasPrefix(got, "Introductory facts.") || !strings.Contains(got, "passing") {
		t.Fatal("lost introduction")
	}
	if got := readerArticleExcerpt(article, "Later topic"); !strings.Contains(got, "Specific details.") {
		t.Fatal("missed heading")
	}
}
