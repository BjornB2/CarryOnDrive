package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func legacyReleaseMigrationFixture(t *testing.T) (*Library, *Kiwix, UpdateLog, githubReleaseMetadata, Package, []byte) {
	t.Helper()
	baselines, e := releaseBaselines()
	if e != nil {
		t.Fatal(e)
	}
	var base Package
	for _, p := range baselines["ALLFATHER-BV/wadamesh"] {
		if p.Series == "wadamesh-tdeck" {
			base = p
		}
	}
	if base.ID == "" {
		t.Fatal("compiled source missing")
	}
	oldPayload := []byte("old firmware in a bounded startup-upgrade fixture")
	base.Size, base.Digest = int64(len(oldPayload)), modelStoreHash(oldPayload)
	oldSoftware := software
	software, _ = json.Marshal([]Package{base})
	t.Cleanup(func() { software = oldSoftware })
	l := open(t, fixture(t))
	t.Cleanup(l.Close)
	enableTestConnection(t, l)
	if e = l.save(base.Path(), oldPayload); e != nil {
		t.Fatal(e)
	}
	if e = l.recordPackage(base); e != nil {
		t.Fatal(e)
	}
	log := UpdateLog{Attempt: time.Now().UTC().Format(time.RFC3339Nano), Success: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), LastUpdate: "2026-12-29T12:00:00Z", Day: "2026-12-30", Used: 1024, Releases: []ReleaseNotice{{Repo: "ALLFATHER-BV/wadamesh", Version: "beta_112", Latest: "beta_116"}, {Repo: "astral-sh/python-build-standalone", Failed: true}}, History: []Event{{At: "2026-12-29T12:00:00Z", Title: "Synthetic completed download", Version: "beta_112", Module: "radio", Updated: true}}}
	raw, _ := json.Marshal(log)
	if e = l.save(logPath, raw); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	t.Cleanup(w.Close)
	w.Schedule()
	return l, w, log, releaseOfferFixture("beta_116", []byte("new synthetic firmware")), base, oldPayload
}

func TestLegacyReleaseNoticeMigrationBackfillsBeforeDailyCheckIsDue(t *testing.T) {
	l, w, old, meta, base, payload := legacyReleaseMigrationFixture(t)
	if len(l.releaseOfferPackages()) != 0 || w.state.Policy.Due(time.Now(), time.Now()) {
		t.Fatal("fixture did not reproduce recent legacy check without offer cache")
	}
	raw, _ := json.Marshal(meta)
	started, release := make(chan struct{}, 1), make(chan struct{})
	var requests, unexpected atomic.Int32
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.github.com/repos/ALLFATHER-BV/wadamesh/releases/latest" {
			unexpected.Add(1)
			return nil, errors.New("only targeted metadata allowed")
		}
		requests.Add(1)
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return setupReply(r, raw, 0), nil
	})
	w.network.probe = func(context.Context, string) error { return nil }
	// This is the normal automatic startup path, not a manual Check now call.
	w.Connection(true)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("24-hour gate suppressed legacy release migration")
	}
	if !w.Snapshot().Checking {
		t.Fatal("background metadata migration was not visible")
	}
	close(release)
	w.wg.Wait()
	view := w.LibraryState()
	if len(view.Updates) != 1 || view.Updates[0].New.Date != "beta_116" || !view.Updates[0].New.ManualOnly || len(view.Queue) != 0 || len(l.releaseOfferPackages()) != 1 {
		t.Fatal("startup did not expose a manual normal-queue update", view.Updates, view.Queue)
	}
	if requests.Load() != 1 || unexpected.Load() != 0 {
		t.Fatal("migration fetched full catalogue or software", requests.Load(), unexpected.Load())
	}
	if got, e := l.read(base.Path()); e != nil || !bytes.Equal(got, payload) {
		t.Fatal("migration changed existing firmware")
	}
	savedRaw, e := l.read(logPath)
	if e != nil {
		t.Fatal(e)
	}
	var saved UpdateLog
	if json.Unmarshal(savedRaw, &saved) != nil || saved.ReleaseOfferSchema != releaseOfferSchema || saved.Attempt != old.Attempt || saved.Success != old.Success || saved.LastUpdate != old.LastUpdate || saved.Day != old.Day || saved.Used != old.Used || len(saved.History) != 1 || saved.History[0] != old.History[0] {
		t.Fatal("migration reset daily schedule/history or failed to persist schema", saved)
	}
	if len(view.Log.Releases) != 1 || view.Log.Releases[0].Repo != "ALLFATHER-BV/wadamesh" {
		t.Fatal("stale internal Python notice remained visible")
	}
	// A second startup with the persisted schema must not bypass the daily gate.
	restarted := NewKiwix(l)
	t.Cleanup(restarted.Close)
	restarted.Schedule()
	restarted.network.probe = func(context.Context, string) error { return nil }
	restarted.Connection(true)
	restarted.wg.Wait()
	if requests.Load() != 1 {
		t.Fatal("one-time migration repeated after restart")
	}
}

func TestLegacyReleaseNoticeMigrationHonorsDisabledOfflineAndReadOnly(t *testing.T) {
	for _, mode := range []string{"disabled", "offline", "read-only"} {
		t.Run(mode, func(t *testing.T) {
			l, w, _, _, _, _ := legacyReleaseMigrationFixture(t)
			var requests atomic.Int32
			setupTransport(t, func(*http.Request) (*http.Response, error) {
				requests.Add(1)
				return nil, errors.New("network forbidden in gated fixture")
			})
			before, _ := l.read(logPath)
			switch mode {
			case "disabled":
				w.state.Policy.Days = 0
			case "offline":
				p := l.Preferences()
				p.Connection = "offline"
				if e := w.SaveSettings(p); e != nil {
					t.Fatal(e)
				}
			case "read-only":
				w.state.Writable = false
			}
			_ = w.checkUpdates(context.Background(), true)
			if requests.Load() != 0 || w.state.Log.ReleaseOfferSchema != 0 || len(l.releaseOfferPackages()) != 0 {
				t.Fatal("gated migration performed a request or completed", mode)
			}
			after, _ := l.read(logPath)
			if !bytes.Equal(before, after) {
				t.Fatal("gated migration rewrote history", mode)
			}
		})
	}
}
