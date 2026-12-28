package library

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStreetIndex(t *testing.T) {
	if _, e := directory([]byte{1, 1, 1}); e == nil {
		t.Fatal("truncated directory")
	}
	if x, y := tileXY(3, 1); x != 1 || y != 1 {
		t.Fatal(x, y)
	}
}
func TestLocalStreetData(t *testing.T) {
	file := os.Getenv("COD_STREET_FILE")
	if file == "" {
		t.Skip("requires local Netherlands archive")
	}
	f, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	start := time.Now()
	data, e := streetData(f, func() bool { return false })
	if e != nil {
		t.Fatal(e)
	}
	r, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	rows, e := io.ReadAll(r)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(time.Since(start), len(data), bytes.Count(rows, []byte("\n")))
	for _, name := range []string{"Damrak\tAmsterdam", "Rechtstraat\tMaastricht"} {
		if !strings.Contains(string(rows), name) {
			t.Error(name)
		}
	}
}

func TestStreetRestart(t *testing.T) {
	source := os.Getenv("COD_STREET_FILE")
	if source == "" {
		t.Skip("requires Netherlands archive")
	}
	var p Package
	for _, item := range mapPackages {
		if item.ID == "map-nld14" {
			p = item
		}
	}
	dir := t.TempDir()
	if e := os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	l := open(t, dir)
	if e := l.safe(p.Path(), true); e != nil {
		t.Fatal(e)
	}
	src, e := os.Open(source)
	if e != nil {
		t.Fatal(e)
	}
	defer src.Close()
	dst, e := l.root.Create(p.Path())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = io.Copy(dst, src); e != nil {
		t.Fatal(e)
	}
	dst.Close()
	if e = l.recordPackage(p); e != nil {
		t.Fatal(e)
	}
	time.Sleep(500 * time.Millisecond)
	l.Close()
	if _, e = os.Stat(dir + "/" + p.streetPath()); !os.IsNotExist(e) {
		t.Fatal("partial index published")
	}
	l = open(t, dir)
	defer l.Close()
	if l.indexMap(p) != "loading" {
		t.Fatal("did not restart")
	}
	l.streetJobs.wg.Wait()
	f, s := l.StreetIndex(p.documentID())
	if f == nil {
		t.Fatal(s)
	}
	f.Close()
}

func TestM6CountryIndexes(t *testing.T) {
	dir := os.Getenv("COD_M6_INDEX_ROOT")
	if dir == "" {
		t.Skip("requires prepared country maps")
	}
	l := open(t, dir)
	defer l.Close()
	for _, p := range mapPackages {
		if os.Getenv("COD_M6_NLD15") == "1" {
			if p.ID != "map-nld15" {
				continue
			}
		} else if p.Purpose != "standard" || p.Country == "REG" {
			continue
		}
		if err := l.statusCheck(p); err != nil {
			t.Fatal(p.ID, err)
		}
		start := time.Now()
		for state := l.indexMap(p); state != "ready"; state = l.indexMap(p) {
			if state != "loading" || time.Since(start) > 8*time.Minute {
				t.Fatal(p.ID, state)
			}
			time.Sleep(time.Second)
		}
		st, err := l.root.Stat(p.streetPath())
		if err != nil {
			t.Fatal(err)
		}
		t.Log(p.ID, st.Size(), time.Since(start))
	}
}
