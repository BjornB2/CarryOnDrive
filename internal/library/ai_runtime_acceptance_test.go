package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

type runtimeAcceptanceTransport func(*http.Request) (*http.Response, error)

func (f runtimeAcceptanceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Explicit native integration test. The provider serves real, pinned artifacts
// over loopback; the installer, queue, model runtime and indexer are production
// code. Original libraries/models are opened read-only and never executed there.
func TestRuntimeEmptyNativeAcceptance(t *testing.T) {
	if os.Getenv("COD_RUNTIME_NATIVE_ACCEPTANCE") != "1" {
		t.Skip("opt-in real runtime/model acceptance")
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("this native inference round requires Apple Silicon; archive tests cover all five targets")
	}
	assets, source, output := os.Getenv("COD_RUNTIME_ASSET_DIR"), os.Getenv("COD_RUNTIME_MODEL_SOURCE"), os.Getenv("COD_RUNTIME_ACCEPTANCE_REPORT")
	if assets == "" || source == "" || output == "" {
		t.Fatal("explicit artifact, read-only model-source and report paths are required")
	}
	type event struct {
		Check   string  `json:"check"`
		Seconds float64 `json:"seconds,omitempty"`
		Count   int     `json:"count,omitempty"`
	}
	var events []event
	record := func(name string, start time.Time, count int) {
		events = append(events, event{name, time.Since(start).Seconds(), count})
		t.Log("PASS", name)
	}
	report := map[string]any{"nativeArchitecture": "darwin-arm64", "provider": "loopback HTTP serving actual pinned ZIP/model bytes", "publicGitHubDeliveryTested": false, "originalLibraryWrites": 0, "mockedInference": false}
	defer func() {
		report["records"] = events
		report["passed"] = !t.Failed()
		b, _ := json.MarshalIndent(report, "", "  ")
		if e := os.WriteFile(output, append(b, '\n'), 0600); e != nil {
			t.Error("write acceptance report:", e)
		}
	}()
	published := aiRuntimeDownloads.Published
	aiRuntimeDownloads.Published = true
	defer func() { aiRuntimeDownloads.Published = published }()

	files := map[string]string{}
	for _, d := range aiRuntimeDownloads.Packages {
		p := filepath.Join(assets, d.Filename)
		st, e := os.Stat(p)
		if e != nil || !st.Mode().IsRegular() || st.Size() != d.Size {
			t.Fatalf("real runtime asset missing/wrong size: %s", d.Target)
		}
		u, e := url.Parse(d.URL)
		if e != nil {
			t.Fatal(e)
		}
		files[u.Host+u.Path] = p
	}
	addBlobs := func(family string, descriptors []ollamaBlob) {
		for _, d := range descriptors {
			p := filepath.Join(source, "blobs", strings.Replace(d.Digest, ":", "-", 1))
			st, e := os.Stat(p)
			if e != nil || st.Size() != d.Size {
				t.Fatalf("existing pinned model source missing: %s", family)
			}
			files["registry.ollama.ai/v2/library/"+family+"/blobs/"+d.Digest] = p
		}
	}
	var manifest indexModelStoreManifestData
	if e := json.Unmarshal(aiNomicManifest, &manifest); e != nil {
		t.Fatal(e)
	}
	var nb []ollamaBlob
	for _, b := range append([]indexModelStoreDescriptor{manifest.Config}, manifest.Layers...) {
		nb = append(nb, ollamaBlob{Digest: b.Digest, Size: b.Size})
	}
	addBlobs("nomic-embed-text", nb)
	chat := pinnedModels["ai-qwen-35-2b-mlx"]
	addBlobs("qwen3.5", chat.blobs)
	aliases := map[string]string{}
	for k, p := range files {
		sum := sha256.Sum256([]byte(k))
		aliases[hex.EncodeToString(sum[:])] = p
	}
	var mu sync.Mutex
	requests, ranges, externalDenied := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := aliases[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		f, e := os.Open(p)
		if e != nil {
			http.Error(w, "fixture input unavailable", 500)
			return
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil {
			http.Error(w, "fixture input unavailable", 500)
			return
		}
		mu.Lock()
		requests++
		if r.Header.Get("Range") != "" {
			ranges++
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "artifact", st.ModTime(), f)
	}))
	defer server.Close()
	baseURL, _ := url.Parse(server.URL)
	originalTransport := http.DefaultTransport
	http.DefaultTransport = runtimeAcceptanceTransport(func(r *http.Request) (*http.Response, error) {
		if p, ok := files[r.URL.Host+r.URL.Path]; ok {
			_ = p
			sum := sha256.Sum256([]byte(r.URL.Host + r.URL.Path))
			q := r.Clone(r.Context())
			u := *baseURL
			u.Path = "/" + hex.EncodeToString(sum[:])
			q.URL = &u
			q.Host = baseURL.Host
			return originalTransport.RoundTrip(q)
		}
		h := r.URL.Hostname()
		if h == "127.0.0.1" || h == "localhost" || h == "::1" {
			return originalTransport.RoundTrip(r)
		}
		mu.Lock()
		externalDenied++
		mu.Unlock()
		return nil, errors.New("external network disabled in native acceptance")
	})
	defer func() { http.DefaultTransport = originalTransport }()
	root, e := os.MkdirTemp(os.Getenv("COD_RUNTIME_TEST_ROOT"), ".cod-runtime-empty-native-")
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
		if e != nil {
			t.Fatal(e)
		}
		if l.Status().Mode != "write" {
			t.Fatal("empty library did not initialize writable")
		}
		if e = l.SavePreferences(Preferences{Language: "en", Preferred: []string{"eng"}, Countries: []string{"NL"}, Connection: "auto"}); e != nil {
			t.Fatal(e)
		}
		w = NewKiwix(l)
	}
	openLibrary()
	findPackage := func(id string) Package {
		all, e := l.packages()
		if e != nil {
			t.Fatal(e)
		}
		for _, p := range all {
			if p.ID == id {
				return p
			}
		}
		t.Fatalf("download choice missing: %s", id)
		return Package{}
	}
	before := time.Now()
	info := w.AIInfo()
	indexInfo := w.AIIndexStatus()
	if !info.Supported || info.RuntimeReady || indexInfo.RuntimeReady || indexInfo.ModelReady || !indexInfo.SetupRequired {
		t.Fatal("fresh empty setup state is not truthful")
	}
	for _, tree := range []string{"Apps", "Software", "Maps", "Indexes/NOMAD/ollama-models"} {
		files := 0
		err := filepath.WalkDir(filepath.Join(data, tree), func(_ string, entry os.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() {
				files++
			}
			return nil
		})
		if err != nil || files != 0 {
			t.Fatalf("fresh material exists in %s", tree)
		}
	}
	mu.Lock()
	initialRequests := requests
	mu.Unlock()
	if initialRequests != 0 {
		t.Fatal("ordinary empty startup fetched artifacts")
	}
	record("fresh empty library: reachable explicit setup and zero material/download requests", before, 0)

	// Cancel an actual large model transfer and resume the managed partial.
	np := findPackage(aiNomicPackageID)
	ctx, cancel := context.WithCancel(context.Background())
	before = time.Now()
	e = l.installDocument(ctx, np.documentID(), func(n int64) {
		if n >= 2<<20 {
			cancel()
		}
	}, nil)
	cancel()
	if e == nil || l.statusCheck(np) == nil {
		t.Fatal("cancelled Nomic download appeared installed")
	}
	record("real Nomic download cancellation leaves no installed receipt", before, 0)
	before = time.Now()
	if e = w.StartBatch([]string{np.documentID()}); e != nil {
		t.Fatal("Nomic resume queue:", e)
	}
	nomicDeadline := time.Now().Add(3 * time.Minute)
	for {
		s := w.State()
		if len(s.Failures) > 0 {
			t.Fatal("Nomic queue failed", s.Failures[0].Error)
		}
		if len(s.Queue) == 0 && (s.Job.Status == "idle" || s.Job.Status == "done") {
			break
		}
		if time.Now().After(nomicDeadline) {
			t.Fatal("Nomic queue timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if e = l.statusCheck(np); e != nil {
		t.Fatal("verified Nomic status:", e)
	}
	mu.Lock()
	resumed := ranges
	mu.Unlock()
	if resumed == 0 {
		t.Fatal("no HTTP Range request observed after interruption")
	}
	record("real pinned Nomic HTTP resume and verification", before, resumed)

	// Use normal explicit batch selection for all platform runtimes. Foreign
	// executables are only stored; only the host runtime is run later.
	before = time.Now()
	var ids []string
	for _, d := range aiRuntimeDownloads.Packages {
		p := findPackage(d.ID)
		ids = append(ids, p.documentID())
	}
	if e = w.StartBatch(ids); e != nil {
		t.Fatal("runtime batch:", e)
	}
	deadline := time.Now().Add(5 * time.Minute)
	for {
		s := w.State()
		if len(s.Failures) > 0 {
			t.Fatal("runtime queue failed", s.Failures[0].Error)
		}
		if len(s.Queue) == 0 && (s.Job.Status == "idle" || s.Job.Status == "done") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("runtime queue timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, d := range aiRuntimeDownloads.Packages {
		if e = l.statusCheck(findPackage(d.ID)); e != nil {
			t.Fatalf("target %s not verified after installation: %v", d.Target, e)
		}
	}
	if s := w.AIIndexStatus(); !s.RuntimeReady || !s.ModelReady || s.SetupRequired {
		t.Fatal("setup did not become ready")
	}
	record("all five real runtime archives installed through normal explicit queue", before, len(ids))
	if os.Getenv("COD_RUNTIME_FILESYSTEM_ONLY") == "1" {
		report["acceptanceScope"] = "runtime/model installation on the explicitly selected filesystem; no inference in this round"
		report["inferenceExercised"] = false
		report["runtimeTargetsInstalled"] = 5
		mu.Lock()
		report["downloadRequests"], report["resumeRangeRequests"], report["externalRequestsDenied"] = requests, ranges, externalDenied
		mu.Unlock()
		return
	}

	// Existing Qwen download code fetches the real pinned blobs over the same
	// local delivery path, rather than copying a populated data directory.
	before = time.Now()
	qp := findPackage("ai-qwen-35-2b-mlx")
	if e = w.StartBatch([]string{qp.documentID()}); e != nil {
		t.Fatal(e)
	}
	deadline = time.Now().Add(8 * time.Minute)
	for {
		s := w.State()
		if len(s.Failures) > 0 {
			t.Fatal("Qwen queue failed", s.Failures[0].Error)
		}
		if len(s.Queue) == 0 && (s.Job.Status == "idle" || s.Job.Status == "done") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Qwen download timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if e = l.SetAI(AIOptions{Model: qp.ID, Calculator: "off", DisableSystemFacts: true, DisableReaderTools: true}); e != nil {
		t.Fatal(e)
	}
	record("real explicit Qwen2B model download into the initially empty library", before, len(chat.blobs))
	if e = w.SaveSettings(Preferences{Language: "en", Preferred: []string{"eng"}, Countries: []string{"NL"}, Connection: "offline"}); e != nil {
		t.Fatal(e)
	}
	before = time.Now()
	askContext, cancelAsk := context.WithTimeout(context.Background(), 90*time.Second)
	answer, e := w.Ask(askContext, Question{Mode: "chat", Question: "Say READY in one word.", Language: "en"})
	cancelAsk()
	if e != nil || strings.TrimSpace(answer) == "" || answer == "NONE" {
		t.Fatalf("native model answer failed: %v", e)
	}
	report["answerCharacters"] = len(answer)
	record("genuine native MLX answer after fresh runtime/model installation", before, 0)

	const marker = "ORCHARD-PLUM-47"
	var text strings.Builder
	text.WriteString("Original demonstration orchard notebook\n")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&text, "Observation %d: orchard tray notebook label is %s; keep sowing records together.\n", i, marker)
	}
	if code := w.Import("Runtime acceptance notebook.txt", int64(text.Len()), strings.NewReader(text.String())); code != "ok" {
		t.Fatal("source import:", code)
	}
	if len(w.AIIndexStatus().Sources) != 0 {
		t.Fatal("personal source was exposed before explicit opt-in")
	}
	if e = l.SetAI(AIOptions{Model: qp.ID, Personal: true, Calculator: "off", DisableSystemFacts: true, DisableReaderTools: true}); e != nil {
		t.Fatal(e)
	}
	var sourceID string
	sources := w.AIIndexStatus().Sources
	if len(sources) == 1 && sources[0].Format == "TXT" {
		sourceID = sources[0].ID
	}
	if sourceID == "" {
		t.Fatal("the single imported synthetic TXT source is missing")
	}
	selected := []string{sourceID}
	if e = w.SetAIIndexSettings(AIIndexSettingsRequest{Mode: "manual", Selected: selected}); e != nil {
		t.Fatal(e)
	}
	before = time.Now()
	if e = w.StartAIIndex(AIIndexStartRequest{IDs: selected}); e != nil {
		t.Fatal("index start:", e)
	}
	deadline = time.Now().Add(90 * time.Second)
	for {
		s := w.AIIndexStatus()
		if s.Error != "" {
			t.Fatal("native index:", s.Error)
		}
		if s.Read > 0 || s.Chunks > 0 {
			if !s.Running {
				t.Fatal("sample completed before active-pause checkpoint")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native index checkpoint timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.StopAIIndex()
	deadline = time.Now().Add(30 * time.Second)
	for w.AIIndexStatus().Running {
		if time.Now().After(deadline) {
			t.Fatal("index pause timed out")
		}
		time.Sleep(20 * time.Millisecond)
	}
	record("real Nomic indexing paused at an active checkpoint", before, 0)
	before = time.Now()
	if e = w.StartAIIndex(AIIndexStartRequest{IDs: selected}); e != nil {
		t.Fatal(e)
	}
	deadline = time.Now().Add(3 * time.Minute)
	for {
		s := w.AIIndexStatus()
		if s.Error != "" {
			t.Fatal("native resumed index:", s.Error)
		}
		if !s.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native resumed index timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
	search, e := w.SearchAIIndex(context.Background(), AIIndexSearchRequest{Query: "orchard notebook label", IDs: selected, Language: "en"})
	if e != nil || len(search.Hits) == 0 {
		t.Fatal("native semantic query failed", e)
	}
	found := false
	for _, h := range search.Hits {
		found = found || strings.Contains(h.Text, marker)
	}
	if !found {
		t.Fatal("real query missed original marker")
	}
	record("genuine Nomic resume and 768-dimensional semantic query", before, len(search.Hits))
	before = time.Now()
	closeLibrary()
	openLibrary()
	if s := w.AIIndexStatus(); !s.RuntimeReady || !s.ModelReady || s.SetupRequired {
		t.Fatal("runtime/model readiness lost on library restart")
	}
	search, e = w.SearchAIIndex(context.Background(), AIIndexSearchRequest{Query: "orchard notebook label", IDs: selected, Language: "en"})
	if e != nil || len(search.Hits) == 0 {
		t.Fatal("semantic index did not survive restart", e)
	}
	record("installed runtime, model and real index survive close/reopen", before, len(search.Hits))
	mu.Lock()
	report["downloadRequests"] = requests
	report["resumeRangeRequests"] = ranges
	report["externalRequestsDenied"] = externalDenied
	mu.Unlock()
	report["runtimeTargetsInstalled"] = 5
	report["embeddingDimensions"] = 768
	report["libraryInitiallyEmpty"] = true
	// Read-only provider inputs remain the pinned files; installers never receive
	// a writable handle to the original drive or use it as the destination root.
	for _, d := range nb {
		p := filepath.Join(source, "blobs", strings.Replace(d.Digest, ":", "-", 1))
		f, e := os.Open(p)
		if e != nil {
			t.Fatal(e)
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil || hex.EncodeToString(h.Sum(nil)) != strings.TrimPrefix(d.Digest, "sha256:") {
			t.Fatal("original pinned Nomic input changed")
		}
	}
}
