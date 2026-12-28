package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func editions() (wiki.Book, wiki.Book) {
	b := wiki.Book{ID: "v1", Name: "wikipedia_nl_all", File: "wiki_2025.zim", Language: "nld", Category: "wikipedia", Flavour: "mini", Size: 100, Date: "2025-01-01T00:00:00Z"}
	next := b
	next.ID = "v2"
	next.File = "wiki_2026.zim"
	next.Date = "2026-01-01T00:00:00Z"
	return b, next
}
func seedOld(t *testing.T, l *Library) (wiki.Book, wiki.Book) {
	old, next := editions()
	d := wiki.Document{Book: old, Digest: strings.Repeat("a", 64)}
	raw, _ := json.Marshal(d)
	for k, v := range map[string][]byte{bookPath(old): make([]byte, old.Size), receipts + "/" + d.Digest + ".json": raw} {
		if e := l.save(k, v); e != nil {
			t.Fatal(e)
		}
	}
	return old, next
}
func TestUpdateFailureKeepsOld(t *testing.T) {
	l := open(t, fixture(t))
	enableTestConnection(t, l)
	defer l.Close()
	old, next := seedOld(t, l)
	w := NewKiwix(l)
	defer w.Close()
	other := next
	other.Flavour = "maxi"
	other.ID = "maxi"
	w.state.Books = []wiki.Book{next, other}
	if u := w.Snapshot().Updates; len(u) != 1 || u[0].New.ID != "v2" {
		t.Fatal(u)
	}
	w.verify = func(ctx context.Context, b wiki.Book) (wiki.Document, []string, error) {
		return wiki.Document{}, nil, transfer.BadDigest
	}
	if e := w.UpdateAll(); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if len(w.State().Installed) != 1 || w.State().Installed[0].ID != old.ID {
		t.Fatal("old missing")
	}
	if _, err := l.root.Lstat(bookPath(next)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if data, e := l.read(bookPath(old)); e != nil || len(data) != int(old.Size) {
		t.Fatal("old changed")
	}
	if e := w.SetPolicy(transfer.Policy{Automatic: true}); e == nil {
		t.Fatal("automatic without interval")
	}
	p := transfer.Policy{Days: 7, Automatic: true}
	if e := w.SetPolicy(p); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	if p.Due(now, now) || !p.Due(now.AddDate(0, 0, -8), now) {
		t.Fatal("interval")
	}
}

func TestDetachedRootAndMissingArchive(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	old, _ := seedOld(t, l)
	if e := l.root.Remove(bookPath(old)); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	defer w.Close()
	if e := w.AuditAction("audit", ""); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if a := w.State().Audit; len(a.Items) != 1 || a.Items[0].Status != "missing" || !a.Items[0].CanDownload {
		t.Fatal(a)
	}
	t.Run("identity-mismatch", func(t *testing.T) {
		restore := replaceTestLibraryIdentity(t, l)
		defer restore()
		if l.writer() == nil || w.AuditAction("repair", old.ID) == nil {
			t.Fatal("wrong identity accepted for repair")
		}
		if _, e := l.root.Stat(bookPath(old)); !os.IsNotExist(e) {
			t.Fatal("missing archive changed during rejected repair")
		}
	})
	t.Run("live-root-rename", func(t *testing.T) {
		detached := dir + "-disconnected"
		renameOpenTestRoot(t, dir, detached)
		defer os.Rename(detached, dir)
		if e := os.Mkdir(dir, 0700); e != nil {
			t.Fatal(e)
		}
		defer os.Remove(dir)
		if l.writer() == nil || w.AuditAction("repair", old.ID) == nil {
			t.Fatal("wrong root")
		}
		if entries, e := os.ReadDir(dir); e != nil || len(entries) > 0 {
			t.Fatal(entries, e)
		}
	})
}

func TestKeepDefault(t *testing.T) {
	for _, tc := range []struct{ file, want string }{
		{"", "0"}, {`{"Days":1,"Automatic":false}`, "0"},
		{`{"Days":1,"Keep":""}`, ""}, {`{"Days":1,"Keep":"1"}`, "1"}, {`{"Days":1,"Keep":"2"}`, "2"},
	} {
		l := open(t, fixture(t))
		if tc.file != "" {
			if err := l.save(policyFile, []byte(tc.file)); err != nil {
				t.Fatal(err)
			}
		}
		w := NewKiwix(l)
		w.Schedule()
		got := w.Snapshot().Policy.Keep
		w.Close()
		l.Close()
		if got != tc.want {
			t.Errorf("%s: got %q want %q", tc.file, got, tc.want)
		}
	}
}
