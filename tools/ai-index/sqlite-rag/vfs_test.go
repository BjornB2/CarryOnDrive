//go:build darwin || linux

package main

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"
)

func TestStockDotfileDurableTransactions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dotfile.sqlite")
	u := url.URL{Scheme: "file", Path: p}
	q := u.Query()
	q.Set("vfs", "unix-dotfile")
	u.RawQuery = q.Encode()
	db, e := sql.Open("sqlite3", u.String())
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	if _, e = db.Exec(`PRAGMA journal_mode=DELETE;PRAGMA synchronous=FULL;CREATE TABLE test(x TEXT);INSERT INTO test VALUES('committed')`); e != nil {
		t.Fatal(e)
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(`INSERT INTO test VALUES('rolled back')`); e != nil {
		t.Fatal(e)
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	var mode string
	var sync int
	if e = db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow(`PRAGMA synchronous`).Scan(&sync); e != nil {
		t.Fatal(e)
	}
	if mode != "delete" || sync != 2 {
		t.Fatalf("unsafe config %s %d", mode, sync)
	}
	db.Close()
	db, e = sql.Open("sqlite3", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var n int
	var integrity string
	if e = db.QueryRow(`SELECT count(*) FROM test`).Scan(&n); e != nil || n != 1 {
		t.Fatalf("rollback lost %d %v", n, e)
	}
	if e = db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); e != nil || integrity != "ok" {
		t.Fatalf("integrity %q %v", integrity, e)
	}
}
