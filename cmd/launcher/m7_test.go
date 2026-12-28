package main

import (
	"carryondrive/internal/library"
	"crypto/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestM7Browsers(t *testing.T) {
	dir := os.Getenv("COD_M7_RADIO")
	if dir == "" {
		t.Skip()
	}
	p := newPacks()
	args := []string{"../../tests/m7-radio.mjs"}
	for i := range p.defs {
		if e := p.prepare(i, dir, false, func() {}); e != nil {
			t.Fatal(e)
		}
		args = append(args, p.states[i].URL, p.states[i].ClientURL)
	}
	c := exec.CommandContext(t.Context(), "node", args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if e := c.Run(); e != nil {
		t.Fatal(e)
	}
}

func TestM7UI(t *testing.T) {
	dir := os.Getenv("COD_M7_UI")
	if !strings.HasPrefix(dir, "/Volumes/TEST/CarryOnDrive-m7-") || strings.Contains(dir, "..") {
		t.Skip()
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	language := "nl"
	if os.Getenv("COD_M7_EN") == "1" {
		language = "en"
	}
	if e = l.SavePreferences(library.Preferences{Connection: "auto", Language: language, Preferred: []string{"nld", "eng"}, Countries: []string{"NL"}}); e != nil {
		t.Fatal(e)
	}
	w := library.NewKiwix(l)
	defer w.Close()
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	host, key := ln.Addr().String(), rand.Text()
	srv := http.Server{Handler: routes(l, w, host, key, func() {}, func() {})}
	defer srv.Close()
	go srv.Serve(ln)
	cmd := exec.CommandContext(t.Context(), "node", "../../tests/m7-ui.mjs", "http://"+host+"/#"+key)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}
