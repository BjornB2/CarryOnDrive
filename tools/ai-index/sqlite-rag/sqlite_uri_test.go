package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteFileURLNativePaths(t *testing.T) {
	cases := []struct{ name, goos, path, wantPath, wantURI string }{
		{"windows drive", "windows", `E:\CarryOn\Indexes\db.sqlite`, "/E:/CarryOn/Indexes/db.sqlite", "file:///E:/CarryOn/Indexes/db.sqlite"},
		{"windows forward", "windows", "E:/CarryOn/db.sqlite", "/E:/CarryOn/db.sqlite", "file:///E:/CarryOn/db.sqlite"},
		{"windows reserved", "windows", `E:\Data #1\a%b.sqlite`, "/E:/Data #1/a%b.sqlite", "file:///E:/Data%20%231/a%25b.sqlite"},
		{"unix", "linux", "/media/CarryOn/db.sqlite", "/media/CarryOn/db.sqlite", "file:///media/CarryOn/db.sqlite"},
		{"unix literal backslash", "darwin", `/Volumes/CarryOn/a\b.sqlite`, `/Volumes/CarryOn/a\b.sqlite`, "file:///Volumes/CarryOn/a%5Cb.sqlite"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := sqliteFileURL(c.path, c.goos)
			if u.String() != c.wantURI {
				t.Fatalf("got %q want %q", u.String(), c.wantURI)
			}
			parsed, e := url.Parse(u.String())
			if e != nil || parsed.Host != "" || parsed.Path != c.wantPath {
				t.Fatalf("bad file URI %+v %v", parsed, e)
			}
		})
	}
}

func TestOpenDBReservedFilenameAndReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db #percent%unicode-é.sqlite")
	db, e := openDB(path, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE original(value TEXT);INSERT INTO original VALUES('literal')"); e != nil {
		db.Close()
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); e != nil {
		t.Fatalf("did not create exact filename: %v", e)
	}
	db, e = openDB(path, true)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var value string
	if e = db.QueryRow("SELECT value FROM original").Scan(&value); e != nil || value != "literal" {
		t.Fatalf("roundtrip %q %v", value, e)
	}
	if _, e = db.Exec("INSERT INTO original VALUES('must fail')"); e == nil {
		t.Fatal("read-only URI permitted write")
	}
	dsn, e := sqliteDSN(path, true)
	if e != nil {
		t.Fatal(e)
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Query().Get("mode") != "ro" || u.Query().Get("_busy_timeout") != "5000" || strings.Contains(u.Fragment, "question") {
		t.Fatalf("bad URI parameters %q %v", dsn, e)
	}
}
