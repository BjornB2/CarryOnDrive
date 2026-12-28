package library

import "testing"

func TestChatLifecycle(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	c := Conversation{ID: "test-1234", Turns: []ConversationTurn{{Question: "Stoel?", Answer: "Antwoord", Mode: "auto", Refs: []ConversationRef{{ID: "book", Path: "chair"}}}}}
	request := func(action string) []Conversation {
		t.Helper()
		rows, err := l.Conversations(ChatAction{Action: action, Conversation: c})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := request("save"); len(rows) != 1 || rows[0].Turns != nil {
		t.Fatal(rows)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	if rows := request("open"); rows[0].Turns[0].Refs[0].Path != "chair" {
		t.Fatal(rows)
	}
	c.Title = "Meubels"
	request("rename")
	c.Turns = append(c.Turns, ConversationTurn{Question: "En nu?"})
	if rows := request("save"); rows[0].Title != "Meubels" {
		t.Fatal(rows)
	}
	if len(request("delete")) != 0 || len(request("list")) != 0 {
		t.Fatal("not deleted")
	}
}

func TestKnowledgeWithoutDownloads(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	if _, err := l.Similarity(t.Context(), SemanticRequest{Query: "stoel", Texts: []string{"chair"}, Temporary: true}); err == nil {
		t.Fatal("missing embedding model accepted")
	}
	if _, err := w.Ask(t.Context(), Question{Mode: "auto", Question: "stoel"}); err == nil {
		t.Fatal("missing model accepted")
	}
	if w.AIInfo().Active != "" {
		t.Fatal("missing model selected")
	}
	if rows, err := l.Conversations(ChatAction{Action: "list"}); err != nil || len(rows) != 0 {
		t.Fatal("history unavailable", err)
	}
}
