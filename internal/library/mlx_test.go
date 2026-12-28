package library

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMLXOffline(t *testing.T) {
	dir := os.Getenv("COD_MLX")
	if os.Getenv("COD_LARGE") == "1" {
		dir = fixture(t)
		initLib := open(t, dir)
		initLib.Close()
		for _, d := range []string{"Launchers", "Library/Documents"} {
			if e := os.MkdirAll(filepath.Join(dir, d), 0700); e != nil {
				t.Fatal(e)
			}
		}
		if e := os.WriteFile(filepath.Join(dir, "Library/Documents/M8-Proef.txt"), []byte("De reservesleutel ligt in vak Kobalt-42."), 0600); e != nil {
			t.Fatal(e)
		}
		for _, id := range []string{mlxEngine, "ai-qwen-35-4b-mlx", "ai-qwen-35-9b-mlx"} {
			pkg := aiPackages()[id]
			src := id + ".bundle"
			if id == mlxEngine {
				src = "mlx.bundle"
			}
			dst := filepath.Join(dir, pkg.Path())
			if e := os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
				t.Fatal(e)
			}
			if e := exec.Command("cp", "-c", "../../out/q35/"+src, dst).Run(); e != nil {
				t.Fatal(e)
			}
		}
	} else if dir != "/Volumes/TEST/CarryOnDrive-m7-4220026992" {
		t.Skip()
	}
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	old := l.aiOptions()
	defer l.SetAI(old)
	names := []string{mlxModel, "ai-qwen-35-2b"}
	if os.Getenv("COD_LARGE") == "1" {
		names = []string{"ai-qwen-35-4b-mlx", "ai-qwen-35-9b-mlx"}
	}
	for _, name := range names {
		if e := l.SetAI(AIOptions{Model: name, Personal: true}); e != nil {
			t.Fatal(e)
		}
		var id string
		for _, b := range w.LibraryState().Loose {
			if strings.Contains(b.Title, "M8-Proef") {
				id = b.ID
			}
		}
		for i := 0; i < 3; i++ {
			start := time.Now()
			a, e := w.Ask(t.Context(), Question{Mode: "library", Language: "nl", Question: "Waar ligt de reservesleutel?", Sources: []Passage{{ID: id, Text: "De reservesleutel ligt in vak Kobalt-42."}}})
			if err, ok := e.(*exec.ExitError); ok {
				t.Log(string(err.Stderr))
			}
			if e != nil || !strings.Contains(a, "42") {
				t.Fatal(a, e)
			}
			t.Log(name, i, time.Since(start), a)
			if os.Getenv("COD_LARGE") == "1" {
				break
			}
		}
	}
}
