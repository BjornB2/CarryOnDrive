package reader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDriveSearch(t *testing.T) {
	root := os.Getenv("COD_SEARCH_TEST")
	if root == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(filepath.Join(root, "Library", "Wikipedia", "*.zim"))
	if len(files) == 0 {
		t.Fatal("missing zim")
	}
	s, e := Start(root, files[0])
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for _, q := range []string{"Frankrijk", "water", "fiets"} {
		r, e := s.Search(context.Background(), q)
		t.Log(q, len(r.Hits), r.Fulltext, e)
		if e != nil || !r.Fulltext || len(r.Hits) == 0 {
			t.Fail()
		}
	}
}
