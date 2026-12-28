package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Recovery uses only an already installed, pinned CPU chat runtime. Extract it
// into the operation's private temp directory; never run directly from USB,
// download software, or change the shared model/index tree.
func (w *Kiwix) prepareIndexEmbeddingRunner(ctx context.Context, temp string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p, ok := aiPackages()[engineID(false)]
	if !ok {
		return "", nil
	}
	archive, err := w.l.verified(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer archive.Close()
	if err = ctx.Err(); err != nil {
		return "", err
	}
	dir := filepath.Join(temp, "embedding-runner")
	if err = os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	if err = unpackAI(archive, dir); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	name := "llama-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(dir, name)
	info, err := os.Lstat(executable)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fs.ErrInvalid
	}
	return executable, nil
}
