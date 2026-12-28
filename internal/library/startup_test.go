package library

import (
	"os"
	"testing"
	"time"
)

// Opt-in timing of listing an existing library without acquiring a write lock.
func TestReadOnlyStartupTiming(t *testing.T) {
	dir := os.Getenv("COD_TIMING")
	if dir == "" {
		t.Skip("set COD_TIMING to an existing library")
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	l := &Library{root: root, state: Status{Path: dir, Mode: "read"}}
	defer l.Close()
	start := time.Now()
	rows, e := l.packageStates()
	if e != nil {
		t.Fatal(e)
	}
	var size int64
	for _, r := range rows {
		if r.Kind == "software" && r.Ready {
			size += r.Size
		}
	}
	t.Logf("package listing %.2f GB of software in %v", float64(size)/1e9, time.Since(start))
}

func TestSoftwareListingNeverAuthorizesCopy(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	items, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	var p Package
	for _, x := range items {
		if x.ID == "rufus-portable-win-x64" {
			p = x
			break
		}
	}
	if p.Size == 0 {
		t.Fatal("missing fixture")
	}
	// Simulate same-size corruption undetectable from file metadata.
	if err = l.save(p.Path(), make([]byte, p.Size)); err != nil {
		t.Fatal(err)
	}
	if l.statusCheck(p) == nil {
		t.Fatal("missing receipt must trigger verification")
	}
	l.checks.Delete(p.Path())
	if err = l.recordPackage(p); err != nil {
		t.Fatal(err)
	}
	if err = l.statusCheck(p); err != nil {
		t.Fatal("listing read payload", err)
	}
	w := NewKiwix(l)
	defer w.Close()
	if _, f, e := w.Packages(t.Context(), "copy", p.documentID()); e == nil || f != nil {
		t.Fatal("copied invalid software")
	}
	if l.statusCheck(p) == nil {
		t.Fatal("known corruption hidden")
	}
	l.checks.Delete(p.Path())
	if err = l.save(p.receipt(), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if l.statusCheck(p) == nil {
		t.Fatal("invalid receipt trusted")
	}
}
