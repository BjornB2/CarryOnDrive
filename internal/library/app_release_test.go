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

// Use distant fixture versions so publishing the next patch does not change expectations.
func TestAppReleaseMetadata(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"tag_name":"v99.0.8","html_url":"https://invalid.example/ignored"}`, "99.0.8"},
		{`{"tag_name":"v1.0.3"}`, "1.0.3"},
		{`{"tag_name":"v1.0.2"}`, "1.0.2"},
		{`{"tag_name":"v99.0.8","draft":true}`, ""},
		{`{"tag_name":"v99.0.8","prerelease":true}`, ""},
		{`{"tag_name":"v99.0.8-rc.1"}`, ""},
		{`{"tag_name":"v099.0.8"}`, ""},
		{`{"tag_name":"99.0.8"}`, ""},
		{`{"tag_name":"v99.0.8/../../outside"}`, ""},
		{`{"tag_name":"v99999999999999999.0.4"}`, ""},
		{`{"tag_name":"v99.0.8"} garbage`, ""},
		{`{`, ""},
		{`{"tag_name":"v99.0.8","body":"` + strings.Repeat("x", appReleaseLimit) + `"}`, ""},
	} {
		got, err := decodeAppRelease(strings.NewReader(tc.body))
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Fatalf("got %q err %v want %q", got, err, tc.want)
		}
	}
	for _, v := range []string{"", "1.0.2", AppVersion, "99.0.8-rc.1", "099.0.8", "99.0.8/other"} {
		if n := appNotice(v); n.Latest != "" || n.URL != "" || n.Current != AppVersion {
			t.Fatal(n)
		}
	}
	n := appNotice("99.0.8")
	if n.Latest != "99.0.8" || n.URL != "https://github.com/BjornB2/CarryOnDrive/releases/tag/v99.0.8" {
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
			return "99.0.8", nil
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
	if n == nil || n.Checking || n.Failed || n.Latest != "99.0.8" || calls.Load() != 1 {
		t.Fatal(n, calls.Load())
	}
	if state := w.LibraryState(); state.Notifications != 1 || len(state.Queue) != 0 {
		t.Fatal("notification must not enqueue", state.Notifications)
	}
	data, err := l.read(appReleaseCache)
	if err != nil || !strings.Contains(string(data), "99.0.8") {
		t.Fatal(string(data), err)
	}
	restarted := NewKiwix(l)
	defer restarted.Close()
	restarted.network.view.State = "online"
	restarted.appReleaseFetch = func(context.Context) (string, error) { calls.Add(1); return "99.0.8", nil }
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
			w.appReleaseFetch = func(context.Context) (string, error) { calls.Add(1); return "99.0.8", nil }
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
		w.appReleaseFetch = func(context.Context) (string, error) { calls.Add(1); return "99.0.8", nil }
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
				return "99.0.8", nil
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
	for _, version := range []string{"99.0.8", "1.0.2", AppVersion, "99.0.8-rc.1", "../evil"} {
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
			if (n.Latest != "") != (version == "99.0.8") {
				t.Fatal(n)
			}
		})
	}
	l, w := appUpdateFixture(t)
	original := []byte(`{"Version":"99.0.8"}`)
	if err := l.save(appReleaseCache, original); err != nil {
		t.Fatal(err)
	}
	w.loadAppRelease()
	w.appReleaseFetch = func(context.Context) (string, error) { return "", errors.New("synthetic failure") }
	startAppCheck(w)
	w.wg.Wait()
	n := w.Snapshot().AppUpdate
	if !n.Failed || n.Latest != "99.0.8" || n.URL != appReleasePage+"99.0.8" {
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

func TestSkipAppUpdatePersistsWithoutSuppressingFutureVersion(t *testing.T) {
	l, w := appUpdateFixture(t)
	if err := l.save(appReleaseCache, []byte(`{"Version":"99.0.8"}`)); err != nil {
		t.Fatal(err)
	}
	w.loadAppRelease()
	settings, err := l.preferences()
	if err != nil {
		t.Fatal(err)
	}
	settings["unrelatedSetting"] = json.RawMessage(`{"keep":42}`)
	raw, _ := json.Marshal(settings)
	if err = l.save(settingsPath, raw); err != nil {
		t.Fatal(err)
	}
	before := l.Preferences()
	w.appReleaseFetch = func(context.Context) (string, error) { t.Error("skip performed a network request"); return "", nil }
	if err = w.SkipAppUpdate("99.0.8"); err != nil {
		t.Fatal(err)
	}
	n := w.Connection(false).AppUpdate
	if n == nil || !n.Skipped || n.Latest != "99.0.8" || n.URL != appReleasePage+"99.0.8" {
		t.Fatal("manual update metadata lost", n)
	}
	saved, err := l.preferences()
	if err != nil || string(saved["unrelatedSetting"]) != `{"keep":42}` || l.Preferences().DisableAppUpdateChecks != before.DisableAppUpdateChecks {
		t.Fatal("unrelated preferences changed", err)
	}
	pref := l.Preferences()
	pref.Language = "en"
	if err = l.SavePreferences(pref); err != nil {
		t.Fatal(err)
	}
	if l.skippedAppVersion() != "99.0.8" {
		t.Fatal("normal preferences save lost skipped version")
	}
	restarted := NewKiwix(l)
	defer restarted.Close()
	if n := restarted.appUpdateNotice(); n == nil || !n.Skipped || n.Latest != "99.0.8" {
		t.Fatal("restart lost skip", n)
	}
	restarted.state.AppUpdate = restarted.appNotice("99.0.9")
	if n := restarted.appUpdateNotice(); n.Skipped || n.Latest != "99.0.9" {
		t.Fatal("newer version suppressed", n)
	}
	if l.skippedAppVersion() != "99.0.8" {
		t.Fatal("checking a newer version rewrote preference")
	}
}

func TestSkipAppUpdateSameVersionFetchAndValidation(t *testing.T) {
	l, w := appUpdateFixture(t)
	w.state.AppUpdate = appNotice("99.0.8")
	if err := w.SkipAppUpdate("99.0.8"); err != nil {
		t.Fatal(err)
	}
	w.appReleaseFetch = func(context.Context) (string, error) { return "99.0.8", nil }
	startAppCheck(w)
	w.wg.Wait()
	if n := w.appUpdateNotice(); !n.Skipped || n.Latest != "99.0.8" {
		t.Fatal("check revived skipped notice", n)
	}
	original, err := l.read(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"", AppVersion, "1.0.2", "99.0.9", "99.0.8-rc.1", "v99.0.8", "99.0.8/other", "099.0.8"} {
		if err := w.SkipAppUpdate(version); err == nil {
			t.Fatal("invalid/not-offered skip accepted", version)
		}
	}
	after, err := l.read(settingsPath)
	if err != nil || string(after) != string(original) {
		t.Fatal("invalid skip changed settings", err)
	}
}

func TestSkipAppUpdateReadOnlyAndSettingsBoundary(t *testing.T) {
	for _, kind := range []string{"state-readonly", "writer-readonly", "settings-symlink", "closing"} {
		t.Run(kind, func(t *testing.T) {
			l, w := appUpdateFixture(t)
			w.state.AppUpdate = appNotice("99.0.8")
			original, err := l.read(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			sentinel := ""
			switch kind {
			case "state-readonly":
				w.state.Writable = false
			case "writer-readonly":
				l.state.Mode = "read"
			case "closing":
				w.closing = true
			case "settings-symlink":
				sentinel = t.TempDir() + "/settings.json"
				if err = os.WriteFile(sentinel, original, 0600); err != nil {
					t.Fatal(err)
				}
				if err = l.root.Remove(settingsPath); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(sentinel, l.state.Path+"/"+settingsPath); err != nil {
					t.Skip("symlink unavailable")
				}
			}
			if err = w.SkipAppUpdate("99.0.8"); err == nil {
				t.Fatal("unsafe skip accepted")
			}
			if w.state.AppUpdate.Skipped {
				t.Fatal("failed save hid update")
			}
			var after []byte
			if sentinel != "" {
				after, err = os.ReadFile(sentinel)
			} else {
				after, err = l.read(settingsPath)
			}
			if err != nil || string(after) != string(original) {
				t.Fatal("failed save changed settings", err)
			}
		})
	}
}

func TestSkipAppUpdatePortableRestart(t *testing.T) {
	l, w := appUpdateFixture(t)
	if err := l.save(appReleaseCache, []byte(`{"Version":"99.0.8"}`)); err != nil {
		t.Fatal(err)
	}
	w.loadAppRelease()
	if err := w.SkipAppUpdate("99.0.8"); err != nil {
		t.Fatal(err)
	}
	root := l.state.Path
	w.Close()
	l.Close()
	next := open(t, root)
	defer next.Close()
	restarted := NewKiwix(next)
	defer restarted.Close()
	if n := restarted.appUpdateNotice(); n == nil || !n.Skipped || n.Latest != "99.0.8" || n.URL == "" {
		t.Fatal("skip missing after reopening portable library", n)
	}
}

func TestSkipAppUpdateMalformedSavedPreferenceCannotSuppress(t *testing.T) {
	l, w := appUpdateFixture(t)
	w.state.AppUpdate = appNotice("99.0.8")
	for _, raw := range []string{`"v99.0.8"`, `["99.0.8"]`, `"99.0.8/other"`, `"099.0.8"`, `null`, `"99.0.9"`} {
		settings, err := l.preferences()
		if err != nil {
			t.Fatal(err)
		}
		settings[appSkippedVersionSetting] = json.RawMessage(raw)
		data, _ := json.Marshal(settings)
		if err = l.save(settingsPath, data); err != nil {
			t.Fatal(err)
		}
		if n := w.appUpdateNotice(); n.Skipped || n.Latest != "99.0.8" {
			t.Fatal("malformed/different preference suppressed offered version", raw, n)
		}
	}
}
