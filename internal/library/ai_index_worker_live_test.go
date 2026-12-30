package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit local acceptance against previously published runtime/model bytes.
// Uses only a temporary synthetic library. Never points at a user's index.
func TestIndexWorkerPublishedRuntimeAndOldDatabaseCompatibility(t *testing.T) {
	runtimeDir := os.Getenv("COD_INDEX_ACCEPT_RUNTIME")
	modelDir := os.Getenv("COD_INDEX_ACCEPT_MODELS")
	if runtimeDir == "" || modelDir == "" {
		t.Skip("isolated native acceptance opt-in")
	}
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	linkTree := func(source, destination string) {
		t.Helper()
		err := filepath.WalkDir(source, func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(source, name)
			if err != nil {
				return err
			}
			if source == modelDir && (rel == "manifests-v2" || strings.HasPrefix(filepath.ToSlash(rel), "manifests-v2/") || rel == filepath.FromSlash("manifests/v2") || strings.HasPrefix(filepath.ToSlash(rel), "manifests/v2/")) {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fs.ErrInvalid
			}
			out := filepath.Join(destination, rel)
			if entry.IsDir() {
				return os.MkdirAll(out, 0700)
			}
			if err = os.Link(name, out); err == nil {
				return nil
			}
			src, err := os.Open(name)
			if err != nil {
				return err
			}
			defer src.Close()
			st, err := src.Stat()
			if err != nil {
				return err
			}
			dst, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, st.Mode().Perm())
			if err != nil {
				return err
			}
			_, err = io.Copy(dst, src)
			closeErr := dst.Close()
			if err != nil {
				return err
			}
			return closeErr
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	base := filepath.Join(l.state.Path, "Apps", "AI", "indexer-darwin-arm64")
	linkTree(runtimeDir, base)
	linkTree(modelDir, filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource)))
	node, worker, helper, _, ok := w.indexRuntime()
	if !ok {
		t.Fatal("previously published pinned runtime rejected")
	}
	originalWorker, err := os.ReadFile(worker)
	if err != nil {
		t.Fatal(err)
	}
	modelStore, err := w.prepareCachedIndexModelStore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	modelFile := filepath.Join(modelStore, "blobs", "sha256-"+defaultIndexModelStorePins().ModelSHA256)
	modelInfo, err := os.Stat(modelFile)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(l.state.Path, "Library", "public-acceptance.txt")
	if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte("Synthetic immutable source only."), 0600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	pages := []string{}
	for i := 0; i < 32; i++ {
		pages = append(pages, fmt.Sprintf("Public fictional entry %d. The community archive keeps collection number %d in a separate labelled cabinet. This is a synthetic retrieval and checkpoint test, with no personal documents.", i, i))
	}
	cacheFile := filepath.Join(t.TempDir(), "pages.json")
	raw, _ := json.Marshal(pages)
	if err = os.WriteFile(cacheFile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	source := aiIndexSource{ID: "public-compatibility", Title: "Public compatibility fixture", File: file, Size: st.Size(), ModTime: st.ModTime().UnixNano(), Fingerprint: indexFingerprint("public-compatibility", st.Size(), st.ModTime().UnixNano()), Format: "TXT", CacheFile: cacheFile, Language: "eng"}
	dbDir := filepath.Join(l.state.Path, "Indexes", "AI", "sources")
	request := aiIndexWorkerRequest{Operation: "index", Root: l.state.Path, Sources: []aiIndexSource{source}, DBDir: dbDir, Helper: helper, ModelRoot: modelStore, Model: aiIndexModel, Dimensions: aiIndexDimensions}
	measurements := []map[string]any{}
	run := func(value aiIndexWorkerRequest, overlay bool) []byte {
		t.Helper()
		job := t.TempDir()
		data, _ := json.Marshal(value)
		requestFile := filepath.Join(job, "request.json")
		if err := os.WriteFile(requestFile, data, 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{}
		if overlay {
			loader, err := w.prepareIndexWorkerOverlay(job, worker)
			if err != nil {
				t.Fatal(err)
			}
			args = append(args, "--import", indexWorkerPreloadURL(loader))
		}
		args = append(args, worker, "--request", requestFile)
		cmd := exec.CommandContext(t.Context(), node, args...)
		cmd.Dir = base
		cmd.Env = append(os.Environ(), "OLLAMA_NO_CLOUD=1", "OLLAMA_NOPRUNE=1", "CARRYON_INDEX_JOB=0")
		start := time.Now()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("actual worker overlay=%v: %v: %s", overlay, err, out)
		}
		elapsed := time.Since(start)
		measurements = append(measurements, map[string]any{"overlay": overlay, "operation": value.Operation, "seconds": elapsed.Seconds()})
		t.Logf("actual pinned runtime overlay=%v operation=%s elapsed=%s", overlay, value.Operation, time.Since(start))
		return out
	}
	if out := run(request, false); !bytes.Contains(out, []byte(`"Stage":"complete"`)) {
		t.Fatalf("old worker did not finish: %s", out)
	}
	db := filepath.Join(dbDir, fmt.Sprintf("%x.sqlite", sha256.Sum256([]byte(source.ID))))
	before, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	// An existing completed database must not be renamed, rewritten or re-embedded.
	run(request, true)
	after, err := os.ReadFile(db)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("completed legacy database changed", err)
	}
	request.Operation = "query"
	request.Query = "community archive labelled cabinet"
	out := run(request, true)
	if !bytes.Contains(out, []byte(`"ID":"public-compatibility"`)) {
		t.Fatalf("old vectors no longer queryable: %s", out)
	}
	after, err = os.ReadFile(db)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("query modified legacy database", err)
	}
	// Reusing native preparations must not copy the large model after a real provider run.
	second, err := w.prepareCachedIndexModelStore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	modelAfter, err := os.Stat(modelFile)
	if err != nil || second != modelStore || !os.SameFile(modelInfo, modelAfter) {
		t.Fatal("provider run invalidated reusable pinned model bytes", err)
	}
	// Also exercise real inference through the new batched path in a fresh DB.
	request.Operation = "index"
	request.Query = ""
	request.DBDir = filepath.Join(l.state.Path, "Indexes", "AI", "fresh")
	freshOut := run(request, true)
	if !bytes.Contains(freshOut, []byte(`"Read":32`)) || !bytes.Contains(freshOut, []byte(`"Chunks":32`)) {
		t.Fatalf("fresh batching lost articles/chunks: %s", freshOut)
	}
	if matches, _ := filepath.Glob(db + ".previous-*"); len(matches) != 0 {
		t.Fatal("legacy compatible database archived", matches)
	}
	workerAfter, err := os.ReadFile(worker)
	if err != nil || !bytes.Equal(originalWorker, workerAfter) {
		t.Fatal("installed runtime changed", err)
	}
	if !w.verifyIndexRuntime("Apps/AI/indexer-darwin-arm64/", "node/bin/node", "sqlite-rag") {
		t.Fatal("pinned runtime no longer valid")
	}
	if os.Getenv("COD_INDEX_ACCEPT_BENCH") == "1" {
		for i, optimized := range []bool{false, true, true, false} {
			request.DBDir = filepath.Join(l.state.Path, "Indexes", "AI", fmt.Sprintf("balanced-%d", i))
			run(request, optimized)
		}
	}
	if report := os.Getenv("COD_INDEX_ACCEPT_REPORT"); report != "" {
		raw, _ := json.MarshalIndent(map[string]any{"result": "PASS", "oldDatabaseByteIdentical": true, "oldVectorsQueryable": true, "modelStoreReused": true, "measurements": measurements}, "", "  ")
		if e := os.WriteFile(report, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Log("PASS actual Nomic inference, pinned Node/libzim/helper, old complete DB byte preservation, old-vector query and native model cache reuse")
}
