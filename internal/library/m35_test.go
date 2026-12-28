package library

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestDrivePublisher(t *testing.T) {
	base := os.Getenv("COD_M35")
	if base == "" {
		t.Skip()
	}
	l := &Library{state: Status{Path: base}}
	p := Package{ID: "solidcraft-macos-apple-silicon"}
	for _, id := range []string{p.ID, "etcher-macos-apple-silicon"} {
		files, _ := filepath.Glob(filepath.Join(base, "Software", id, "*.dmg"))
		if len(files) == 0 {
			t.Fatal(id)
		}
		name, _ := filepath.Rel(base, files[0])
		e := l.verifyPublisher(p, name)
		if (e == nil) != (id == p.ID) {
			t.Fatal(id, e)
		}
		t.Log(id, e)
	}
	v := mintLatest(context.Background(), &http.Client{Timeout: 12 * time.Second})
	if v == "" {
		t.Fatal("Mint")
	}
	t.Log("Mint", v)
}

// Only run on the disposable, fully copied test directory.
func TestOfflineClone(t *testing.T) {
	dir := os.Getenv("COD_M35_CLONE")
	if dir == "" {
		t.Skip()
	}
	if !strings.HasPrefix(filepath.Base(dir), "cod-m35-") {
		t.Fatal("expected disposable clone")
	}
	var previous []string
	var selection Composition
	for i := 0; i < 2; i++ {
		func() {
			l := open(t, dir)
			defer l.Close()
			if l.Status().Mode != "write" {
				t.Fatal("clone locked")
			}
			prefs := l.Preferences()
			if i == 0 {
				prefs.Connection = "offline"
				if e := l.SavePreferences(prefs); e != nil {
					t.Fatal(e)
				}
			} else if prefs.Connection != "offline" {
				t.Fatal("lost offline setting")
			}
			c, e := l.Composition()
			if e != nil {
				t.Fatal(e)
			}
			if i == 0 {
				selection = c
			} else if !reflect.DeepEqual(selection, c) {
				t.Fatal("selection changed")
			}
			w := NewKiwix(l)
			defer w.Close()
			state := w.LibraryState()
			if state.PackageWarning {
				t.Fatal("package warning")
			}
			var ids []string
			zim := ""
			for _, b := range state.Installed {
				if b.Broken {
					t.Fatal("broken", b.File)
				}
				ids = append(ids, fmt.Sprintf("%s:%t:%t", b.ID, b.Preferred, b.Alternate))
				if b.Category == "wikivoyage" && !b.Alternate {
					zim = b.ID
				}
			}
			sort.Strings(ids)
			if i == 0 {
				previous = ids
			} else if !reflect.DeepEqual(previous, ids) {
				t.Fatal("different active editions")
			}
			if zim == "" {
				t.Fatal("missing Wikivoyage")
			}
			r, e := w.Search(context.Background(), zim, "Amsterdam")
			if e != nil || len(r.Hits) == 0 {
				t.Fatal("offline search", e)
			}
			t.Log("offline", i, len(ids), r.Hits[0].Title)
		}()
	}
}
