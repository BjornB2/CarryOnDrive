package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type fileID struct{ volume, index, links uint64 }

var unsafeStage = errors.New("onveilige tijdelijke opslag")
var ErrStageSpace = errors.New("onvoldoende vrije ruimte op de tijdelijke schijf")

func volume(path string) (uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !st.IsDir() {
		return 0, unsafeStage
	}
	id, err := identity(f)
	return id.volume, err
}

func stageRoot(libraryPath, folder, libraryID, digest string) (*os.Root, string, error) {
	sum, err := hex.DecodeString(digest)
	if err != nil || len(sum) != sha256.Size || libraryID == "" || !filepath.IsAbs(folder) || folder != filepath.Clean(folder) {
		return nil, "", unsafeStage
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return nil, "", err
	}
	if resolved != folder {
		return nil, "", unsafeStage
	}
	library, err := volume(libraryPath)
	if err != nil {
		return nil, "", err
	}
	target, err := volume(folder)
	if err != nil {
		return nil, "", err
	}
	if library == target {
		return nil, "", errors.New("kies een tijdelijke map op een ander volume")
	}
	root, err := os.OpenRoot(folder)
	return root, fmt.Sprintf(".CarryOnDrive-%x", sha256.Sum256([]byte(libraryID+"\x00"+digest))), err
}

const payload = "download.part"

// OpenStage opens a private resumable file. Its name is the absolute path
// for display. A complete stage still needs Check before activation.
func OpenStage(libraryPath, folder, libraryID, digest string, size int64, create bool) (*os.File, error) {
	root, name, err := stageRoot(libraryPath, folder, libraryID, digest)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	_, free := Capacity(folder)
	return openStage(root, name, size, free, create)
}

func openStage(root *os.Root, name string, size, free int64, create bool) (*os.File, error) {
	if size <= 0 {
		return nil, unsafeStage
	}
	st, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) && create {
		if free < size {
			return nil, ErrStageSpace
		}
		if err = root.Mkdir(name, 0700); err != nil {
			return nil, err
		}
		f, err := root.OpenFile(filepath.Join(name, payload), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			root.Remove(name)
			return nil, err
		}
		marker, err := markerName(name, f)
		if err == nil {
			var m *os.File
			m, err = root.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				err = m.Close()
			}
		}
		if err != nil {
			f.Close()
			root.Remove(filepath.Join(name, payload))
			root.Remove(name)
			return nil, err
		}
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, unsafeStage
	}
	path := filepath.Join(name, payload)
	info, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > size {
		return nil, unsafeStage
	}
	f, err := root.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) {
		f.Close()
		return nil, unsafeStage
	}
	marker, err := markerName(name, f)
	if err != nil {
		f.Close()
		return nil, err
	}
	tag, err := root.Lstat(marker)
	if err != nil || !tag.Mode().IsRegular() || tag.Size() != 0 {
		f.Close()
		return nil, unsafeStage
	}
	if remaining := size - current.Size(); remaining > 0 && remaining > free {
		f.Close()
		return nil, ErrStageSpace
	}
	return f, nil
}

// Bind the marker to the original file, so a replacement cannot be reused.
func markerName(name string, f *os.File) (string, error) {
	id, err := identity(f)
	if err != nil {
		return "", err
	}
	if id.links != 1 {
		return "", unsafeStage
	}
	return filepath.Join(name, fmt.Sprintf(".owner-%x", id.index)), nil
}

func DiscardStage(libraryPath, folder, libraryID, digest string) error {
	root, name, err := stageRoot(libraryPath, folder, libraryID, digest)
	if err != nil {
		return err
	}
	defer root.Close()
	return discard(root, name)
}

func discard(root *os.Root, name string) error {
	const maxSize = 1<<63 - 1
	f, err := openStage(root, name, maxSize, maxSize, false)
	if err != nil {
		return err
	}
	marker, err := markerName(name, f)
	f.Close()
	if err != nil {
		return err
	}
	for _, path := range []string{filepath.Join(name, payload), marker, name} {
		if err := root.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

// Copy replaces only the caller's temporary destination. The source remains
// available for retries until the caller verifies and activates the copy.
func Copy(ctx context.Context, src, dst *os.File, progress func(int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := src.Stat()
	if err != nil {
		return err
	}
	d, err := dst.Stat()
	if err != nil {
		return err
	}
	id, err := identity(dst)
	if err != nil {
		return err
	}
	if !s.Mode().IsRegular() || !d.Mode().IsRegular() || os.SameFile(s, d) || id.links != 1 {
		return unsafeStage
	}
	if _, err = dst.Seek(0, 0); err != nil {
		return err
	}
	if err = dst.Truncate(0); err != nil {
		return err
	}
	reader := io.NewSectionReader(src, 0, s.Size())
	buf := make([]byte, 1<<20)
	for written := int64(0); written < s.Size(); {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, err := reader.Read(buf)
		if n > 0 {
			if _, e := dst.Write(buf[:n]); e != nil {
				return e
			}
			written += int64(n)
			if progress != nil {
				progress(written)
			}
		}
		if err != nil {
			return err
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return dst.Sync()
}

// StageBinding follows the still-open descriptor across the first allocation.
// exFAT on macOS changes a zero-length file's inode on the first write.
func StageBinding(f *os.File) (func() error, error) {
	dir := filepath.Dir(f.Name())
	marker, err := markerName(dir, f)
	if err != nil {
		return nil, err
	}
	// Commit the first allocation before reading the exFAT file ID. A short
	// buffered write may otherwise get its final ID only at close.
	synced := false
	return func() error {
		if !synced {
			if e := f.Sync(); e != nil {
				return e
			}
			synced = true
		}
		now, e := markerName(dir, f)
		if e != nil {
			return e
		}
		if marker == now {
			return nil
		}
		opened, e := f.Stat()
		if e != nil {
			return e
		}
		current, e := os.Lstat(f.Name())
		if e != nil || !os.SameFile(opened, current) {
			return unsafeStage
		}
		if _, e = os.Lstat(now); !errors.Is(e, os.ErrNotExist) {
			return unsafeStage
		}
		if e = os.Rename(marker, now); e != nil {
			return e
		}
		marker = now
		return nil
	}, nil
}

// SingleLink rejects files shared with another path before resuming a transfer.
func SingleLink(f *os.File) bool {
	id, err := identity(f)
	return err == nil && id.links == 1
}
