package library

import (
	"carryondrive/internal/transfer"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// Prepared assets belong to one Library session on native internal storage.
// They contain no source text or index databases and are removed after the
// active worker has stopped. Model bytes are still rehashed by every worker.
type indexAssetCache struct {
	mu      sync.Mutex
	closed  atomic.Bool
	entries map[string]indexAssetEntry
}
type indexAssetEntry struct {
	directory, path  string
	owner            fs.FileInfo
	source, prepared map[string]indexAssetStamp
}
type indexAssetStamp struct {
	info   fs.FileInfo
	digest string
}

func sameIndexAssetStamps(a, b map[string]indexAssetStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for name, old := range a {
		now, ok := b[name]
		if !ok || !os.SameFile(old.info, now.info) || old.info.Mode() != now.info.Mode() || (!old.info.IsDir() && (old.info.Size() != now.info.Size() || !old.info.ModTime().Equal(now.info.ModTime()) || old.digest != now.digest)) {
			return false
		}
	}
	return true
}
func indexAssetFileStamp(ctx context.Context, root *os.Root, name string, hashAll, singleLink bool) (indexAssetStamp, error) {
	if err := ctx.Err(); err != nil {
		return indexAssetStamp{}, err
	}
	before, err := root.Lstat(name)
	if err != nil {
		return indexAssetStamp{}, err
	}
	if !before.Mode().IsRegular() {
		return indexAssetStamp{}, fs.ErrInvalid
	}
	f, err := root.Open(name)
	if err != nil {
		return indexAssetStamp{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return indexAssetStamp{}, err
	}
	if !os.SameFile(before, opened) || (singleLink && !transfer.SingleLink(f)) {
		return indexAssetStamp{}, fs.ErrInvalid
	}
	result := indexAssetStamp{info: opened}
	if hashAll || opened.Size() <= 65536 {
		h := sha256.New()
		if _, err = io.Copy(h, indexModelStoreReader{ctx: ctx, reader: f}); err != nil {
			return indexAssetStamp{}, err
		}
		result.digest = hex.EncodeToString(h.Sum(nil))
	}
	after, err := root.Lstat(name)
	if err != nil || !os.SameFile(opened, after) || after.Size() != opened.Size() || !after.ModTime().Equal(opened.ModTime()) {
		return indexAssetStamp{}, fs.ErrInvalid
	}
	return result, ctx.Err()
}
func indexAssetTree(ctx context.Context, directory string, hashAll bool, expected map[string]indexAssetStamp) (map[string]indexAssetStamp, error) {
	info, err := os.Lstat(directory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fs.ErrInvalid
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	bound, err := root.Stat(".")
	if err != nil || !os.SameFile(info, bound) {
		return nil, fs.ErrInvalid
	}
	out := map[string]indexAssetStamp{".": {info: info}}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if expected != nil {
			old, ok := expected[name]
			if !ok {
				return fs.ErrInvalid
			}
			now, e := root.Lstat(name)
			if e != nil {
				return e
			}
			if !os.SameFile(old.info, now) || old.info.Mode() != now.Mode() || (!now.IsDir() && (old.info.Size() != now.Size() || !old.info.ModTime().Equal(now.ModTime()))) {
				return fs.ErrInvalid
			}
		}
		if entry.Type()&os.ModeSymlink != 0 {
			// unpackAI intentionally permits flat, relative shared-library
			// aliases. Preserve those only for the verified runner cache.
			if !hashAll || filepath.Dir(name) != "." {
				return fs.ErrInvalid
			}
			target, e := root.Readlink(name)
			if e != nil {
				return e
			}
			if target == "." || target == ".." || filepath.Base(target) != target || (!strings.HasSuffix(target, ".dylib") && !strings.Contains(target, ".so")) {
				return fs.ErrInvalid
			}
			st, e := root.Lstat(name)
			if e != nil {
				return e
			}
			resolved, e := root.Stat(name)
			if e != nil || !resolved.Mode().IsRegular() {
				return fs.ErrInvalid
			}
			out[name] = indexAssetStamp{info: st, digest: "link:" + target}
			return nil
		}
		if entry.IsDir() {
			st, e := root.Lstat(name)
			if e != nil {
				return e
			}
			out[name] = indexAssetStamp{info: st}
			return nil
		}
		st, e := indexAssetFileStamp(ctx, root, name, hashAll, true)
		if e != nil {
			return e
		}
		out[name] = st
		return nil
	})
	return out, err
}

// Drop only provider-created aliases from our own native store. Aliases on the
// removable source tree are never copied, followed or changed.
func clearIndexAssetAliases(directory string, expected fs.FileInfo) error {
	st, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fs.ErrInvalid
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	bound, err := root.Stat(".")
	if err != nil || !os.SameFile(bound, expected) {
		return fs.ErrInvalid
	}
	// Ollama 0.40 uses a root manifests-v2 namespace; earlier runtimes used
	// manifests/v2. Both are provider-owned aliases, never canonical inputs.
	if err = root.RemoveAll("manifests-v2"); err != nil {
		return err
	}
	// Native providers also cache derived model metadata. It is not pinned
	// input and must not make an otherwise unchanged session cache miss.
	if err = root.RemoveAll("metadata"); err != nil {
		return err
	}
	st, err = root.Lstat("manifests")
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fs.ErrInvalid
	}
	manifests, err := root.OpenRoot("manifests")
	if err != nil {
		return err
	}
	defer manifests.Close()
	return manifests.RemoveAll("v2")
}

func (c *indexAssetCache) get(ctx context.Context, key string, source func(context.Context) (map[string]indexAssetStamp, error), prepare func(context.Context, string) (string, error), hashAll, aliases bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if c.closed.Load() {
		return "", fs.ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed.Load() {
		return "", fs.ErrClosed
	}
	current, err := source(ctx)
	if err != nil {
		if ctx.Err() == nil {
			if entry, ok := c.entries[key]; ok {
				_ = os.RemoveAll(entry.directory)
				delete(c.entries, key)
			}
		}
		return "", err
	}
	if entry, ok := c.entries[key]; ok {
		owner, ownerErr := os.Lstat(entry.directory)
		valid := ownerErr == nil && owner.IsDir() && owner.Mode() == entry.owner.Mode() && owner.Mode()&os.ModeSymlink == 0 && os.SameFile(entry.owner, owner) && sameIndexAssetStamps(entry.source, current)
		if valid && aliases {
			valid = clearIndexAssetAliases(entry.path, entry.prepared["."].info) == nil
		}
		if valid {
			prepared, e := indexAssetTree(ctx, entry.path, hashAll, entry.prepared)
			valid = e == nil && sameIndexAssetStamps(entry.prepared, prepared)
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		if valid {
			return entry.path, nil
		}
		_ = os.RemoveAll(entry.directory)
		delete(c.entries, key)
	}
	directory, err := os.MkdirTemp("", "carryon-index-assets-")
	if err != nil {
		return "", err
	}
	owner, err := os.Lstat(directory)
	if err != nil {
		_ = os.RemoveAll(directory)
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(directory)
		}
	}()
	path, err := prepare(ctx, directory)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if !indexModelStoreWithin(directory, path) || path == directory {
		return "", fs.ErrInvalid
	}
	prepared, err := indexAssetTree(ctx, path, hashAll, nil)
	if err != nil {
		return "", err
	}
	after, err := source(ctx)
	if err != nil {
		return "", err
	}
	if !sameIndexAssetStamps(current, after) {
		return "", fs.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if c.closed.Load() {
		return "", fs.ErrClosed
	}
	if c.entries == nil {
		c.entries = map[string]indexAssetEntry{}
	}
	c.entries[key] = indexAssetEntry{directory: directory, path: path, owner: owner, source: after, prepared: prepared}
	keep = true
	return path, nil
}
func (c *indexAssetCache) close() {
	c.closed.Store(true)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range c.entries {
		_ = os.RemoveAll(entry.directory)
	}
	c.entries = nil
}
func (w *Kiwix) indexModelStoreAssetSource(ctx context.Context, pins indexModelStorePins) (map[string]indexAssetStamp, error) {
	name := indexModelStoreSource + "/" + indexModelStoreManifest
	if err := w.l.safe(name, false); err != nil {
		return nil, err
	}
	raw, err := w.l.read(name)
	if err != nil {
		return nil, err
	}
	descriptors, err := indexModelStoreDescriptors(raw, pins)
	if err != nil {
		return nil, err
	}
	names := []string{name}
	for _, d := range descriptors {
		names = append(names, indexModelStoreSource+"/blobs/sha256-"+strings.TrimPrefix(d.Digest, "sha256:"))
	}
	out := map[string]indexAssetStamp{}
	for _, name := range names {
		if err := w.l.safe(name, false); err != nil {
			return nil, err
		}
		stamp, err := indexAssetFileStamp(ctx, w.l.root, name, false, false)
		if err != nil {
			return nil, err
		}
		out[name] = stamp
	}
	return out, nil
}
func (w *Kiwix) prepareCachedIndexModelStoreWithPins(ctx context.Context, pins indexModelStorePins) (string, error) {
	return w.l.indexAssets.get(ctx, "model-store", func(ctx context.Context) (map[string]indexAssetStamp, error) {
		return w.indexModelStoreAssetSource(ctx, pins)
	}, func(ctx context.Context, temp string) (string, error) {
		return w.prepareIndexModelStoreWithPins(ctx, temp, pins)
	}, false, true)
}
func (w *Kiwix) prepareCachedIndexModelStore(ctx context.Context) (string, error) {
	return w.prepareCachedIndexModelStoreWithPins(ctx, defaultIndexModelStorePins())
}
func (w *Kiwix) prepareCachedIndexEmbeddingRunner(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p, ok := aiPackages()[engineID(false)]
	if !ok {
		return "", nil
	}
	source := func(ctx context.Context) (map[string]indexAssetStamp, error) {
		if err := w.l.safe(p.Path(), false); err != nil {
			return nil, err
		}
		stamp, err := indexAssetFileStamp(ctx, w.l.root, p.Path(), false, false)
		if err != nil {
			return nil, err
		}
		return map[string]indexAssetStamp{p.Path() + ":" + p.identity(): stamp}, nil
	}
	path, err := w.l.indexAssets.get(ctx, "embedding-runner", source, func(ctx context.Context, temp string) (string, error) {
		executable, err := w.prepareIndexEmbeddingRunner(ctx, temp)
		if executable == "" || err != nil {
			return "", err
		}
		return filepath.Dir(executable), nil
	}, true, false)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if path == "" || err != nil {
		return "", err
	}
	name := "llama-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(path, name), nil
}
