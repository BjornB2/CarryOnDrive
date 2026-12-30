package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"carryondrive/internal/wiki"
)

type firmwareBatchFixture struct {
	dir      string
	l        *Library
	w        *Kiwix
	offers   []Package
	payloads map[string][]byte
	old      map[string][]byte
}

func TestFirmwareUpdateBatchChecksCombinedSpaceBeforeQueueMutation(t *testing.T) {
	f := newFirmwareBatchFixture(t, 32<<20)
	existing, _ := editions()
	existing.Size = f.l.Status().Free - workspace - (64 << 20)
	if existing.Size <= 0 {
		t.Fatal("fixture needs at least 64 MiB free")
	}
	if e := f.w.saveQueue([]wiki.Book{existing}); e != nil {
		t.Fatal(e)
	}
	f.w.pauseHead()
	budget := f.w.available() - workspace
	if budget < 32<<20 || budget >= 96<<20 {
		t.Fatalf("unexpected fixture budget: %d", budget)
	}
	before, _ := f.l.read(queuePath)
	job := f.w.State().Job
	var requests atomic.Int32
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		return nil, errors.New("capacity check must not download")
	})
	if e := f.w.StartBatch(f.ids()); e == nil {
		t.Fatal("combined firmware size exceeded budget but batch was accepted")
	}
	after, _ := f.l.read(queuePath)
	if !bytes.Equal(before, after) || !slices.Equal(firmwareBatchQueueIDs(f.w), []string{existing.ID}) || f.w.State().Job != job {
		t.Fatal("failed capacity check partly mutated existing paused queue")
	}
	if requests.Load() != 0 {
		t.Fatal("failed preflight started a transfer")
	}
	for _, p := range f.offers {
		for _, name := range []string{p.stage(), p.receipt()} {
			if _, e := f.l.root.Lstat(name); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("failed preflight created new data", name, e)
			}
		}
	}
	f.checkOld(t, f.l)
}

func TestFirmwareUpdateBatchPauseCancelAndResumeAfterOfflineRestart(t *testing.T) {
	f := newFirmwareBatchFixture(t, 0)
	ids := f.ids()
	head := f.offers[0]
	const cut = 4096
	var requests, ranges atomic.Int32
	var stalled atomic.Bool
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, ok := f.payloads[path.Base(r.URL.Path)]
		if !ok {
			http.NotFound(rw, r)
			return
		}
		if path.Base(r.URL.Path) == path.Base(head.URL) && stalled.CompareAndSwap(false, true) {
			rw.Header().Set("Content-Length", fmt.Sprint(len(body)))
			rw.Write(body[:cut])
			rw.(http.Flusher).Flush()
			close(started)
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
			return
		}
		if path.Base(r.URL.Path) == path.Base(head.URL) && r.Header.Get("Range") == fmt.Sprintf("bytes=%d-", cut) {
			ranges.Add(1)
		}
		http.ServeContent(rw, r, "firmware.bin", time.Unix(1, 0), bytes.NewReader(body))
	}))
	defer server.Close()
	local, _ := url.Parse(server.URL)
	transport := http.DefaultTransport
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		accepted := false
		for _, p := range f.offers {
			if r.URL.String() == p.URL {
				accepted = true
				break
			}
		}
		if !accepted {
			return nil, errors.New("external requests disabled in fixture")
		}
		q := r.Clone(r.Context())
		u := *local
		u.Path = "/" + path.Base(r.URL.Path)
		q.URL = &u
		q.Host = local.Host
		return transport.RoundTrip(q)
	})
	if e := f.w.StartBatch(ids); e != nil {
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("batch did not start its head")
	}
	deadline := time.Now().Add(5 * time.Second)
	for f.l.received(head) != cut && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if f.l.received(head) != cut {
		t.Fatal("head did not retain partial transfer")
	}
	f.w.Pause()
	f.w.wg.Wait()
	if f.w.State().Job.Status != "paused" || !slices.Equal(firmwareBatchQueueIDs(f.w), ids) {
		t.Fatal("pause discarded pending members")
	}
	waiting := f.offers[1]
	if e := f.l.save(waiting.stage(), f.payloads[path.Base(waiting.URL)][:17]); e != nil {
		t.Fatal(e)
	}
	if e := f.w.ChangeQueue("cancel", waiting.documentID(), ""); e == nil {
		t.Fatal("cancel accepted without matching file confirmation")
	}
	if f.l.received(waiting) != 17 {
		t.Fatal("rejected cancellation changed staged data")
	}
	if e := f.w.ChangeQueue("cancel", waiting.documentID(), waiting.Path()); e != nil {
		t.Fatal(e)
	}
	if _, e := f.l.root.Lstat(waiting.stage()); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal("canceled member stage retained", e)
	}
	if f.l.received(head) != cut {
		t.Fatal("canceling waiting member changed head stage")
	}
	if e := f.w.StartBatch(ids); e != nil {
		t.Fatal(e)
	}
	want := []string{ids[0], ids[2], ids[1]}
	if !slices.Equal(firmwareBatchQueueIDs(f.w), want) || f.w.State().Job.Status != "paused" {
		t.Fatal("retry duplicated/resumed paused members")
	}
	preferences := f.l.Preferences()
	preferences.Connection = "offline"
	if e := f.w.SaveSettings(preferences); e != nil {
		t.Fatal(e)
	}
	f.w.Close()
	f.l.Close()
	l := open(t, f.dir)
	t.Cleanup(l.Close)
	w := NewKiwix(l)
	t.Cleanup(w.Close)
	if !slices.Equal(firmwareBatchQueueIDs(w), want) || w.State().Job.Received != cut {
		t.Fatal("restart lost partial/group queue")
	}
	before := requests.Load()
	if e := w.Start(ids[0]); e != nil {
		t.Fatal(e)
	}
	if requests.Load() != before || w.State().Job.Status != "paused" {
		t.Fatal("offline restart attempted network or resumed")
	}
	preferences = l.Preferences()
	preferences.Connection = "auto"
	if e := w.SaveSettings(preferences); e != nil {
		t.Fatal(e)
	}
	if e := w.Start(ids[0]); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if len(w.State().Queue) != 0 || len(w.State().Failures) != 0 {
		t.Fatal("group update did not finish normally", w.State().Job)
	}
	if ranges.Load() != 1 {
		t.Fatal("head did not resume its partial range", ranges.Load())
	}
	for _, p := range f.offers {
		file, e := l.verified(p)
		if e != nil {
			t.Fatal(e)
		}
		file.Close()
		if _, e = l.root.Lstat(p.receipt()); e != nil {
			t.Fatal("new receipt missing", e)
		}
		if _, e = l.root.Lstat(p.stage()); !errors.Is(e, fs.ErrNotExist) {
			t.Fatal("completed stage retained", e)
		}
	}
	f.checkOld(t, l)
	if len(w.LibraryState().Updates) != 0 {
		t.Fatal("completed firmware still offered as pending update")
	}
}

func newFirmwareBatchFixture(t *testing.T, advertisedSize int64) firmwareBatchFixture {
	t.Helper()
	baselines, e := releaseBaselines()
	if e != nil {
		t.Fatal(e)
	}
	wanted := map[string]bool{"wadamesh-attaky": true, "wadamesh-tdeck": true, "wadamesh-tdeck-merged": true}
	var selected []Package
	for _, base := range baselines["ALLFATHER-BV/wadamesh"] {
		if wanted[base.Series] {
			selected = append(selected, base)
		}
	}
	if len(selected) != 3 {
		t.Fatal("three compiled firmware blueprints missing")
	}
	payloads, old := map[string][]byte{}, map[string][]byte{}
	meta := githubReleaseMetadata{Tag: "beta_116"}
	for i := range selected {
		base := &selected[i]
		oldPayload := []byte("old synthetic firmware: " + base.Series)
		base.Size, base.Digest = int64(len(oldPayload)), modelStoreHash(oldPayload)
		old[base.Path()] = oldPayload
		body := bytes.Repeat([]byte("new synthetic firmware: "+base.Series+"\n"), 4096)
		name := path.Base(base.URL)
		payloads[name] = body
		size := int64(len(body))
		if advertisedSize > 0 {
			size = advertisedSize
		}
		meta.Assets = append(meta.Assets, githubReleaseAsset{Name: name, State: "uploaded", Size: size, Digest: "sha256:" + modelStoreHash(body), URL: "https://github.com/ALLFATHER-BV/wadamesh/releases/download/beta_116/" + name})
	}
	original := software
	software, _ = json.Marshal(selected)
	t.Cleanup(func() { software = original })
	dir := fixture(t)
	l := open(t, dir)
	t.Cleanup(l.Close)
	enableTestConnection(t, l)
	for _, base := range selected {
		if e = l.save(base.Path(), old[base.Path()]); e != nil {
			t.Fatal(e)
		}
		if e = l.recordPackage(base); e != nil {
			t.Fatal(e)
		}
		raw, e := l.read(base.receipt())
		if e != nil {
			t.Fatal(e)
		}
		old[base.receipt()] = raw
	}
	if e = l.acceptReleaseOffers("ALLFATHER-BV/wadamesh", meta); e != nil {
		t.Fatal(e)
	}
	offers := l.releaseOfferPackages()
	if len(offers) != 3 {
		t.Fatal("group update did not include all firmware variants")
	}
	w := NewKiwix(l)
	t.Cleanup(w.Close)
	updates := w.LibraryState().Updates
	if len(updates) != 3 {
		t.Fatalf("installed old firmware did not expose three normal update members: %d", len(updates))
	}
	for _, u := range updates {
		if !u.New.ManualOnly || u.Old.Date != "beta_112" || u.New.Date != "beta_116" {
			t.Fatal("wrong package update pair", u)
		}
	}
	return firmwareBatchFixture{dir: dir, l: l, w: w, offers: offers, payloads: payloads, old: old}
}

func (f firmwareBatchFixture) ids() []string {
	ids := make([]string, 0, len(f.offers))
	for _, p := range f.offers {
		ids = append(ids, p.documentID())
	}
	return ids
}

func (f firmwareBatchFixture) checkOld(t *testing.T, l *Library) {
	t.Helper()
	for name, want := range f.old {
		got, e := l.read(name)
		if e != nil || !bytes.Equal(got, want) {
			t.Fatalf("batch changed old firmware/receipt %s: %v", name, e)
		}
	}
}

func firmwareBatchQueueIDs(w *Kiwix) []string {
	ids := []string{}
	for _, b := range w.State().Queue {
		ids = append(ids, b.ID)
	}
	return ids
}

func TestFirmwareUpdateBatchAppendsAllMembersOnceAndPreservesPausedQueue(t *testing.T) {
	f := newFirmwareBatchFixture(t, 0)
	existing, _ := editions()
	if e := f.w.saveQueue([]wiki.Book{existing}); e != nil {
		t.Fatal(e)
	}
	f.w.pauseHead()
	before := f.w.State().Job
	ids := f.ids()
	request := []string{ids[1], ids[0], ids[1], ids[2]}
	if e := f.w.StartBatch(request); e != nil {
		t.Fatal(e)
	}
	want := []string{existing.ID, ids[1], ids[0], ids[2]}
	if !slices.Equal(firmwareBatchQueueIDs(f.w), want) || f.w.State().Job != before {
		t.Fatal("batch lost order, duplicated a member or resumed a paused head")
	}
	if e := f.w.StartBatch(request); e != nil || !slices.Equal(firmwareBatchQueueIDs(f.w), want) {
		t.Fatal("second package click duplicated pending firmware", e)
	}
	preferences := f.l.Preferences()
	preferences.Connection = "offline"
	if e := f.w.SaveSettings(preferences); e != nil {
		t.Fatal(e)
	}
	f.w.Close()
	f.l.Close()
	l := open(t, f.dir)
	t.Cleanup(l.Close)
	w := NewKiwix(l)
	t.Cleanup(w.Close)
	if !slices.Equal(firmwareBatchQueueIDs(w), want) || w.State().Job.Status != "paused" || w.State().Job.ID != existing.ID {
		t.Fatal("offline restart lost the combined paused queue")
	}
	if w.Connection(false).State != "manual" {
		t.Fatal("offline preference was lost")
	}
	f.checkOld(t, l)
}
