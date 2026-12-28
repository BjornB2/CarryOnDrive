package library

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchDocuments(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	for _, name := range []string{"Personal/secret.txt", looseDir + "/deeper/skip.txt", looseDir + "/.skip.pdf", looseDir + "/skip.html", looseDir + "/read.TXT"} {
		if err := l.save(name, []byte("Een\nTwee")); err != nil {
			t.Fatal(err)
		}
	}
	files := l.looseFiles()
	if len(files) != 1 || files[0].File != "read.TXT" {
		t.Fatal(files)
	}
	if _, _, e := l.SearchFile("loose:../../Personal/secret.txt"); e == nil {
		t.Fatal("unlisted file")
	}
	f, format, e := l.SearchFile(files[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	parts, e := DocumentText(f, format)
	f.Close()
	if e != nil || len(parts) != 2 || parts[1] != "Twee" {
		t.Fatal(parts, e)
	}
	if err := l.save(looseDir+"/read.TXT", []byte("Anders")); err != nil {
		t.Fatal(err)
	}
	if _, _, e = l.SearchFile(files[0].ID); e == nil {
		t.Fatal("stale ID")
	}
	t.Run("symlink-not-indexed", func(t *testing.T) {
		link := filepath.Join(dir, looseDir, "link.txt")
		symlinkTestProbe(t, filepath.Join(dir, "Personal/secret.txt"), link)
		defer os.Remove(link)
		files := l.looseFiles()
		if len(files) != 1 || files[0].File != "read.TXT" {
			t.Fatal("symlink entered document index")
		}
	})
}
func TestEPUBText(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, text := range map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="Book/main.opf"/></rootfiles></container>`,
		"Book/main.opf":          `<package><manifest><item id="a" href="a.xhtml"/><item id="b" href="b.xhtml"/></manifest><spine><itemref idref="b"/><itemref idref="a"/></spine></package>`,
		"Book/a.xhtml":           `<html><head><title>skip</title></head><body><p>Second</p></body></html>`,
		"Book/b.xhtml":           `<html><body><script>skip</script><p>First <em>word</em></p></body></html>`,
	} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(text)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	f, e := os.CreateTemp(t.TempDir(), "book")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, e = f.Write(buf.Bytes()); e != nil {
		t.Fatal(e)
	}
	parts, e := DocumentText(f, "EPUB")
	if e != nil || strings.Join(parts, "|") != "First word|Second" {
		t.Fatal(parts, e)
	}
}

func TestLoosePDFIndexLifecycle(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	name := looseDir + "/work.pdf"
	if e := l.save(name, []byte("PDF fixture")); e != nil {
		t.Fatal(e)
	}
	id := l.looseFiles()[0].ID
	pages := []byte(`["test passage"]`)
	if _, e := l.PDFPages(id, pages); e != nil {
		t.Fatal(e)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	l.looseFiles()
	if got, e := l.PDFPages(id, nil); e != nil || !bytes.Equal(got, pages) {
		t.Fatal(e)
	}
	cache := "Indexes/Documents/" + looseCachePrefix + strings.TrimPrefix(id, "loose:") + ".json"
	raw, e := os.ReadFile(filepath.Join(dir, cache))
	if e != nil {
		t.Fatal(e)
	}
	if e = l.save(cache, bytes.ReplaceAll(raw, []byte("passage"), []byte("changed"))); e != nil {
		t.Fatal(e)
	}
	if _, e = l.PDFPages(id, nil); e == nil {
		t.Fatal("corrupt index accepted")
	}
	if e := l.save(name, []byte("updated PDF fixture")); e != nil {
		t.Fatal(e)
	}
	if _, e := l.PDFPages(id, nil); e == nil {
		t.Fatal("stale PDF")
	}
	next := l.looseFiles()[0].ID
	if _, e := l.PDFPages(next, nil); e == nil {
		t.Fatal("stale cache")
	}
	if _, e := l.PDFPages(next, pages); e != nil {
		t.Fatal(e)
	}
	if e := l.root.Remove(name); e != nil {
		t.Fatal(e)
	}
	if len(l.looseFiles()) != 0 {
		t.Fatal("removed document listed")
	}
	files, e := os.ReadDir(filepath.Join(dir, "Indexes/Documents"))
	if e != nil || len(files) != 0 {
		t.Fatal(files, e)
	}
}
