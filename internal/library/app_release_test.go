package library

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAppReleaseMetadata(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"tag_name":"v1.0.5","html_url":"https://invalid.example/ignored"}`, "1.0.5"},
		{`{"tag_name":"v1.0.3"}`, "1.0.3"},
		{`{"tag_name":"v1.0.2"}`, "1.0.2"},
		{`{"tag_name":"v1.0.5","draft":true}`, ""},
		{`{"tag_name":"v1.0.5","prerelease":true}`, ""},
		{`{"tag_name":"v1.0.5-rc.1"}`, ""},
		{`{"tag_name":"v01.0.5"}`, ""},
		{`{"tag_name":"1.0.5"}`, ""},
		{`{"tag_name":"v1.0.5/../../outside"}`, ""},
		{`{"tag_name":"v99999999999999999.0.4"}`, ""},
		{`{"tag_name":"v1.0.5"} garbage`, ""},
		{`{`, ""},
		{`{"tag_name":"v1.0.5","body":"` + strings.Repeat("x", appReleaseLimit) + `"}`, ""},
	} {
		got, err := decodeAppRelease(strings.NewReader(tc.body))
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Fatalf("got %q err %v want %q", got, err, tc.want)
		}
	}
	for _, v := range []string{"", "1.0.2", AppVersion, "1.0.5-rc.1", "01.0.5", "1.0.5/other"} {
		if n := appNotice(v); n.Latest != "" || n.URL != "" || n.Current != AppVersion {
			t.Fatal(n)
		}
	}
	n := appNotice("1.0.5")
	if n.Latest != "1.0.5" || n.URL != "https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.5" {
		t.Fatal(n)
	}
}

func appUpdateFixture(t *testing.T) (*Library, *Kiwix) {
	t.Helper()
	l := open(t, fixture(t))
	p := l.Preferences()
	p.Connection = "auto"
	if err := l.SavePreferences(p); err != nil {
		t.Fatal(err)
	}
	w := NewKiwix(l)
	w.network.view.State = "online"
	w.network.last = time.Now()
	t.Cleanup(func() { w.Close(); l.Close() })
	return l, w
}
func startAppCheck(w *Kiwix) { w.mu.Lock(); w.startAppUpdateCheck(); w.mu.Unlock() }

func TestAppUpdateOncePerLaunchAndNonblocking(t *testing.T) {
	l, w := appUpdateFixture(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	w.appReleaseFetch = func(ctx context.Context) (string, error) {
		calls.Add(1)
		close(entered)
		select {
		case <-release:
			return "1.0.5", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	started := time.Now()
	startAppCheck(w)
	if time.Since(started) > time.Second {
		t.Fatal("startup blocked on check")
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("check missing")
	}
	for range 4 {
		startAppCheck(w)
	}
	n := w.Connection(false).AppUpdate
	if n == nil || !n.Checking {
		t.Fatal(n)
	}
	close(release)
	w.wg.Wait()
	n = w.Connection(false).AppUpdate
	if n == nil || n.Checking || n.Failed || n.Latest != "1.0.5" || calls.Load() != 1 {
		t.Fatal(n, calls.Load())
	}
	if state := w.LibraryState(); state.Notifications != 1 || len(state.Queue) != 0 {
		t.Fatal("notification must not enqueue", state.Notifications)
	}
	data, err := l.read(appReleaseCache)
	if err != nil || !strings.Contains(string(data), "1.0.5") {
		t.Fatal(string(data), err)
	}
	restarted := NewKiwix(l)
	defer restarted.Close()
	restarted.network.view.State = "online"
	restarted.appReleaseFetch = func(context.Context) (string, error) { calls.Add(1); return "1.0.5", nil }
	startAppCheck(restarted)
	restarted.wg.Wait()
	if calls.Load() != 2 {
		t.Fatal("daily catalog cadence suppressed launch check")
	}
}

func TestAppUpdateConnectionAndOptOutGates(t *testing.T) {
	for _, state := range []string{"unset", "manual", "checking", "offline"} {
		t.Run(state, func(t *testing.T) {
			_, w := appUpdateFixture(t)
			w.network.view.State = state
			var calls atomic.Int32
			w.appReleaseFetch = func(context.Context) (string, error) { calls.Add(1); return "1.0.5", nil }
			startAppCheck(w)
			w.wg.Wait()
			if calls.Load() != 0 || w.appUpdateStarted {
				t.Fatal("network check outside online preference", state)
			}
		})
	}
	t.Run("disabled", func(t *testing.T) {
		l, w := appUpdateFixture(t)
		p := l.Preferences()
		p.DisableAppUpdateChecks = true
		if err := l.SavePreferences(p); err != nil {
			t.Fatal(err)
		}
		var calls atomic.Int32
		w.appReleaseFetch = func(context.Context) (string, error) { calls.Add(1); return "1.0.5", nil }
		startAppCheck(w)
		w.wg.Wait()
		if calls.Load() != 0 || w.appUpdateStarted {
			t.Fatal("opt out ignored")
		}
		p.DisableAppUpdateChecks = false
		if err := w.SaveSettings(p); err != nil {
			t.Fatal(err)
		}
		w.wg.Wait()
		if calls.Load() != 1 {
			t.Fatal("enable while online not checked")
		}
	})
	t.Run("readonly", func(t *testing.T) {
		_, w := appUpdateFixture(t)
		w.state.Writable = false
		w.appReleaseFetch = func(context.Context) (string, error) { t.Error("read only check"); return "", nil }
		startAppCheck(w)
		if w.appUpdateStarted {
			t.Fatal("read only started")
		}
	})
	t.Run("closing", func(t *testing.T) {
		_, w := appUpdateFixture(t)
		w.closing = true
		w.appReleaseFetch = func(context.Context) (string, error) { t.Error("closing check"); return "", nil }
		startAppCheck(w)
		if w.appUpdateStarted {
			t.Fatal("closing started")
		}
	})
}

func TestAppUpdateCancellationDoesNotCache(t *testing.T) {
	for _, choice := range []string{"optout", "offline", "close"} {
		t.Run(choice, func(t *testing.T) {
			l, w := appUpdateFixture(t)
			entered := make(chan struct{})
			cancelled := make(chan struct{})
			w.appReleaseFetch = func(ctx context.Context) (string, error) {
				close(entered)
				<-ctx.Done()
				close(cancelled)
				return "1.0.5", nil
			}
			startAppCheck(w)
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("not started")
			}
			p := l.Preferences()
			switch choice {
			case "optout":
				p.DisableAppUpdateChecks = true
				if err := w.SaveSettings(p); err != nil {
					t.Fatal(err)
				}
			case "offline":
				p.Connection = "offline"
				if err := w.SaveSettings(p); err != nil {
					t.Fatal(err)
				}
			case "close":
				w.Close()
			}
			select {
			case <-cancelled:
			case <-time.After(time.Second):
				t.Fatal("request not cancelled")
			}
			w.wg.Wait()
			if n := w.Snapshot().AppUpdate; n.Checking || n.Latest != "" {
				t.Fatal(n)
			}
			if _, err := l.read(appReleaseCache); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("cancelled response cached", err)
			}
		})
	}
}

func TestAppUpdateCacheValidationAndFailure(t *testing.T) {
	for _, version := range []string{"1.0.5", "1.0.2", AppVersion, "1.0.5-rc.1", "../evil"} {
		t.Run(version, func(t *testing.T) {
			l := open(t, fixture(t))
			defer l.Close()
			data, _ := json.Marshal(struct{ Version string }{version})
			if err := l.save(appReleaseCache, data); err != nil {
				t.Fatal(err)
			}
			w := NewKiwix(l)
			defer w.Close()
			n := w.Snapshot().AppUpdate
			if (n.Latest != "") != (version == "1.0.5") {
				t.Fatal(n)
			}
		})
	}
	l, w := appUpdateFixture(t)
	original := []byte(`{"Version":"1.0.5"}`)
	if err := l.save(appReleaseCache, original); err != nil {
		t.Fatal(err)
	}
	w.loadAppRelease()
	w.appReleaseFetch = func(context.Context) (string, error) { return "", errors.New("synthetic failure") }
	startAppCheck(w)
	w.wg.Wait()
	n := w.Snapshot().AppUpdate
	if !n.Failed || n.Latest != "1.0.5" || n.URL != appReleasePage+"1.0.5" {
		t.Fatal(n)
	}
	data, err := l.read(appReleaseCache)
	if err != nil || string(data) != string(original) {
		t.Fatal("failure replaced cache")
	}
}

func TestAppUpdatePreferencePreservesSettings(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	p := l.Preferences()
	if p.DisableAppUpdateChecks {
		t.Fatal("old installs should default to enabled")
	}
	raw, err := l.preferences()
	if err != nil {
		t.Fatal(err)
	}
	raw["customPreserved"] = json.RawMessage(`{"value":42}`)
	data, _ := json.Marshal(raw)
	if err = l.save(settingsPath, data); err != nil {
		t.Fatal(err)
	}
	p.DisableAppUpdateChecks = true
	if err = l.SavePreferences(p); err != nil {
		t.Fatal(err)
	}
	if !l.Preferences().DisableAppUpdateChecks {
		t.Fatal("optout lost")
	}
	path := l.state.Path
	l.Close()
	reopened := open(t, path)
	defer reopened.Close()
	if !reopened.Preferences().DisableAppUpdateChecks {
		t.Fatal("optout lost after restart")
	}
	raw, err = reopened.preferences()
	if err != nil || string(raw["customPreserved"]) != `{"value":42}` {
		t.Fatal("unrelated preference changed", err, string(raw["customPreserved"]))
	}
	if _, err = reopened.read(appReleaseCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preferences must not check remotely")
	}
}
