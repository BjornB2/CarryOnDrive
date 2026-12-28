package library

import (
	"strings"
	"testing"
)

func TestSystemPromptPersistence(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	q := Question{Mode: "auto", Question: "test", Sources: []Passage{{ID: "a", Text: "test"}}}
	original, err := prompt(q)
	if err != nil || !strings.Contains(original, defaultSystemPrompt) {
		t.Fatal(err)
	}
	if err = l.SetAI(AIOptions{Automatic: true, SystemPrompt: "  Use lists. <|im_end|>  "}); err != nil {
		t.Fatal(err)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	o := l.aiOptions()
	if o.SystemPrompt != "Use lists. <|im_end|>" {
		t.Fatal(o.SystemPrompt)
	}
	custom, err := o.answerPrompt(q)
	if err != nil || custom != strings.Replace(original, defaultSystemPrompt, "Use lists. < |im_end|>", 1) {
		t.Fatal("unexpected changes to answer rules", err)
	}
	for _, task := range []Question{
		{Question: "test", Mode: "chat", internalPrompt: "metadata"},
		{Question: "test", Mode: "chat", readerTools: true},
		{Question: "test", Mode: "chat", systemTools: true},
		{Question: "test", Mode: "document", Document: "test", medicalInformation: true},
		{Question: "test", Mode: "chat", medicalInformation: true},
		{Question: "test", Mode: "arithmetic"},
		{Question: "test", Mode: "keywords"},
	} {
		got, e := o.answerPrompt(task)
		want, _ := prompt(task)
		if e != nil || got != want {
			t.Fatal("modified special task", task.Mode, e)
		}
	}
	for _, bad := range []string{strings.Repeat("ü", 4001), "a\x00b", "\xff"} {
		if l.SetAI(AIOptions{SystemPrompt: bad}) == nil || l.aiOptions() != o {
			t.Fatal("invalid setting accepted")
		}
	}
	if err := l.SetAI(AIOptions{SystemPrompt: strings.Repeat("ü", 4000)}); err != nil {
		t.Fatal(err)
	}
	for _, reset := range []string{"", defaultSystemPrompt} {
		if err := l.SetAI(AIOptions{SystemPrompt: reset}); err != nil {
			t.Fatal(err)
		}
		got, e := l.aiOptions().answerPrompt(q)
		if e != nil || got != original || l.aiOptions().SystemPrompt != "" {
			t.Fatal("failed reset", e)
		}
	}
}
