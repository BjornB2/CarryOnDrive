package library

import (
	"io"
	"strings"
	"testing"
)

func TestOwnContent(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	for _, s := range []string{"../test.pdf", ".test.txt", "a/b.zip", "x.html", "file.exe.txt/", "foo\\bar.zip", "x\u202etxt.zip"} {
		if w.Import(s, 1, strings.NewReader("a")) == "ok" {
			t.Fatal(s)
		}
	}
	put := func(s string, n int64) string { return w.Import(s, n, strings.NewReader("demo")) }
	if put("X.txt", 9) == "ok" || put("X.txt", 4) != "ok" || put("X.txt", 3) != "exists" || put("x.zip", 4) != "ok" {
		t.Fatal("exclusive write")
	}
	if len(l.looseFiles()) != 1 || len(l.LocalApps()) != 1 {
		t.Fatal("scope")
	}
	id := l.LocalApps()[0].ID
	if l.SaveLocal(LocalInfo{ID: id, Platform: "Linux", Version: "2.4"}) != nil || l.LocalApps()[0].Platform != "Linux" {
		t.Fatal("metadata")
	}
	f, _, e := l.AppCopy(id)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := io.ReadAll(f)
	f.Close()
	if string(data) != "demo" {
		t.Fatal("content")
	}
	if _, _, e = l.AppCopy(l.looseFiles()[0].ID); e == nil {
		t.Fatal("wrong type")
	}
}
