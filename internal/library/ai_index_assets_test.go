package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestIndexAssetModelStoreReusesVerifiedBytesAndDropsOnlyPrivateAliases(t *testing.T) {
	l, w, pins, _ := modelStoreFixture(t, nil)
	original := modelStoreFiles(t, filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource)))
	first, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(first, "blobs", "sha256-"+pins.ModelSHA256)
	before, err := os.Stat(model)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(first, "manifests", "v2")
	if err = os.MkdirAll(alias, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(alias, "provider-alias"), []byte("untrusted generated alias"), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(model)
	if err != nil {
		t.Fatal(err)
	}
	if again != first || !os.SameFile(before, after) {
		t.Fatal("cache hit copied the large pinned blob")
	}
	if _, err = os.Lstat(alias); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("private aliases retained", err)
	}
	if got := modelStoreFiles(t, filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))); !reflect.DeepEqual(got, original) {
		t.Fatal("source tree changed")
	}
	root := filepath.Dir(first)
	l.indexAssets.close()
	if _, err = os.Lstat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("cache not removed", err)
	}
	if _, err = w.prepareCachedIndexModelStoreWithPins(t.Context(), pins); !errors.Is(err, fs.ErrClosed) {
		t.Fatal("closed cache accepted work", err)
	}
}

func TestIndexAssetModelStoreRejectsChangedSourceAndRebuildsChangedCache(t *testing.T) {
	for _, kind := range []string{"cached-bytes", "cached-symlink", "cached-hardlink", "source-valid-replacement", "source-corrupt", "source-missing", "source-symlink", "unexpected-cache-file"} {
		t.Run(kind, func(t *testing.T) {
			l, w, pins, _ := modelStoreFixture(t, nil)
			first, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
			if err != nil {
				t.Fatal(err)
			}
			cacheModel := filepath.Join(first, "blobs", "sha256-"+pins.ModelSHA256)
			sourceModel := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource), "blobs", "sha256-"+pins.ModelSHA256)
			valid, err := os.ReadFile(sourceModel)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "cached-bytes":
				err = os.WriteFile(cacheModel, []byte("corrupt cache"), 0600)
			case "cached-symlink":
				if err = os.Remove(cacheModel); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(sourceModel, cacheModel)
				if err != nil {
					t.Skip("symlink unavailable", err)
				}
			case "cached-hardlink":
				if err = os.Remove(cacheModel); err != nil {
					t.Fatal(err)
				}
				err = os.Link(sourceModel, cacheModel)
				if err != nil {
					t.Skip("hardlinks unavailable", err)
				}
			case "source-valid-replacement":
				if err = os.Remove(sourceModel); err != nil {
					t.Fatal(err)
				}
				err = os.WriteFile(sourceModel, valid, 0600)
			case "source-corrupt":
				err = os.WriteFile(sourceModel, []byte("corrupted source"), 0600)
			case "source-missing":
				err = os.Remove(sourceModel)
			case "source-symlink":
				outside := filepath.Join(t.TempDir(), "model")
				if err = os.WriteFile(outside, valid, 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.Remove(sourceModel); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(outside, sourceModel)
				if err != nil {
					t.Skip("symlink unavailable", err)
				}
			case "unexpected-cache-file":
				err = os.WriteFile(filepath.Join(first, "unexpected"), []byte("not pinned"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			second, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
			if kind == "source-corrupt" || kind == "source-missing" || kind == "source-symlink" {
				if err == nil || second != "" {
					t.Fatal("bad source reused cache", kind, second, err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if second == first {
					t.Fatal("changed cache/source was reused")
				}
				if _, err = os.Stat(filepath.Dir(first)); !errors.Is(err, fs.ErrNotExist) {
					t.Fatal("invalid old cache retained", err)
				}
				if got, err := os.ReadFile(filepath.Join(second, "blobs", "sha256-"+pins.ModelSHA256)); err != nil || !reflect.DeepEqual(got, valid) {
					t.Fatal("rebuilt bytes", err)
				}
			}
		})
	}
}

func TestIndexAssetCacheCancellationAndConcurrentClose(t *testing.T) {
	var cache indexAssetCache
	source := func(ctx context.Context) (map[string]indexAssetStamp, error) {
		return map[string]indexAssetStamp{}, ctx.Err()
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := cache.get(ctx, "fixture", source, func(context.Context, string) (string, error) {
		t.Fatal("cancelled preparation started")
		return "", nil
	}, true, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	started := make(chan string, 1)
	release := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		_, err := cache.get(t.Context(), "fixture", source, func(ctx context.Context, directory string) (string, error) {
			path := filepath.Join(directory, "prepared")
			if err := os.Mkdir(path, 0700); err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(path, "runner"), []byte("synthetic"), 0700); err != nil {
				return "", err
			}
			started <- directory
			<-release
			return path, nil
		}, true, false)
		finished <- err
	}()
	directory := <-started
	closed := make(chan struct{})
	go func() { cache.close(); close(closed) }()
	deadline := time.Now().Add(time.Second)
	for !cache.closed.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !cache.closed.Load() {
		t.Fatal("close did not prevent new work")
	}
	close(release)
	if err := <-finished; !errors.Is(err, fs.ErrClosed) {
		t.Fatal("concurrent close published an asset", err)
	}
	<-closed
	if _, err := os.Stat(directory); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("partial cache leaked", err)
	}
}

func TestIndexAssetCacheSerializesPreparationAndHashesExecutableBytes(t *testing.T) {
	var cache indexAssetCache
	t.Cleanup(cache.close)
	source := func(ctx context.Context) (map[string]indexAssetStamp, error) {
		return map[string]indexAssetStamp{}, ctx.Err()
	}
	calls := 0
	prepare := func(ctx context.Context, directory string) (string, error) {
		calls++
		path := filepath.Join(directory, "prepared")
		if err := os.Mkdir(path, 0700); err != nil {
			return "", err
		}
		return path, os.WriteFile(filepath.Join(path, "runner"), []byte("trusted runner"), 0700)
	}
	var wg sync.WaitGroup
	results := make(chan string, 8)
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			path, err := cache.get(t.Context(), "fixture", source, prepare, true, false)
			results <- path
			errs <- err
		})
	}
	wg.Wait()
	close(results)
	close(errs)
	var first string
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for path := range results {
		if first == "" {
			first = path
		}
		if path != first {
			t.Fatal("concurrent preparation duplicated cache")
		}
	}
	if calls != 1 {
		t.Fatal("prepare calls", calls)
	}
	file := filepath.Join(first, "runner")
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	// Same size and restored mtime must not hide a changed cached executable.
	if err = os.WriteFile(file, []byte("altered runner"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(file, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, err := cache.get(t.Context(), "fixture", source, prepare, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if after == first || calls != 2 {
		t.Fatal("mutated executable reused")
	}
}

func TestIndexAssetCacheCancelledPreparationCleansDirectory(t *testing.T) {
	var cache indexAssetCache
	t.Cleanup(cache.close)
	ctx, cancel := context.WithCancel(t.Context())
	var directory string
	source := func(ctx context.Context) (map[string]indexAssetStamp, error) {
		return map[string]indexAssetStamp{}, ctx.Err()
	}
	_, err := cache.get(ctx, "fixture", source, func(ctx context.Context, root string) (string, error) {
		directory = root
		path := filepath.Join(root, "prepared")
		if err := os.Mkdir(path, 0700); err != nil {
			return "", err
		}
		cancel()
		return path, nil
	}, true, false)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("cancelled directory leaked", err)
	}
}

func TestIndexAssetRunnerPreservesOnlyInternalSharedLibraryAliases(t *testing.T) {
	var cache indexAssetCache
	t.Cleanup(cache.close)
	source := func(ctx context.Context) (map[string]indexAssetStamp, error) {
		return map[string]indexAssetStamp{}, ctx.Err()
	}
	symlinkUnavailable := false
	prepare := func(ctx context.Context, directory string) (string, error) {
		path := filepath.Join(directory, "runner")
		if err := os.Mkdir(path, 0700); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(path, "libexample.so.1"), []byte("verified library bytes"), 0700); err != nil {
			return "", err
		}
		if err := os.Symlink("libexample.so.1", filepath.Join(path, "libexample.so")); err != nil {
			symlinkUnavailable = true
			return "", err
		}
		return path, nil
	}
	first, err := cache.get(t.Context(), "runner", source, prepare, true, false)
	if err != nil {
		if symlinkUnavailable {
			t.Skip("shared library aliases unavailable", err)
		}
		t.Fatal(err)
	}
	second, err := cache.get(t.Context(), "runner", source, prepare, true, false)
	if err != nil || second != first {
		t.Fatal("valid shared library alias not reused", err)
	}
	outside := filepath.Join(t.TempDir(), "liboutside.so")
	if err = os.WriteFile(outside, []byte("untrusted library"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(first, "libexample.so")
	if err = os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(outside, alias); err != nil {
		t.Fatal(err)
	}
	third, err := cache.get(t.Context(), "runner", source, prepare, true, false)
	if err != nil || third == first {
		t.Fatal("escaping alias not replaced", err)
	}
	target, err := os.Readlink(filepath.Join(third, "libexample.so"))
	if err != nil || target != "libexample.so.1" {
		t.Fatal("trusted alias missing", err)
	}
	bytes, err := os.ReadFile(outside)
	if err != nil || string(bytes) != "untrusted library" {
		t.Fatal("external target changed", err)
	}
}

func TestIndexAssetCachedFallbackAbsentAndCancelled(t *testing.T) {
	_, w, _ := indexTestFixture(t)
	if path, err := w.prepareCachedIndexEmbeddingRunner(t.Context()); path != "" || err != nil {
		t.Fatal("absent optional runtime blocks primary", path, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if path, err := w.prepareCachedIndexEmbeddingRunner(ctx); path != "" || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled fallback preparation", path, err)
	}
}

func TestIndexAssetModelStoreDropsCurrentProviderAliasesWithoutFollowingLinks(t *testing.T) {
	l, w, pins, _ := modelStoreFixture(t, nil)
	sourceRoot := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))
	sourceAlias := filepath.Join(sourceRoot, "manifests-v2", "ollama.com", "library", "nomic-embed-text", "v1.5")
	if err := os.MkdirAll(filepath.Dir(sourceAlias), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourceAlias, []byte("original provider alias must stay unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	original := modelStoreFiles(t, sourceRoot)
	first, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(first, "blobs", "sha256-"+pins.ModelSHA256)
	before, err := os.Stat(model)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "sentinel")
	if err = os.WriteFile(outside, []byte("external bytes must stay unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(first, "manifests-v2", "ollama.com", "library", "nomic-embed-text", "v1.5")
	if err = os.MkdirAll(filepath.Dir(alias), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(outside, alias); err != nil {
		// Windows may lack symlink permission. It still exercises the same known
		// alias namespace cleanup using a generated provider file.
		if err = os.WriteFile(alias, []byte("private provider alias"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	second, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(model)
	if err != nil {
		t.Fatal(err)
	}
	if second != first || !os.SameFile(before, after) {
		t.Fatal("current provider alias caused pinned model recopy")
	}
	if _, err = os.Lstat(filepath.Join(first, "manifests-v2")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("current provider aliases retained", err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "external bytes must stay unchanged" {
		t.Fatal("followed external alias", err)
	}
	if got := modelStoreFiles(t, sourceRoot); !reflect.DeepEqual(got, original) {
		t.Fatal("original aliases/source changed")
	}
	// A provider can also replace the whole alias namespace with a symlink.
	if err = os.Symlink(filepath.Dir(outside), filepath.Join(first, "manifests-v2")); err == nil {
		third, e := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
		if e != nil || third != first {
			t.Fatal("namespace symlink caused recopy", e)
		}
		if data, e := os.ReadFile(outside); e != nil || string(data) != "external bytes must stay unchanged" {
			t.Fatal("followed namespace symlink", e)
		}
	}
}

func TestIndexAssetModelStoreDropsOnlyPrivateProviderMetadata(t *testing.T) {
	l, w, pins, _ := modelStoreFixture(t, nil)
	sourceRoot := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))
	sourceMeta := filepath.Join(sourceRoot, "metadata", "sha256-"+pins.ModelSHA256+".json")
	if err := os.MkdirAll(filepath.Dir(sourceMeta), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourceMeta, []byte("original metadata must remain untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	original := modelStoreFiles(t, sourceRoot)
	first, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(first, "blobs", "sha256-"+pins.ModelSHA256)
	before, err := os.Stat(model)
	if err != nil {
		t.Fatal(err)
	}
	privateMeta := filepath.Join(first, "metadata", "sha256-"+pins.ModelSHA256+".json")
	if err = os.MkdirAll(filepath.Dir(privateMeta), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(privateMeta, []byte(`{"provider":"derived"}`), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(model)
	if err != nil {
		t.Fatal(err)
	}
	if second != first || !os.SameFile(before, after) {
		t.Fatal("derived metadata caused large model recopy")
	}
	if _, err = os.Lstat(filepath.Join(first, "metadata")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("private derived metadata retained", err)
	}
	if got := modelStoreFiles(t, sourceRoot); !reflect.DeepEqual(got, original) {
		t.Fatal("original metadata/source changed")
	}
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "sentinel")
	if err = os.WriteFile(sentinel, []byte("outside directory must remain untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(outside, filepath.Join(first, "metadata")); err == nil {
		third, e := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
		if e != nil || third != first {
			t.Fatal("metadata namespace symlink caused recopy", e)
		}
		if data, e := os.ReadFile(sentinel); e != nil || string(data) != "outside directory must remain untouched" {
			t.Fatal("followed metadata namespace symlink", e)
		}
	}
	// An unrecognized provider directory still cannot be trusted or reused.
	if err = os.Mkdir(filepath.Join(first, "unknown-metadata"), 0700); err != nil {
		t.Fatal(err)
	}
	fourth, err := w.prepareCachedIndexModelStoreWithPins(t.Context(), pins)
	if err != nil || fourth == first {
		t.Fatal("unrecognized cache metadata was accepted", err)
	}
}
