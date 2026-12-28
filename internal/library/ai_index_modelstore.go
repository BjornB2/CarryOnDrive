package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const indexModelStoreSource = "Indexes/NOMAD/ollama-models"
const indexModelStoreManifest = "manifests/registry.ollama.ai/library/nomic-embed-text/v1.5"

type indexModelStorePins struct {
	ManifestSHA256       string
	LegacyManifestSHA256 string
	LegacyManifestSize   int64
	ModelSHA256          string
	ModelSize            int64
}

type indexModelStoreDescriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

type indexModelStoreManifestData struct {
	SchemaVersion int                         `json:"schemaVersion"`
	MediaType     string                      `json:"mediaType"`
	Config        indexModelStoreDescriptor   `json:"config"`
	Layers        []indexModelStoreDescriptor `json:"layers"`
}

// Each job receives its own provider-writable store. Only pinned legacy input is
// read from the library; provider v2 aliases and other models are never followed.
// The caller owns jobTemp on an OS-native filesystem and removes that whole job.
func (w *Kiwix) prepareIndexModelStore(ctx context.Context, jobTemp string) (string, error) {
	return w.prepareIndexModelStoreWithPins(ctx, jobTemp, defaultIndexModelStorePins())
}

func validIndexModelStoreHash(value string) bool {
	raw, err := hex.DecodeString(value)
	return err == nil && len(raw) == sha256.Size && hex.EncodeToString(raw) == value
}

func indexModelStoreWithin(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (w *Kiwix) validateIndexModelStoreTemp(jobTemp string) error {
	if !filepath.IsAbs(jobTemp) || filepath.Clean(jobTemp) != jobTemp {
		return fs.ErrInvalid
	}
	info, err := os.Lstat(jobTemp)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fs.ErrInvalid
	}
	temp, err := filepath.EvalSymlinks(jobTemp)
	if err != nil {
		return err
	}
	source, err := filepath.EvalSymlinks(w.l.state.Path)
	if err != nil {
		return err
	}
	if indexModelStoreWithin(source, temp) || indexModelStoreWithin(temp, source) {
		return fs.ErrInvalid
	}
	return nil
}

func (w *Kiwix) openIndexModelStoreSource(name string, size int64) (*os.File, error) {
	if err := w.l.safe(name, false); err != nil {
		return nil, err
	}
	info, err := w.l.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || (size >= 0 && info.Size() != size) {
		return nil, fs.ErrInvalid
	}
	file, err := w.l.root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || (size >= 0 && info.Size() != size) {
		file.Close()
		if err != nil {
			return nil, err
		}
		return nil, fs.ErrInvalid
	}
	return file, nil
}

type indexModelStoreReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r indexModelStoreReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.reader.Read(buffer)
	if cancelled := r.ctx.Err(); cancelled != nil {
		return 0, cancelled
	}
	return n, err
}

func indexModelStoreDescriptors(raw []byte, pins indexModelStorePins) ([]indexModelStoreDescriptor, error) {
	if !validIndexModelStoreHash(pins.ManifestSHA256) || !validIndexModelStoreHash(pins.LegacyManifestSHA256) || pins.ManifestSHA256 == pins.LegacyManifestSHA256 || pins.LegacyManifestSize <= 0 || pins.LegacyManifestSize > 65536 || !validIndexModelStoreHash(pins.ModelSHA256) || pins.ModelSize <= 0 || pins.ModelSize > 300<<20 {
		return nil, fs.ErrInvalid
	}
	digest := sha256.Sum256(raw)
	actualHash := hex.EncodeToString(digest[:])
	fresh := actualHash == pins.LegacyManifestSHA256
	if actualHash != pins.ManifestSHA256 && !fresh {
		return nil, fs.ErrInvalid
	}
	var manifest indexModelStoreManifestData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fs.ErrInvalid
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, fs.ErrInvalid
	}
	const legacyType = "application/vnd.docker.distribution.manifest.v2+json"
	if manifest.SchemaVersion != 2 || manifest.MediaType != legacyType || manifest.Config.MediaType != "application/vnd.docker.container.image.v1+json" || (fresh && (len(manifest.Layers) != 3 || int64(len(raw)) != pins.LegacyManifestSize)) || (!fresh && len(manifest.Layers) != 4) {
		return nil, fs.ErrInvalid
	}
	descriptors := append([]indexModelStoreDescriptor{manifest.Config}, manifest.Layers...)
	allowed := map[string]bool{
		"application/vnd.ollama.image.model":   true,
		"application/vnd.ollama.image.license": true,
		"application/vnd.ollama.image.params":  true,
		legacyType:                             true,
	}
	seenDigest := make(map[string]bool)
	seenType := make(map[string]bool)
	for i, descriptor := range descriptors {
		hash, ok := strings.CutPrefix(descriptor.Digest, "sha256:")
		if !ok || !validIndexModelStoreHash(hash) || seenDigest[hash] || descriptor.Size <= 0 {
			return nil, fs.ErrInvalid
		}
		seenDigest[hash] = true
		if i > 0 {
			if !allowed[descriptor.MediaType] || seenType[descriptor.MediaType] {
				return nil, fs.ErrInvalid
			}
			seenType[descriptor.MediaType] = true
		}
		if descriptor.MediaType == "application/vnd.ollama.image.model" {
			if hash != pins.ModelSHA256 || descriptor.Size != pins.ModelSize {
				return nil, fs.ErrInvalid
			}
		} else if descriptor.Size > 65536 {
			return nil, fs.ErrInvalid
		}
		if i > 0 && descriptor.MediaType == legacyType && (fresh || hash != pins.LegacyManifestSHA256 || descriptor.Size != pins.LegacyManifestSize) {
			return nil, fs.ErrInvalid
		}
	}
	for _, mediaType := range []string{"application/vnd.ollama.image.model", "application/vnd.ollama.image.license", "application/vnd.ollama.image.params"} {
		if !seenType[mediaType] {
			return nil, fs.ErrInvalid
		}
	}
	if !fresh && !seenType[legacyType] {
		return nil, fs.ErrInvalid
	}
	return descriptors, nil
}

func (w *Kiwix) copyIndexModelStoreBlob(ctx context.Context, store string, descriptor indexModelStoreDescriptor) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	hash := strings.TrimPrefix(descriptor.Digest, "sha256:")
	relative := "blobs/sha256-" + hash
	source, err := w.openIndexModelStoreSource(indexModelStoreSource+"/"+relative, descriptor.Size)
	if err != nil {
		return err
	}
	defer source.Close()
	destination, err := os.OpenFile(filepath.Join(store, filepath.FromSlash(relative)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	checksum := sha256.New()
	reader := indexModelStoreReader{ctx: ctx, reader: io.LimitReader(source, descriptor.Size+1)}
	n, copyErr := io.CopyBuffer(io.MultiWriter(destination, checksum), reader, make([]byte, 64<<10))
	if copyErr == nil && (n != descriptor.Size || hex.EncodeToString(checksum.Sum(nil)) != hash) {
		copyErr = fs.ErrInvalid
	}
	if copyErr == nil {
		copyErr = ctx.Err()
	}
	if copyErr == nil {
		copyErr = destination.Sync()
	}
	return errors.Join(copyErr, destination.Close())
}

func (w *Kiwix) prepareIndexModelStoreWithPins(ctx context.Context, jobTemp string, pins indexModelStorePins) (modelRoot string, err error) {
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = w.validateIndexModelStoreTemp(jobTemp); err != nil {
		return "", err
	}
	source, err := w.openIndexModelStoreSource(indexModelStoreSource+"/"+indexModelStoreManifest, -1)
	if err != nil {
		return "", err
	}
	info, err := source.Stat()
	if err != nil || info.Size() > 65536 {
		source.Close()
		if err != nil {
			return "", err
		}
		return "", fs.ErrInvalid
	}
	raw, err := io.ReadAll(indexModelStoreReader{ctx: ctx, reader: io.LimitReader(source, 65537)})
	err = errors.Join(err, source.Close())
	if err != nil {
		return "", err
	}
	descriptors, err := indexModelStoreDescriptors(raw, pins)
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	store := filepath.Join(jobTemp, "model-store")
	if err = os.Mkdir(store, 0700); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(store))
		}
	}()
	if err = os.Mkdir(filepath.Join(store, "blobs"), 0700); err != nil {
		return "", err
	}
	for _, descriptor := range descriptors {
		if err = w.copyIndexModelStoreBlob(ctx, store, descriptor); err != nil {
			return "", err
		}
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	target := filepath.Join(store, filepath.FromSlash(indexModelStoreManifest))
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", err
	}
	destination, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = destination.Write(raw)
	if err == nil {
		err = destination.Sync()
	}
	err = errors.Join(err, destination.Close(), ctx.Err())
	if err != nil {
		return "", err
	}
	return store, nil
}
