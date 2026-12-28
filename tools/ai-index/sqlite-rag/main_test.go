package main

import (
	vec "carryon/sqlite-rag/vec"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestStockVecRoundtrip(t *testing.T) {
	vec.Auto()
	dir := t.TempDir()
	input := filepath.Join(dir, "rows.jsonl")
	f, e := os.Create(input)
	if e != nil {
		t.Fatal(e)
	}
	enc := json.NewEncoder(f)
	for _, c := range []Chunk{{ID: "a", SourceID: "source1", Path: "A/article", Title: "First", Text: "literal original first", Embedding: []float32{1, 0}}, {ID: "b", SourceID: "source2", Path: "B/article", Title: "Second", Text: "literal original second", Embedding: []float32{0, 1}}} {
		if e = enc.Encode(c); e != nil {
			t.Fatal(e)
		}
	}
	f.Close()
	p := filepath.Join(dir, "test.sqlite")
	n, _, e := importRows(p, input, "fixture-only", 2, 0)
	if e != nil || n != 2 {
		t.Fatalf("import %d %v", n, e)
	}
	db, e := openDB(p, true)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var v string
	if e = db.QueryRow(`select vec_version()`).Scan(&v); e != nil || v != "v0.1.9" {
		t.Fatalf("stock version %q %v", v, e)
	}
	hits, e := query(db, []float32{1, 0}, 2)
	if e != nil {
		t.Fatal(e)
	}
	if len(hits) != 2 || hits[0].ID != "a" || hits[0].Text != "literal original first" || hits[0].Path != "A/article" || math.Abs(hits[0].Distance) > 0.00001 {
		t.Fatalf("bad joined result %+v", hits)
	}
	if _, _, e = importRows(p, input, "fixture-only", 2, 0); e == nil {
		t.Fatal("overwrote database")
	}
	if _, e = query(db, []float32{1}, 2); e == nil {
		t.Fatal("accepted dimension mismatch")
	}
	if _, e = query(db, []float32{1, 0}, 0); e == nil {
		t.Fatal("accepted invalid k")
	}
}
func TestRejectInvalidVectors(t *testing.T) {
	for _, v := range [][]float32{{1}, {float32(math.NaN()), 0}, {float32(math.Inf(1)), 0}} {
		if _, e := blob(v, 2); e == nil {
			t.Fatal("invalid vector accepted")
		}
	}
}
