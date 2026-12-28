package library

import (
	"strings"
	"testing"
)

func TestRerankRequestLimits(t *testing.T) {
	valid := RerankRequest{Query: "chair joints", Texts: []string{"mortise and tenon", "dovetail"}, TopN: 1}
	if !validRerank(valid) {
		t.Fatal("valid request rejected")
	}
	for _, q := range []RerankRequest{{Query: "", Texts: valid.Texts, TopN: 1}, {Query: strings.Repeat("q", 1601), Texts: valid.Texts, TopN: 1}, {Query: "x", Texts: []string{""}, TopN: 1}, {Query: "x", Texts: []string{strings.Repeat("x", 8001)}, TopN: 1}, {Query: "x", Texts: valid.Texts, TopN: 3}, {Query: "x", Texts: valid.Texts, TopN: 0}} {
		if validRerank(q) {
			t.Fatalf("invalid request accepted: query bytes=%d texts=%d top=%d", len(q.Query), len(q.Texts), q.TopN)
		}
	}
}

func TestRerankerMissingIsOptional(t *testing.T) {
	l := &Library{state: Status{Path: t.TempDir()}}
	if l.RerankerReady() {
		t.Fatal("missing helper reported ready")
	}
	if _, err := l.Rerank(t.Context(), RerankRequest{Query: "x", Texts: []string{"text"}, TopN: 1}); err == nil {
		t.Fatal("missing helper accepted")
	}
}
