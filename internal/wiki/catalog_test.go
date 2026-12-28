package wiki

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestKiwix(t *testing.T) {
	if os.Getenv("COD_KIWIX") != "1" {
		t.Skip("live feed")
	}
	b, e := Fetch(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	books, e := Parse(b)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(len(books))
	for _, book := range books {
		if book.Name == "wikipedia_nl_top" && book.Flavour == "mini" {
			d, mirrors, e := book.Verify(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			if book.Size > 200e6 {
				t.Fatal("unexpected size")
			}
			dest := filepath.Join("../../out/research", book.File)
			f, e := os.OpenFile(dest, os.O_CREATE|os.O_RDWR, 0600)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			_ = d.Download(ctx, f, mirrors, func(n int64) {
				if n > 4e6 {
					cancel()
				}
			})
			st, _ := f.Stat()
			t.Log("resume", st.Size())
			if e = d.Download(context.Background(), f, mirrors, func(int64) {}); e != nil {
				t.Fatal(e)
			}
			if e = d.Check(f); e != nil {
				t.Fatal(e)
			}
			t.Log(d.File, d.Size, "SHA-256 OK")
			return
		}
	}
	t.Fatal("no Dutch mini")
}

func TestDirectCatalogAcquisition(t *testing.T) {
	for _, suffix := range []string{"", ".meta4", "?redirect=1"} {
		feed := "<feed><totalResults>1</totalResults><entry><id>example</id><link type='application/x-zim' href='" + base + "wiki/demo.zim" + suffix + "' length='100'/></entry></feed>"
		rows, e := Parse([]byte(feed))
		if suffix == "?redirect=1" {
			if e == nil {
				t.Fatal("query accepted")
			}
			continue
		}
		if e != nil || len(rows) != 1 || rows[0].File != "demo.zim" {
			t.Fatal(e)
		}
	}
}
