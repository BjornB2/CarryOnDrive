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

func TestM8UI(t *testing.T) {
	dir := os.Getenv("COD_M8")
	if dir != "/Volumes/TEST/CarryOnDrive-m7-4220026992" || strings.Contains(dir, "..") {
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
	if e = l.SetAI(library.AIOptions{Automatic: true, Personal: true}); e != nil {
		t.Fatal(e)
	}
	defer l.SetAI(library.AIOptions{})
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
	cmd := exec.CommandContext(t.Context(), "node", "../../tests/m8-ui.mjs", "http://"+host+"/#"+key)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}

func TestPicker(t *testing.T) {
	if os.Getenv("COD_PICKER") != "1" {
		t.Skip()
	}
	dir := t.TempDir()
	if e := os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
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
	cmd := exec.CommandContext(t.Context(), "node", "../../tests/model-picker.mjs", "http://"+host+"/#"+key)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}

func TestResidentBrowser(t *testing.T) {
	if os.Getenv("COD_RESIDENT") != "1" {
		t.Skip()
	}
	dir := t.TempDir()
	if os.Getenv("COD_BALANCE_DRIVE") == "1" && os.Getenv("COD_M8LAB") != "1" {
		drive, err := os.MkdirTemp("/Volumes/CarryOn", ".chat-test-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(drive)
		dir = drive
	}
	if e := os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if os.Getenv("COD_M8LAB") == "1" {
		for _, name := range []string{"Software/ai-llama-mac-arm64", "Library/stack_exchange", "Library/Packages", "Config/receipts/packages"} {
			if e := os.CopyFS(dir+"/"+name, os.DirFS("/Volumes/CarryOn/"+name)); e != nil {
				t.Fatal(e)
			}
		}
		if err := os.MkdirAll(dir+"/Software/ai-embed-qwen3", 0700); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("cp", "../../out/m8lab/q.gguf", dir+"/Software/ai-embed-qwen3/Qwen3-Embedding-0.6B-Q8_0.gguf").Run(); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("COD_BALANCE") == "1" {
		for _, path := range []string{"Apps", "Library/Wikipedia", "Config/catalog", "Config/receipts/kiwix"} {
			if err := os.CopyFS(dir+"/"+path, os.DirFS("/Volumes/CarryOn/"+path)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if os.Getenv("COD_SMALL_CHAT") == "1" {
		if os.Getenv("COD_M8LAB") != "1" {
			if err := os.CopyFS(dir+"/Software/ai-llama-mac-arm64", os.DirFS("/Volumes/CarryOn/Software/ai-llama-mac-arm64")); err != nil {
				t.Fatal(err)
			}
		}
		dest := dir + "/Software/ai-qwen-35-08b"
		if err := os.MkdirAll(dest, 0700); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("cp", "../../out/gg/model", dest+"/Qwen3.5-0.8B-Q4_K_M.gguf").Run(); err != nil {
			t.Fatal(err)
		}
	} else {
		for _, id := range []string{"ai-mlx-arm64", "ai-qwen-35-9b-mlx"} {
			src := "/Volumes/CarryOn/Software/" + id
			if id == "ai-mlx-arm64" && os.Getenv("COD_STAGED_MLX") == "1" {
				src = "../../out/qv/runtime"
			}
			if err := os.CopyFS(dir+"/Software/"+id, os.DirFS(src)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := l.SavePreferences(library.Preferences{Connection: "offline", Language: "nl", Preferred: []string{"nld"}}); err != nil {
		t.Fatal(err)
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
	cmd := exec.CommandContext(t.Context(), "node", "../../tests/resident-chat.mjs", "http://"+host+"/#"+key)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}

	if os.Getenv("COD_M8LAB") == "1" && os.Getenv("COD_KNOT") != "1" {
		cache, err := os.Stat(dir + "/Indexes/AI/passages-v1.json")
		if err != nil {
			t.Fatal(err)
		}
		t.Log("cache bytes", cache.Size())
		if cache.Size() > 5<<20 {
			t.Fatal("cache limit")
		}
		var id string
		for _, b := range w.LibraryState().Installed {
			if strings.Contains(b.Title, "Woodworking") {
				id = b.ID
				break
			}
		}
		if id == "" {
			t.Fatal("missing test archive")
		}
		q := library.Question{Language: "nl", Mode: "auto", Question: "Hoe lang is de plank volgens deze twee proefmetingen? Bespreek de verschillen.", Sources: []library.Passage{
			{ID: id, Text: "Proefmeting A vermeldt dat de plank 123 cm lang is."},
			{ID: id, Text: "Proefmeting B vermeldt voor dezelfde plank 145 cm."},
		}}
		result, err := w.Ask(t.Context(), q)
		t.Log("conflict", result)
		if err != nil || !strings.Contains(result, "123") || !strings.Contains(result, "145") || !strings.Contains(result, "[1]") || !strings.Contains(result, "[2]") {
			t.Fatal("missing conflicting evidence", err)
		}
		q.Sources[0].ID = "replaced-test-package"
		if _, err = w.Ask(t.Context(), q); err == nil {
			t.Fatal("accepted stale source")
		}

		if err = l.SetAI(library.AIOptions{}); err != nil {
			t.Fatal(err)
		}
		if w.AIInfo().Active != "" {
			t.Fatal("model still active")
		}
		if _, err = w.Ask(t.Context(), library.Question{Mode: "chat", Question: "Hallo"}); err == nil {
			t.Fatal("disabled model answered")
		}
	}
}
