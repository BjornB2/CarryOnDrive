package main

import (
	vec "carryon/sqlite-rag/vec"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestE5IncrementalSeparateIdentity(t *testing.T) {
	vec.Auto()
	dir := t.TempDir()
	db, input, checkpoint := filepath.Join(dir, "e5.sqlite"), filepath.Join(dir, "rows.jsonl"), filepath.Join(dir, "checkpoint.json")
	embedding := make([]float32, 384)
	embedding[0] = 1
	raw, _ := json.Marshal(Chunk{ID: "one", SourceID: "synthetic", Path: "A/one", Title: "Literal", Text: "Synthetic text", Embedding: embedding})
	if err := os.WriteFile(input, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(checkpoint, []byte(`{"fingerprint":"e5-fixture","cursor":1,"complete":true,"section_hashes":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := upsertRows(db, input, checkpoint, e5IndexIdentity, 384); err != nil {
		t.Fatal(err)
	}
	got, err := indexStatus(db, "")
	if err != nil {
		t.Fatal(err)
	}
	meta := got["metadata"].(map[string]string)
	if got["rows"] != 1 || meta["dimensions"] != "384" || meta["model"] != e5IndexIdentity {
		t.Fatalf("wrong E5 identity: %+v", got)
	}
	for _, value := range []struct {
		model string
		dims  int
	}{{"nomic-test", 384}, {e5IndexIdentity, 768}, {"arbitrary", 384}, {"multilingual-e5-small:int8", 384}} {
		if _, err := upsertRows(filepath.Join(dir, "rejected.sqlite"), input, checkpoint, value.model, value.dims); err == nil {
			t.Fatalf("accepted incompatible identity: %+v", value)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "rejected.sqlite")); !os.IsNotExist(err) {
		t.Fatal("invalid identity opened a database")
	}
	// A valid legacy-sized request still cannot write Nomic vectors into E5.
	if _, err := upsertRows(db, "", checkpoint, "nomic-test", 768); err == nil {
		t.Fatal("accepted legacy write into E5 index")
	}
	got, err = indexStatus(db, "")
	if err != nil || got["rows"] != 1 || got["metadata"].(map[string]string)["model"] != e5IndexIdentity {
		t.Fatal("identity rejection damaged E5 index")
	}
}
