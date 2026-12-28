package library

import (
	"carryondrive/internal/wiki"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestCancelWhileChecking(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "6")
		w.Write([]byte("abc"))
		w.(http.Flusher).Flush()
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()
	p := Package{Kind: "software", ID: "test-next", Category: "software", Publisher: "Test", URL: server.URL + "/next.bin", Digest: fmt.Sprintf("%x", sha256.Sum256([]byte("abcdef"))), Size: 6}
	l.definitions.Store(&Definitions{Packages: []Package{p}})
	w := NewKiwix(l)
	defer w.Close()
	first, _ := editions()
	next := (PackageState{Package: p}).entry("nl")
	w.state.Queue = []wiki.Book{first, next}
	w.state.Job = Job{ID: first.ID, Status: "verifying", Checked: 42}
	a := w.beginNext(t.Context(), first.ID)
	if a == nil {
		t.Fatal("no prefetch")
	}
	defer a.stop()
	select {
	case <-started:
	case <-time.After(time.Second * 3):
		t.Fatal("no parallel transfer")
	}
	if _, err := l.root.Lstat(p.Path()); !os.IsNotExist(err) {
		t.Fatal("activated before verification")
	}
	done := make(chan error, 1)
	go func() { done <- w.ChangeQueue("cancel", next.ID, next.File) }()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel blocked")
	}
	requireQueue(t, w, first)
	if j := w.State().Job; j.Checked != 42 || j.NextID != "" || j.Status != "verifying" {
		t.Fatal(j)
	}
	if _, err := l.root.Lstat(p.stage()); !os.IsNotExist(err) {
		t.Fatal("partial left behind")
	}
}
