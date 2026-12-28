package library

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGGUFPhoto(t *testing.T) {
	for _, id := range aiModels {
		if !isMLX(id) && aiPackages()[projector(id)].Size == 0 {
			t.Fatal(id)
		}
	}
	root := os.Getenv("COD_GG_PHOTO")
	if root == "" {
		t.Skip()
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	id := aiModels[0]
	engine := engineID(false)
	for key, path := range map[string]string{id: root + "/model", projector(id): root + "/proj", engine: filepath.Join("/Volumes/CarryOn", aiPackages()[engine].Path())} {
		p := aiPackages()[key]
		dest := filepath.Join(dir, p.Path())
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("cp", path, dest).Run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetAI(AIOptions{Model: id}); err != nil {
		t.Fatal(err)
	}
	im, e := os.ReadFile(root + "/red.jpg")
	if e != nil {
		t.Fatal(e)
	}
	answer, e := w.Ask(t.Context(), Question{Language: "nl", Mode: "photo", Question: "Welke kleur heeft de cirkel?", Image: base64.StdEncoding.EncodeToString(im)})
	if ex, ok := e.(*exec.ExitError); ok {
		t.Log(string(ex.Stderr))
	}
	t.Log(answer, e)
	if e != nil || !strings.Contains(strings.ToLower(answer), "ro") {
		t.Fail()
	}
}
