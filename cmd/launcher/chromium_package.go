package main

import (
	"archive/zip"
	"carryondrive/internal/library"
	"carryondrive/internal/transfer"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// These are the layouts of the pinned Chromium snapshots.
// Extension and package receipts alone are never trusted for execution.
func chromiumEntry(platform string) string {
	switch platform {
	case "darwin/arm64":
		return "chrome-mac/Chromium.app/Contents/MacOS/Chromium"
	case "darwin/amd64":
		return "chrome-mac/Chromium.app/Contents/MacOS/Chromium"
	case "linux/amd64":
		return "chrome-linux/chrome"

	case "windows/amd64":
		return "chrome-win/chrome.exe"
	}
	return ""
}

func prepareChromium(ctx context.Context, root string) (string, func(), error) {
	p, ok := library.ChromiumPackage(runtime.GOOS, runtime.GOARCH)
	entry := chromiumEntry(runtime.GOOS + "/" + runtime.GOARCH)
	if !ok || entry == "" {
		return "", func() {}, fs.ErrNotExist
	}
	exe, cleanup, err := stageChromium(ctx, root, p, entry)
	if err == nil && runtime.GOOS == "darwin" {
		applyDriveIcon(ctx, exe)
	}
	return exe, cleanup, err
}

type browserInput struct {
	context.Context
	src io.Reader
}

func (r browserInput) Read(p []byte) (int, error) {
	if err := r.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

func stageChromium(ctx context.Context, root string, p library.Package, entry string) (string, func(), error) {
	nothing := func() {}
	drive, err := os.OpenRoot(root)
	if err != nil {
		return "", nothing, err
	}
	defer drive.Close()
	name := filepath.FromSlash(p.Path())
	info, err := drive.Lstat(name)
	if err != nil {
		return "", nothing, err
	}
	if !info.Mode().IsRegular() || info.Size() != p.Size || p.Size <= 0 || p.Size > 512<<20 {
		return "", nothing, fs.ErrInvalid
	}
	src, err := drive.Open(name)
	if err != nil {
		return "", nothing, err
	}
	defer src.Close()
	dir, err := os.MkdirTemp("", "carryondrive-chromium-")
	if err != nil {
		return "", nothing, err
	}
	cleanup := func() { removeBrowserTemp(dir) }
	ok := false
	defer func() {
		if !ok {
			cleanup()
		}
	}()
	// Verify a private snapshot. Removable media can change during extraction.
	file := filepath.Join(dir, "browser.zip")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return "", nothing, err
	}
	defer f.Close()
	if _, err = io.Copy(f, io.LimitReader(browserInput{ctx, src}, p.Size+1)); err != nil {
		return "", nothing, err
	}
	if err = transfer.CheckContext(ctx, f, p.Size, p.Digest, nil); err != nil {
		return "", nothing, err
	}
	z, err := zip.NewReader(f, p.Size)
	if err != nil {
		return "", nothing, err
	}
	if err = unpackBrowser(ctx, z, dir); err != nil {
		return "", nothing, err
	}
	if err = f.Close(); err != nil {
		return "", nothing, err
	}
	if err = os.Remove(file); err != nil {
		return "", nothing, err
	}
	exe := filepath.Join(dir, filepath.FromSlash(entry))
	st, err := os.Lstat(exe)
	if err != nil {
		return "", nothing, err
	}
	if !st.Mode().IsRegular() || st.Size() == 0 {
		return "", nothing, fs.ErrInvalid
	}
	ok = true
	return exe, cleanup, nil
}

func unpackBrowser(ctx context.Context, z *zip.Reader, dir string) error {
	if len(z.File) > 10000 {
		return fs.ErrInvalid
	}
	quota := uint64(1280 << 20)
	links := map[string]string{}
	for _, a := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.TrimSuffix(a.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:") || a.UncompressedSize64 > quota {
			return fs.ErrInvalid
		}
		quota -= a.UncompressedSize64
		rel, err := filepath.Localize(name)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, rel)
		if a.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return err
		}
		if a.Mode()&os.ModeSymlink != 0 {
			if runtime.GOOS != "darwin" || a.UncompressedSize64 > 4096 {
				return fs.ErrInvalid
			}
			b, err := a.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(b)
			b.Close()
			if err != nil {
				return err
			}
			target := string(data)
			if !fs.ValidPath(target) || strings.ContainsAny(target, "\\:") {
				return fs.ErrInvalid
			}
			links[dst] = target
			continue
		}
		if !a.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		mode := os.FileMode(0600)
		if a.Mode()&0111 != 0 {
			mode = 0700
		}
		b, err := a.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			b.Close()
			return err
		}
		_, err = io.Copy(out, browserInput{ctx, b})
		if err = errors.Join(err, b.Close(), out.Close()); err != nil {
			return err
		}
	}
	// Framework links are local downward references, created only after all writes.
	for file, target := range links {
		if err := os.Symlink(target, file); err != nil {
			return err
		}
	}
	return nil
}
