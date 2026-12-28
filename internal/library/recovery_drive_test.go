package library

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDriveEditions(t *testing.T) {
	if os.Getenv("COD_TEST_VOLUME") != "/Volumes/TEST" {
		t.Skip()
	}
	dir, e := os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-edit-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	if e = os.Mkdir(dir+"/Launchers", 0755); e != nil {
		t.Fatal(e)
	}
	read := func(name string) []byte {
		b, e := os.ReadFile("../../out/recovery34/" + name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	var old []Package
	if e = json.Unmarshal(read("old.json"), &old); e != nil {
		t.Fatal(e)
	}
	books, maps := textbooks, mapPackages
	defer func() { textbooks = books; mapPackages = maps }()
	textbooks, _ = json.Marshal(old[1:])
	mapPackages = old[:1]
	l := open(t, dir)
	enableTestConnection(t, l)
	for i, p := range old {
		if e = l.save(p.Path(), read([]string{"old.pmtiles", "old.pdf"}[i])); e != nil {
			t.Fatal(e)
		}
		if e = l.recordPackage(p); e != nil {
			t.Fatal(e)
		}
	}
	if e = l.acceptDefinitions(read("upgrade.cod")); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	w.Schedule()
	list := w.LibraryState().Updates
	if len(list) != 2 {
		t.Fatalf("updates %d", len(list))
	}
	for _, u := range list {
		t.Log(u.New.Title, u.Old.Date, u.New.Date)
		if e = w.StartBatch([]string{u.New.ID}); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(180 * time.Second)
		for len(w.State().Queue) > 0 && time.Now().Before(deadline) {
			time.Sleep(250 * time.Millisecond)
		}
		if s := w.State(); s.Job.Status != "done" {
			t.Fatalf("job %+v", s.Job)
		}
	}
	w.Close()
	l.Close()
	l = open(t, dir)
	w = NewKiwix(l)
	for _, p := range old {
		if e = w.RestoreEdition(context.Background(), p.documentID()); e != nil {
			t.Fatal(e)
		}
	}
	w.Close()
	l.Close()
	l = open(t, dir)
	defer l.Close()
	w = NewKiwix(l)
	defer w.Close()
	w.Schedule()
	state := w.LibraryState()
	if len(state.Installed) != 4 || len(state.Updates) != 0 {
		t.Fatal("restart", len(state.Installed), len(state.Updates))
	}
	for _, b := range state.Installed {
		isOld := b.ID == old[0].documentID() || b.ID == old[1].documentID()
		if b.Preferred != isOld || b.Alternate == isOld {
			t.Fatal("preference lost", b.Date)
		}
		if !isOld {
			if e = w.RestoreEdition(context.Background(), b.ID); e != nil {
				t.Fatal(e)
			}
		}
		p, ok := l.document(b.ID)
		if !ok {
			t.Fatal(b.ID)
		}
		f, e := l.verified(p)
		if e != nil {
			t.Fatal(e)
		}
		f.Close()
		if p.Kind == "map" {
			data, e := l.MapBytes(b.ID, 0, 7)
			if e != nil || !bytes.Equal(data, []byte("PMTiles")) {
				t.Fatal(e)
			}
		} else {
			_, f, e := w.Packages(context.Background(), "open", b.ID)
			if e != nil {
				t.Fatal(e)
			}
			f.Close()
		}
		t.Log(filepath.Base(b.File), "verified")
	}
}

func TestDriveResume(t *testing.T) {
	dir := os.Getenv("COD_RESUME_DIR")
	if dir == "" {
		t.Skip()
	}
	if filepath.Dir(dir) != "/Volumes/TEST" || !strings.HasPrefix(filepath.Base(dir), "CarryOnDrive-resume-") {
		t.Fatal("unexpected drive")
	}
	l := open(t, dir)
	defer l.Close()
	var p Package
	for _, b := range mapPackages {
		if b.ID == "map-world6" {
			p = b
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := l.received(p)
	if os.Getenv("COD_INTERRUPT") == "1" {
		if start != 0 {
			t.Fatal(start)
		}
		e := l.installWithProgress(ctx, p, func(n int64) {
			if n > 5<<20 {
				cancel()
			}
		})
		if e == nil || l.received(p) == 0 || l.received(p) >= p.Size {
			t.Fatal("no partial file", e)
		}
		t.Log("paused", l.received(p))
		return
	}
	if start == 0 {
		t.Fatal("partial missing")
	}
	first := int64(-1)
	if e := l.installWithProgress(ctx, p, func(n int64) {
		if first < 0 {
			first = n
		}
	}); e != nil {
		t.Fatal(e)
	}
	if first != start {
		t.Fatal("restarted", first, start)
	}
	f, e := l.verified(p)
	if e != nil {
		t.Fatal(e)
	}
	f.Close()
	t.Log("resumed and verified", first, p.Size)
}
