package library

import (
	"bytes"
	"carryondrive/internal/wiki"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

func TestSwitchZIM(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	a, b := editions()
	for i, book := range []wiki.Book{a, b} {
		data := bytes.Repeat([]byte{byte(i)}, int(book.Size))
		d := wiki.Document{Book: book, Digest: fmt.Sprintf("%x", sha256.Sum256(data))}
		receipt, _ := json.Marshal(d)
		if e := l.save(bookPath(book), data); e != nil {
			t.Fatal(e)
		}
		if e := l.save(receipts+"/"+d.Digest+".json", receipt); e != nil {
			t.Fatal(e)
		}
	}
	w := NewKiwix(l)
	if e := w.RestoreEdition(context.Background(), a.ID); e != nil {
		t.Fatal(e)
	}
	w.Close()
	l.Close()
	l = open(t, dir)
	defer l.Close()
	w = NewKiwix(l)
	defer w.Close()
	if e := l.save(bookPath(b), make([]byte, b.Size)); e != nil {
		t.Fatal(e)
	}
	if e := w.RestoreEdition(context.Background(), b.ID); e == nil {
		t.Fatal("corrupt edition selected")
	}
	installed := w.LibraryState().Installed
	if len(installed) != 2 || !installed[0].Preferred || !installed[1].Alternate {
		t.Fatal("selection lost")
	}
}
