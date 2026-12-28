package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func modelStoreHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func modelStoreFixture(t *testing.T, model []byte) (*Library, *Kiwix, indexModelStorePins, []byte) {
	t.Helper()
	l, w, _ := indexTestFixture(t)
	if model == nil {
		model = []byte("synthetic Nomic model")
	}
	types := []string{"application/vnd.docker.container.image.v1+json", "application/vnd.ollama.image.model", "application/vnd.ollama.image.license", "application/vnd.ollama.image.params"}
	contents := [][]byte{[]byte("synthetic config"), model, []byte("synthetic license"), []byte("synthetic params")}
	descriptors := make([]indexModelStoreDescriptor, 0, len(contents))
	for i, data := range contents {
		hash := modelStoreHash(data)
		if err := l.save(indexModelStoreSource+"/blobs/sha256-"+hash, data); err != nil {
			t.Fatal(err)
		}
		descriptors = append(descriptors, indexModelStoreDescriptor{MediaType: types[i], Digest: "sha256:" + hash, Size: int64(len(data))})
	}
	const legacyType = "application/vnd.docker.distribution.manifest.v2+json"
	fresh := indexModelStoreManifestData{SchemaVersion: 2, MediaType: legacyType, Config: descriptors[0], Layers: descriptors[1:]}
	freshRaw, err := json.Marshal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	legacyHash := modelStoreHash(freshRaw)
	if err = l.save(indexModelStoreSource+"/blobs/sha256-"+legacyHash, freshRaw); err != nil {
		t.Fatal(err)
	}
	migrated := fresh
	migrated.Layers = append(append([]indexModelStoreDescriptor{}, fresh.Layers...), indexModelStoreDescriptor{MediaType: legacyType, Digest: "sha256:" + legacyHash, Size: int64(len(freshRaw))})
	raw, err := json.Marshal(migrated)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.save(indexModelStoreSource+"/"+indexModelStoreManifest, raw); err != nil {
		t.Fatal(err)
	}
	pins := indexModelStorePins{ManifestSHA256: modelStoreHash(raw), LegacyManifestSHA256: legacyHash, LegacyManifestSize: int64(len(freshRaw)), ModelSHA256: modelStoreHash(model), ModelSize: int64(len(model))}
	return l, w, pins, raw
}

func modelStoreFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, e := os.Readlink(name)
			result[relative] = "symlink:" + target
			return e
		}
		raw, err := os.ReadFile(name)
		if err == nil {
			result[relative] = modelStoreHash(raw)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestIndexModelStoreCopiesOnlyPinnedLegacyFilesPrivately(t *testing.T) {
	l, w, pins, raw := modelStoreFixture(t, nil)
	base := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))
	v2 := filepath.Join(base, "manifests", "v2")
	if err := os.MkdirAll(v2, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "blobs", "sha256-"+pins.ModelSHA256), filepath.Join(v2, "provider-alias")); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	before := modelStoreFiles(t, base)
	job := t.TempDir()
	store, err := w.prepareIndexModelStoreWithPins(t.Context(), job, pins)
	if err != nil {
		t.Fatal(err)
	}
	if store != filepath.Join(job, "model-store") {
		t.Fatal("wrong private store", store)
	}
	after := modelStoreFiles(t, store)
	if len(after) != 6 {
		t.Fatalf("unexpected store files: %v", after)
	}
	for name := range after {
		if strings.Contains(name, "v2") {
			t.Fatal("provider alias copied", name)
		}
	}
	manifest, err := os.ReadFile(filepath.Join(store, filepath.FromSlash(indexModelStoreManifest)))
	if err != nil || !bytes.Equal(manifest, raw) {
		t.Fatal("legacy manifest changed", err)
	}
	sourceInfo, _ := os.Stat(filepath.Join(base, "blobs", "sha256-"+pins.ModelSHA256))
	destInfo, _ := os.Stat(filepath.Join(store, "blobs", "sha256-"+pins.ModelSHA256))
	if os.SameFile(sourceInfo, destInfo) {
		t.Fatal("model was linked to shared input")
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(store); info.Mode().Perm() != 0700 {
			t.Fatal("nonprivate store permissions")
		}
		if destInfo.Mode().Perm() != 0600 {
			t.Fatal("nonprivate blob permissions")
		}
	}
	if err = os.WriteFile(filepath.Join(store, "blobs", "sha256-"+pins.ModelSHA256), []byte("provider-private modification"), 0600); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, modelStoreFiles(t, base)) {
		t.Fatal("original model store changed")
	}
}

func TestIndexModelStoreRejectsCorruptInputWithoutSourceWrites(t *testing.T) {
	for _, kind := range []string{"manifest", "blob", "size", "missing"} {
		t.Run(kind, func(t *testing.T) {
			l, w, pins, _ := modelStoreFixture(t, nil)
			base := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))
			name := indexModelStoreSource + "/blobs/sha256-" + pins.ModelSHA256
			switch kind {
			case "manifest":
				if err := l.save(indexModelStoreSource+"/"+indexModelStoreManifest, []byte("unverified manifest")); err != nil {
					t.Fatal(err)
				}
			case "blob":
				if err := l.save(name, bytes.Repeat([]byte("?"), int(pins.ModelSize))); err != nil {
					t.Fatal(err)
				}
			case "size":
				if err := l.save(name, []byte("short")); err != nil {
					t.Fatal(err)
				}
			case "missing":
				if err := l.root.Remove(name); err != nil {
					t.Fatal(err)
				}
			}
			before := modelStoreFiles(t, base)
			job := t.TempDir()
			keep := filepath.Join(job, "keep")
			if err := os.WriteFile(keep, []byte("unrelated job data"), 0600); err != nil {
				t.Fatal(err)
			}
			path, err := w.prepareIndexModelStoreWithPins(t.Context(), job, pins)
			if err == nil || path != "" {
				t.Fatal("corruption accepted", path, err)
			}
			if _, err = os.Stat(filepath.Join(job, "model-store")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("failed store retained", err)
			}
			if got, err := os.ReadFile(keep); err != nil || string(got) != "unrelated job data" {
				t.Fatal("unrelated job data changed", err)
			}
			if !reflect.DeepEqual(before, modelStoreFiles(t, base)) {
				t.Fatal("source changed during rejected preparation")
			}
		})
	}
}

func TestIndexModelStoreRejectsUnsafeDescriptors(t *testing.T) {
	_, _, pins, raw := modelStoreFixture(t, nil)
	for _, kind := range []string{"traversal", "uppercase", "duplicate", "negative", "large-metadata", "wrong-model", "unknown-type", "extra-layer", "wrong-legacy-manifest", "missing-required-type"} {
		t.Run(kind, func(t *testing.T) {
			var m indexModelStoreManifestData
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "traversal":
				m.Layers[0].Digest = "sha256:../../outside"
			case "uppercase":
				m.Layers[0].Digest = strings.ToUpper(m.Layers[0].Digest)
			case "duplicate":
				m.Layers[2].Digest = m.Layers[1].Digest
			case "negative":
				m.Layers[1].Size = -1
			case "large-metadata":
				m.Layers[1].Size = 65537
			case "wrong-model":
				m.Layers[0].Digest = "sha256:" + strings.Repeat("0", 64)
			case "unknown-type":
				m.Layers[1].MediaType = "provider/new-model"
			case "extra-layer":
				m.Layers = append(m.Layers, m.Layers[0])
			case "wrong-legacy-manifest":
				m.Layers[3].Digest = "sha256:" + strings.Repeat("1", 64)
			case "missing-required-type":
				m.Layers[2].MediaType = "application/vnd.ollama.image.license"
			}
			changed, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			testPins := pins
			testPins.ManifestSHA256 = modelStoreHash(changed)
			if _, err = indexModelStoreDescriptors(changed, testPins); !errors.Is(err, fs.ErrInvalid) {
				t.Fatal("invalid descriptor accepted", err)
			}
		})
	}
}

func TestIndexModelStoreRejectsSymlinksAndSharedJobPaths(t *testing.T) {
	t.Run("blob-symlink", func(t *testing.T) {
		l, w, pins, _ := modelStoreFixture(t, nil)
		name := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource), "blobs", "sha256-"+pins.ModelSHA256)
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		external := filepath.Join(t.TempDir(), "external")
		if err := os.WriteFile(external, []byte("synthetic Nomic model"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, name); err != nil {
			t.Skip("symlink fixture unavailable", err)
		}
		before, err := os.ReadFile(external)
		if err != nil {
			t.Fatal(err)
		}
		if path, err := w.prepareIndexModelStoreWithPins(t.Context(), t.TempDir(), pins); err == nil || path != "" {
			t.Fatal("symlink blob accepted")
		}
		after, _ := os.ReadFile(external)
		if !bytes.Equal(before, after) {
			t.Fatal("symlink target changed")
		}
	})
	t.Run("job-symlink", func(t *testing.T) {
		_, w, pins, _ := modelStoreFixture(t, nil)
		target := t.TempDir()
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(target, alias); err != nil {
			t.Skip("symlink fixture unavailable", err)
		}
		if path, err := w.prepareIndexModelStoreWithPins(t.Context(), alias, pins); err == nil || path != "" {
			t.Fatal("symlink job accepted")
		}
		if files, _ := os.ReadDir(target); len(files) != 0 {
			t.Fatal("symlink job target changed")
		}
	})
	t.Run("library-job", func(t *testing.T) {
		l, w, pins, _ := modelStoreFixture(t, nil)
		if path, err := w.prepareIndexModelStoreWithPins(t.Context(), l.state.Path, pins); err == nil || path != "" {
			t.Fatal("shared library output accepted")
		}
		if _, err := os.Stat(filepath.Join(l.state.Path, "model-store")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("shared library was written")
		}
	})
}

type modelStorePartialCancel struct {
	context.Context
	stop       context.CancelFunc
	path       string
	size       int64
	sawPartial bool
}

func (c *modelStorePartialCancel) Err() error {
	if info, err := os.Stat(c.path); err == nil && info.Size() > 0 && info.Size() < c.size {
		c.sawPartial = true
		c.stop()
	}
	return c.Context.Err()
}

func TestIndexModelStoreCancellationCleansOnlyOwnPartialStore(t *testing.T) {
	l, w, pins, _ := modelStoreFixture(t, bytes.Repeat([]byte("synthetic-model-"), 100000))
	base := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))
	before := modelStoreFiles(t, base)
	job := t.TempDir()
	keep := filepath.Join(job, "keep")
	if err := os.WriteFile(keep, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	inner, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &modelStorePartialCancel{Context: inner, stop: cancel, path: filepath.Join(job, "model-store", "blobs", "sha256-"+pins.ModelSHA256), size: pins.ModelSize}
	path, err := w.prepareIndexModelStoreWithPins(ctx, job, pins)
	if path != "" || !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored", path, err)
	}
	if !ctx.sawPartial {
		t.Fatal("test did not cancel during a real partial model copy")
	}
	if _, err = os.Stat(filepath.Join(job, "model-store")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("partial store not removed", err)
	}
	if raw, err := os.ReadFile(keep); err != nil || string(raw) != "keep" {
		t.Fatal("unrelated job data removed", err)
	}
	if !reflect.DeepEqual(before, modelStoreFiles(t, base)) {
		t.Fatal("source changed on cancellation")
	}
}

func TestIndexModelStoreExistingTargetAndPreCancelledContext(t *testing.T) {
	_, w, pins, _ := modelStoreFixture(t, nil)
	job := t.TempDir()
	existing := filepath.Join(job, "model-store")
	if err := os.Mkdir(existing, 0700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(existing, "keep")
	if err := os.WriteFile(keep, []byte("owned elsewhere"), 0600); err != nil {
		t.Fatal(err)
	}
	if path, err := w.prepareIndexModelStoreWithPins(t.Context(), job, pins); path != "" || !errors.Is(err, fs.ErrExist) {
		t.Fatal("existing target overwritten", path, err)
	}
	if raw, err := os.ReadFile(keep); err != nil || string(raw) != "owned elsewhere" {
		t.Fatal("existing target was deleted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	empty := t.TempDir()
	if path, err := w.prepareIndexModelStore(ctx, empty); path != "" || !errors.Is(err, context.Canceled) {
		t.Fatal("pre-cancel ignored", path, err)
	}
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Fatal("pre-cancel created output")
	}
}

func TestIndexModelStoreAcceptsPinnedFreshThreeLayerInstallation(t *testing.T) {
	l, w, pins, _ := modelStoreFixture(t, nil)
	fresh, err := l.read(indexModelStoreSource + "/blobs/sha256-" + pins.LegacyManifestSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.save(indexModelStoreSource+"/"+indexModelStoreManifest, fresh); err != nil {
		t.Fatal(err)
	}
	// A fresh install has no migrated fourth manifest layer/blob.
	if err = l.root.Remove(indexModelStoreSource + "/blobs/sha256-" + pins.LegacyManifestSHA256); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(l.state.Path, filepath.FromSlash(indexModelStoreSource))
	before := modelStoreFiles(t, base)
	store, err := w.prepareIndexModelStoreWithPins(t.Context(), t.TempDir(), pins)
	if err != nil {
		t.Fatal(err)
	}
	files := modelStoreFiles(t, store)
	if len(files) != 5 {
		t.Fatal("fresh store should contain four blobs and legacy manifest", files)
	}
	raw, err := os.ReadFile(filepath.Join(store, filepath.FromSlash(indexModelStoreManifest)))
	if err != nil || !bytes.Equal(raw, fresh) {
		t.Fatal("fresh manifest not preserved", err)
	}
	if _, err = os.Stat(filepath.Join(store, "blobs", "sha256-"+pins.LegacyManifestSHA256)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("reconstructed an unnecessary migrated blob", err)
	}
	if !reflect.DeepEqual(before, modelStoreFiles(t, base)) {
		t.Fatal("fresh source modified")
	}
}
