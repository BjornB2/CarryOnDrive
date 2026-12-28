package main

import (
	vec "carryon/sqlite-rag/vec"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestIncrementalAtomicResumeIdentityAndDedupe(t *testing.T) {
	vec.Auto()
	dir := t.TempDir()
	db := filepath.Join(dir, "source.sqlite")
	input := filepath.Join(dir, "rows.jsonl")
	state := filepath.Join(dir, "state.json")
	vector := make([]float32, 768)
	vector[0] = 1
	write := func(cursor int, fingerprint string, embedding []float32) {
		t.Helper()
		row := Chunk{ID: "stable", SourceID: "source", Path: "A/article", Title: "Literal", Text: "literal original", Embedding: embedding}
		raw, _ := json.Marshal(row)
		if e := os.WriteFile(input, append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
		raw, _ = json.Marshal(map[string]any{"fingerprint": fingerprint, "cursor": cursor, "complete": cursor == 2, "section_hashes": []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}})
		if e := os.WriteFile(state, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(1, "fingerprint", vector)
	if _, e := upsertRows(db, input, state, "nomic-test", 768); e != nil {
		t.Fatal(e)
	}
	write(2, "fingerprint", []float32{1})
	if _, e := upsertRows(db, input, state, "nomic-test", 768); e == nil {
		t.Fatal("accepted wrong dimension")
	}
	got, e := indexStatus(db, "")
	if e != nil {
		t.Fatal(e)
	}
	if got["state"].(map[string]any)["cursor"] != float64(1) {
		t.Fatal("failed batch advanced checkpoint")
	}
	write(2, "other", vector)
	if _, e := upsertRows(db, input, state, "nomic-test", 768); e == nil {
		t.Fatal("accepted changed fingerprint")
	}
	write(2, "fingerprint", vector)
	if _, e := upsertRows(db, input, state, "nomic-test", 768); e != nil {
		t.Fatal(e)
	}
	got, e = indexStatus(db, "")
	if e != nil {
		t.Fatal(e)
	}
	if got["rows"] != 1 || got["state"].(map[string]any)["complete"] != true {
		t.Fatalf("dedupe/completion failed %+v", got)
	}
	hashes := filepath.Join(dir, "hashes.json")
	os.WriteFile(hashes, []byte(`["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]`), 0600)
	got, e = indexStatus(db, hashes)
	if e != nil {
		t.Fatal(e)
	}
	if len(got["seen_section_hashes"].([]string)) != 1 {
		t.Fatal("persisted section dedupe lost")
	}
}
