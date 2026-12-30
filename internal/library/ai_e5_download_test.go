package library

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestE5DownloadChoicesKeepLegacyPinsSeparate(t *testing.T) {
	choices := e5DownloadPackages()
	if len(choices) != 6 || len(aiRuntimePackages) != 5 {
		t.Fatal("E5 replaced legacy runtime definitions")
	}
	seen := map[string]bool{}
	for _, p := range choices {
		if seen[p.ID] || !strings.HasPrefix(p.ID, "ai-e5-") || p.Size <= 0 || p.UnpackedSize <= 0 || !validIndexModelStoreHash(p.Digest) {
			t.Fatalf("invalid choice: %+v", p)
		}
		seen[p.ID] = true
		if _, ok := aiRuntimePackages[p.ID]; ok {
			t.Fatal("E5 overwrote a legacy pin")
		}
		if p.DownloadAvailable == nil || *p.DownloadAvailable != aiE5Downloads.Published {
			t.Fatal("download availability bypassed publication gate")
		}
		if got, ok := e5SetupPackage(p.ID); !ok || got.Digest != p.Digest {
			t.Fatal("choice lookup differs")
		}
	}
	if !seen[aiE5ModelPackageID] || !seen[e5HostRuntimeID()] {
		t.Fatal("model/host runtime choice missing")
	}
	if _, ok := e5SetupPackage(aiNomicPackageID); ok {
		t.Fatal("legacy model reclassified as E5")
	}
	if defaultIndexModelStorePins().ModelSHA256 != "970aa74c0a90ef7482477cf803618e776e173c007bf957f635f1015bfcfef0e6" {
		t.Fatal("legacy Nomic model bytes changed")
	}
}

func TestE5ReadinessDoesNotDownloadOrCreateMaterial(t *testing.T) {
	l := open(t, fixture(t))
	t.Cleanup(l.Close)
	if err := l.e5Status(context.Background()); err == nil {
		t.Fatal("empty installation reported E5 ready")
	}
	for _, base := range []string{e5ModelDirectory, e5RuntimeDirectory()} {
		if _, err := l.root.Lstat(base); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("readiness created material: %s (%v)", base, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.e5Status(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("readiness ignored cancellation: %v", err)
	}
}
