package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"runtime"

	"carryondrive/internal/transfer"
)

// EnsureBundledIndexRuntime installs only the runtime for this executable's OS
// and architecture. The shared model is intentionally not embedded or fetched.
// This also works without a network connection when a drive changes computers.
func (l *Library) EnsureBundledIndexRuntime(ctx context.Context) error {
	if l.Status().Mode != "write" {
		return nil
	}
	target := runtime.GOOS + "-" + runtime.GOARCH
	for _, id := range []string{"ai-e5-base-" + target, "ai-e5-runtime-" + target} {
		raw := bundledIndexRuntimeArchive(id)
		if len(raw) == 0 {
			continue
		}
		d, ok := aiRuntimeDescriptor(id)
		if !ok || d.Target != target {
			return fs.ErrInvalid
		}
		p, ok := aiSetupPackage(id)
		if !ok {
			return fs.ErrInvalid
		}
		if err := l.installBundledRuntime(ctx, p, d, raw); err != nil {
			return err
		}
	}
	return nil
}

func (l *Library) installBundledRuntime(ctx context.Context, p Package, d aiRuntimeDownload, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := l.writer(); err != nil {
		return err
	}
	if l.aiSetupStatus(p) == nil {
		return nil
	}
	digest := sha256.Sum256(raw)
	if int64(len(raw)) != d.Size || hex.EncodeToString(digest[:]) != d.SHA256 {
		return transfer.BadDigest
	}
	if transfer.Plan(d.Size, 0, l.Status().Free, d.UnpackedSize+workspace).Shortage > 0 {
		return errors.New("Onvoldoende schijfruimte voor de ingebouwde runtime")
	}
	archiveName := "Updates/staging/bundled-runtime-" + rand.Text() + ".zip"
	archive, err := l.openSetupStage(archiveName)
	if err != nil {
		return err
	}
	defer l.root.Remove(archiveName)
	_, err = io.Copy(archive, indexModelStoreReader{ctx: ctx, reader: bytes.NewReader(raw)})
	if err == nil {
		err = archive.Sync()
	}
	if err != nil {
		archive.Close()
		return err
	}
	tree := "Updates/staging/bundled-runtime-tree-" + rand.Text()
	// Prepare only the parent. Creating/removing this directory before
	// extraction can leave stale dentries on virtiofs/exFAT bind mounts.
	// extractRuntime creates the random staging directory exactly once.
	if err = l.safe(tree, true); err != nil {
		archive.Close()
		return err
	}
	defer l.root.RemoveAll(tree)
	err = l.extractRuntime(ctx, archive, tree, d)
	err = errors.Join(err, archive.Close())
	if err != nil {
		return err
	}
	return l.activateRuntimeTree(ctx, p, d, tree)
}
