package main

import (
	"carryondrive/internal/library"
	"crypto/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"testing"
)

func TestM6ViewerOnDrive(t *testing.T) {
	dir := os.Getenv("COD_M6_ROOT")
	if dir == "" {
		t.Skip("opt in with a prepared test drive")
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if _, e = l.Journeys(nil); e != nil {
		t.Fatal(e)
	}
	w := library.NewKiwix(l)
	defer w.Close()
	if os.Getenv("COD_M6_INSTALL") == "1" {
		for _, b := range w.LibraryState().Books {
			if b.Category == "maps" && b.Format == "GZ" {
				if _, _, e = w.Packages(t.Context(), "install", b.ID); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	ids := []string{}
	for _, b := range w.LibraryState().Installed {
		if b.Category == "maps" && b.Format == "GZ" {
			ids = append(ids, b.ID)
		}
	}
	if len(ids) != 6 {
		t.Fatal(len(ids))
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	host, key := ln.Addr().String(), rand.Text()
	srv := http.Server{Handler: routes(l, w, host, key, func() {}, func() {})}
	defer srv.Close()
	go srv.Serve(ln)
	script := "../../tests/water.mjs"
	if os.Getenv("COD_M6_T07") == "1" {
		script = "../../tests/t07.mjs"
	}
	cmd := exec.CommandContext(t.Context(), "node", script)
	cmd.Env = append(os.Environ(), "COD_TEST_URL=http://"+host+"/#"+key)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}
