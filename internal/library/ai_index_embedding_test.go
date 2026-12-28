package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIndexEmbeddingRecoveryUsesOnlyInstalledVerifiedArchive(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	dir := t.TempDir()
	path, err := w.prepareIndexEmbeddingRunner(t.Context(), dir)
	if err != nil || path != "" {
		t.Fatalf("missing optional runtime: path=%q err=%v", path, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "embedding-runner")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing runtime created executable directory", err)
	}
	p, ok := aiPackages()[engineID(false)]
	if !ok {
		t.Skip("no runtime on this platform")
	}
	if err = l.save(p.Path(), []byte("untrusted incomplete runtime")); err != nil {
		t.Fatal(err)
	}
	path, err = w.prepareIndexEmbeddingRunner(t.Context(), dir)
	if err == nil || path != "" {
		t.Fatal("unverified archive accepted", path, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "embedding-runner")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unverified archive was unpacked", err)
	}
}
func TestIndexEmbeddingRecoveryHonoursCancelledContext(t *testing.T) {
	_, w, _ := indexTestFixture(t)
	ctx, stop := context.WithCancel(t.Context())
	stop()
	path, err := w.prepareIndexEmbeddingRunner(ctx, t.TempDir())
	if path != "" || !errors.Is(err, context.Canceled) {
		t.Fatal(path, err)
	}
}
