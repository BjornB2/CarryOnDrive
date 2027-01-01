package library

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"carryondrive/internal/aicatalog"
	"carryondrive/internal/transfer"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func aiFixture(t *testing.T) (*Library, aicatalog.Entry) {
	t.Helper()
	dir := fixture(t)
	l, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(l.Close)
	r := aicatalog.Entry{ID: "author/model", Source: "huggingface", Name: "Fixture model", Type: "llm", Author: "author", License: "MIT", Modified: "2027-01-01T00:00:00Z", Card: "A fixture model card.", Variants: []aicatalog.Variant{{ID: aicatalog.Hash("variant"), Title: "model.gguf", Revision: strings.Repeat("a", 40), Status: "complete", Format: "GGUF", Files: []aicatalog.File{{Name: "model.gguf", URL: "https://huggingface.co/author/model/resolve/" + strings.Repeat("a", 40) + "/model.gguf", SHA256: aicatalog.Hash("model data"), Size: 10, Role: "model"}}}}}
	if e = l.aiStore(r); e != nil {
		t.Fatal(e)
	}
	return l, r
}
func TestAIPlanDeduplicationAndPersistence(t *testing.T) {
	l, r := aiFixture(t)
	set, ok := l.aiSet(r, r.Variants[0])
	if !ok {
		t.Fatal("set absent")
	}
	plan, e := l.aiPlan([]string{set.documentID(), set.documentID()})
	if e != nil || len(plan.Files) != 2 {
		t.Fatalf("%+v %v", plan, e)
	}
	expanded, e := l.expandDependencies([]string{set.documentID()})
	if e != nil || len(expanded) != 2 || expanded[1] != set.documentID() {
		t.Fatalf("bad order %v %v", expanded, e)
	}
	packages := l.aiCandidates()
	var blob Package
	for _, p := range packages {
		if p.Purpose == "ai-file" {
			blob = p
		}
	}
	if e = l.safe(blob.Path(), true); e != nil {
		t.Fatal(e)
	}
	if e = l.root.WriteFile(blob.Path(), []byte("model data"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = l.recordPackage(blob); e != nil {
		t.Fatal(e)
	}
	plan, e = l.aiPlan([]string{set.documentID()})
	if e != nil || plan.Download != set.Size {
		t.Fatalf("existing bytes not deducted %+v %v", plan, e)
	}
	l.aiLibrary.Store(nil)
	if _, ok = l.aiSet(r, r.Variants[0]); !ok {
		t.Fatal("registration lost on reload")
	}
	// A saved queue cannot smuggle an arbitrary download URL into this registry.
	raw, _ := l.definitionFile(aiRegistryPath)
	var registry aiRegistry
	_ = json.Unmarshal(raw, &registry)
	for k, v := range registry.Entries {
		v.Variants[0].Files[0].URL = "https://evil.example/engine.exe"
		registry.Entries[k] = v
	}
	raw, _ = json.Marshal(registry)
	if e = l.save(aiRegistryPath, raw); e != nil {
		t.Fatal(e)
	}
	l.aiLibrary.Store(nil)
	if len(l.aiCandidates()) != 0 {
		t.Fatal("untrusted persisted source accepted")
	}
}
func TestAISetCannotActivateWithoutRequiredFiles(t *testing.T) {
	l, r := aiFixture(t)
	set, _ := l.aiSet(r, r.Variants[0])
	if e := l.installTracked(context.Background(), set, nil, nil); e == nil {
		t.Fatal("activated incomplete set")
	}
	if _, e := l.root.Lstat(set.Path()); !os.IsNotExist(e) {
		t.Fatal("published incomplete set")
	}
}
func TestAIArchiveRejectsTraversalAndCorruption(t *testing.T) {
	for _, name := range []string{"../outside", "/outside", "C:/outside", "file:stream", "good/file.txt"} {
		f, e := os.CreateTemp(t.TempDir(), "archive-")
		if e != nil {
			t.Fatal(e)
		}
		z := zip.NewWriter(f)
		w, _ := z.Create(name)
		_, _ = w.Write([]byte("data"))
		_ = z.Close()
		e = checkAIArchive(context.Background(), f, "test.zip")
		f.Close()
		if (e == nil) != (name == "good/file.txt") {
			t.Fatalf("%s %v", name, e)
		}
	}
	f, _ := os.Create(filepath.Join(t.TempDir(), "broken.zip"))
	_, _ = f.WriteString("PK not an archive")
	if checkAIArchive(context.Background(), f, "test.zip") == nil {
		t.Fatal("corrupt zip accepted")
	}
	f.Close()
}
func TestAIMissingHashCannotTrustExistingFile(t *testing.T) {
	l, _ := aiFixture(t)
	p := Package{ID: "ai-library-file-" + aicatalog.Hash("x"), Purpose: "ai-file", URL: "https://huggingface.co/a/b/resolve/main/model.gguf", Size: 4, Digest: aicatalog.Hash("x"), AILocalHash: true}
	f, e := os.CreateTemp(t.TempDir(), "unverified-")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	_, _ = f.WriteString("data")
	if e = l.aiCheck(context.Background(), f, p, nil); !os.IsNotExist(e) {
		t.Fatalf("existing file gained source trust: %v", e)
	}
	if _, e = l.root.Lstat("Config/ai-local-hashes/" + p.ID + ".txt"); e == nil || !os.IsNotExist(e) && e != fs.ErrNotExist {
		t.Fatal("unexpected checksum")
	}
}

type aiRoundTrip func(*http.Request) (*http.Response, error)

func (f aiRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAIFullQueueStorageAndBuiltinRegistration(t *testing.T) {
	l, r := aiFixture(t)
	var buf bytes.Buffer
	buf.WriteString("GGUF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(3))
	_ = binary.Write(&buf, binary.LittleEndian, uint64(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint64(3))
	str := func(s string) { _ = binary.Write(&buf, binary.LittleEndian, uint64(len(s))); buf.WriteString(s) }
	for _, kv := range [][2]string{{"general.architecture", "llama"}, {"tokenizer.ggml.model", "llama"}, {"tokenizer.chat_template", "{{messages}}"}} {
		str(kv[0])
		_ = binary.Write(&buf, binary.LittleEndian, uint32(8))
		str(kv[1])
	}
	data := buf.Bytes()
	r.Variants[0].Files[0].Size = int64(len(data))
	r.Variants[0].Files[0].SHA256 = aicatalog.Hash(string(data))
	if e := l.aiStore(r); e != nil {
		t.Fatal(e)
	}
	set, _ := l.aiSet(r, r.Variants[0])
	before := http.DefaultTransport
	defer func() { http.DefaultTransport = before }()
	http.DefaultTransport = aiRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != r.Variants[0].Files[0].URL {
			return nil, fmt.Errorf("unexpected network request %s", req.URL.Host)
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
	})
	if e := l.SavePreferences(Preferences{Language: "nl", Connection: "auto", Preferred: []string{"nld"}, Countries: []string{}}); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	defer w.Close()
	if e := w.StartBatch([]string{set.documentID()}); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		state := w.State()
		if len(state.Failures) > 0 {
			t.Fatal(state.Failures)
		}
		if len(state.Queue) == 0 && state.Job.Status != "downloading" && state.Job.Status != "verifying" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e := l.aiSetReady(set); e != nil {
		t.Fatal("set not published", e)
	}
	models := l.libraryModels()
	id := "ai-library-model-" + r.Variants[0].Files[0].SHA256
	if _, ok := models[id]; !ok {
		t.Fatal("not registered for builtin AI")
	}
	plan, e := l.aiPlan([]string{set.documentID()})
	if e != nil || plan.Download != 0 {
		t.Fatalf("duplicate storage %+v %v", plan, e)
	}
	original := l.aiOptions()
	if original.Model != "" || !original.Automatic {
		t.Fatal("library changed default model")
	}
	if e = l.SetAI(AIOptions{Model: id}); e != nil {
		t.Fatal("existing AI settings cannot choose shared model", e)
	}
	// Selecting a shared model must remain scoped to one computer.
	if options, explicit := l.aiOptionsForHost(l.aiWarningHost(), "darwin"); !explicit || options.Model != id {
		t.Fatal("shared model preference not host-scoped")
	}
	if l.portableAIOptions().Model != "" {
		t.Fatal("rewrote portable preference")
	}
	saved, _ := l.aiOptionsForHost(l.aiWarningHost(), "darwin")
	registry := l.aiLibrary.Load()
	l.aiLibrary.Store(&aiRegistry{})
	saved.Personal = !saved.Personal
	if e = l.setAIForHost(saved, l.aiWarningHost(), "darwin", false); e != nil {
		t.Fatal("unavailable unchanged model blocked unrelated settings", e)
	}
	l.aiLibrary.Store(registry)
	// A different computer's saved choice also protects these shared bytes.
	if e = l.setAIForHost(AIOptions{Model: id}, strings.Repeat("b", 64), "linux", true); e != nil {
		t.Fatal(e)
	}
	if e = l.SetAI(AIOptions{}); e != nil {
		t.Fatal(e)
	}
	remove, e := l.aiRemovalPlan([]string{set.documentID()})
	if e != nil {
		t.Fatal(e)
	}
	if remove.Download != set.Size {
		t.Fatalf("active shared weights would be deleted: %d != %d", remove.Download, set.Size)
	}
	if _, e = w.aiRemove([]string{set.documentID()}, true); e != nil {
		t.Fatal(e)
	}
	if _, ok := l.libraryModels()[id]; !ok {
		t.Fatal("removed active shared model")
	}
}

func TestAIUpdateIncludesChangedDependenciesAtSameSourceVersion(t *testing.T) {
	l, r := aiFixture(t)
	old, _ := l.aiSet(r, r.Variants[0])
	all := l.aiCandidates()
	for _, p := range all {
		if p.Purpose == "ai-file" {
			_ = l.safe(p.Path(), true)
			_ = l.root.WriteFile(p.Path(), []byte("model data"), 0600)
			if e := l.recordPackage(p); e != nil {
				t.Fatal(e)
			}
		}
	}
	old, _ = l.document(old.documentID())
	if e := l.installTracked(context.Background(), old, nil, nil); e != nil {
		t.Fatal(e)
	}
	// Same upstream revision, a corrected metadata/dependency requirement.
	r.Card += "\nAdditional offline dependency note."
	time.Sleep(time.Millisecond)
	if e := l.aiStore(r); e != nil {
		t.Fatal(e)
	}
	rows, e := l.packageStates()
	if e != nil {
		t.Fatal(e)
	}
	updates := l.packageUpdates(rows, 1<<30)
	found := false
	for _, u := range updates {
		if u.Old.ID == old.documentID() {
			found = true
			if u.New.Size <= old.Size {
				t.Fatal("update size omits set/dependency bytes")
			}
		}
	}
	if !found {
		t.Fatal("same-release dependency update omitted")
	}
}

func TestAIBuiltinVolatileRuntimeCannotStartNewDownload(t *testing.T) {
	l, _ := aiFixture(t)
	all, _ := initialPackages()
	var engine Package
	for _, p := range all {
		if p.Purpose == "ai" && strings.Contains(p.URL, "github.com/ggml-org/llama.cpp/releases/download/b") {
			engine = p
			break
		}
	}
	if engine.ID == "" {
		t.Skip("no volatile legacy engine")
	}
	if aicatalog.EphemeralDownload(engine.URL) {
		t.Fatal("fixed numbered release incorrectly blocked")
	}
	engine.URL = "https://github.com/ggml-org/llama.cpp/releases/download/nightly/llama.zip"
	if e := l.installTracked(context.Background(), engine, nil, nil); !errors.Is(e, errAIEphemeral) {
		t.Fatalf("moving nightly alias accepted: %v", e)
	}
}

func TestAILibraryBuiltinWeightsReuseExistingPackage(t *testing.T) {
	l, entry := aiFixture(t)
	packages, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	var builtin Package
	for _, p := range packages {
		if modelID(p.ID) && !isOllamaCatalogModel(p.ID) && strings.HasSuffix(p.URL, ".gguf") {
			builtin = p
			break
		}
	}
	if builtin.ID == "" {
		t.Fatal("builtin GGUF absent")
	}
	file := &entry.Variants[0].Files[0]
	file.SHA256 = builtin.Digest
	file.Size = builtin.Size
	if err = l.aiStore(entry); err != nil {
		t.Fatal(err)
	}
	set, ok := l.aiSet(entry, entry.Variants[0])
	if !ok || set.Requires != builtin.ID {
		t.Fatalf("builtin identity not reused: %q", set.Requires)
	}
	for _, p := range l.aiCandidates() {
		if p.Purpose == "ai-file" && p.Digest == builtin.Digest {
			t.Fatal("duplicate weights registered")
		}
	}
}

func TestAICataloguePaginationDoesNotPersistDerivedPackageCopies(t *testing.T) {
	l, entry := aiFixture(t)
	entry.Card = strings.Repeat("Documentation. ", 17000)
	v := entry.Variants[0]
	entry.Variants = nil
	for i := range 110 {
		next := v
		next.ID = aicatalog.Hash(fmt.Sprint(i))
		next.Title = fmt.Sprintf("Variant %d", i)
		entry.Variants = append(entry.Variants, next)
	}
	if err := l.aiStore(entry); err != nil {
		t.Fatal("next page rejected because generated instructions are duplicated", err)
	}
	before := map[string]bool{}
	for _, p := range l.aiCandidates() {
		before[p.ID] = true
	}
	raw, err := l.definitionFile(aiRegistryPath)
	if err != nil || len(raw) > 1<<20 {
		t.Fatalf("catalogue should retain one source card, not a copy per package: bytes=%d err=%v", len(raw), err)
	}
	l.aiLibrary.Store(nil)
	after := l.aiCandidates()
	if len(after) != len(before) {
		t.Fatalf("package identities lost after reload: %d != %d", len(after), len(before))
	}
	for _, p := range after {
		if !before[p.ID] {
			t.Fatal("package identity changed after reload")
		}
	}
}

func TestAIBatchStorePreservesRecipeIdentity(t *testing.T) {
	l, first := aiFixture(t)
	before := map[string]bool{}
	for _, p := range l.aiCandidates() {
		before[p.ID] = true
	}
	second := first
	second.ID = "author/second"
	second.Name = "Second fixture"
	second.Variants = append([]aicatalog.Variant{}, first.Variants...)
	second.Variants[0].ID = aicatalog.Hash("second fixture")
	second.Variants[0].Files = append([]aicatalog.File{}, first.Variants[0].Files...)
	second.Variants[0].Files[0].URL = strings.Replace(second.Variants[0].Files[0].URL, "author/model", "author/second", 1)
	if err := l.aiStoreEntries([]aicatalog.Entry{first, second}); err != nil {
		t.Fatal(err)
	}
	after := map[string]bool{}
	for _, p := range l.aiCandidates() {
		after[p.ID] = true
	}
	for id := range before {
		if !after[id] {
			t.Fatal("batch changed an existing package identity")
		}
	}
	l.aiLibrary.Store(nil)
	reloaded := l.aiCandidates()
	if len(reloaded) != len(after) {
		t.Fatal("batch registration lost on reload")
	}
}

func TestAIRegistryBudgetIsSeparateFromSignedDefinitions(t *testing.T) {
	l, entry := aiFixture(t)
	before := map[string]bool{}
	for _, p := range l.aiCandidates() {
		before[p.ID] = true
	}
	entry.Variants = nil
	entry.Card = strings.Repeat("x", 12<<20)
	second := entry
	second.ID = "author/large-second"
	if err := l.aiStoreEntries([]aicatalog.Entry{entry, second}); err != nil {
		t.Fatal(err)
	}
	raw, err := l.aiRegistryFile()
	if err != nil || len(raw) <= definitionLimit {
		t.Fatalf("AI-specific catalogue budget not used: %d %v", len(raw), err)
	}
	if _, err = l.definitionFile(aiRegistryPath); err == nil {
		t.Fatal("ordinary signed-definition limit was weakened")
	}
	l.aiLibrary.Store(nil)
	ids := map[string]bool{}
	for _, p := range l.aiCandidates() {
		ids[p.ID] = true
	}
	for id := range before {
		if !ids[id] {
			t.Fatal("existing model identity lost after larger catalogue reload")
		}
	}
}
func TestAIRecipeMemoSurvivesFreshMetadataAndPreservesIdentity(t *testing.T) {
	l, r := aiFixture(t)
	v := r.Variants[0]
	first, ok := l.aiSet(r, v)
	if !ok {
		t.Fatal("missing fixture set")
	}
	cached := l.aiRegistry().recipeCache
	if _, ok = cached.Load(aiRecipeKey(r, v)); !ok {
		t.Fatal("recipe not memoized")
	}
	if err := l.aiStore(r); err != nil {
		t.Fatal(err)
	}
	if l.aiRegistry().recipeCache != cached {
		t.Fatal("unchanged metadata discarded recipe cache")
	}
	v.PackageID = first.documentID()
	v.Present = true
	v.Builtin = true
	again, ok := l.aiSet(r, v)
	if !ok || again.ID != first.ID {
		t.Fatal("display-only metadata changed recipe identity")
	}
	r.Card += "\nNew offline instruction."
	if err := l.aiStore(r); err != nil {
		t.Fatal(err)
	}
	changed, ok := l.aiSet(r, v)
	if !ok || changed.ID == first.ID {
		t.Fatal("changed card reused stale cached recipe")
	}
}

func TestUnchangedModelPopularityDoesNotRewriteRegistry(t *testing.T) {
	l, r := aiFixture(t)
	before, err := l.root.Stat(aiRegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	original := l.aiRegistry()
	r.Downloads += 100
	r.Likes += 10
	if err = l.aiStore(r); err != nil {
		t.Fatal(err)
	}
	after, err := l.root.Stat(aiRegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	if original != l.aiRegistry() || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("fresh popularity counters rebuilt unchanged manifests")
	}
}

func TestExistingAIMetadataDecorationTiming(t *testing.T) {
	source := os.Getenv("COD_AI_METADATA_FIXTURE")
	if source == "" {
		t.Skip("explicit metadata-only clone")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	l, _ := aiFixture(t)
	if err = l.save(aiRegistryPath, raw); err != nil {
		t.Fatal(err)
	}
	l.aiLibrary.Store(nil)
	start := time.Now()
	registry := l.aiRegistry()
	load := time.Since(start)
	var rows []aicatalog.Entry
	variants := 0
	for _, r := range registry.Entries {
		variants += len(r.Variants)
		if len(rows) < 30 && r.Source == "huggingface" {
			rows = append(rows, r)
		}
	}
	start = time.Now()
	shared := l.aiSharedModels()
	for _, r := range rows {
		l.aiDecorateShared(r, shared)
	}
	cold := time.Since(start)
	start = time.Now()
	shared = l.aiSharedModels()
	for _, r := range rows {
		l.aiDecorateShared(r, shared)
	}
	warm := time.Since(start)
	t.Logf("Metadata clone only: %d bytes, %d records / %d variants; initial load %v; first page processing %v; repeated %v", len(raw), len(registry.Entries), variants, load, cold, warm)
}

// Distributions remain opaque archives on the drive, including exFAT.
func TestAITarCaseDistinctMembersAndUnsafeArchives(t *testing.T) {
	for _, tc := range []struct {
		name    string
		members []string
		valid   bool
	}{
		{"Linux terminfo", []string{"python/share/terminfo/2/2621A", "python/share/terminfo/2/2621a"}, true},
		{"duplicate", []string{"python/bin/python", "python/bin/python"}, false},
		{"normalized duplicate", []string{"python/bin/python", "./python/bin/python"}, false},
		{"traversal", []string{"../outside"}, false},
		{"absolute", []string{"/outside"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "archive-")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			g := gzip.NewWriter(f)
			w := tar.NewWriter(g)
			for _, name := range tc.members {
				if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: 4}); err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write([]byte("data")); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := g.Close(); err != nil {
				t.Fatal(err)
			}
			if err := checkAIArchive(context.Background(), f, "python.tar.gz"); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}

// Read-only acceptance against real already-downloaded user-selected archives.
func TestExistingAIPythonArchives(t *testing.T) {
	dir := os.Getenv("COD_AI_STAGED_ARCHIVES")
	if dir == "" {
		t.Skip("explicit read-only archive fixture required")
	}
	for _, digest := range []string{"482ab7e324d42b0701f9ae88a8a86e9591b84a9a89d69e91d760796474609aad", "377068f63325422b75679c9c1b3f9a73d5630ea545b289cfe4bc6b969dfd1c20"} {
		t.Run(digest[:8], func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, digest+".part"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			st, err := f.Stat()
			if err != nil {
				t.Fatal(err)
			}
			if err := transfer.Check(f, st.Size(), digest, nil); err != nil {
				t.Fatal(err)
			}
			if err := checkAIArchive(context.Background(), f, "python.tar.gz"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAIArchiveQueueFailureRetryAndSharedDependency(t *testing.T) {
	l, r := aiFixture(t)
	var buf bytes.Buffer
	g := gzip.NewWriter(&buf)
	tw := tar.NewWriter(g)
	for _, name := range []string{"python/share/terminfo/2/2621A", "python/share/terminfo/2/2621a"} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: 4}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte("data"))
	}
	_ = tw.Close()
	_ = g.Close()
	data := buf.Bytes()
	r.Source = "engines"
	r.ID = "ggml-org/whisper.cpp"
	r.Variants[0].Files[0].URL = "https://github.com/ggml-org/whisper.cpp/releases/download/v1.0.0/python.tar.gz"
	r.Variants[0].Files[0].Name = "python.tar.gz"
	r.Variants[0].Files[0].Size = int64(len(data))
	r.Variants[0].Files[0].SHA256 = aicatalog.Hash(string(data))
	r.Variants[0].Format = "tar.gz"
	second := r.Variants[0]
	second.ID = aicatalog.Hash("second")
	second.Title = "second platform"
	r.Variants = append(r.Variants, second)
	if err := l.aiStore(r); err != nil {
		t.Fatal(err)
	}
	one, _ := l.aiSet(r, r.Variants[0])
	two, _ := l.aiSet(r, r.Variants[1])
	before := http.DefaultTransport
	defer func() { http.DefaultTransport = before }()
	var calls atomic.Int32
	http.DefaultTransport = aiRoundTrip(func(req *http.Request) (*http.Response, error) {
		payload := bytes.Clone(data)
		if calls.Add(1) == 1 {
			payload[0] ^= 255
		} // Failed checksum must not activate; retry redownloads.
		return &http.Response{StatusCode: 200, ContentLength: int64(len(payload)), Body: io.NopCloser(bytes.NewReader(payload)), Header: make(http.Header)}, nil
	})
	if err := l.SavePreferences(Preferences{Language: "nl", Connection: "auto", Preferred: []string{"nld"}, Countries: []string{}}); err != nil {
		t.Fatal(err)
	}
	w := NewKiwix(l)
	defer w.Close()
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			s := w.State()
			if len(s.Queue) == 0 && s.Job.Status != "downloading" && s.Job.Status != "verifying" {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("queue timeout")
	}
	if err := w.StartBatch([]string{one.documentID(), two.documentID()}); err != nil {
		t.Fatal(err)
	}
	wait()
	if len(w.State().Failures) != 3 {
		t.Fatalf("expected dependency and two blocked sets: %+v", w.State().Failures)
	}
	if l.aiSetReady(one) == nil || l.aiSetReady(two) == nil {
		t.Fatal("incomplete set activated")
	}
	if err := w.StartBatch([]string{one.documentID(), two.documentID()}); err != nil {
		t.Fatal(err)
	}
	wait()
	if len(w.State().Failures) != 0 {
		t.Fatal(w.State().Failures)
	}
	if err := l.aiSetReady(one); err != nil {
		t.Fatal(err)
	}
	if err := l.aiSetReady(two); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("shared dependency downloaded %d times", calls.Load())
	}
	plan, err := l.aiPlan([]string{one.documentID(), two.documentID()})
	if err != nil || plan.Download != 0 {
		t.Fatalf("duplicate download %+v %v", plan, err)
	}
}
