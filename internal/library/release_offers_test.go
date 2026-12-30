package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
)

func releaseOfferFixture(tag string, payload []byte) githubReleaseMetadata {
	return githubReleaseMetadata{Tag: tag, Assets: []githubReleaseAsset{{Name: "wadamesh-tdeck.bin", State: "uploaded", Size: int64(len(payload)), Digest: "sha256:" + modelStoreHash(payload), URL: "https://github.com/ALLFATHER-BV/wadamesh/releases/download/" + tag + "/wadamesh-tdeck.bin"}}}
}
func releaseOfferOne(t *testing.T, meta githubReleaseMetadata) Package {
	t.Helper()
	_, offers, e := validatedReleaseOffers("ALLFATHER-BV/wadamesh", meta)
	if e != nil || len(offers) != 1 {
		t.Fatalf("offer fixture rejected: %d %v", len(offers), e)
	}
	return offers[0]
}

func TestReleaseOfferUsesExactCompiledAssetAndImmutablePath(t *testing.T) {
	p := releaseOfferOne(t, releaseOfferFixture("beta_116", []byte("synthetic firmware")))
	base, ok := validatedReleaseOfferBase(p)
	if !ok || base.Series != "wadamesh-tdeck" || base.Version != "beta_112" || p.Version != "beta_116" || !p.ManualOnly || p.Platform != base.Platform || p.Purpose != base.Purpose || p.Path() == base.Path() || p.receipt() == base.receipt() {
		t.Fatal("identity/platform/path not retained", p)
	}
	if !strings.HasSuffix(p.ID, "-"+p.Digest) || len(p.ID) > 180 || len(filepath.Base(p.receipt())) > 250 {
		t.Fatal("release identity lost complete digest or exceeded a portable filename component")
	}
	if offerVersion("FreeCAD/FreeCAD", "1."+strings.Repeat("1", 63)) != "" {
		t.Fatal("oversized release tag accepted")
	}
	changed := p
	changed.Platform = "wrong-platform"
	if _, ok = validatedReleaseOfferBase(changed); ok {
		t.Fatal("accepted foreign platform")
	}
	for _, change := range []func(*githubReleaseMetadata){
		func(m *githubReleaseMetadata) { m.Assets[0].Digest = "" },
		func(m *githubReleaseMetadata) { m.Assets[0].Digest = "sha512:" + strings.Repeat("a", 64) },
		func(m *githubReleaseMetadata) { m.Assets[0].URL = "https://evil.invalid/wadamesh-tdeck.bin" },
		func(m *githubReleaseMetadata) {
			m.Assets[0].URL = strings.Replace(m.Assets[0].URL, "/wadamesh/", "/other/", 1)
		},
		func(m *githubReleaseMetadata) { m.Assets[0].URL += "?download=1" },
		func(m *githubReleaseMetadata) { m.Assets[0].Name = "other-board.bin" },
		func(m *githubReleaseMetadata) { m.Assets[0].State = "new" },
		func(m *githubReleaseMetadata) { m.Assets[0].Size = 0 },
		func(m *githubReleaseMetadata) { m.Assets[0].Size = 65 << 20 },
	} {
		meta := releaseOfferFixture("beta_116", []byte("synthetic firmware"))
		change(&meta)
		if _, offers, _ := validatedReleaseOffers("ALLFATHER-BV/wadamesh", meta); len(offers) != 0 {
			t.Fatal("unverified asset became downloadable", meta)
		}
	}
	for _, meta := range []githubReleaseMetadata{{Tag: "../../outside"}, {Tag: "beta_116", Draft: true}, {Tag: "beta_116", Prerelease: true}} {
		if _, _, e := validatedReleaseOffers("ALLFATHER-BV/wadamesh", meta); e == nil {
			t.Fatal("invalid release accepted")
		}
	}
	meta := releaseOfferFixture("beta_116", []byte("synthetic firmware"))
	meta.Assets = append(meta.Assets, meta.Assets[0])
	if _, _, e := validatedReleaseOffers("ALLFATHER-BV/wadamesh", meta); e == nil {
		t.Fatal("ambiguous duplicate asset accepted")
	}
}

func TestReleaseOfferStandaloneTemplatesExcludeManagedSeeds(t *testing.T) {
	baselines, e := releaseBaselines()
	if e != nil {
		t.Fatal(e)
	}
	if len(baselines["astral-sh/python-build-standalone"]) != 0 || len(baselines["ggml-org/llama.cpp"]) != 0 {
		t.Fatal("managed seed exposed as standalone software")
	}
	for repo, version := range map[string]string{"pbatard/rufus": "4.17", "FreeCAD/FreeCAD": "26.4", "brave/brave-browser": "1.101.69"} {
		for _, base := range baselines[repo] {
			name := releaseAssetName(base, repo, version)
			if name == "" {
				t.Fatal("reviewed filename template unavailable", repo, base.ID)
			}
			meta := githubReleaseMetadata{Tag: "v" + version, Assets: []githubReleaseAsset{{Name: name, State: "uploaded", Digest: "sha256:" + strings.Repeat("a", 64), Size: 100, URL: "https://github.com/" + repo + "/releases/download/v" + version + "/" + name}}}
			_, offers, e := validatedReleaseOffers(repo, meta)
			if e != nil || len(offers) != 1 || offers[0].Platform != base.Platform || offers[0].Series != base.Series {
				t.Fatalf("standalone filename/platform changed %s/%s: %v", repo, base.ID, e)
			}
		}
	}
	for _, base := range baselines["bambulab/BambuStudio"] {
		if releaseAssetName(base, "bambulab/BambuStudio", "02.09.03.00") != "" {
			t.Fatal("guessed an unreviewed timestamped asset filename")
		}
	}
}

func TestReleaseOfferRejectsOverlongReceiptIdentity(t *testing.T) {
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
		t.Fatal("fixture baseline missing")
	}
	base.Series = "wadamesh-" + strings.Repeat("x", 130)
	old := software
	software, _ = json.Marshal([]Package{base})
	defer func() { software = old }()
	if _, offers, e := validatedReleaseOffers("ALLFATHER-BV/wadamesh", releaseOfferFixture("beta_116", []byte("firmware"))); e == nil || len(offers) != 0 {
		t.Fatal("overlong portable receipt identity accepted")
	}
}

func TestReleaseOfferLatePlatformAssetsBackfillWithSameTag(t *testing.T) {
	baselines, e := releaseBaselines()
	if e != nil {
		t.Fatal(e)
	}
	var windows, mac Package
	for _, p := range baselines["brave/brave-browser"] {
		if p.Series == "brave-windows-x64" {
			windows = p
		}
		if p.Series == "brave-macos-universal" {
			mac = p
		}
	}
	if windows.ID == "" || mac.ID == "" {
		t.Fatal("compiled standalone platform baselines missing")
	}
	oldPayload := []byte("old Windows installer fixture")
	windows.Size, windows.Digest = int64(len(oldPayload)), modelStoreHash(oldPayload)
	oldSoftware := software
	software, _ = json.Marshal([]Package{windows, mac})
	defer func() { software = oldSoftware }()
	asset := func(base Package, payload string) githubReleaseAsset {
		name := releaseAssetName(base, "brave/brave-browser", "1.101.69")
		return githubReleaseAsset{Name: name, State: "uploaded", Size: int64(len(payload)), Digest: "sha256:" + modelStoreHash([]byte(payload)), URL: "https://github.com/brave/brave-browser/releases/download/v1.101.69/" + name}
	}
	winAsset, macAsset := asset(windows, "new Windows fixture"), asset(mac, "new Mac fixture")
	meta := githubReleaseMetadata{Tag: "v1.101.69", Assets: []githubReleaseAsset{winAsset}}
	l := open(t, fixture(t))
	defer l.Close()
	if e = l.acceptReleaseOffers("brave/brave-browser", meta); e != nil {
		t.Fatal(e)
	}
	first := l.releaseOfferPackages()[0]
	if e = l.save(windows.Path(), oldPayload); e != nil {
		t.Fatal(e)
	}
	if e = l.recordPackage(windows); e != nil {
		t.Fatal(e)
	}
	// The catalogue already knows this tag from its Windows asset. A later
	// check must still ingest the newly published Mac asset under that tag.
	meta.Assets = append(meta.Assets, macAsset)
	raw, _ := json.Marshal(meta)
	var requests atomic.Int32
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.github.com/repos/brave/brave-browser/releases/latest" {
			return nil, errors.New("unexpected external request")
		}
		requests.Add(1)
		return setupReply(r, raw, 0), nil
	})
	w := NewKiwix(l)
	defer w.Close()
	if notices := w.releases(context.Background()); len(notices) != 0 || requests.Load() != 1 {
		t.Fatal("equal known release tag skipped backfill or produced a duplicate advisory", notices, requests.Load())
	}
	if len(l.releaseOfferPackages()) != 2 {
		t.Fatal("late Mac asset not added")
	}
	if _, ok := l.document(first.documentID()); !ok {
		t.Fatal("backfill invalidated existing Windows choice")
	}
	before, _ := l.readReleaseOffers()
	meta.Assets[0].Digest = "sha256:" + strings.Repeat("b", 64)
	if e = l.acceptReleaseOffers("brave/brave-browser", meta); e == nil {
		t.Fatal("changed existing asset accepted during backfill")
	}
	after, _ := l.readReleaseOffers()
	if !bytes.Equal(before, after) {
		t.Fatal("failed backfill mutated accepted cache")
	}
	l.releaseOffers.Store(nil)
	l.loadReleaseOffers()
	if len(l.releaseOfferPackages()) != 2 {
		t.Fatal("restart lost an append-only platform asset")
	}
}

func TestReleaseOfferCachePreservesOldChoicesAndRejectsMutation(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	first := releaseOfferFixture("beta_116", []byte("first synthetic firmware"))
	if e := l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", first); e != nil {
		t.Fatal(e)
	}
	p := releaseOfferOne(t, first)
	before, e := l.readReleaseOffers()
	if e != nil {
		t.Fatal(e)
	}
	if e = l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", releaseOfferFixture("beta_116", []byte("changed existing tag"))); e == nil {
		t.Fatal("accepted replacement of an existing immutable offer")
	}
	after, _ := l.readReleaseOffers()
	if !bytes.Equal(before, after) {
		t.Fatal("failed update changed accepted cache")
	}
	if e = l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", releaseOfferFixture("beta_117", []byte("next synthetic firmware"))); e != nil {
		t.Fatal(e)
	}
	if _, ok := l.document(p.documentID()); !ok {
		t.Fatal("new release invalidated queued old ID")
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	if _, ok := l.document(p.documentID()); !ok || len(l.releaseOfferPackages()) != 2 {
		t.Fatal("offline restart lost immutable offers")
	}
	copy := l.releaseOfferPackages()
	copy[0].URL = "https://invalid.example/"
	if strings.Contains(l.releaseOfferPackages()[0].URL, "invalid.example") {
		t.Fatal("getter leaked mutable catalogue backing slice")
	}
	raw, _ := l.readReleaseOffers()
	raw = bytes.Replace(raw, []byte("https://github.com/ALLFATHER-BV/wadamesh/releases/download/beta_116/"), []byte("https://invalid.example/"), 1)
	if _, e = parseReleaseOffers(raw); e == nil {
		t.Fatal("tampered cached origin trusted")
	}
	if e = l.save(releaseOffersPath, []byte(`{"Version":1,"Releases":`)); e != nil {
		t.Fatal(e)
	}
	l.releaseOffers.Store(nil)
	if e = l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", releaseOfferFixture("beta_118", []byte("later"))); e == nil {
		t.Fatal("corrupt prior cache overwritten")
	}
	raw, e = l.readReleaseOffers()
	if e != nil || string(raw) != `{"Version":1,"Releases":` {
		t.Fatal("corrupt cache was not preserved")
	}
}

func TestReleaseOffersNormalQueueResumeAfterOfflineRestart(t *testing.T) {
	payload := bytes.Repeat([]byte("synthetic firmware only\n"), 4096)
	meta := releaseOfferFixture("beta_116", payload)
	p := releaseOfferOne(t, meta)
	dir := fixture(t)
	l := open(t, dir)
	enableTestConnection(t, l)
	if e := l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", meta); e != nil {
		t.Fatal(e)
	}
	base, _ := validatedReleaseOfferBase(p)
	oldBytes := []byte("immutable previous firmware fixture")
	if e := l.save(base.Path(), oldBytes); e != nil {
		t.Fatal(e)
	}
	const cut = 271
	if e := l.save(p.stage(), payload[:cut]); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	if e := w.saveQueue([]wiki.Book{(PackageState{Package: p}).entry("en")}); e != nil {
		t.Fatal(e)
	}
	w.Close()
	l.Close()
	l = open(t, dir)
	defer l.Close()
	w = NewKiwix(l)
	defer w.Close()
	if state := w.State(); len(state.Queue) != 1 || state.Job.Status != "paused" || state.Job.Received != cut {
		t.Fatal("restart discarded queued offer/stage", state.Job)
	}
	var requests, ranges atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Range") == fmt.Sprintf("bytes=%d-", cut) {
			ranges.Add(1)
		}
		http.ServeContent(rw, r, "firmware.bin", time.Unix(1, 0), bytes.NewReader(payload))
	}))
	defer server.Close()
	local, _ := url.Parse(server.URL)
	transport := http.DefaultTransport
	http.DefaultTransport = blobTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != p.URL {
			return nil, errors.New("external requests disabled in fixture")
		}
		copy := r.Clone(r.Context())
		copy.URL = local
		copy.Host = local.Host
		return transport.RoundTrip(copy)
	})
	defer func() { http.DefaultTransport = transport }()
	if e := w.Start(p.documentID()); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if state := w.State(); state.Job.Status != "done" || len(state.Queue) != 0 || len(state.Failures) != 0 {
		t.Fatal("normal queue did not complete", state.Job)
	}
	if requests.Load() != 1 || ranges.Load() != 1 {
		t.Fatal("resume did not use range", requests.Load(), ranges.Load())
	}
	f, e := l.verified(p)
	if e != nil {
		t.Fatal(e)
	}
	f.Close()
	if _, e = l.root.Lstat(p.receipt()); e != nil {
		t.Fatal("receipt missing", e)
	}
	if got, e := l.read(base.Path()); e != nil || !bytes.Equal(got, oldBytes) {
		t.Fatal("previous firmware overwritten")
	}
	if _, e = l.root.Lstat(p.stage()); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal("completed stage retained")
	}
}

func TestReleaseOffersAreManualAndPythonNoticesAreFilteredWithoutHistoryRewrite(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	p := releaseOfferOne(t, releaseOfferFixture("beta_116", []byte("firmware")))
	w.state.Policy = transfer.Policy{Days: 1, Modes: [4]string{"auto", "auto", "auto", "auto"}}
	w.autoQueue([]Update{{New: (PackageState{Package: p}).entry("en")}}, time.Now())
	if len(w.state.Queue) != 0 {
		t.Fatal("upstream offer was automatically downloaded")
	}
	w.state.Log.Releases = []ReleaseNotice{{Repo: "astral-sh/python-build-standalone", Failed: true}, {Repo: "ALLFATHER-BV/wadamesh", Version: "beta_112", Latest: "beta_116"}}
	raw, _ := json.Marshal(w.state.Log)
	if e := l.save(logPath, raw); e != nil {
		t.Fatal(e)
	}
	view := w.LibraryState()
	if len(view.Log.Releases) != 1 || view.Log.Releases[0].Repo != "ALLFATHER-BV/wadamesh" || len(w.state.Log.Releases) != 2 {
		t.Fatal("obsolete internal Python notice shown or history mutated")
	}
	after, e := l.read(logPath)
	if e != nil || !bytes.Equal(raw, after) {
		t.Fatal("filter rewrote history")
	}
}

// Opt-in: real official metadata and one small firmware download, always in a
// temporary empty library. It does not flash, execute or modify user material.
func TestReleaseOfferOfficialWadaDownload(t *testing.T) {
	metadata := os.Getenv("COD_RELEASE_OFFER_LIVE")
	if metadata == "" {
		t.Skip("requires explicitly prepared official metadata")
	}
	raw, e := os.ReadFile(metadata)
	if e != nil || len(raw) > releaseOffersLimit {
		t.Fatal("metadata unavailable", e)
	}
	var meta githubReleaseMetadata
	if json.Unmarshal(raw, &meta) != nil {
		t.Fatal("invalid metadata")
	}
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	if e = l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", meta); e != nil {
		t.Fatal(e)
	}
	var p Package
	for _, offer := range l.releaseOfferPackages() {
		if offer.Series == "wadamesh-tdeck" {
			p = offer
			break
		}
	}
	if p.ID == "" || p.Size > 8<<20 {
		t.Fatal("small exact firmware offer missing")
	}
	w := NewKiwix(l)
	defer w.Close()
	timer := time.AfterFunc(90*time.Second, w.Pause)
	defer timer.Stop()
	start := time.Now()
	if e = w.Start(p.documentID()); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if w.State().Job.Status != "done" {
		t.Fatal(w.State().Job)
	}
	f, e := l.verified(p)
	if e != nil {
		t.Fatal(e)
	}
	f.Close()
	report := map[string]any{"status": "PASS", "actualOfficialHTTP": true, "normalQueue": true, "repo": "ALLFATHER-BV/wadamesh", "version": p.Version, "url": p.URL, "bytes": p.Size, "sha256": p.Digest, "seconds": time.Since(start).Seconds(), "executedOrFlashed": false, "userDataModified": false}
	if target := os.Getenv("COD_RELEASE_OFFER_REPORT"); target != "" {
		data, _ := json.MarshalIndent(report, "", "  ")
		if e = os.WriteFile(filepath.Clean(target), append(data, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("PASS real official %s %d-byte firmware through the normal queue", p.Version, p.Size)
}
