package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"carryondrive/internal/library"
	"carryondrive/internal/wiki"
)

type radioFixtureTransport func(*http.Request) (*http.Response, error)

func (f radioFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRadioReleaseOffersInstallQueuedGenerationNotNewerTarget(t *testing.T) {
	dir := t.TempDir()
	if e := os.Mkdir(filepath.Join(dir, "Launchers"), 0700); e != nil {
		t.Fatal(e)
	}
	seed, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	seed.Close()
	p := radioOffersFixture(t, dir)
	_, _, known, _, e := radioOverlayBlueprint()
	if e != nil {
		t.Fatal(e)
	}
	board := ""
	for _, target := range known {
		if target.Platform == "esp32" {
			board = target.Board
			break
		}
	}
	if board == "" {
		t.Fatal("known esp32 blueprint missing")
	}
	payloads := map[string][]byte{}
	mk := func(name, tag, url string, body []byte) asset {
		payloads[url] = body
		return asset{Name: name, Tag: tag, URL: url, Size: int64(len(body)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(body))}
	}
	zipBytes := func(files map[string][]byte) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for n, data := range files {
			w, e := z.Create(n)
			if e != nil {
				t.Fatal(e)
			}
			w.Write(data)
		}
		z.Close()
		return b.Bytes()
	}
	var tarBytes bytes.Buffer
	tw := tar.NewWriter(&tarBytes)
	tw.WriteHeader(&tar.Header{Name: "index.html", Size: 6, Mode: 0600})
	tw.Write([]byte("client"))
	tw.Close()
	base := firmwarePack{Revision: "111111111111", Versions: map[string][]string{"firmware": {"v2.7.26.abcdef1"}}, Store: "https://example.invalid/store"}
	base.Client = mk("pinned client", "client", "https://github.com/meshtastic/web/releases/download/client/client.tar", tarBytes.Bytes())
	base.Android = mk("pinned APK", "apk", "https://github.com/meshtastic/Meshtastic-Android/releases/download/apk/app.apk", []byte("synthetic APK"))
	base.Web = []asset{mk("index.html", "web", "https://raw.githubusercontent.com/meshtastic/web-flasher/pin/index.html", []byte("<html>synthetic pinned flasher</html>"))}
	base.Files = []asset{mk("", "v2.7.26.abcdef1", "https://github.com/meshtastic/firmware/releases/download/v2.7.26.abcdef1/firmware-esp32-2.7.26.abcdef1.zip", zipBytes(map[string][]byte{"firmware-" + board + "-2.7.26.abcdef1.bin": []byte("old firmware")}))}
	base.Bytes = base.Client.Size + base.Android.Size + base.Web[0].Size + base.Files[0].Size
	p.defs[0] = base
	g := p.rememberRadio(0, base, false)
	p.latest[0] = g
	p.setLive(0, g)
	oldFiles := map[string][]byte{}
	for _, a := range append([]asset{base.Client, base.Android}, base.Files...) {
		oldFiles[a.name()] = payloads[a.URL]
	}
	oldFiles[webPath(0)] = zipBytes(map[string][]byte{"revision": []byte(base.Revision), "index.html": payloads[base.Web[0].URL]})
	for name, body := range oldFiles {
		target := filepath.Join(g.dir, name)
		if e := os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(target, body, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if got := p.RadioReleaseSources(); len(got) != 1 || got[radioRepo(0)] != "v2.7.26.abcdef1" {
		t.Fatal("installed generation directory not discovered", got)
	}
	// This test seeds a small trusted recipe; production seeds are exclusively
	// compiled/current/previous signed manifests, tested separately above.
	for _, tag := range []string{"v2.8.0.abcdef1", "v2.9.0.abcdef1"} {
		var m radioReleaseMetadata
		json.Unmarshal(radioMetadataFixture(t, 0, p.defs[0], "firmware", tag), &m)
		body := zipBytes(map[string][]byte{"firmware-" + board + "-" + strings.TrimPrefix(tag, "v") + ".bin": []byte("synthetic " + tag)})
		m.Assets[0].Size = int64(len(body))
		m.Assets[0].Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(body))
		payloads[m.Assets[0].URL] = body
		raw, _ := json.Marshal(m)
		if ok, e := p.AcceptRadioRelease(radioRepo(0), raw); e != nil || !ok {
			t.Fatal(e)
		}
	}
	var queued generation
	var id string
	for key, x := range p.offers {
		if tags := x.def.Versions["firmware"]; len(tags) > 0 && tags[0] == "v2.8.0.abcdef1" {
			queued, id = x, key
		}
	}
	if id == "" {
		t.Fatal("first queued generation lost")
	}
	// A canceled attempt leaves live selection and all old data intact.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := p.Install(ctx, id, func(int64) {}); e == nil || p.live[0].def.Revision != base.Revision {
		t.Fatal("canceled install activated a generation")
	}
	var denyAPK atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if denyAPK.Load() && r.URL.Query().Get("origin") == base.Android.URL {
			http.Error(w, "fixture unavailable", http.StatusServiceUnavailable)
			return
		}
		data, ok := payloads[r.URL.Query().Get("origin")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "fixture", time.Unix(1, 0), bytes.NewReader(data))
	}))
	defer server.Close()
	transport := http.DefaultTransport
	local, _ := url.Parse(server.URL)
	http.DefaultTransport = radioFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if _, ok := payloads[r.URL.String()]; !ok {
			return nil, fmt.Errorf("unreviewed fixture request %s", r.URL)
		}
		q := r.Clone(r.Context())
		u := *local
		u.RawQuery = url.Values{"origin": {r.URL.String()}}.Encode()
		q.URL = &u
		q.Host = local.Host
		return transport.RoundTrip(q)
	})
	defer func() { http.DefaultTransport = transport }()
	// Restore an ordinary persisted radio queue while offline, then resume its
	// original ID through the central downloader rather than installing latest.
	if e := os.MkdirAll(filepath.Join(dir, "Launchers"), 0700); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	l.Radio = p
	prefs := l.Preferences()
	prefs.Connection = "offline"
	prefs.DisableAppUpdateChecks = true
	if e = l.SavePreferences(prefs); e != nil {
		t.Fatal(e)
	}
	book, ok := p.Resolve(id)
	if !ok {
		t.Fatal("queued recipe missing")
	}
	queue, _ := json.Marshal([]wiki.Book{book})
	if e = os.MkdirAll(filepath.Join(dir, "Updates"), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "Updates/kiwix-queue.json"), queue, 0600); e != nil {
		t.Fatal(e)
	}
	w := library.NewKiwix(l)
	defer w.Close()
	if len(w.State().Queue) != 1 || w.State().Job.Status != "paused" {
		t.Fatal("offline restart lost pending radio recipe")
	}
	if e = w.Start(id); e != nil || w.State().Job.Status != "paused" {
		t.Fatal("offline queued update did not remain paused", e)
	}
	prefs.Connection = "auto"
	if e = w.SaveSettings(prefs); e != nil {
		t.Fatal(e)
	}
	if e = w.Start(id); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(w.State().Queue) > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(w.State().Queue) != 0 || len(w.State().Failures) != 0 {
		t.Fatal("normal queue failed to install complete recipe", w.State().Job)
	}
	defer p.stop(0)
	if p.live[0].def.Revision != queued.def.Revision || p.latest[0].def.Revision == queued.def.Revision {
		t.Fatal("installation silently substituted the newest recipe")
	}
	if got := p.RadioReleaseSources()[radioRepo(0)]; got != "v2.8.0.abcdef1" {
		t.Fatal("release discovery did not follow installed selected generation", got)
	}
	for _, a := range append([]asset{queued.def.Client, queued.def.Android}, queued.def.Files...) {
		got, e := os.ReadFile(filepath.Join(queued.dir, a.name()))
		if e != nil || !a.valid(got) {
			t.Fatal("incomplete queued bundle", a.URL, e)
		}
	}
	choice, e := os.ReadFile(filepath.Join(dir, radioChoice(0)))
	if e != nil || string(choice) != queued.def.Revision {
		t.Fatal("wrong live choice persisted", e)
	}
	if _, e = os.Stat(filepath.Join(p.latest[0].dir, webPath(0))); !os.IsNotExist(e) {
		t.Fatal("install also wrote the newer pending target")
	}
	// Existing verified files and active service survive a persistence failure.
	priorURL := p.states[0].URL
	if e = os.Mkdir(filepath.Join(dir, radioChoice(0)+".tmp"), 0700); e != nil {
		t.Fatal(e)
	}
	newID := p.book(0).ID
	if e = p.Install(context.Background(), newID, func(int64) {}); e == nil {
		t.Fatal("choice write failure ignored")
	}
	if p.live[0].def.Revision != queued.def.Revision || p.states[0].URL != priorURL {
		t.Fatal("failed activation replaced live generation/service")
	}
	response, e := (&http.Client{Transport: transport}).Get(priorURL)
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal("old flasher service stopped on failed activation")
	}
	if e = os.Remove(filepath.Join(dir, radioChoice(0)+".tmp")); e != nil {
		t.Fatal(e)
	}
	badAPK := append([]byte{}, payloads[base.Android.URL]...)
	badAPK[0] ^= 1
	if e = os.WriteFile(filepath.Join(p.latest[0].dir, base.Android.name()), badAPK, 0600); e != nil {
		t.Fatal(e)
	}
	if e = p.prepareWith(context.Background(), 0, p.latest[0], false, func() {}); e == nil {
		t.Fatal("same-size corrupt APK passed complete-bundle verification")
	}
	denyAPK.Store(true)
	if e = p.Install(context.Background(), newID, func(int64) {}); e == nil {
		t.Fatal("corrupt APK with unavailable verified replacement activated")
	}
	if p.live[0].def.Revision != queued.def.Revision || p.states[0].URL != priorURL {
		t.Fatal("APK verification failure replaced old live generation")
	}
	if _, e = os.Stat(filepath.Join(queued.dir, webPath(0))); e != nil {
		t.Fatal(e)
	}
	for name, want := range oldFiles {
		got, e := os.ReadFile(filepath.Join(g.dir, name))
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("old generation changed", name, e)
		}
	}
}

func radioMetadataFixture(t *testing.T, i int, d firmwarePack, role, tag string) []byte {
	t.Helper()
	old := d.Versions[role][0]
	m := radioReleaseMetadata{Tag: tag}
	for _, a := range d.Files {
		if a.Tag != old {
			continue
		}
		name := path.Base(a.URL)
		if i == 0 {
			name = strings.Replace(name, strings.TrimPrefix(old, "v"), strings.TrimPrefix(tag, "v"), 1)
		} else {
			name = meshCoreVersionToken.ReplaceAllString(name, "-"+strings.TrimPrefix(tag, role+"-")+"-abcdef1")
		}
		var next = struct {
			Name, State, Digest string
			Size                int64
			URL                 string `json:"browser_download_url"`
		}{Name: name, State: "uploaded", Digest: a.Digest, Size: a.Size, URL: "https://github.com/" + radioRepo(i) + "/releases/download/" + tag + "/" + name}
		m.Assets = append(m.Assets, next)
	}
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func radioOffersFixture(t *testing.T, dir string) *packs {
	t.Helper()
	p := newPacks()
	p.dir = dir
	for i, d := range p.defs {
		g := p.rememberRadio(i, d, false)
		p.latest[i] = g
		p.setLive(i, g)
	}
	return p
}
func TestRadioReleaseOffersPreserveCompletePinnedBundleAndComposeRoles(t *testing.T) {
	p := radioOffersFixture(t, t.TempDir())
	before := cloneRadioPack(p.defs[1])
	live := p.live[1]
	for _, role := range []string{"companion", "repeater", "room-server"} {
		raw := radioMetadataFixture(t, 1, p.defs[1], role, role+"-v1.20.0")
		if ok, e := p.AcceptRadioRelease(radioRepo(1), raw); e != nil || !ok {
			t.Fatalf("%s: %v", role, e)
		}
		if p.live[1].def.Revision != live.def.Revision {
			t.Fatal("metadata discovery activated incomplete generation")
		}
	}
	after := p.defs[1]
	for _, role := range []string{"companion", "repeater", "room-server"} {
		if !reflect.DeepEqual(after.Versions[role], []string{role + "-v1.20.0", before.Versions[role][0]}) {
			t.Fatal("role update overwritten", role, after.Versions)
		}
	}
	if before.Client != after.Client || before.Android != after.Android || before.Store != after.Store || !reflect.DeepEqual(before.Web, after.Web) {
		t.Fatal("firmware discovery upgraded pinned auxiliary software")
	}
	var total = after.Client.Size + after.Android.Size
	for _, a := range append(append([]asset{}, after.Web...), after.Files...) {
		total += a.Size
	}
	if after.Bytes != total || !p.book(1).ManualOnly || len(after.Files) != 2*(361+207+175) {
		t.Fatal("incomplete bundle, incorrect transfer size or automatic download eligibility")
	}
	if _, e := os.Stat(filepath.Join(p.dir, "LoRa")); !os.IsNotExist(e) {
		t.Fatal("metadata discovery downloaded material", e)
	}
	for _, field := range []string{"android", "web", "client", "store"} {
		nominal, _, _ := deriveRadioOffer(1, before, radioMetadataFixture(t, 1, before, "companion", "companion-v1.20.0"))
		d := cloneRadioPack(before)
		switch field {
		case "android":
			d.Android.Name += " changed"
		case "web":
			d.Web[0].Name += " changed"
		case "client":
			d.Client.Name += " changed"
		case "store":
			d.Store += " changed"
		}
		x, _, e := deriveRadioOffer(1, d, radioMetadataFixture(t, 1, d, "companion", "companion-v1.20.0"))
		if e != nil || x.Revision == nominal.Revision {
			t.Fatal("recipe identity omitted", field, e)
		}
	}
}

func TestRadioReleaseOffersOfficialMetadata(t *testing.T) {
	dir := os.Getenv("COD_RADIO_RELEASE_METADATA")
	if dir == "" {
		t.Skip("requires separately fetched official metadata; no content download")
	}
	for i, name := range []string{"meshtastic", "meshcore"} {
		raw, e := os.ReadFile(filepath.Join(dir, "cod-"+name+"-release.json"))
		if e != nil {
			t.Fatal(e)
		}
		base := newPacks().defs[i]
		_, _, e = deriveRadioOffer(i, base, raw)
		if e != nil {
			t.Fatalf("official %s metadata failed complete baseline matching: %v", name, e)
		}
		var m radioReleaseMetadata
		json.Unmarshal(raw, &m)
		t.Logf("official %s metadata accepted: %s (%d assets); firmware bodies not fetched", radioRepo(i), m.Tag, len(m.Assets))
	}
	if list := os.Getenv("COD_RADIO_RELEASE_LIST"); list != "" {
		raw, e := os.ReadFile(list)
		if e != nil {
			t.Fatal(e)
		}
		var rows []json.RawMessage
		if e = json.Unmarshal(raw, &rows); e != nil {
			t.Fatal(e)
		}
		seen := map[string]bool{}
		base := newPacks().defs[1]
		for _, raw := range rows {
			var m radioReleaseMetadata
			json.Unmarshal(raw, &m)
			if m.Draft || m.Prerelease {
				continue
			}
			for _, role := range []string{"companion", "repeater", "room-server"} {
				if seen[role] || !strings.HasPrefix(m.Tag, role+"-v") {
					continue
				}
				if _, _, e = deriveRadioOffer(1, base, raw); e != nil {
					t.Fatal("official complete role rejected", role, e)
				}
				seen[role] = true
				t.Logf("official MeshCore complete %s metadata validated: %s (%d assets)", role, m.Tag, len(m.Assets))
			}
		}
		if len(seen) != 3 {
			t.Fatal("official fixture missing reviewed role", seen)
		}
	}
}

func TestRadioReleaseOffersProductionWriterFailurePreservesTarget(t *testing.T) {
	dir := t.TempDir()
	if e := os.Mkdir(filepath.Join(dir, "Launchers"), 0700); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	p := radioVersions(l)
	if p.saveOffers == nil {
		t.Fatal("production packs lack library writer guard")
	}
	before := p.book(1)
	live := p.live[1].def.Revision
	target := p.latest[1].def.Revision
	l.Close()
	raw := radioMetadataFixture(t, 1, p.defs[1], "companion", "companion-v1.20.0")
	if ok, e := p.AcceptRadioRelease(radioRepo(1), raw); e == nil || ok {
		t.Fatal("closed library writer accepted metadata")
	}
	if p.book(1).ID != before.ID || p.live[1].def.Revision != live || p.latest[1].def.Revision != target || len(p.offerRecords) != 0 {
		t.Fatal("failed persistence mutated catalogue/live target")
	}
	if _, e = os.Stat(filepath.Join(dir, radioOffersPath)); !os.IsNotExist(e) {
		t.Fatal("closed writer created cache", e)
	}
}

func TestRadioReleaseOffersConcurrentMetadataAndAPISnapshots(t *testing.T) {
	dir := t.TempDir()
	if e := os.Mkdir(filepath.Join(dir, "Launchers"), 0700); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	p := radioVersions(l)
	l.Radio = p
	w := library.NewKiwix(l)
	defer w.Close()
	var metadata [][]byte
	for _, role := range []string{"companion", "repeater", "room-server"} {
		metadata = append(metadata, radioMetadataFixture(t, 1, p.defs[1], role, role+"-v1.20.0"))
	}
	transport := http.DefaultTransport
	http.DefaultTransport = radioFixtureTransport(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("network disabled in concurrency fixture")
	})
	defer func() { http.DefaultTransport = transport }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	errors := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, raw := range metadata {
			if _, e := p.AcceptRadioRelease(radioRepo(1), raw); e != nil {
				errors <- e
				return
			}
		}
	}()
	for range 12 {
		snapshot := p.radioBooksSnapshot()
		if snapshot[0].ID == "" || snapshot[1].ID == "" {
			t.Fatal("incomplete snapshot")
		}
		rec := httptest.NewRecorder()
		p.api(l, rec, httptest.NewRequest("GET", "/api/radio", nil), func() {}, w)
		if rec.Code != 200 {
			t.Fatal("radio API failed during check", rec.Code)
		}
		_ = p.prepareContext(ctx, 1, dir, true, func() {})
	}
	wg.Wait()
	select {
	case e := <-errors:
		t.Fatal(e)
	default:
	}
}

func TestRadioReleaseOffersSameVersionBuildAndCompactHistory(t *testing.T) {
	p := radioOffersFixture(t, t.TempDir())
	first := radioMetadataFixture(t, 0, p.defs[0], "firmware", "v2.7.26.abcdef1")
	if ok, e := p.AcceptRadioRelease(radioRepo(0), first); e != nil || !ok {
		t.Fatal("same-core official build did not become a choice", e)
	}
	firstID := p.book(0).ID
	second := radioMetadataFixture(t, 0, p.defs[0], "firmware", "v2.7.26.abcdef2")
	var expanded map[string]any
	json.Unmarshal(second, &expanded)
	expanded["body"] = strings.Repeat("irrelevant release notes", 4096)
	second, _ = json.Marshal(expanded)
	if ok, e := p.AcceptRadioRelease(radioRepo(0), second); e != nil || !ok {
		t.Fatal(e)
	}
	latest := p.book(0).ID
	if latest == firstID {
		t.Fatal("same-core distinct build reused identity")
	}
	if ok, e := p.AcceptRadioRelease(radioRepo(0), first); e != nil || !ok || p.book(0).ID != latest {
		t.Fatal("known old tag rolled latest target backwards", e)
	}
	cache, e := os.ReadFile(filepath.Join(p.dir, radioOffersPath))
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(cache, []byte("irrelevant release notes")) || len(cache) > 20000 {
		t.Fatal("cache retained unrelated release metadata", len(cache))
	}
}

func TestRadioReleaseOffersReplayKeepsNewerSignedTarget(t *testing.T) {
	dir := t.TempDir()
	p := radioOffersFixture(t, dir)
	raw := radioMetadataFixture(t, 1, p.defs[1], "companion", "companion-v1.20.0")
	if _, e := p.AcceptRadioRelease(radioRepo(1), raw); e != nil {
		t.Fatal(e)
	}
	oldID := p.book(1).ID
	q := radioOffersFixture(t, dir)
	newSigned, _, e := deriveRadioOffer(1, q.defs[1], radioMetadataFixture(t, 1, q.defs[1], "companion", "companion-v1.21.0"))
	if e != nil {
		t.Fatal(e)
	}
	g := q.rememberRadio(1, newSigned, false)
	q.defs[1] = newSigned
	q.latest[1] = g
	q.setLive(1, g)
	q.loadRadioOffers()
	if q.book(1).Date != newSigned.Revision {
		t.Fatal("older cached release replaced newer signed target")
	}
	if _, ok := q.Resolve(oldID); !ok {
		t.Fatal("signed update invalidated older immutable queued choice")
	}
}
func TestRadioReleaseOffersRejectIncompleteOrUntrustedAssets(t *testing.T) {
	for _, i := range []int{0, 1} {
		base := newPacks().defs[i]
		role, tag := "firmware", "v2.8.0.abcdef1"
		if i == 1 {
			role, tag = "companion", "companion-v1.20.0"
		}
		raw := radioMetadataFixture(t, i, base, role, tag)
		if _, ok, e := deriveRadioOffer(i, base, raw); e != nil || !ok {
			t.Fatal("valid complete fixture rejected", i, e)
		}
		for _, mutation := range []string{"missing", "digest", "origin", "filename", "state", "duplicate", "draft", "prerelease"} {
			t.Run(fmt.Sprint(i)+mutation, func(t *testing.T) {
				var m radioReleaseMetadata
				json.Unmarshal(raw, &m)
				switch mutation {
				case "missing":
					m.Assets = m.Assets[1:]
				case "digest":
					m.Assets[0].Digest = ""
				case "origin":
					m.Assets[0].URL = strings.Replace(m.Assets[0].URL, "github.com", "evil.example", 1)
				case "filename":
					m.Assets[0].Name = "otherboard.bin"
				case "state":
					m.Assets[0].State = "new"
				case "duplicate":
					m.Assets = append(m.Assets, m.Assets[0])
				case "draft":
					m.Draft = true
				case "prerelease":
					m.Prerelease = true
				}
				changed, _ := json.Marshal(m)
				if _, _, e := deriveRadioOffer(i, base, changed); e == nil {
					t.Fatal("unsafe/incomplete release accepted")
				}
			})
		}
	}
}
func TestRadioReleaseOffersImmutableQueueIDsAndOfflineCache(t *testing.T) {
	dir := t.TempDir()
	p := radioOffersFixture(t, dir)
	raw := radioMetadataFixture(t, 1, p.defs[1], "companion", "companion-v1.20.0")
	if ok, e := p.AcceptRadioRelease(radioRepo(1), raw); e != nil || !ok {
		t.Fatal(e)
	}
	first := p.book(1)
	firstRecipe := p.latest[1].def
	if ok, e := p.AcceptRadioRelease(radioRepo(1), raw); e != nil || !ok || len(p.offerRecords) != 1 {
		t.Fatal("repeat check duplicated immutable recipe", e)
	}
	next := radioMetadataFixture(t, 1, p.defs[1], "companion", "companion-v1.21.0")
	if ok, e := p.AcceptRadioRelease(radioRepo(1), next); e != nil || !ok {
		t.Fatal(e)
	}
	second := p.book(1)
	if first.ID == second.ID {
		t.Fatal("new release reused queued identity")
	}
	q := radioOffersFixture(t, dir)
	q.loadRadioOffers()
	for _, b := range []string{first.ID, second.ID} {
		got, ok := q.Resolve(b)
		if !ok || !got.ManualOnly {
			t.Fatal("offline restart lost explicit queued offer", b)
		}
	}
	if !reflect.DeepEqual(q.offers[first.ID].def, firstRecipe) || q.book(1).ID != second.ID || q.live[1].def.Revision == q.latest[1].def.Revision {
		t.Fatal("replay changed queued target or autoactivated new recipe")
	}
	var mutated radioReleaseMetadata
	json.Unmarshal(next, &mutated)
	mutated.Assets[0].Digest = "sha256:" + strings.Repeat("0", 64)
	bad, _ := json.Marshal(mutated)
	cache, _ := os.ReadFile(filepath.Join(dir, radioOffersPath))
	if _, e := q.AcceptRadioRelease(radioRepo(1), bad); e == nil {
		t.Fatal("same-tag asset mutation accepted")
	}
	got, _ := os.ReadFile(filepath.Join(dir, radioOffersPath))
	if !bytes.Equal(cache, got) {
		t.Fatal("failed check rewrote immutable cache")
	}
	if e := os.WriteFile(filepath.Join(dir, radioOffersPath), []byte("broken cache"), 0600); e != nil {
		t.Fatal(e)
	}
	r := radioOffersFixture(t, dir)
	r.loadRadioOffers()
	if len(r.offerRecords) != 0 {
		t.Fatal("corrupt cache partially loaded")
	}
	if _, e := r.AcceptRadioRelease(radioRepo(1), raw); e == nil {
		t.Fatal("new check overwrote corrupt cache")
	}
	got, _ = os.ReadFile(filepath.Join(dir, radioOffersPath))
	if string(got) != "broken cache" {
		t.Fatal("corrupt bytes not retained")
	}
}
func TestRadioReleaseOffersRefuseSymlinkedCache(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	p := radioOffersFixture(t, dir)
	if e := os.Mkdir(filepath.Join(dir, "Config"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(out, filepath.Join(dir, "Config", "catalog")); e != nil {
		t.Skip("symlinks unavailable", e)
	}
	raw := radioMetadataFixture(t, 0, p.defs[0], "firmware", "v2.8.0.abcdef1")
	if _, e := p.AcceptRadioRelease(radioRepo(0), raw); e == nil {
		t.Fatal("symlinked cache accepted")
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 0 {
		t.Fatal("cache escaped library")
	}
}
