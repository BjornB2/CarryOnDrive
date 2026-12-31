//go:build cod_bundled_ai

package library

import (
	"errors"
	"io/fs"
	"net/http"
	"runtime"
	"testing"
)

func TestActualBundledRuntimeFreshOfflinePreparation(t *testing.T) {
	l := open(t, fixture(t))
	t.Cleanup(l.Close)
	setupTransport(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("embedded fresh preparation used network")
		return nil, fs.ErrPermission
	})
	if len(bundledIndexRuntimeArchive(e5BaseHostID())) == 0 || len(bundledIndexRuntimeArchive(e5HostRuntimeID())) == 0 {
		t.Fatal("native runtime missing")
	}
	if len(bundledIndexRuntimeArchive(aiE5ModelPackageID)) != 0 {
		t.Fatal("model embedded")
	}
	for target := range aiIndexManifestPins {
		if target != runtime.GOOS+"-"+runtime.GOARCH && len(bundledIndexRuntimeArchive("ai-e5-base-"+target)) != 0 {
			t.Fatal("foreign runtime unnecessarily embedded", target)
		}
	}
	if err := l.EnsureBundledIndexRuntime(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{e5BaseHostID(), e5HostRuntimeID()} {
		p, ok := aiSetupPackage(id)
		if !ok {
			t.Fatal(id)
		}
		if err := l.aiSetupStatus(p); err != nil {
			t.Fatal(id, err)
		}
		if _, err := l.root.Lstat(p.runtimeDirectory() + "/" + aiRuntimeNotice); err != nil {
			t.Fatal(id, "legal notice missing", err)
		}
	}
	w := NewKiwix(l)
	defer w.Close()
	if _, _, _, _, ok := w.indexRuntimeForModel(aiE5IndexModel); !ok {
		t.Fatal("E5-only base unavailable")
	}
	if _, _, _, _, ok := w.indexRuntimeForModel(aiIndexModel); ok {
		t.Fatal("E5-only base incorrectly presented as Nomic/chat runtime")
	}
	if _, err := l.root.Lstat("Apps/AI/indexer-" + runtime.GOOS + "-" + runtime.GOARCH); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("legacy runtime unexpectedly installed", err)
	}
	if _, err := l.root.Lstat(e5ModelDirectory); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("runtime preparation created model", err)
	}
	if err := l.EnsureBundledIndexRuntime(t.Context()); err != nil {
		t.Fatal("offline restart", err)
	}
}
