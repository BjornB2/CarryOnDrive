package library

import (
	"carryondrive/internal/wiki"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestConnectionPrivacy(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	if w.Connection(true).State != "unset" || w.network.probing {
		t.Fatal("existing drive opted in")
	}
	p := l.Preferences()
	p.Connection = "auto"
	if err := w.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	probe, cancel, err := w.onlineContext(context.Background(), "Kiwix")
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	p.Connection = "offline"
	if err = w.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	select {
	case <-probe.Done():
	case <-time.After(time.Second):
		t.Fatal("still connected")
	}
	restarted := NewKiwix(l)
	defer restarted.Close()
	if restarted.Connection(true).State != "manual" || restarted.network.probing {
		t.Fatal("offline preference lost")
	}
	b, _ := editions()
	restarted.state.Books = []wiki.Book{b}
	for _, e := range []error{restarted.Refresh(context.Background()), restarted.InstallReader(context.Background()), restarted.Start(b.ID), restarted.StartBatch([]string{b.ID}), restarted.UpdateAll()} {
		if !errors.Is(e, errOffline) {
			t.Fatalf("offline gate: %v", e)
		}
	}
}
func TestProbeClassification(t *testing.T) {
	for _, s := range []string{"Kiwix", "OpenStax"} {
		res := httptest.NewRecorder()
		res.WriteString("<html>sign in</html>")
		if validateProbe(s, res.Result()) == nil {
			t.Fatal("portal")
		}
	}
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	w := NewKiwix(l)
	defer w.Close()
	for _, test := range []struct {
		a, b  error
		state string
	}{{nil, nil, "online"}, {context.DeadlineExceeded, nil, "limited"}, {errors.New("bad feed"), context.DeadlineExceeded, "limited"}, {context.DeadlineExceeded, context.DeadlineExceeded, "offline"}} {
		w.network.probe = func(_ context.Context, s string) error {
			if s == "Kiwix" {
				return test.a
			}
			return test.b
		}
		w.network.last = time.Time{}
		w.Connection(true)
		w.wg.Wait()
		if w.network.view.State != test.state {
			t.Fatal(w.network.view)
		}
	}
}
func TestResumeConfirmedOnly(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	w := NewKiwix(l)
	defer w.Close()
	b, _ := editions()
	w.state.Books = []wiki.Book{b}
	payload := []byte(strings.Repeat("x", int(b.Size)))
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { rw.Write(payload) }))
	defer server.Close()
	calls := 0
	w.verify = func(ctx context.Context, b wiki.Book) (wiki.Document, []string, error) {
		calls++
		if calls == 1 {
			return wiki.Document{}, nil, context.DeadlineExceeded
		}
		return wiki.Document{Book: b, Digest: fmt.Sprintf("%x", sha256.Sum256(payload))}, []string{server.URL}, nil
	}
	if e := w.Start(b.ID); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if w.State().Job.Status != "paused" {
		t.Fatal(w.State().Job)
	}
	w.network.probe = func(context.Context, string) error { return context.DeadlineExceeded }
	w.Connection(true)
	w.wg.Wait()
	if calls != 1 || w.network.view.State != "offline" {
		t.Fatal(calls)
	}
	w.network.probe = func(context.Context, string) error { return nil }
	w.network.retry = time.Now().Add(-time.Second)
	w.Connection(false)
	w.wg.Wait()
	if calls != 2 || len(w.State().Installed) != 1 {
		t.Fatal(w.State().Job)
	}
	_, other := editions()
	if e := w.saveQueue([]wiki.Book{other}); e != nil {
		t.Fatal(e)
	}
	w.pauseHead()
	w.network.waiting = other.ID
	w.Pause()
	w.network.last = time.Time{}
	w.Connection(true)
	w.wg.Wait()
	if calls != 2 || w.State().Job.Status != "paused" {
		t.Fatal("manual pause lost")
	}
}
func TestNoResumeOnReplacedDrive(t *testing.T) {
	for _, probe := range []string{"identity-mismatch", "live-root-rename"} {
		t.Run(probe, func(t *testing.T) {
			dir := fixture(t)
			l := open(t, dir)
			defer l.Close()
			enableTestConnection(t, l)
			w := NewKiwix(l)
			defer w.Close()
			b, _ := editions()
			w.state.Queue = []wiki.Book{b}
			w.pauseHead()
			w.network.waiting = b.ID
			w.network.attempt = 1
			if probe == "live-root-rename" {
				renameOpenTestRoot(t, dir, t.TempDir()+"/moved")
			} else {
				restore := replaceTestLibraryIdentity(t, l)
				defer restore()
			}
			w.afterCheck()
			if w.stop != nil || w.network.waiting != "" {
				t.Fatal("wrong drive")
			}
		})
	}
}
func TestLiveConnection(t *testing.T) {
	if os.Getenv("COD_CHECK") != "1" {
		t.Skip()
	}
	for _, s := range []string{"Kiwix", "OpenStax"} {
		if e := probeSource(context.Background(), s); e != nil {
			t.Error(s, e)
		}
	}
}

func enableTestConnection(t *testing.T, l *Library) {
	t.Helper()
	p := l.Preferences()
	p.Connection = "auto"
	p.DisableAppUpdateChecks = true // unrelated network fixtures remain offline/deterministic
	if e := l.SavePreferences(p); e != nil {
		t.Fatal(e)
	}
}

// Exercise an actual partial file, not just a failed metadata request.
func TestConnectionRangeRecovery(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	w := NewKiwix(l)
	defer w.Close()
	b, _ := editions()
	w.state.Books = []wiki.Book{b}
	payload := []byte(strings.Repeat("a", int(b.Size)))
	started := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "" {
			rw.Header().Set("Content-Length", "100")
			rw.Write(payload[:40])
			rw.(http.Flusher).Flush()
			started <- struct{}{}
			<-r.Context().Done()
			return
		}
		if r.Header.Get("Range") != "bytes=40-" {
			t.Error("wrong resume offset")
			rw.WriteHeader(400)
			return
		}
		rw.Header().Set("Content-Range", "bytes 40-99/100")
		rw.WriteHeader(206)
		rw.Write(payload[40:])
	}))
	defer server.Close()
	defer w.Pause()
	w.verify = func(context.Context, wiki.Book) (wiki.Document, []string, error) {
		return wiki.Document{Book: b, Digest: fmt.Sprintf("%x", sha256.Sum256(payload))}, []string{server.URL}, nil
	}
	w.network.probe = func(context.Context, string) error { return context.DeadlineExceeded }
	if e := w.Start(b.ID); e != nil {
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("transfer did not start")
	}
	for i := 0; i < 200 && w.State().Job.Received != 40; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	w.Connection(true)
	w.wg.Wait()
	if w.State().Job.Received != 40 || w.State().Job.Status != "paused" {
		t.Fatal(w.State().Job)
	}
	w.network.probe = func(context.Context, string) error { return nil }
	for i := 0; i < 2 && len(w.State().Installed) == 0; i++ {
		w.network.retry = time.Now().Add(-time.Second)
		w.Connection(false)
		w.wg.Wait()
	}
	if len(w.State().Installed) != 1 {
		t.Fatal(w.State().Job)
	}
}
func TestLimitedQueue(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	w := NewKiwix(l)
	defer w.Close()
	b, _ := editions()
	note := testNote(t, l)
	w.state.Queue = []wiki.Book{b, (PackageState{Package: note}).entry("nl")}
	w.pauseHead()
	w.network.waiting = b.ID
	w.network.probe = func(_ context.Context, s string) error {
		if s == "Kiwix" {
			return context.DeadlineExceeded
		}
		return nil
	}
	w.Connection(true)
	w.wg.Wait()
	requireQueue(t, w, b)
	if w.State().Job.Status != "paused" || len(w.LibraryState().Installed) != 1 {
		t.Fatal(w.State().Job)
	}
}
