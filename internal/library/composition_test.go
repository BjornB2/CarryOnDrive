package library

import (
	"carryondrive/internal/wiki"
	"testing"
)

func TestCompositionAndBatch(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	enableTestConnection(t, l)
	c, e := l.Composition()
	if e != nil || c.Level != "standard" {
		t.Fatal(c, e)
	}
	c.Manual["kiwix/wiki"] = Override{true, "mini"}
	c.Profiles = []string{"Maker", "Education"}
	for _, codes := range [][]string{{}, {"eng", "eng"}, {"../bad"}} {
		c.Languages = codes
		if l.SaveComposition(c) == nil {
			t.Fatal("invalid languages", codes)
		}
	}
	c.Languages = []string{"nld", "fra"}
	if e = l.SaveComposition(c); e != nil {
		t.Fatal(e)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	c, e = l.Composition()
	if e != nil || c.Manual["kiwix/wiki"].Variant != "mini" || len(c.Profiles) != 2 || len(c.Languages) != 2 || c.Languages[1] != "fra" {
		t.Fatal(c, e)
	}
	for _, bad := range []map[string]string{{"Complete": "extended"}, {"Maker": "bad"}, {"nope": "compact"}} {
		c.Levels = bad
		if l.SaveComposition(c) == nil {
			t.Fatal("invalid override", bad)
		}
	}
	c.Levels = map[string]string{"Maker": "extended", "Education": "compact"}
	if err := l.SaveComposition(c); err != nil {
		t.Fatal(err)
	}
	restored, err := l.Composition()
	if err != nil || restored.Level != "standard" || restored.Levels["Education"] != "compact" || restored.Levels["Maker"] != "extended" {
		t.Fatal(restored, err)
	}
	c.Level = "invalid"
	if l.SaveComposition(c) == nil {
		t.Fatal("invalid level")
	}
	w := NewKiwix(l)
	defer w.Close()
	a, b := editions()
	large := b
	large.ID = "huge"
	large.Size = l.Status().Total + 1 // Free space may grow between the two probes.
	w.state.Books = []wiki.Book{a, b, large}
	for _, id := range []string{"unknown", "huge"} {
		if w.StartBatch([]string{a.ID, id}) == nil {
			t.Fatal("accepted", id)
		}
		requireQueue(t, w)
	}
	if e = w.saveQueue([]wiki.Book{a}); e != nil {
		t.Fatal(e)
	}
	w.pauseHead()
	if e = w.StartBatch([]string{a.ID, b.ID, b.ID}); e != nil {
		t.Fatal(e)
	}
	requireQueue(t, w, a, b)
	if w.state.Job.Status != "paused" {
		t.Fatal("resumed paused task")
	}
}

func TestMixedQueue(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	enableTestConnection(t, l)
	w := NewKiwix(l)
	a, b := editions()
	w.state.Books = []wiki.Book{a, b}
	doc := (PackageState{Package: testNote(t, l)}).entry("nl")
	var e error
	if e = w.saveQueue([]wiki.Book{a}); e != nil {
		t.Fatal(e)
	}
	w.pauseHead()
	if w.StartBatch([]string{doc.ID, "document:invalid"}) == nil {
		t.Fatal("invalid source accepted")
	}
	requireQueue(t, w, a)
	if e = w.StartBatch([]string{doc.ID, b.ID, doc.ID}); e != nil {
		t.Fatal(e)
	}
	q := w.State().Queue
	if len(q) != 3 || q[1].ID != doc.ID || q[2].ID != b.ID {
		t.Fatal(q)
	}
	q[1].SourceURL = "https://invalid.invalid/"
	if e = w.saveQueue(q); e != nil {
		t.Fatal(e)
	}
	w.Close()
	l.Close()
	l = open(t, dir)
	defer l.Close()
	w = NewKiwix(l)
	defer w.Close()
	q = w.State().Queue
	if len(q) != 3 || q[1].SourceURL != "" || q[1].ID != doc.ID {
		t.Fatal(q)
	}
	if e = w.RemoveQueued(a.ID); e != nil {
		t.Fatal(e)
	}
	if e = w.RemoveQueued(b.ID); e != nil {
		t.Fatal(e)
	}
	if e = w.Start(doc.ID); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	view := w.LibraryState()
	if len(view.Installed) != 1 || view.Installed[0].ID != doc.ID || len(view.Failures) > 0 {
		t.Fatal(view.Installed, view.Failures)
	}
	if e = w.StartBatch([]string{doc.ID}); e != nil {
		t.Fatal(e)
	}
	requireQueue(t, w)
}

func TestTransferSelectionOnly(t *testing.T) {
	a, b := open(t, fixture(t)), open(t, fixture(t))
	defer a.Close()
	defer b.Close()
	plan, _ := a.Composition()
	plan.Profiles = []string{"Starter"}
	plan.Languages = []string{"nld", "eng"}
	plan.Levels = map[string]string{"Starter": "compact"}
	if e := a.SaveComposition(plan); e != nil {
		t.Fatal(e)
	}
	data, e := a.read(compositionPath)
	if e != nil || b.save(compositionPath, data) != nil {
		t.Fatal("transfer")
	}
	got, e := b.Composition()
	if e != nil || len(got.Profiles) != 1 || got.Profiles[0] != "Starter" || got.Levels["Starter"] != "compact" || len(got.Languages) != 2 {
		t.Fatal(got, e)
	}
}
