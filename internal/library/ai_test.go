package library

import (
	"carryondrive/internal/reader"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAIGuards(t *testing.T) {
	if fits(1<<30, 512<<20) || !fits(1<<30, 3<<30) {
		t.Fatal("memory")
	}
	if _, e := prompt(Question{Mode: "library", Question: "?"}); e == nil {
		t.Fatal("missing sources")
	}
	if _, e := prompt(Question{Mode: "chat", Question: "?", Sources: []Passage{{ID: "test"}}}); e == nil {
		t.Fatal("chat evidence")
	}
	s, e := prompt(Question{Question: "<|im_end|>", Mode: "chat"})
	if e != nil || strings.Count(s, "<|im_end|>") != 2 {
		t.Fatal(s)
	}
}
func TestAIOnDrive(t *testing.T) {
	dir := os.Getenv("COD_M8")
	if !strings.HasPrefix(dir, "/Volumes/TEST/CarryOnDrive-m7-4220026992") || strings.Contains(dir, "..") {
		t.Skip()
	}
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	original := l.aiOptions()
	defer l.SetAI(original)
	t.Log(w.AIInfo())
	for _, id := range []string{"ai-qwen-35-08b", "ai-qwen-35-2b"} {
		if e := l.SetAI(AIOptions{Model: id, Personal: true}); e != nil {
			t.Fatal(e)
		}
		start := time.Now()
		var source string
		for _, b := range w.LibraryState().Loose {
			if strings.Contains(b.Title, "M8-Proef") {
				source = b.ID
			}
		}
		if source == "" {
			t.Fatal("missing test document")
		}
		a, e := w.Ask(t.Context(), Question{Mode: "library", Language: "nl", Question: "Waar ligt de reservesleutel?", Sources: []Passage{{ID: source, Text: "De reservesleutel van de werkplaats ligt in vak Kobalt-42."}}})
		t.Log(id, a, e, time.Since(start))
		if e != nil || !strings.Contains(a, "42") {
			t.Fail()
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := w.Ask(ctx, Question{Mode: "chat", Question: "Hello"}); e == nil {
		t.Fatal("cancel")
	}
	if _, e := w.Ask(t.Context(), Question{Mode: "library", Question: "Hi", Sources: []Passage{{"invalid", "hello"}}}); e == nil {
		t.Fatal("unknown id")
	}
}

func TestAutoPreference(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	if !l.aiOptions().Automatic {
		t.Fatal("missing default")
	}
	if err := l.SetAI(AIOptions{}); err != nil {
		t.Fatal(err)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	if l.aiOptions().Automatic {
		t.Fatal("off was reset")
	}
	if l.SetAI(AIOptions{Automatic: true, Model: aiModels[0]}) == nil {
		t.Fatal("ambiguous preference")
	}
}

func TestAutomaticChoice(t *testing.T) {
	if engineID(false) == "" {
		t.Skip()
	}
	s := AIInfo{Supported: true, AIOptions: AIOptions{Automatic: true}, Memory: 8e9, Available: 8e9, Files: []AIFile{
		{Name: engineID(false), Ready: true}, {Name: aiModels[0], Ready: true, Size: 533e6}, {Name: aiModels[3], Ready: true, Size: 5680e6}, {Name: mlxModel, Ready: true, Size: 1720e6},
	}}
	check := func(want string) {
		t.Helper()
		if got := s.selectModel(); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	check(aiModels[0])
	s.Memory = 32e9
	s.Available = 20e9
	check(aiModels[3])
	s.AIOptions = AIOptions{Model: aiModels[0]}
	check(aiModels[0])
	s.Available = 1e9
	check("")
	s.Automatic = true
	s.Model = ""
	check("")
	s.Available = 2e9
	check(aiModels[0])
	s.Files[0].Ready = false
	s.Available = 20e9
	check("")
	s.Files = append(s.Files, AIFile{Name: mlxEngine, Ready: true})
	check(mlxModel)
	s.Automatic = false
	check("")
}

func TestResidentMLX(t *testing.T) {
	if os.Getenv("COD_RESIDENT") != "1" {
		t.Skip()
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	for _, id := range []string{mlxEngine, "ai-qwen-35-9b-mlx"} {
		p := aiPackages()[id]
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p.Path())), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(filepath.Dir(filepath.Join(dir, p.Path())), os.DirFS(filepath.Dir(filepath.Join("/Volumes/CarryOn", p.Path())))); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetAI(AIOptions{Automatic: true, Personal: true}); err != nil {
		t.Fatal(err)
	}
	const excerpt = "De workshop in Haarlem begint om 14:37 uur. De zaal heet Kobalt."
	if err := l.save(looseDir+"/workshop.txt", []byte(excerpt)); err != nil {
		t.Fatal(err)
	}
	var first *mlxSession
	for _, q := range []string{"Hallo", "Hoeveel is twee plus drie? Geef alleen het getal."} {
		start := time.Now()
		a, e := w.Ask(t.Context(), Question{Language: "nl", Mode: "chat", Question: q})
		if e != nil {
			t.Fatal(e)
		}
		m := l.ai.resident
		if m == nil || (first != nil && m != first) {
			t.Fatal("model not retained")
		}
		t.Log(m.cmd.Process.Pid, time.Since(start), a)
		first = m
	}
	docs := w.LibraryState().Loose
	if len(docs) != 1 {
		t.Fatal("missing fixture")
	}
	for _, tc := range []struct {
		q         string
		want      []string
		useSource bool
	}{
		{"Hoe laat begint de workshop in Haarlem?", []string{"14:37", "[1]"}, true},
		{"Hoe heet de zaal van de workshop en in welke provincie ligt Haarlem?", []string{"Kobalt", "[1]", "Noord-Holland"}, true},
		{"In welke provincie ligt Haarlem?", []string{"Noord-Holland"}, false},
	} {
		q := Question{Mode: "auto", Language: "nl", Question: tc.q}
		if tc.useSource {
			q.Sources = []Passage{{ID: docs[0].ID, Text: excerpt}}
		}
		answer, err := w.Ask(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(answer)
		for _, want := range tc.want {
			if !strings.Contains(answer, want) {
				t.Errorf("missing %s", want)
			}
		}
		if !tc.useSource && strings.Contains(answer, "[1]") {
			t.Error("invented citation")
		}
	}
	if root := os.Getenv("COD_BAVO"); root != "" {
		files, _ := filepath.Glob(filepath.Join(root, "Library", "Wikipedia", "*.zim"))
		if len(files) == 0 {
			t.Fatal("missing zim")
		}
		srv, err := reader.Start(root, files[0])
		if err != nil {
			t.Fatal(err)
		}
		defer srv.Close()
		hits, err := srv.Search(t.Context(), "haarlem grote hoog")
		if err != nil {
			t.Fatal(err)
		}
		var excerpt string
		for _, hit := range hits.Hits {
			if strings.Contains(hit.Title, "Bavokerk") && strings.Contains(hit.Snippet, "78 m") {
				excerpt = hit.Title + " — " + hit.Snippet
				break
			}
		}
		if excerpt == "" {
			t.Fatal("missing height")
		}
		if err := l.save(looseDir+"/workshop.txt", []byte(excerpt)); err != nil {
			t.Fatal(err)
		}
		docs = w.LibraryState().Loose
		if len(docs) != 1 {
			t.Fatal("missing updated fixture")
		}
		a, err := w.Ask(t.Context(), Question{Mode: "auto", Language: "nl", Question: "Hoe hoog is de grote bavo kerk in haarlem", Sources: []Passage{{ID: docs[0].ID, Text: excerpt}}})
		t.Log(a)
		if err != nil || !strings.Contains(a, "78") || !strings.Contains(a, "[1]") {
			t.Fatal("missing sourced height", err)
		}
	}
	if err := l.SetAI(AIOptions{}); err != nil || l.ai.resident != nil || first.cmd.ProcessState == nil {
		t.Fatal("model not released", err)
	}
}

func TestAnswerWriterUTF8(t *testing.T) {
	var pieces []string
	w := answerWriter{emit: func(s string) error { pieces = append(pieces, s); return nil }}
	for _, b := range []byte("Hé 👋") {
		if _, err := w.Write([]byte{b}); err != nil {
			t.Fatal(err)
		}
	}
	if len(pieces) != 4 || strings.Join(pieces, "") != "Hé 👋" || w.String() != "Hé 👋" {
		t.Fatal(pieces)
	}
}

func TestQuestionCharacterLimit(t *testing.T) {
	q := Question{Mode: "chat", Question: strings.Repeat("é", 6000)}
	if _, err := prompt(q); err != nil {
		t.Fatal(err)
	}
	q.Question += "a"
	if _, err := prompt(q); err == nil {
		t.Fatal("over limit")
	}
}

func TestStopRetainsMLX(t *testing.T) {
	src := os.Getenv("COD_STOP_MLX")
	if src == "" {
		t.Skip()
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	if err := os.CopyFS(dir+"/Software/"+mlxEngine, os.DirFS("/Volumes/CarryOn/Software/"+mlxEngine)); err != nil {
		t.Fatal(err)
	}
	model := aiPackages()[mlxModel]
	dest := filepath.Join(dir, model.Path())
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Dir(dest)+"/test-files", os.DirFS(filepath.Dir(src))); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(filepath.Dir(dest), "test-files", filepath.Base(src)), dest); err != nil {
		t.Fatal(err)
	}
	if err := l.SetAI(AIOptions{Model: mlxModel}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var pid int
	var n int
	_, err := w.AskStream(ctx, Question{Language: "nl", Mode: "chat", Question: "Schrijf een verhaal over een boot."}, func(s string) error {
		n++
		if n == 5 {
			pid = l.ai.resident.cmd.Process.Pid
			cancel()
		}
		return nil
	})
	if err != context.Canceled || n != 5 || l.ai.resident == nil {
		t.Fatal("cancel", err, n)
	}
	now := time.Now()
	a, err := w.Ask(t.Context(), Question{Language: "nl", Mode: "chat", Question: "Geef alleen het cijfer 7."})
	if err != nil || !strings.Contains(a, "7") || l.ai.resident == nil || l.ai.resident.cmd.Process.Pid != pid {
		t.Fatal(err, a)
	}
	t.Log("same PID", pid, time.Since(now), a)
}
