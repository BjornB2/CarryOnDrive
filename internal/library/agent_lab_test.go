package library

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentLab(t *testing.T) {
	if os.Getenv("COD_AGENT_LAB") != "1" {
		t.Skip()
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	id := "ai-qwen-35-9b-mlx"
	if err := os.CopyFS(dir+"/Software/"+mlxEngine, os.DirFS("/Volumes/CarryOn/Software/"+mlxEngine)); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, aiPackages()[id].Path())
	os.MkdirAll(filepath.Dir(dest), 0700)
	if e := exec.Command("cp", "/Volumes/CarryOn/Software/"+id+"/model.bundle", dest).Run(); e != nil {
		t.Fatal(e)
	}
	if e := l.SetAI(AIOptions{Model: id}); e != nil {
		t.Fatal(e)
	}
	if _, e := w.Ask(t.Context(), Question{Mode: "chat", Language: "nl", Question: "Antwoord alleen met OK."}); e != nil {
		t.Fatal(e)
	}
	in := json.NewDecoder(os.Stdin)
	for {
		var req struct {
			System, Data string
			Limit        int
		}
		if e := in.Decode(&req); e != nil {
			return
		}
		prompt := "<|im_start|>system\n" + cleanPrompt(req.System) + "<|im_end|>\n<|im_start|>user\n" + cleanPrompt(req.Data) + "<|im_end|>\n<|im_start|>assistant\n<think>\n\n</think>\n\n"
		a, e := l.ai.resident.answer(t.Context(), prompt, "", min(300, max(5, req.Limit)), l.ai.report, nil)
		if e != nil {
			t.Fatal(e)
		}
		json.NewEncoder(os.Stdout).Encode(strings.TrimSpace(a))
	}
}
