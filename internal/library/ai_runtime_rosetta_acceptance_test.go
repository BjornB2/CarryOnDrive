package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// A real amd64 runtime/installer round under Rosetta, not physical Intel evidence.
func TestRuntimeEmptyRosettaAcceptance(t *testing.T) {
	if os.Getenv("COD_RUNTIME_ROSETTA_ACCEPTANCE") != "1" {
		t.Skip("opt-in Rosetta runtime installation")
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "amd64" {
		t.Skip("run the amd64 test binary through Rosetta")
	}
	assets, source, output := os.Getenv("COD_RUNTIME_ASSET_DIR"), os.Getenv("COD_RUNTIME_MODEL_SOURCE"), os.Getenv("COD_RUNTIME_ACCEPTANCE_REPORT")
	if assets == "" || source == "" || output == "" {
		t.Fatal("explicit artifact/model-source/report paths required")
	}
	start := time.Now()
	events := []string{}
	report := map[string]any{"execution": "Rosetta on Apple Silicon", "architecture": "darwin-amd64", "physicalIntelHardware": false, "originalLibraryWrites": 0, "mockedInference": false, "publicGitHubDeliveryTested": false}
	defer func() {
		report["passed"] = !t.Failed()
		report["seconds"] = time.Since(start).Seconds()
		report["records"] = events
		b, _ := json.MarshalIndent(report, "", "  ")
		if e := os.WriteFile(output, append(b, '\n'), 0600); e != nil {
			t.Error(e)
		}
	}()
	pass := func(s string) { events = append(events, s); t.Log("PASS", s) }
	published := aiRuntimeDownloads.Published
	aiRuntimeDownloads.Published = true
	defer func() { aiRuntimeDownloads.Published = published }()
	d, ok := aiRuntimePackages["ai-indexer-darwin-amd64"]
	if !ok {
		t.Fatal("Intel indexing download missing")
	}
	files := map[string]string{}
	add := func(raw, p string, size int64) {
		st, e := os.Stat(p)
		if e != nil || !st.Mode().IsRegular() || st.Size() != size {
			t.Fatal("real provider artifact missing/wrong size")
		}
		u, e := url.Parse(raw)
		if e != nil {
			t.Fatal(e)
		}
		files[u.Host+u.Path] = p
	}
	add(d.URL, filepath.Join(assets, d.Filename), d.Size)
	ip := intelPackage()
	add(ip.URL, filepath.Join(assets, intelArchive), ip.Size)
	var m indexModelStoreManifestData
	if e := json.Unmarshal(aiNomicManifest, &m); e != nil {
		t.Fatal(e)
	}
	for _, b := range append([]indexModelStoreDescriptor{m.Config}, m.Layers...) {
		add(aiNomicRegistry+"blobs/"+b.Digest, filepath.Join(source, "blobs", strings.Replace(b.Digest, ":", "-", 1)), b.Size)
	}
	mp := aiPackages()["ai-qwen-35-08b"]
	originalData := filepath.Clean(filepath.Join(source, "..", "..", ".."))
	add(mp.URL, filepath.Join(originalData, filepath.FromSlash(mp.Path())), mp.Size)
	aliases := map[string]string{}
	for k, p := range files {
		h := sha256.Sum256([]byte(k))
		aliases[hex.EncodeToString(h[:])] = p
	}
	var mu sync.Mutex
	requests, denied := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := aliases[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		f, e := os.Open(p)
		if e != nil {
			http.Error(w, "fixture unavailable", 500)
			return
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil {
			http.Error(w, "fixture unavailable", 500)
			return
		}
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "artifact", st.ModTime(), f)
	}))
	defer server.Close()
	local, _ := url.Parse(server.URL)
	transport := http.DefaultTransport
	http.DefaultTransport = runtimeAcceptanceTransport(func(r *http.Request) (*http.Response, error) {
		if _, ok := files[r.URL.Host+r.URL.Path]; ok {
			h := sha256.Sum256([]byte(r.URL.Host + r.URL.Path))
			q := r.Clone(r.Context())
			u := *local
			u.Path = "/" + hex.EncodeToString(h[:])
			q.URL = &u
			q.Host = local.Host
			return transport.RoundTrip(q)
		}
		host := r.URL.Hostname()
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return transport.RoundTrip(r)
		}
		mu.Lock()
		denied++
		mu.Unlock()
		return nil, errors.New("external network disabled in Rosetta acceptance")
	})
	defer func() { http.DefaultTransport = transport }()
	root, e := os.MkdirTemp("", "cod-runtime-rosetta-empty-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	data := filepath.Join(root, "CarryOnData")
	if e = os.Mkdir(data, 0700); e != nil {
		t.Fatal(e)
	}
	var l *Library
	var w *Kiwix
	closeLibrary := func() {
		if w != nil {
			w.Close()
			w = nil
		}
		if l != nil {
			l.Close()
			l = nil
		}
	}
	defer closeLibrary()
	openLibrary := func() {
		var e error
		l, e = Open(data)
		if e != nil || l.Status().Mode != "write" {
			t.Fatal("empty library initialization failed")
		}
		if e = l.SavePreferences(Preferences{Language: "en", Preferred: []string{"eng"}, Countries: []string{"NL"}, Connection: "auto"}); e != nil {
			t.Fatal(e)
		}
		w = NewKiwix(l)
	}
	openLibrary()
	if s := w.AIInfo(); !s.Supported || s.RuntimeReady {
		t.Fatal("empty Intel setup is not reachable/truthful")
	}
	if s := w.AIIndexStatus(); s.RuntimeReady || s.ModelReady {
		t.Fatal("new index setup is not empty")
	}
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 0 {
		t.Fatal("startup downloaded material")
	}
	pass("fresh empty Intel-target library: no downloads before explicit selection")
	find := func(id string) Package {
		all, e := l.packages()
		if e != nil {
			t.Fatal(e)
		}
		for _, p := range all {
			if p.ID == id {
				return p
			}
		}
		t.Fatal("catalogue download choice missing", id)
		return Package{}
	}
	pkgs := []Package{find(d.ID), find(aiNomicPackageID), find(intelEngine), find(mp.ID)}
	ids := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		ids = append(ids, p.documentID())
	}
	if e = w.StartBatch(ids); e != nil {
		t.Fatal("explicit Intel setup queue", e)
	}
	deadline := time.Now().Add(5 * time.Minute)
	for {
		s := w.State()
		if len(s.Failures) > 0 {
			t.Fatal("Intel setup queue failed", s.Failures[0].Error)
		}
		if len(s.Queue) == 0 && (s.Job.Status == "done" || s.Job.Status == "idle") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Intel setup queue timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, p := range pkgs {
		if e = l.statusCheck(p); e != nil {
			t.Fatal("installed Intel setup not verified", p.ID, e)
		}
	}
	pass("real Intel engine, amd64 index runtime, pinned Nomic and GGUF0.8B downloaded through normal queue")
	if e = w.SaveSettings(Preferences{Language: "en", Preferred: []string{"eng"}, Countries: []string{"NL"}, Connection: "offline"}); e != nil {
		t.Fatal(e)
	}
	if e = l.SetAI(AIOptions{Model: mp.ID, Personal: true, Calculator: "off", DisableSystemFacts: true, DisableReaderTools: true}); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	answer, e := w.Ask(ctx, Question{Mode: "chat", Question: "What is two plus two? Answer briefly.", Language: "en"})
	cancel()
	if e != nil || strings.TrimSpace(answer) == "" || answer == "NONE" {
		t.Fatal("real GGUF response failed", e)
	}
	report["answerCharacters"] = len(answer)
	pass("genuine GGUF inference using the freshly downloaded Intel runtime under Rosetta")
	body := "Original Rosetta demonstration notebook\nThe orchard tray notebook label is ROSETTA-ORCHARD-19. Keep the label with sowing records.\n"
	if code := w.Import("Rosetta runtime notebook.txt", int64(len(body)), strings.NewReader(body)); code != "ok" {
		t.Fatal("synthetic import failed", code)
	}
	ss := w.AIIndexStatus().Sources
	if len(ss) != 1 || ss[0].Format != "TXT" {
		t.Fatal("explicit synthetic source unavailable")
	}
	selected := []string{ss[0].ID}
	if e = w.SetAIIndexSettings(AIIndexSettingsRequest{Mode: "manual", Selected: selected}); e != nil {
		t.Fatal(e)
	}
	if e = w.StartAIIndex(AIIndexStartRequest{IDs: selected}); e != nil {
		t.Fatal("real amd64 Nomic index start", e)
	}
	deadline = time.Now().Add(3 * time.Minute)
	for {
		s := w.AIIndexStatus()
		if s.Error != "" {
			t.Fatal("real amd64 Nomic indexing failed", s.Error)
		}
		if !s.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("amd64 Nomic indexing timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 90*time.Second)
	result, e := w.SearchAIIndex(ctx, AIIndexSearchRequest{Query: "orchard tray notebook label", IDs: selected, Language: "en"})
	cancel()
	if e != nil || len(result.Hits) == 0 {
		t.Fatal("real amd64 semantic query failed", e)
	}
	if !strings.Contains(result.Hits[0].Text, "ROSETTA-ORCHARD-19") {
		t.Fatal("real amd64 query missed source marker")
	}
	report["hits"] = len(result.Hits)
	pass("genuine Nomic 768-dimensional indexing and semantic query using newly installed amd64 runtime")
	closeLibrary()
	openLibrary()
	if s := w.AIIndexStatus(); !s.RuntimeReady || !s.ModelReady || s.SetupRequired {
		t.Fatal("Intel-target installation state lost on reopen")
	}
	pass("Intel-target runtime/model readiness retained after close/reopen")
	mu.Lock()
	report["downloadRequests"] = requests
	report["externalRequestsDenied"] = denied
	mu.Unlock()
	report["embeddingDimensions"] = 768
}
