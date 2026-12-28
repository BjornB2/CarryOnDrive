package reader

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInvalidReader(t *testing.T) {
	root := t.TempDir()
	if Check(root) == nil {
		t.Fatal("missing binary accepted")
	}
	if _, err := Start(root, filepath.Join(filepath.Dir(root), "outside.zim")); err == nil {
		t.Fatal("outside file accepted")
	}
}

func TestViewer(t *testing.T) {
	filename := os.Getenv("COD_READER_ZIM")
	if filename == "" {
		t.Skip("requires local ZIM and pinned Apps/kiwix-serve")
	}
	file, e := filepath.Abs(filename)
	if e != nil {
		t.Fatal(e)
	}
	s, e := Start(filepath.Dir(file), file)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	c := http.Client{Timeout: 2 * time.Second}
	res, e := c.Get(s.URL)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !s.Alive() {
		t.Fatal("viewer unavailable")
	}
	if q := os.Getenv("COD_READER_QUERY"); q != "" {
		r, e := s.Search(context.Background(), q)
		if e != nil || len(r.Hits) == 0 {
			t.Fatal(q, e)
		}
		t.Log(q, len(r.Hits), r.Fulltext)
	}
	s.Close()
	if s.Alive() {
		t.Fatal("still running")
	}
}
