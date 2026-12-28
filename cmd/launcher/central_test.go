package main

import (
	"carryondrive/internal/library"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCentralRadioQueue(t *testing.T) {
	base := os.Getenv("PACK_TEST_ROOT")
	if base == "" {
		t.Skip("requires downloaded packs")
	}
	dir, e := os.MkdirTemp(filepath.Dir(base), "CarryOnDrive-radioqueue-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	if e = os.Mkdir(filepath.Join(dir, "Launchers"), 0755); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	prefs := l.Preferences()
	prefs.Connection = "auto"
	if e = l.SavePreferences(prefs); e != nil {
		t.Fatal(e)
	}
	if e = os.CopyFS(filepath.Join(dir, "LoRa"), os.DirFS(filepath.Join(base, "LoRa"))); e != nil {
		t.Fatal(e)
	}
	p := newPacks()
	p.dir = dir
	l.Radio = p
	for i := range p.defs {
		if os.Getenv("COD_FETCH_RADIO") == "1" {
			var a asset
			for _, f := range p.defs[i].Files {
				if (strings.Contains(f.Tag, "1.19.0") || strings.Contains(f.Tag, "2.7.26")) && (a.Size == 0 || f.Size < a.Size) {
					a = f
				}
			}
			if a.Size == 0 {
				t.Fatal("missing firmware")
			}
			if e = os.Remove(filepath.Join(dir, a.name())); e != nil {
				t.Fatal(e)
			}
			t.Log("fetch", a.name())
		}
		if e = os.WriteFile(filepath.Join(dir, webPath(i)+".revision"), []byte("previous"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	// Stage the shared installers so this offline test never queues an external fetch.
	books, err := library.BuiltinDocuments()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range books {
		if b.Purpose != "browser" || !(strings.HasPrefix(b.SoftwareSeries, "chrome-") || strings.HasPrefix(b.SoftwareSeries, "brave-")) {
			continue
		}
		sub := filepath.Dir(b.File)
		if _, err := os.Stat(filepath.Join(base, b.File)); os.IsNotExist(err) {
			t.Skip("requires downloaded browser installers", b.Title)
		}
		if err := os.CopyFS(filepath.Join(dir, sub), os.DirFS(filepath.Join(base, sub))); err != nil {
			t.Fatal(err)
		}
	}
	w := library.NewKiwix(l)
	defer w.Close()
	if n, _ := w.RadioBrowsers(); n != 0 {
		t.Fatal("unverified browser installer", n)
	}
	if n := len(w.LibraryState().Updates); n != 2 {
		t.Fatalf("updates %d", n)
	}
	if e = w.StartBatch([]string{p.book(0).ID, p.book(1).ID}); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(4 * time.Minute)
	for len(w.State().Queue) > 0 && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
	}
	s := w.LibraryState()
	if len(s.Queue) != 0 || len(s.Updates) != 0 || len(s.Log.History) != 2 || s.Log.History[0].Title != "MeshCore" || s.Log.History[1].Title != "Meshtastic" {
		t.Fatalf("queue %d updates %d history %v job %v", len(s.Queue), len(s.Updates), s.Log.History, s.Job)
	}
	for i := range p.defs {
		for _, a := range p.defs[i].Files {
			if st, e := os.Stat(filepath.Join(dir, a.name())); e != nil || st.Size() != a.Size {
				t.Fatal(a.name())
			}
		}
		p.stop(i)
	}
}
func TestPackFeed(t *testing.T) {
	raw, e := fs.ReadFile(newPacks().web, "packs.json")
	if e != nil || !library.ValidRadio(raw) {
		t.Fatal("radio index")
	}
}
