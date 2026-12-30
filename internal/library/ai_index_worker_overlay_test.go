package library

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIndexWorkerPreloadURLPreservesNativeAndUNCPaths(t *testing.T) {
	unc := indexWorkerPreloadURL(filepath.FromSlash("//server/share/test folder/preload.mjs"))
	u, e := url.Parse(unc)
	if e != nil || u.Host != "server" || u.Path != "/share/test folder/preload.mjs" {
		t.Fatalf("UNC preload lost its host/path: %s: %v", unc, e)
	}
	local := indexWorkerPreloadURL(filepath.Join(t.TempDir(), "test folder", "preload.mjs"))
	u, e = url.Parse(local)
	if e != nil || u.Scheme != "file" || u.Host != "" || !strings.HasSuffix(u.Path, "/test folder/preload.mjs") {
		t.Fatalf("local preload path changed: %s: %v", local, e)
	}
}

func TestIndexWorkerApplicationCodeMatchesReviewedTools(t *testing.T) {
	for _, name := range []string{"worker.mjs", "e5-embedding.mjs", "index-batch.mjs", "embedding-diagnostics.mjs", "embedding-performance.mjs", "embedding-runner.mjs"} {
		actual, e := indexWorkerCode.ReadFile("index-worker/" + name)
		if e != nil {
			t.Fatal(e)
		}
		reviewed, e := os.ReadFile(filepath.Join("..", "..", "tools", "ai-index", name))
		if e != nil || !bytes.Equal(actual, reviewed) {
			t.Fatalf("embedded orchestration differs from reviewed source: %s: %v", name, e)
		}
	}
}

func TestIndexWorkerOverlayKeepsPinnedRuntimeUnchanged(t *testing.T) {
	node := os.Getenv("COD_INDEX_TEST_NODE")
	if node == "" {
		var e error
		node, e = exec.LookPath("node")
		if e != nil {
			t.Skip("Node is an optional runtime dependency")
		}
	}
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	for _, binding := range []string{"@openzim/libzim", "@leonsilicon/napi-libzim"} {
		t.Run(binding, func(t *testing.T) {
			dir := filepath.Join(l.state.Path, "Apps", "AI", strings.ReplaceAll(binding, "/", "-"))
			if e := os.MkdirAll(dir, 0700); e != nil {
				t.Fatal(e)
			}
			worker := filepath.Join(dir, "worker.mjs")
			original := []byte("import {Archive} from '" + binding + "'; throw Error('old worker must not execute');")
			if e := os.WriteFile(worker, original, 0600); e != nil {
				t.Fatal(e)
			}
			pkg := filepath.Join(dir, "node_modules", filepath.FromSlash(binding))
			if e := os.MkdirAll(pkg, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"type":"module","exports":"./index.mjs"}`), 0600); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(pkg, "index.mjs"), []byte("export class Archive{constructor(){throw Error('no archive read expected')}}"), 0600); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(dir, "extractor.mjs"), []byte("export class ZIMExtractionService{};export class TokenChunker{};export function extractStructuredContent(){};export function dedupeZimChunks(){};export function chunkTextHash(){};"), 0600); e != nil {
				t.Fatal(e)
			}
			job := t.TempDir()
			loader, e := w.prepareIndexWorkerOverlay(job, worker)
			if e != nil {
				t.Fatal(e)
			}
			request := aiIndexWorkerRequest{Model: aiIndexModel, Dimensions: aiIndexDimensions, Operation: "query", Sources: []aiIndexSource{}, Query: "public fixture", DBDir: filepath.Join(job, "absent-db"), Helper: filepath.Join(job, "absent-helper"), ModelRoot: filepath.Join(job, "absent-model")}
			raw, _ := json.Marshal(request)
			requestFile := filepath.Join(job, "request.json")
			if e = os.WriteFile(requestFile, raw, 0600); e != nil {
				t.Fatal(e)
			}
			cmd := exec.CommandContext(t.Context(), node, "--import", indexWorkerPreloadURL(loader), worker, "--request", requestFile)
			out, e := cmd.CombinedOutput()
			if e != nil || !bytes.Contains(out, []byte(`"Complete":true`)) {
				t.Fatalf("overlay: %v: %s", e, out)
			}
			after, e := os.ReadFile(worker)
			if e != nil || !bytes.Equal(original, after) {
				t.Fatal("installed runtime modified", e)
			}
			for _, name := range []string{request.DBDir, request.ModelRoot} {
				if _, e := os.Stat(name); !os.IsNotExist(e) {
					t.Fatalf("read-only query created %s", name)
				}
			}
		})
	}
}

func TestIndexWorkerOverlayRejectsUnknownOrExternalRuntime(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	outside := filepath.Join(t.TempDir(), "worker.mjs")
	if e := os.WriteFile(outside, []byte("import {Archive} from '@openzim/libzim';"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := w.prepareIndexWorkerOverlay(t.TempDir(), outside); e == nil {
		t.Fatal("external runtime accepted")
	}
	unknown := filepath.Join(l.state.Path, "unknown.mjs")
	if e := os.WriteFile(unknown, []byte("unrecognized runtime"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := w.prepareIndexWorkerOverlay(t.TempDir(), unknown); e == nil {
		t.Fatal("unrecognized binding accepted")
	}
}
