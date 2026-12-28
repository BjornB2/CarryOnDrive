package reader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGutenbergDrive(t *testing.T) {
	base := os.Getenv("COD_GUTENBERG")
	if base == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(filepath.Join(base, "Library/books/gutenberg_nl*.zim"))
	if len(files) == 0 {
		t.Fatal("missing Gutenberg")
	}
	s, e := Start(base, files[0])
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for _, q := range []string{"Max Havelaar", "makelaar in koffie", "Lauriergracht", "Droogstoppel"} {
		r, e := s.Search(context.Background(), q)
		t.Log(q, r.Fulltext, len(r.Hits), e)
		if e != nil || !r.Fulltext || len(r.Hits) == 0 {
			t.Fatal(q, e)
		}
		if q == "Lauriergracht" && r.Hits[0].Title != "Max Havelaar" {
			t.Fatal("missing passage")
		}
	}
}
