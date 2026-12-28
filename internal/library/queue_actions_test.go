package library

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"carryondrive/internal/wiki"
)

func requireQueue(t *testing.T, w *Kiwix, want ...wiki.Book) {
	t.Helper()
	got := w.State().Queue
	if len(got) != len(want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	for i, b := range want {
		if got[i].ID != b.ID {
			t.Fatalf("queue[%d]=%s, want %s", i, got[i].ID, b.ID)
		}
	}
}

func TestQueueActionsReorderWaitingOnly(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	head, second := editions()
	third := second
	third.ID, third.File = "v3", "wiki_2027.zim"
	w := NewKiwix(l)
	defer w.Close()
	if err := w.saveQueue([]wiki.Book{head, second, third}); err != nil {
		t.Fatal(err)
	}
	w.pauseHead()
	for _, tc := range []struct{ action, id string }{{"down", head.ID}, {"up", second.ID}, {"down", third.ID}, {"up", "unknown"}} {
		if err := w.ChangeQueue(tc.action, tc.id, ""); err == nil {
			t.Errorf("accepted %s %s", tc.action, tc.id)
		}
		requireQueue(t, w, head, second, third)
	}
	if err := w.ChangeQueue("down", second.ID, ""); err != nil {
		t.Fatal(err)
	}
	requireQueue(t, w, head, third, second)
	restarted := NewKiwix(l)
	defer restarted.Close()
	requireQueue(t, restarted, head, third, second)
	if err := restarted.ChangeQueue("up", second.ID, ""); err != nil {
		t.Fatal(err)
	}
	requireQueue(t, restarted, head, second, third)
	if job := restarted.State().Job; job.ID != head.ID || job.Status != "paused" {
		t.Fatal(job)
	}
}

func TestQueueActionsCancelRequiresFile(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	first, second := editions()
	a := wiki.Document{Book: first, Digest: strings.Repeat("a", 64)}
	b := wiki.Document{Book: second, Digest: strings.Repeat("b", 64)}
	saved := jobs + "/" + a.Digest + ".json"
	for path, d := range map[string]wiki.Document{latest: a, saved: a, jobs + "/" + b.Digest + ".json": b} {
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if err = l.save(path, raw); err != nil {
			t.Fatal(err)
		}
		if err = l.save(partial(d), []byte("ab")); err != nil {
			t.Fatal(err)
		}
	}
	w := NewKiwix(l)
	defer w.Close()
	if err := w.saveQueue([]wiki.Book{first, second}); err != nil {
		t.Fatal(err)
	}
	w.pauseHead()
	for _, confirm := range []string{"", second.File} {
		if err := w.ChangeQueue("cancel", first.ID, confirm); err == nil {
			t.Fatalf("accepted %q", confirm)
		}
		requireQueue(t, w, first, second)
		for _, path := range []string{partial(a), latest, saved} {
			if _, err := l.root.Lstat(path); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.ChangeQueue("cancel", first.ID, first.File); err != nil {
		t.Fatal(err)
	}
	requireQueue(t, w, second)
	for _, path := range []string{partial(a), latest, saved} {
		if _, err := l.root.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("%s still present: %v", path, err)
		}
	}
	restarted := NewKiwix(l)
	defer restarted.Close()
	requireQueue(t, restarted, second)
	for _, state := range []WikiState{w.State(), restarted.State()} {
		if len(state.Pending) != 1 || state.Pending[0].ID != second.ID || state.Job.ID != second.ID || state.Job.Received != 2 {
			t.Fatalf("pending %v, job %v", state.Pending, state.Job)
		}
	}
}

func TestQueueActionsContinueAfterFailure(t *testing.T) {
	l := open(t, fixture(t))
	enableTestConnection(t, l)
	defer l.Close()
	first, second := editions()
	payload := make([]byte, second.Size)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(payload) }))
	defer server.Close()
	w := NewKiwix(l)
	defer w.Close()
	if err := w.saveQueue([]wiki.Book{first, second}); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("controle van bron mislukt")
	w.verify = func(ctx context.Context, b wiki.Book) (wiki.Document, []string, error) {
		if b.ID == first.ID {
			return wiki.Document{}, nil, failure
		}
		return wiki.Document{Book: b, Digest: fmt.Sprintf("%x", sha256.Sum256(payload))}, []string{server.URL}, nil
	}
	if err := w.Start(first.ID); err != nil {
		t.Fatal(err)
	}
	w.wg.Wait()
	state := w.State()
	if len(state.Failures) != 1 || state.Failures[0].Book.ID != first.ID || !strings.Contains(state.Failures[0].Error, failure.Error()) {
		t.Fatalf("failures %v", state.Failures)
	}
	if len(state.Installed) != 1 || state.Installed[0].ID != second.ID {
		t.Fatalf("installed %v, job %v", state.Installed, state.Job)
	}
	requireQueue(t, w)
}
