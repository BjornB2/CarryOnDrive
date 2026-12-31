package library

import (
	"archive/zip"
	"bytes"
	"carryondrive/internal/wiki"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type setupZIPEntry struct {
	name string
	data []byte
	mode fs.FileMode
}

func setupZIP(t *testing.T, entries []setupZIPEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(entry.mode)
		w, e := z.CreateHeader(header)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(entry.data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func setupRuntimeFixture(t *testing.T) (*Library, Package, aiRuntimeDownload, []byte, []setupZIPEntry) {
	t.Helper()
	l := open(t, fixture(t))
	t.Cleanup(l.Close)
	target := runtime.GOOS + "-" + runtime.GOARCH
	id := aiRuntimePackageID(target)
	node, helper := runtimeFileNames(target)
	entries := []setupZIPEntry{{node, []byte("fixture node"), 0755}, {helper, []byte("fixture helper"), 0755}, {"worker.mjs", []byte("fixture worker"), 0644}, {"ollama/llama-server", []byte("fixture provider subprocess"), 0755}}
	var manifest struct {
		Version int
		Files   []aiIndexRuntimeFile
	}
	manifest.Version = 1
	var total int64
	for _, entry := range entries {
		manifest.Files = append(manifest.Files, aiIndexRuntimeFile{Path: entry.name, SHA256: modelStoreHash(entry.data), Size: int64(len(entry.data))})
		total += int64(len(entry.data))
	}
	raw, e := json.Marshal(manifest)
	if e != nil {
		t.Fatal(e)
	}
	entries = append(entries, setupZIPEntry{"runtime-manifest.json", raw, 0644})
	notice := []byte("Fixture copyright notice\n")
	entries = append(entries, setupZIPEntry{aiRuntimeNotice, notice, 0644})
	total += int64(len(raw) + len(notice))
	data := setupZIP(t, entries)
	d := aiRuntimeDownload{ID: id, Target: target, Platform: target, URL: "https://runtime.invalid/fixture.zip", SourceURL: "https://runtime.invalid/source.tar.gz", Filename: "fixture.zip", Size: int64(len(data)), SHA256: modelStoreHash(data), ManifestSHA256: modelStoreHash(raw), UnpackedSize: total, FileCount: len(entries), NoticeSize: int64(len(notice)), NoticeSHA256: modelStoreHash(notice)}
	old, had := aiRuntimePackages[id]
	published := aiRuntimeDownloads.Published
	aiRuntimeDownloads.Published = true
	aiRuntimePackages[id] = d
	t.Cleanup(func() {
		aiRuntimeDownloads.Published = published
		if had {
			aiRuntimePackages[id] = old
		} else {
			delete(aiRuntimePackages, id)
		}
	})
	return l, runtimeDownloadPackage(d), d, data, entries
}
func setupTransport(t *testing.T, fn func(*http.Request) (*http.Response, error)) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = blobTransport(fn)
	t.Cleanup(func() { http.DefaultTransport = old })
}
func setupReply(req *http.Request, data []byte, offset int) *http.Response {
	status := 200
	header := http.Header{}
	if offset > 0 {
		status = 206
		header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(data)-1, len(data)))
	}
	return &http.Response{StatusCode: status, Header: header, ContentLength: int64(len(data) - offset), Body: io.NopCloser(bytes.NewReader(data[offset:])), Request: req}
}
func TestAIRuntimeExplicitResumeActivationAndLegacyRecognition(t *testing.T) {
	l, p, d, data, _ := setupRuntimeFixture(t)
	cut := len(data) / 2
	if e := l.save(p.stage(), data[:cut]); e != nil {
		t.Fatal(e)
	}
	calls := 0
	setupTransport(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("Range") != fmt.Sprintf("bytes=%d-", cut) {
			t.Fatal("download did not resume")
		}
		return setupReply(req, data, cut), nil
	})
	if e := l.installRuntimePackage(t.Context(), p, nil, nil); e != nil {
		t.Fatal(e)
	}
	if calls != 1 || l.aiSetupStatus(p) != nil {
		t.Fatal("installed runtime unavailable", calls)
	}
	node, _ := runtimeFileNames(d.Target)
	for _, name := range []string{node, "ollama/llama-server"} {
		st, e := l.root.Lstat(p.runtimeDirectory() + "/" + name)
		if e != nil {
			t.Fatal("installed subprocess missing", name, e)
		}
		if !st.Mode().IsRegular() || st.Size() == 0 {
			t.Fatal("installed subprocess is not a nonempty regular file", name)
		}
		// Windows reports ordinary files as 0666; executable permissions are
		// not represented by POSIX mode bits there. aiSetupStatus above also
		// verifies the installed manifest and every subprocess payload hash.
		if runtime.GOOS != "windows" && st.Mode().Perm()&0100 == 0 {
			t.Fatal("subprocess executable mode missing", name)
		}
	}
	if _, e := l.root.Lstat(p.stage()); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal("verified archive not cleaned", e)
	}
	if e := l.installRuntimePackage(t.Context(), p, nil, nil); e != nil || calls != 1 {
		t.Fatal("already installed runtime redownloaded", e, calls)
	}
	if e := l.root.Remove(p.receipt()); e != nil {
		t.Fatal(e)
	}
	if e := l.root.Remove(p.runtimeDirectory() + "/" + aiRuntimeNotice); e != nil {
		t.Fatal(e)
	}
	if e := l.aiSetupStatus(p); e != nil {
		t.Fatal("pre-existing frozen runtime must not require redownload for added notices", e)
	}
	if e := l.recordPackage(p); e != nil {
		t.Fatal(e)
	}
	if e := l.aiSetupStatus(p); e == nil {
		t.Fatal("managed installation silently accepted its missing required notice")
	}
}
func TestAIRuntimeArchiveAdversarialAndCancellation(t *testing.T) {
	for _, kind := range []string{"traversal", "absolute", "backslash", "symlink", "duplicate", "case-alias", "unexpected", "corrupt-payload", "executable-text", "bomb", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			l, _, d, _, entries := setupRuntimeFixture(t)
			switch kind {
			case "traversal":
				entries[0].name = "../outside"
			case "absolute":
				entries[0].name = "/outside"
			case "backslash":
				entries[0].name = "..\\outside"
			case "symlink":
				entries[0].mode = os.ModeSymlink | 0755
			case "duplicate":
				entries[1].name = entries[0].name
			case "case-alias":
				entries[1].name = strings.ToUpper(entries[0].name)
			case "unexpected":
				entries[0].name = "extra-program"
			case "corrupt-payload":
				entries[0].data = []byte("changed bytes")
			case "executable-text":
				entries[2].mode = 0755
			case "bomb":
				d.UnpackedSize--
			}
			data := setupZIP(t, entries)
			name := "Updates/staging/fixture.zip"
			if e := l.save(name, data); e != nil {
				t.Fatal(e)
			}
			f, e := l.root.Open(name)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			ctx := t.Context()
			if kind == "cancel" {
				cancelCtx, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelCtx
			}
			if e = l.extractRuntime(ctx, f, "Updates/staging/extract-fixture", d); e == nil {
				t.Fatal("malformed or cancelled archive accepted")
			}
			if _, e = l.root.Lstat("Apps/AI/indexer-" + d.Target); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("archive unexpectedly activated", e)
			}
			if _, e = os.Lstat(filepath.Join(l.state.Path, "outside")); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("archive escaped staging")
			}
		})
	}
}
func TestAIRuntimeReceiptFailureRollsBackAndBusyPreservesTarget(t *testing.T) {
	for _, kind := range []string{"receipt-failure", "busy", "cancel", "quota", "digest"} {
		t.Run(kind, func(t *testing.T) {
			l, p, d, data, _ := setupRuntimeFixture(t)
			target := p.runtimeDirectory()
			if e := l.save(target+"/old-user-runtime", []byte("preserve me")); e != nil {
				t.Fatal(e)
			}
			calls := 0
			setupTransport(t, func(req *http.Request) (*http.Response, error) {
				calls++
				if kind == "digest" {
					bad := bytes.Repeat([]byte("x"), len(data))
					return setupReply(req, bad, 0), nil
				}
				return setupReply(req, data, 0), nil
			})
			ctx := t.Context()
			switch kind {
			case "receipt-failure":
				if e := l.save("Config/receipts/packages", []byte("blocked receipt parent")); e != nil {
					t.Fatal(e)
				}
			case "busy":
				l.indexControl.running = true
				defer func() { l.indexControl.running = false }()
			case "cancel":
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			case "quota":
				d.UnpackedSize = 1 << 62
				aiRuntimePackages[p.ID] = d
				p = runtimeDownloadPackage(d)
			}
			if e := l.installRuntimePackage(ctx, p, nil, nil); e == nil {
				t.Fatal("failure unexpectedly accepted")
			}
			raw, e := l.root.ReadFile(target + "/old-user-runtime")
			if e != nil || string(raw) != "preserve me" {
				t.Fatal("old runtime lost on failed install", e)
			}
			if _, e = l.root.Lstat(target + "/worker.mjs"); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("failed runtime became visible")
			}
			if (kind == "quota" || kind == "cancel") && calls != 0 {
				t.Fatal("early failure started network", calls)
			}
		})
	}
}
func TestAISetupDownloadGatesAndRemoval(t *testing.T) {
	l, p, _, _, _ := setupRuntimeFixture(t)
	off := false
	p.DownloadAvailable = &off
	if e := l.installRuntimePackage(t.Context(), p, nil, nil); e == nil {
		t.Fatal("unpublished runtime downloaded")
	}
	w := NewKiwix(l)
	defer w.Close()
	if _, e := l.expandDependencies([]string{p.documentID()}); e != nil { // fixture registry publication still true
		t.Fatal(e)
	}
	for _, id := range []string{p.documentID(), nomicDownloadPackage().documentID()} {
		if e := w.deleteInstalled(id, "anything"); e == nil || !strings.Contains(e.Error(), "gedeelde AI-component") {
			t.Fatal("setup removal failed open or gave opaque error", e)
		}
	}
}
func TestAISetupDependenciesDeduplicateAndRequirePublishedRuntime(t *testing.T) {
	l, _, d, _, _ := setupRuntimeFixture(t)
	id := aiRuntimePackageID("darwin-arm64")
	old, had := aiRuntimePackages[id]
	d.ID = id
	d.Target = "darwin-arm64"
	d.Platform = d.Target
	aiRuntimePackages[id] = d
	t.Cleanup(func() {
		if had {
			aiRuntimePackages[id] = old
		} else {
			delete(aiRuntimePackages, id)
		}
	})
	p := runtimeDownloadPackage(d)
	a := ollamaPackage(Package{ID: "ai-qwen-35-2b-mlx"})
	b := ollamaPackage(Package{ID: "ai-qwen-35-4b-mlx"})
	// Prepare Apple model dependencies on any host; no foreign executable is run.
	ids, e := l.expandDependencies([]string{a.documentID(), b.documentID(), p.documentID()})
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, id := range ids {
		if id == p.documentID() {
			count++
		}
	}
	if count != 1 || ids[0] != p.documentID() {
		t.Fatal("shared prerequisite not first or counted more than once", ids)
	}
	aiRuntimeDownloads.Published = false
	if _, e = l.expandDependencies([]string{a.documentID()}); e == nil {
		t.Fatal("blocked prerequisite accepted into batch")
	}
}
func TestNomicExplicitResumeCommitLastAndSharedBlobPreservation(t *testing.T) {
	l, _, pins, migrated := modelStoreFixture(t, nil)
	oldStore := indexModelStoreSource
	fresh, e := l.root.ReadFile(oldStore + "/blobs/sha256-" + pins.LegacyManifestSHA256)
	if e != nil {
		t.Fatal(e)
	}
	ds, e := indexModelStoreDescriptors(fresh, pins)
	if e != nil {
		t.Fatal(e)
	}
	blobs := map[string][]byte{}
	var size int64
	for _, d := range ds {
		data, e := l.root.ReadFile(oldStore + "/blobs/sha256-" + strings.TrimPrefix(d.Digest, "sha256:"))
		if e != nil {
			t.Fatal(e)
		}
		blobs[d.Digest] = data
		size += d.Size
	}
	if e = l.root.RemoveAll(oldStore); e != nil {
		t.Fatal(e)
	}
	sentinel := oldStore + "/blobs/shared-qwen-user-file"
	if e = l.save(sentinel, []byte("shared data stays")); e != nil {
		t.Fatal(e)
	}
	first := ds[0]
	partial := oldStore + "/blobs/sha256-" + strings.TrimPrefix(first.Digest, "sha256:") + ".partial"
	if e = l.save(partial, blobs[first.Digest][:3]); e != nil {
		t.Fatal(e)
	}
	calls := 0
	client := &http.Client{Transport: blobTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		digest := strings.TrimPrefix(req.URL.Path, "/blobs/")
		data := blobs[digest]
		if data == nil {
			t.Fatal("mutable manifest or unexpected blob requested", req.URL)
		}
		offset := 0
		if digest == first.Digest {
			offset = 3
			if req.Header.Get("Range") != "bytes=3-" {
				t.Fatal("model did not resume")
			}
		}
		if _, e := l.root.Lstat(oldStore + "/" + indexModelStoreManifest); !errors.Is(e, fs.ErrNotExist) {
			t.Fatal("manifest committed before blobs verified")
		}
		return setupReply(req, data, offset), nil
	})}
	p := Package{ID: aiNomicPackageID, Kind: "software", Version: "fixture", Digest: pins.LegacyManifestSHA256, Size: size}
	if e = l.installNomicWithManifest(t.Context(), p, fresh, pins, "https://fixture.invalid/", client, nil, nil); e != nil {
		t.Fatal(e)
	}
	raw, e := l.root.ReadFile(oldStore + "/" + indexModelStoreManifest)
	if e != nil || !bytes.Equal(raw, fresh) || calls != len(ds) {
		t.Fatal("new store not committed", e, calls)
	}
	if data, e := l.root.ReadFile(sentinel); e != nil || string(data) != "shared data stays" {
		t.Fatal("shared model modified", e)
	}
	// Preserve the accepted migrated manifest too, repairing only its missing
	// original-manifest blob from the embedded immutable metadata.
	if e = l.save(oldStore+"/"+indexModelStoreManifest, migrated); e != nil {
		t.Fatal(e)
	}
	noNetwork := &http.Client{Transport: blobTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("existing model redownloaded")
		return nil, fs.ErrPermission
	})}
	if e = l.installNomicWithManifest(t.Context(), p, fresh, pins, "https://fixture.invalid/", noNetwork, nil, nil); e != nil {
		t.Fatal(e)
	}
	raw, e = l.root.ReadFile(oldStore + "/" + indexModelStoreManifest)
	if e != nil || !bytes.Equal(raw, migrated) {
		t.Fatal("valid legacy manifest was rewritten", e)
	}
}
func TestNomicRejectsBadManifestCorruptionAndLinkedStage(t *testing.T) {
	for _, kind := range []string{"manifest", "corruption", "cancel", "hardlink"} {
		t.Run(kind, func(t *testing.T) {
			l, _, pins, _ := modelStoreFixture(t, nil)
			fresh, e := l.root.ReadFile(indexModelStoreSource + "/blobs/sha256-" + pins.LegacyManifestSHA256)
			if e != nil {
				t.Fatal(e)
			}
			ds, _ := indexModelStoreDescriptors(fresh, pins)
			if e = l.root.RemoveAll(indexModelStoreSource); e != nil {
				t.Fatal(e)
			}
			ctx := t.Context()
			if kind == "manifest" {
				fresh = append(fresh, ' ')
			}
			if kind == "cancel" {
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			}
			if kind == "hardlink" {
				name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(ds[0].Digest, "sha256:") + ".partial"
				if e = l.safe(name, true); e != nil {
					t.Fatal(e)
				}
				if e = l.save("Personal/sentinel", []byte("unchanged")); e != nil {
					t.Fatal(e)
				}
				if e = os.Link(filepath.Join(l.state.Path, "Personal/sentinel"), filepath.Join(l.state.Path, filepath.FromSlash(name))); e != nil {
					t.Skip("hardlinks unavailable")
				}
			}
			client := &http.Client{Transport: blobTransport(func(req *http.Request) (*http.Response, error) {
				return setupReply(req, bytes.Repeat([]byte("x"), int(ds[0].Size)), 0), nil
			})}
			p := Package{ID: aiNomicPackageID, Kind: "software", Version: "fixture", Digest: pins.LegacyManifestSHA256}
			if e = l.installNomicWithManifest(ctx, p, fresh, pins, "https://fixture.invalid/", client, nil, nil); e == nil {
				t.Fatal("corrupt or cancelled model accepted")
			}
			if _, e = l.root.Lstat(indexModelStoreSource + "/" + indexModelStoreManifest); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("failed model marked installed")
			}
			if kind == "hardlink" {
				if raw, e := l.root.ReadFile("Personal/sentinel"); e != nil || string(raw) != "unchanged" {
					t.Fatal("linked original overwritten")
				}
			}
		})
	}
}

func TestAISetupQueuedStateAndEnglishTitles(t *testing.T) {
	l, p, _, _, _ := setupRuntimeFixture(t)
	w := NewKiwix(l)
	defer w.Close()
	nomic := nomicDownloadPackage()
	queue := []wiki.Book{(PackageState{Package: p}).entry("en")}
	for _, id := range []string{e5HostRuntimeID(), aiE5ModelPackageID, aiWindowsPrerequisiteID} {
		ep, _ := aiSetupPackage(id)
		queue = append(queue, (PackageState{Package: ep}).entry("en"))
	}
	if e := w.saveQueue(queue); e != nil {
		t.Fatal(e)
	}
	status := w.AIIndexStatus()
	if !status.HardwareSupported || status.Supported || status.RuntimeReady || status.ModelReady || !status.SetupRequired {
		t.Fatal("empty installation claimed readiness", status)
	}
	if len(status.SetupPackages) != 4 {
		t.Fatal(status.SetupPackages)
	}
	for _, p := range status.SetupPackages {
		if !p.Queued {
			t.Fatal("queued setup file reported downloadable again", p)
		}
	}
	if title := aiPackageTitle(nomic, "en"); title != "Nomic Embed Text v1.5" {
		t.Fatal("English setup title remained Dutch")
	}
	info := w.AIInfo()
	if !info.HardwareSupported || !info.Supported {
		t.Fatal("missing runtime hid host setup choices")
	}
	for _, p := range info.SetupPackages {
		if !p.Queued {
			t.Fatal("AIInfo setup lost queue state")
		}
	}
}
func TestNomicConfirmedCancelDeletesOnlyItsPartials(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	p := nomicDownloadPackage()
	ds, e := indexModelStoreDescriptors(aiNomicManifest, defaultIndexModelStorePins())
	if e != nil {
		t.Fatal(e)
	}
	var partials []string
	for _, d := range ds {
		name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(d.Digest, "sha256:") + ".partial"
		if e = l.save(name, []byte("x")); e != nil {
			t.Fatal(e)
		}
		partials = append(partials, name)
	}
	if e = l.save(p.stage(), []byte(nomicDownloadIntent)); e != nil {
		t.Fatal(e)
	}
	const sentinel = indexModelStoreSource + "/blobs/sha256-shared-qwen"
	if e = l.save(sentinel, []byte("verified user model remains")); e != nil {
		t.Fatal(e)
	}
	b := (PackageState{Package: p}).entry("en")
	if e = w.saveQueue([]wiki.Book{b}); e != nil {
		t.Fatal(e)
	}
	w.pauseHead()
	for _, name := range partials {
		if _, e = l.root.Lstat(name); e != nil {
			t.Fatal("ordinary pause deleted resume state", e)
		}
	}
	if e = w.ChangeQueue("cancel", b.ID, b.File); e != nil {
		t.Fatal(e)
	}
	for _, name := range append(partials, p.stage()) {
		if _, e = l.root.Lstat(name); !errors.Is(e, fs.ErrNotExist) {
			t.Fatal("explicit cancellation left partial download", name, e)
		}
	}
	if data, e := l.root.ReadFile(sentinel); e != nil || string(data) != "verified user model remains" {
		t.Fatal("shared verified model was removed", e)
	}
	if l.nomicPending() {
		t.Fatal("cancelled Nomic kept a pending-download marker")
	}
}
func TestNomicSharedBlobAloneDoesNotCreatePhantomPending(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	ds, _ := indexModelStoreDescriptors(aiNomicManifest, defaultIndexModelStorePins())
	// A shared provider blob can exist independently of selecting Nomic. It must
	// reduce additional storage, not imply an interrupted Nomic download.
	name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(ds[0].Digest, "sha256:") + ".partial"
	if e := l.save(name, []byte("x")); e != nil {
		t.Fatal(e)
	}
	for _, pending := range w.LibraryState().Pending {
		if pending.ID == nomicDownloadPackage().documentID() {
			t.Fatal("shared model state invented a pending user download")
		}
	}
}

func TestPortableAppleModelStoredSeparatelyFromHostRuntimeReadiness(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	id := "ai-qwen-35-2b-mlx"
	old := pinnedModels[id]
	t.Cleanup(func() { pinnedModels[id] = old })
	data := []byte("synthetic model only")
	m := pinnedModel{raw: []byte("synthetic immutable provider manifest"), tag: "2b-mlx", size: int64(len(data)), blobs: []ollamaBlob{{Digest: "sha256:" + modelStoreHash(data), Size: int64(len(data))}}}
	pinnedModels[id] = m
	if e := l.save(ollamaManifestPath(id), m.raw); e != nil {
		t.Fatal(e)
	}
	if e := l.save(m.blobs[0].path(), data); e != nil {
		t.Fatal(e)
	}
	info := w.AIInfo()
	found := false
	for _, p := range info.Packages {
		if p.Name == id {
			found = true
			if !p.Ready || p.Requires != aiRuntimePackageID("darwin-arm64") {
				t.Fatal("downloaded portable model hidden or stripped dependency", p)
			}
		}
	}
	if !found {
		t.Fatal("portable model missing from choices")
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		for _, f := range info.Files {
			if f.Name == id && f.Ready {
				t.Fatal("model without runtime marked executable")
			}
		}
		if info.RuntimeReady || !info.ModelReady || !info.SetupRequired {
			t.Fatal("model bytes and execution readiness conflated", info)
		}
	}
}
