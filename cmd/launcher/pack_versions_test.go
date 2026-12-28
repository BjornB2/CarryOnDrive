package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSwitchGeneration(t *testing.T) {
	p := newPacks()
	p.dir = t.TempDir()
	if e := os.Mkdir(filepath.Join(p.dir, "Config"), 0700); e != nil {
		t.Fatal(e)
	}
	makeVersion := func(rev string) generation {
		dir := t.TempDir()
		write := func(name string, data []byte) {
			full := filepath.Join(dir, name)
			if e := os.MkdirAll(filepath.Dir(full), 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(full, data, 0600); e != nil {
				t.Fatal(e)
			}
		}
		html := []byte(rev)
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		tw.WriteHeader(&tar.Header{Name: "index.html", Size: int64(len(html)), Mode: 0600})
		tw.Write(html)
		tw.Close()
		mk := func(name string, b []byte) asset {
			return asset{URL: "https://example.org/" + name, Name: name, Tag: "test", Size: int64(len(b)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(b))}
		}
		client := mk("client.tar", buf.Bytes())
		write(client.name(), buf.Bytes())
		buf.Reset()
		z := zip.NewWriter(&buf)
		for name, b := range map[string][]byte{"revision": html, "index.html": html} {
			f, e := z.Create(name)
			if e != nil {
				t.Fatal(e)
			}
			f.Write(b)
		}
		z.Close()
		write(webPath(0), buf.Bytes())
		return generation{dir: dir, def: firmwarePack{Revision: rev, Web: []asset{mk("index.html", html)}, Client: client, Android: client}}
	}
	a, b := makeVersion("000000000001"), makeVersion("000000000002")
	p.setLive(0, b)
	p.states[0].Action = "switch"
	defer p.stop(0)
	if e := p.switchGeneration(0, a, func() {}); e != nil {
		t.Fatal(e)
	}
	if p.other[0].dir != b.dir || p.live[0].dir != a.dir {
		t.Fatal("wrong version")
	}
	if e := p.switchGeneration(0, b, func() {}); e != nil {
		t.Fatal(e)
	}
	before := p.states[0].ClientURL
	block := filepath.Join(p.dir, radioChoice(0)+".tmp")
	if e := os.Mkdir(block, 0700); e != nil {
		t.Fatal(e)
	}
	if e := p.switchGeneration(0, a, func() {}); e == nil || p.states[0].ClientURL != before || p.live[0].dir != b.dir {
		t.Fatal("failed save replaced client")
	}
	if e := os.Remove(block); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(a.dir, a.def.Client.name()), []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := p.switchGeneration(0, a, func() {}); e == nil {
		t.Fatal("corrupt client")
	}
	data, e := os.ReadFile(filepath.Join(p.dir, radioChoice(0)))
	if e != nil || string(data) != b.def.Revision || p.live[0].dir != b.dir {
		t.Fatal("lost working version")
	}
}
