package library

import (
	"carryondrive/internal/wiki"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRecoverKiwixWithoutCatalog(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	for i, id := range []string{"a", "b", "c", "d"} {
		d := wiki.Document{Book: wiki.Book{ID: id, File: "test_" + id + ".zim", Category: "wikipedia", Size: 5}, Digest: strings.Repeat(id, 64)}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		path := jobs + "/" + d.Digest + ".json"
		if i == 0 {
			path = latest
		}
		if err = l.save(path, raw); err != nil {
			t.Fatal(err)
		}
		data := []byte("ab")
		if i == 2 {
			data = []byte("too large")
		}
		if i == 3 {
			continue
		}
		if err = l.save(partial(d), data); err != nil {
			t.Fatal(err)
		}
	}
	w := NewKiwix(l)
	defer w.Close()
	s := w.State()
	if len(s.Pending) != 2 || s.Job.ID != "a" || s.Job.Received != 2 || s.Pending[1].ID != "b" || s.Pending[1].Received != 2 {
		t.Fatalf("%+v", s)
	}
}

func TestDeleteRequiresMatchingFile(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	d := wiki.Document{Book: wiki.Book{ID: "test", Category: "wikipedia", File: "test.zim", Size: 3}, Digest: strings.Repeat("a", 64)}
	data, _ := json.Marshal(d)
	for path, raw := range map[string][]byte{bookPath(d.Book): []byte("zim"), receipts + "/" + d.Digest + ".json": data} {
		if e := l.save(path, raw); e != nil {
			t.Fatal(e)
		}
	}
	w := NewKiwix(l)
	defer w.Close()
	for _, file := range []string{"", "wrong.zim", "../test.zim"} {
		if w.DeleteInstalled(d.ID, file) == nil {
			t.Fatal("missing confirmation")
		}
		if _, e := l.root.Lstat(bookPath(d.Book)); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.DeleteInstalled(d.ID, d.File); e != nil {
		t.Fatal(e)
	}
	if len(w.State().Installed) != 0 {
		t.Fatal("installation still visible")
	}
	for _, path := range []string{bookPath(d.Book), receipts + "/" + d.Digest + ".json"} {
		if _, e := l.root.Lstat(path); !os.IsNotExist(e) {
			t.Fatal(path, e)
		}
	}
}
func TestQueueCapacityAndRestart(t *testing.T) {
	l := open(t, fixture(t))
	enableTestConnection(t, l)
	defer l.Close()
	first := wiki.Book{ID: "one", Category: "wikipedia", File: "test.zim", Size: 500}
	w := NewKiwix(l)
	defer w.Close()
	if e := w.saveQueue([]wiki.Book{first}); e != nil {
		t.Fatal(e)
	}
	w = NewKiwix(l)
	defer w.Close()
	if w.state.Job.Status != "paused" || w.state.Job.ID != "one" {
		t.Fatal(w.state.Job)
	}
	second := wiki.Book{ID: "two", Category: "wikipedia", File: "second.zim", Size: l.Status().Free}
	w.state.Books = []wiki.Book{second}
	if w.Start("two") == nil {
		t.Fatal("capacity")
	}
	w.state.Books[0].Size = 100
	if e := w.Start("two"); e != nil {
		t.Fatal(e)
	}
	if w.Start("two") == nil || len(w.State().Queue) != 2 {
		t.Fatal("duplicate")
	}
	if e := w.RemoveQueued("one"); e != nil || w.State().Job.ID != "two" {
		t.Fatal(e)
	}
}

func TestIndependentLanguages(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	if e := l.SavePreferences(Preferences{Language: "nl", Preferred: []string{"eng", "fra", "nld"}}); e != nil {
		t.Fatal(e)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	p := l.Preferences()
	if p.Language != "nl" || strings.Join(p.Preferred, ",") != "eng,fra,nld" {
		t.Fatal(p)
	}
	if l.SavePreferences(Preferences{Language: "en", Preferred: []string{"eng", "eng"}}) == nil {
		t.Fatal("duplicate")
	}
	if e := l.SavePreferences(Preferences{Language: "en", Preferred: []string{}}); e != nil || len(l.Preferences().Preferred) != 0 {
		t.Fatal(e)
	}
}

func TestCountrySettings(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	p := Preferences{Language: "en", Preferred: []string{"nld"}, Countries: []string{"BE", "NL"}}
	if l.SavePreferences(p) != nil || strings.Join(l.Preferences().Countries, ",") != "BE,NL" {
		t.Fatal("country order")
	}
	for _, codes := range [][]string{{"US", "US"}, {"ZZ"}, {"nl"}} {
		p.Countries = codes
		if l.SavePreferences(p) == nil {
			t.Fatal(codes)
		}
	}
	const path = "Config/kiwix-countries.json"
	if err := l.save(path, []byte(`{"FR":["maps_en_france"]}`)); err != nil {
		t.Fatal(err)
	}
	if m, ok := l.coverage(); !ok || len(m["FR"]) != 1 || len(m["NL"]) != 1 {
		t.Fatal(m)
	}
	if err := l.save(path, []byte(`{"FR":["../file"]}`)); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.coverage(); ok {
		t.Fatal("invalid extension")
	}
}
