package transfer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testRoot(t *testing.T) *os.Root {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestStageLocation(t *testing.T) {
	dir := testRoot(t).Name()
	digest := strings.Repeat("a", 64)
	if _, free := Capacity(dir); free < 0 {
		t.Fatal("missing capacity")
	}
	for _, folder := range []string{".", dir, filepath.Join(dir, "missing")} {
		if _, err := OpenStage(dir, folder, "lib", digest, 12, true); err == nil {
			t.Fatalf("accepted %q", folder)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
}

func TestStageSpaceAndRetry(t *testing.T) {
	root := testRoot(t)
	const name = "private"
	data := strings.Repeat("x", 2<<20)
	size := int64(len(data))
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	if _, err := openStage(root, name, size, size-1, true); !errors.Is(err, ErrStageSpace) {
		t.Fatal(err)
	}
	if _, err := openStage(root, name, size, size, false); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	f, err := openStage(root, name, size, size, true)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name() != filepath.Join(root.Name(), name, payload) {
		t.Fatal(f.Name())
	}
	// Mirror the downloader: the first allocation can change the file ID on exFAT.
	bind, err := StageBinding(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString(data[:10]); err != nil {
		t.Fatal(err)
	}
	if err = bind(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err = openStage(root, name, size, size-11, false); !errors.Is(err, ErrStageSpace) {
		t.Fatal(err)
	}
	f, err = openStage(root, name, size, size-10, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte(data[10:]), 10); err != nil {
		t.Fatal(err)
	}
	f.Close()
	f, err = openStage(root, name, size, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = Check(f, size, digest, nil); err != nil {
		t.Fatal(err)
	}
	dst := staging(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err = Copy(ctx, f, dst, func(int64) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	f.Close()
	f, err = openStage(root, name, size, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = Copy(t.Context(), f, f, nil); err == nil {
		t.Fatal("source overwritten")
	}
	if err = Check(f, size, digest, nil); err != nil {
		t.Fatal(err)
	}
	if err = Copy(t.Context(), f, dst, nil); err != nil {
		t.Fatal(err)
	}
	if err = Check(dst, size, digest, nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err = discard(root, name); err != nil {
		t.Fatal(err)
	}
	if _, err = root.Stat(name); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestStageRejectsReplacement(t *testing.T) {
	for _, kind := range []string{"symlink", "hardlink", "replacement"} {
		t.Run(kind, func(t *testing.T) {
			root := testRoot(t)
			const name = "private"
			f, err := openStage(root, name, 20, 20, true)
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
			path := filepath.Join(name, payload)
			if err = root.Rename(path, "original"); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "symlink":
				if err = root.Symlink("../original", path); err != nil {
					t.Skip(err)
				}
			case "hardlink":
				if err = root.Link("original", path); err != nil {
					t.Skip(err)
				}
			case "replacement":
				if err = root.WriteFile(path, []byte("unrelated"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = openStage(root, name, 20, 20, true); err == nil {
				t.Fatal("accepted replacement")
			}
			if err = discard(root, name); err == nil {
				t.Fatal("discarded replacement")
			}
			if _, err = root.Lstat(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}
