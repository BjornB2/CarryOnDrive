package library

import (
	"carryondrive/internal/wiki"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDriveZIMRollback(t *testing.T) {
	base := os.Getenv("COD_ZIM_TEST")
	if base == "" {
		t.Skip()
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	dir, e := os.MkdirTemp(filepath.Dir(base), "cod-zim-")
	check(e)
	defer os.RemoveAll(dir)
	check(os.Mkdir(filepath.Join(dir, "Launchers"), 0755))
	l, e := Open(dir)
	check(e)
	bin, e := os.ReadFile(filepath.Join(base, "Apps/kiwix-serve"))
	check(e)
	check(l.save("Apps/kiwix-serve", bin))
	check(os.Chmod(filepath.Join(dir, "Apps/kiwix-serve"), 0755))
	for _, month := range []string{"09", "12"} {
		file := "wikivoyage_nl_all_nopic_2026-" + month + ".zim"
		path := filepath.Join("../../out/recovery34", file)
		data, e := os.ReadFile(path)
		check(e)
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		expected, e := os.ReadFile(path + ".sha256")
		check(e)
		if !strings.HasPrefix(string(expected), hash+" ") {
			t.Fatal("digest mismatch")
		}
		b := wiki.Book{ID: month, Name: "wikivoyage_nl_all", File: file, Language: "nld", Category: "wikivoyage", Flavour: "nopic", Size: int64(len(data)), Date: "2026-" + month + "-01T00:00:00Z"}
		raw, e := json.Marshal(wiki.Document{Book: b, Digest: hash})
		check(e)
		check(l.save(bookPath(b), data))
		check(l.save(receipts+"/"+hash+".json", raw))
	}
	l.Close()
	seq := []string{"12", "09", "12"}
	for j, id := range seq {
		func() {
			l, e := Open(dir)
			check(e)
			defer l.Close()
			w := NewKiwix(l)
			defer w.Close()
			active := ""
			for _, b := range w.LibraryState().Installed {
				if b.Preferred {
					active += b.ID
				} else if !b.Alternate {
					t.Fatal("unmarked")
				}
			}
			if active != id {
				t.Fatal("selection", active, id)
			}
			r, e := w.Search(context.Background(), active, "Amsterdam")
			check(e)
			if len(r.Hits) == 0 {
				t.Fatal("empty search")
			}
			url, e := w.Open(active)
			check(e)
			c := http.Client{Timeout: 10 * time.Second}
			resp, e := c.Get(url)
			check(e)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatal(resp.Status)
			}
			t.Log("reopened", active, r.Hits[0].Title, resp.Status)
			if j < 2 {
				check(w.RestoreEdition(context.Background(), seq[j+1]))
			}
		}()
	}
}
