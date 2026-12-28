package library

import (
	"bytes"
	"carryondrive/internal/transfer"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

const usbOllamaModelID = "ai-qwen-35-9b-mlx"
const modelStore = "Indexes/NOMAD/ollama-models/"
const registryBase = "https://registry.ollama.ai/v2/library/qwen3.5/"

//go:embed ollama-models/*.json
var manifests embed.FS

type ollamaBlob struct {
	Digest string
	Size   int64
}

func (b ollamaBlob) path() string {
	return modelStore + "blobs/" + strings.Replace(b.Digest, ":", "-", 1)
}

type pinnedModel struct {
	raw   []byte
	tag   string
	size  int64
	blobs []ollamaBlob
}

var pinnedModels = func() map[string]pinnedModel {
	m := map[string]pinnedModel{}
	for _, size := range []string{"2b", "4b", "9b"} {
		raw, err := manifests.ReadFile("ollama-models/" + size + ".json")
		var doc struct {
			Config ollamaBlob
			Layers []ollamaBlob
		}
		if err != nil || json.Unmarshal(raw, &doc) != nil || len(doc.Layers) == 0 {
			panic("invalid bundled model manifest")
		}
		p := pinnedModel{raw: raw, tag: size + "-mlx"}
		seen := map[string]bool{}
		for _, b := range append(doc.Layers, doc.Config) {
			if seen[b.Digest] {
				continue
			}
			seen[b.Digest] = true
			if len(b.Digest) != 71 || !strings.HasPrefix(b.Digest, "sha256:") || strings.ContainsAny(b.Digest, "/\\") || b.Size < 0 {
				panic("invalid model blob")
			}
			p.blobs = append(p.blobs, b)
			p.size += b.Size
		}
		m["ai-qwen-35-"+p.tag] = p
	}
	return m
}()

func ollamaModelTag(id string) string {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return ""
	}
	if m, ok := pinnedModels[id]; ok {
		return "qwen3.5:" + m.tag
	}
	return ""
}
func ollamaManifestPath(id string) string {
	return modelStore + "manifests-v2/ollama.com/library/qwen3.5/" + pinnedModels[id].tag
}
func isOllamaCatalogModel(id string) bool { _, ok := pinnedModels[id]; return ok }
func ollamaPackage(p Package) Package {
	if !isOllamaCatalogModel(p.ID) {
		return p
	}
	m := pinnedModels[p.ID]
	p.Size = m.size
	p.Digest = fmt.Sprintf("%x", sha256.Sum256(m.raw))
	p.Requires = aiRuntimePackageID("darwin-arm64")
	p.URL = registryBase + "manifests/" + m.tag
	p.Version = "ollama-" + m.tag + "-" + p.Digest[:12]
	p.NL = "Qwen 3.5 " + strings.ToUpper(strings.TrimSuffix(m.tag, "-mlx")) + " · Ollama MLX"
	p.EN = p.NL
	p.DescriptionNL = "Tekst en beeldanalyse via Ollama op Apple Silicon."
	p.DescriptionEN = "Text and image analysis via Ollama on Apple Silicon."
	return p
}
func (l *Library) ollamaManifest(id string) error {
	m, ok := pinnedModels[id]
	if !ok {
		return fs.ErrInvalid
	}
	name := ollamaManifestPath(id)
	if e := l.safe(name, false); e != nil {
		return e
	}
	st, e := l.root.Lstat(name)
	if e != nil {
		return e
	}
	if st.Size() != int64(len(m.raw)) {
		return transfer.BadDigest
	}
	raw, e := l.root.ReadFile(name)
	if e != nil {
		return e
	}
	if !bytes.Equal(raw, m.raw) {
		return transfer.BadDigest
	}
	return nil
}
func (l *Library) ollamaModelStatus(id string) error {
	if e := l.ollamaManifest(id); e != nil {
		return e
	}
	if t, ok := l.ollamaChecks.Load(id); ok && time.Since(t.(time.Time)) < 30*time.Second {
		return nil
	}
	blobs := pinnedModels[id].blobs
	if e := l.safe(blobs[0].path(), false); e != nil {
		return e
	}
	for _, b := range blobs {
		st, e := l.root.Lstat(b.path())
		if e != nil {
			return e
		}
		if !st.Mode().IsRegular() || st.Size() != b.Size {
			return transfer.BadDigest
		}
	}
	l.ollamaChecks.Store(id, time.Now())
	return nil
}
func (w *Kiwix) ollamaChatReady(id string) bool {
	if ollamaModelTag(id) == "" || w.l.ollamaModelStatus(id) != nil {
		return false
	}
	_, _, _, _, ok := w.indexRuntime()
	return ok
}
func (l *Library) checkBlob(ctx context.Context, b ollamaBlob) error {
	if e := l.safe(b.path(), false); e != nil {
		return e
	}
	f, e := l.root.Open(b.path())
	if e != nil {
		return e
	}
	defer f.Close()
	return transfer.CheckContext(ctx, f, b.Size, b.Digest[7:], nil)
}
func (w *Kiwix) verifyOllamaModel(ctx context.Context, id string) error {
	if e := w.l.ollamaManifest(id); e != nil {
		return e
	}
	for _, b := range pinnedModels[id].blobs {
		if e := w.l.checkBlob(ctx, b); e != nil {
			return e
		}
	}
	return nil
}
func (l *Library) fetchOllamaBlob(ctx context.Context, c *http.Client, b ollamaBlob, report func(int64)) error {
	name := b.path()
	tmp := name + ".partial"
	if e := l.safe(tmp, true); e != nil {
		return e
	}
	f, e := l.root.OpenFile(tmp, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if !transfer.SingleLink(f) {
		return fs.ErrInvalid
	}
	url := registryBase + "blobs/" + b.Digest
	e = transfer.Download(ctx, c, f, []string{url, url, url}, b.Size, report)
	if e == nil {
		e = transfer.CheckContext(ctx, f, b.Size, b.Digest[7:], nil)
	}
	if e != nil {
		if e == transfer.BadDigest {
			f.Truncate(0)
		}
		return e
	}
	before, e := f.Stat()
	if e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	after, e := l.root.Lstat(tmp)
	if e != nil || !os.SameFile(before, after) {
		return fs.ErrInvalid
	}
	if e = l.writer(); e != nil {
		return e
	}
	return l.root.Rename(tmp, name)
}
func (l *Library) installOllamaModel(ctx context.Context, p Package, progress, checked func(int64)) error {
	m, ok := pinnedModels[p.ID]
	if !ok {
		return fs.ErrInvalid
	}
	c := &http.Client{Timeout: 45 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 6 {
			return fs.ErrInvalid
		}
		return nil
	}}
	var done int64
	for _, b := range m.blobs {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := l.checkBlob(ctx, b); e != nil {
			if err := l.fetchOllamaBlob(ctx, c, b, func(n int64) {
				if progress != nil {
					progress(done + n)
				}
			}); err != nil {
				return err
			}
		}
		done += b.Size
		if progress != nil {
			progress(done)
		}
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if checked != nil {
		checked(done)
	}
	if e := l.save(ollamaManifestPath(p.ID), m.raw); e != nil {
		return e
	}
	l.ollamaChecks.Delete(p.ID)
	return l.recordPackage(ollamaPackage(p))
}
