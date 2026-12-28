package library

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReaderToolsLocalPaths(t *testing.T) {
	for _, path := range []string{"", "..", "/outside", "../secret", "A/../secret", "A/%2e%2e/x", "A/%252e%252e/escape", "A%2farticle", "A/%5c", "A/Title?redirect=x", "//remote", "https://example.com", "javascript:bad", "I/file.jpg", "A/evil.js", "A/Asset.pdf", "A/Name\x00"} {
		if validReaderPath("ZIM", path) {
			t.Errorf("accepted %q", path)
		}
	}
	for _, path := range []string{"A/Bone_fracture", "Bone_fracture", "A/Een mooie dag", "A/Æther", "A/Test_(article)"} {
		if !validReaderPath("ZIM", path) {
			t.Errorf("rejected %q", path)
		}
	}
	for _, path := range []string{"", "0", "01", "-1", "+1", "1.0", "999999999999", "../x"} {
		if validReaderPath("PDF", path) {
			t.Errorf("accepted page %q", path)
		}
	}
}

func TestReaderToolsPermissions(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	if e := l.save(looseDir+"/Notebook.txt", []byte("One\nTwo\nThree")); e != nil {
		t.Fatal(e)
	}
	id := l.looseFiles()[0].ID
	if o := l.aiOptions(); !o.Personal || !o.SupplyTools || o.DisableReaderTools || o.DisableSystemFacts {
		t.Fatal("expected local tools enabled by default")
	}
	if e := l.SetAI(AIOptions{Automatic: true, Personal: false}); e != nil {
		t.Fatal(e)
	}
	if o := l.aiOptions(); o.Personal || o.SupplyTools {
		t.Fatal("explicit opt-out must persist")
	}
	read := ReaderRequest{Kind: "read", ID: id, Path: "2", Language: "nl"}
	if _, e := w.ReaderLookup(t.Context(), read); !errors.Is(e, fs.ErrPermission) {
		t.Fatal(e)
	}
	if e := l.SetAI(AIOptions{Automatic: true, Personal: true}); e != nil {
		t.Fatal(e)
	}
	hits, e := w.ReaderLookup(t.Context(), ReaderRequest{Kind: "catalog", Query: "noteBook", Language: "en"})
	if e != nil || len(hits) != 1 || hits[0].ID != id || hits[0].Text != "" || hits[0].Path != "" {
		t.Fatal(hits, e)
	}
	hits, e = w.ReaderLookup(t.Context(), read)
	if e != nil || len(hits) != 1 || hits[0].Text != "Two" || hits[0].Path != "2" {
		t.Fatal(hits, e)
	}
	hits, e = w.ReaderLookup(t.Context(), ReaderRequest{Kind: "search", ID: id, Query: "three", Language: "en"})
	if e != nil || len(hits) != 1 || hits[0].Text != "Three" || hits[0].Path != "3" {
		t.Fatal(hits, e)
	}
	invalid := read
	invalid.Path = "4"
	if _, e = w.ReaderLookup(t.Context(), invalid); !errors.Is(e, fs.ErrInvalid) {
		t.Fatal(e)
	}
	if e = l.SetAI(AIOptions{Automatic: true}); e != nil {
		t.Fatal(e)
	}
	if _, e = w.ReaderLookup(t.Context(), read); !errors.Is(e, fs.ErrPermission) {
		t.Fatal(e)
	}
	if e = l.SetAI(AIOptions{Automatic: true, Personal: true}); e != nil {
		t.Fatal(e)
	}
	if e = l.save(looseDir+"/Notebook.txt", []byte("Replaced")); e != nil {
		t.Fatal(e)
	}
	if _, e = w.ReaderLookup(t.Context(), read); !errors.Is(e, fs.ErrPermission) {
		t.Fatal("stale ID", e)
	}
}

func TestReaderToolsCachedPDF(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	if e := l.save(looseDir+"/Manual.pdf", []byte("local PDF fixture")); e != nil {
		t.Fatal(e)
	}
	id := l.looseFiles()[0].ID
	if e := l.SetAI(AIOptions{Automatic: true, Personal: true}); e != nil {
		t.Fatal(e)
	}
	if _, e := l.PDFPages(id, []byte(`["Intro","Install","Safety"]`)); e != nil {
		t.Fatal(e)
	}
	for _, q := range []ReaderRequest{{Kind: "read", ID: id, Path: "3", Language: "nl"}, {Kind: "read", ID: id, Query: "safety", Language: "nl"}} {
		hits, e := w.ReaderLookup(t.Context(), q)
		if e != nil || len(hits) != 1 || hits[0].Text != "Safety" || hits[0].Path != "3" || hits[0].Title != "Manual · pagina 3" {
			t.Fatal(hits, e)
		}
	}
}
func TestReaderToolsFocusAndBounds(t *testing.T) {
	s := strings.Repeat("Ω", 2300) + "needle" + strings.Repeat(" 🐉", 2000)
	out := readerExcerpt(s, "NEEDLE")
	if len(out) > 2200 || !strings.Contains(out, "needle") || !utf8.ValidString(out) || !strings.Contains(s, out) {
		t.Fatal(out)
	}
	pages := []string{"one", "two", "three", "four", "five", "six", "seven"}
	hits, e := readerPages(t.Context(), aiIndexSource{ID: "test", Title: "Book", Format: "EPUB"}, pages, ReaderRequest{Kind: "read", Language: "en"})
	if e != nil || len(hits) != 6 || hits[5].Title != "Book · paragraph 6" {
		t.Fatal(hits, e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := (&Kiwix{}).ReaderLookup(ctx, ReaderRequest{Kind: "catalog", Language: "nl"}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
