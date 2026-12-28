package reader

import (
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidArchive(t *testing.T) {
	r, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if native.installArchive(context.Background(), r, strings.NewReader("wrong")) == nil {
		t.Fatal("corrupt file accepted")
	}
	if _, e = r.Lstat("Apps"); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal("unexpected installation")
	}
	for _, host := range []string{"http://download.kiwix.org", "https://invalid.example", "https://user@master.download.kiwix.org"} {
		req, _ := http.NewRequest("GET", host+releasePath, nil)
		if releaseRedirect(req, nil) == nil {
			t.Fatal("unexpected redirect", host)
		}
	}
}
func TestInstallReader(t *testing.T) {
	if native.file == "" {
		t.Skip("unsupported")
	}
	mode := os.Getenv("COD_INSTALL_READER")
	if mode == "" {
		t.Skip("requires local archive or explicit live mode")
	}
	root := t.TempDir()
	ctx := context.Background()
	if mode == "live" {
		if e := Install(ctx, root); e != nil {
			t.Fatal(e)
		}
	} else {
		r, e := os.OpenRoot(root)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Close()
		src, e := os.Open(mode)
		if e != nil {
			t.Fatal(e)
		}
		defer src.Close()
		if e = native.installArchive(ctx, r, src); e != nil {
			t.Fatal(e)
		}
	}
	if e := Check(root); e != nil {
		t.Fatal(e)
	}
	files, e := os.ReadDir(filepath.Join(root, "Apps"))
	if e != nil || len(files) != 1 || files[0].Name() != native.file {
		t.Fatal(files, e)
	}
	if e := Install(ctx, root); !errors.Is(e, fs.ErrExist) {
		t.Fatal("overwrite", e)
	}
}

func TestReleasePlatforms(t *testing.T) {
	paths := map[string]bool{}
	for osarch, p := range packages {
		if paths[p.file] || p.file == "" || p.size <= 0 || p.installedSize <= 0 {
			t.Fatal(osarch)
		}
		paths[p.file] = true
		for _, h := range []string{p.digest, p.sha} {
			if _, e := hex.DecodeString(h); e != nil || len(h) != 64 {
				t.Fatal(osarch)
			}
		}
	}
}
func TestOfflineArchives(t *testing.T) {
	dir := os.Getenv("COD_READER_ARCHIVES")
	if dir == "" {
		t.Skip("requires vendor archives")
	}
	root := t.TempDir()
	r, e := os.OpenRoot(root)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	for osarch, p := range packages {
		t.Run(osarch, func(t *testing.T) {
			src, e := os.Open(filepath.Join(dir, p.archive))
			if e != nil {
				t.Fatal(e)
			}
			defer src.Close()
			if e = p.installArchive(t.Context(), r, src); e != nil {
				t.Fatal(e)
			}
			if e = p.check(root); e != nil {
				t.Fatal(e)
			}
			if p.file == p.archive {
				d, e := p.unpackWindows(root)
				if e != nil {
					t.Fatal(e)
				}
				defer os.RemoveAll(d)
				if _, e = os.Stat(filepath.Join(d, "kiwix-serve.exe")); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}
