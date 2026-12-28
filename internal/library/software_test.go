package library

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSoftwareTransfer(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	items, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	var p Package
	for _, item := range items {
		if item.ID == "rufus-portable-win-x64" {
			p = item
		}
	}
	if p.Path() != "Software/rufus-portable-win-x64/rufus-4.16p.exe" {
		t.Fatal(p.Path())
	}
	if os.Getenv("COD_LIVE_SOFTWARE") != "1" {
		data := "fixture"
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, data) }))
		defer server.Close()
		p.URL = server.URL + "/fixture.exe"
		p.Size = int64(len(data))
		if l.installPackage(context.Background(), p) == nil {
			t.Fatal("accepted bad digest")
		}
		if _, e := l.root.Lstat(p.Path()); !os.IsNotExist(e) {
			t.Fatal(e)
		}
		p.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	}
	if err := l.installPackage(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	f, err := l.verified(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if os.Getenv("COD_LIVE_SOFTWARE") == "1" {
		if err := l.root.Rename(p.Path(), p.stage()); err != nil {
			t.Fatal(err)
		}
		partial, err := l.root.OpenFile(p.stage(), os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := partial.Truncate(512000); err != nil {
			t.Fatal(err)
		}
		partial.Close()
		var start int64 = -1
		if err := l.installWithProgress(context.Background(), p, func(n int64) {
			if start < 0 {
				start = n
			}
		}); err != nil || start != 512000 {
			t.Fatal("resume", start, err)
		}
		w := NewKiwix(l)
		defer w.Close()
		if _, f, e := w.Packages(context.Background(), "open", p.ID); e == nil || f != nil {
			t.Fatal("served software")
		}
		guide, _ := l.read("START-HERE.html")
		if strings.Contains(string(guide), p.Path()) {
			t.Fatal("software in guide")
		}
		if _, _, e := w.Packages(context.Background(), "remove", p.ID); e != nil {
			t.Fatal(e)
		}
	}
}

func TestSoftwareResume(t *testing.T) {
	data := "1234567890"
	var resumed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=4-" {
			resumed = true
			w.Header().Set("Content-Range", "bytes 4-9/10")
			w.WriteHeader(206)
			fmt.Fprint(w, data[4:])
			return
		}
		w.Header().Set("Content-Length", "10")
		fmt.Fprint(w, data[:4])
	}))
	defer srv.Close()
	dir := fixture(t)
	l := open(t, dir)
	p := Package{Kind: "software", ID: "test", Size: 10, URL: srv.URL + "/test.exe", Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
	if err := l.installPackage(context.Background(), p); err == nil || l.received(p) != 4 {
		t.Fatal(err)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	if err := l.installPackage(context.Background(), p); err != nil || !resumed || l.received(p) != 0 {
		t.Fatal(err)
	}
}

func TestLiveSoftwarePause(t *testing.T) {
	id := os.Getenv("COD_PAUSE_SOFTWARE")
	if id == "" {
		t.Skip("live software test")
	}
	items, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	var p Package
	for _, item := range items {
		if item.ID == id && item.Kind == "software" {
			p = item
		}
	}
	if p.ID == "" {
		t.Fatal("unknown software")
	}
	dir := fixture(t)
	l := open(t, dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = l.installWithProgress(ctx, p, func(n int64) {
		if n >= 4<<20 {
			cancel()
		}
	})
	n := l.received(p)
	if err == nil || n == 0 || n >= p.Size {
		t.Fatal("pause", n, err)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	var first int64 = -1
	if err := l.installWithProgress(context.Background(), p, func(v int64) {
		if first < 0 {
			first = v
		}
	}); err != nil || first != n {
		t.Fatal("resume", first, n, err)
	}
	f, err := l.verified(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Log("verified", p.ID, n, p.Size)
}

func TestSoftwareCancelPartial(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	items, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range items {
		if p.Kind != "software" {
			continue
		}
		if err := l.save(p.stage(), []byte("partial")); err != nil {
			t.Fatal(err)
		}
		b := (PackageState{Package: p}).entry("en")
		if w.remaining(b) != p.Size-7 || len(w.LibraryState().Pending) != 1 {
			t.Fatal("missing progress")
		}
		if w.ChangeQueue("cancel", b.ID, "wrong") == nil || l.received(p) != 7 {
			t.Fatal("wrong confirmation accepted")
		}
		if err := w.ChangeQueue("cancel", b.ID, b.File); err != nil || l.received(p) != 0 {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("no software")
}
