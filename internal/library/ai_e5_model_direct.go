package library

import (
	"bytes"
	"carryondrive/internal/transfer"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"
)

// The platform-independent model is fetched byte-for-byte from its author,
// never from a CarryOnDrive release. Local metadata preserves the installed
// file identities used by all existing E5 indexes and all host runtimes.
//
//go:embed e5-model-upstream.json
var e5ModelUpstreamJSON []byte

//go:embed e5-model-manifest.json
var e5ModelManifest []byte

//go:embed e5-model-notices.txt
var e5ModelNotices []byte

//go:embed e5-model-provenance.json
var e5ModelProvenance []byte

type e5ModelUpstreamFile struct {
	Path, URL, SHA256 string
	Size              int64
}
type e5ModelUpstream struct {
	Version  int
	Revision string
	Files    []e5ModelUpstreamFile
}

var e5ModelOfficial = func() e5ModelUpstream {
	var p e5ModelUpstream
	if json.Unmarshal(e5ModelUpstreamJSON, &p) != nil || p.Version != 1 || p.Revision != "614241f622f53c4eeff9890bdc4f31cfecc418b3" || len(p.Files) != 6 {
		panic("invalid official E5 model pins")
	}
	seen := map[string]bool{}
	for _, f := range p.Files {
		if !fs.ValidPath(f.Path) || strings.ContainsAny(f.Path, "\\:\x00") || seen[f.Path] || f.Size <= 0 || !validIndexModelStoreHash(f.SHA256) || f.URL != "https://huggingface.co/intfloat/multilingual-e5-small/resolve/"+p.Revision+"/"+f.Path {
			panic("invalid official E5 model file")
		}
		seen[f.Path] = true
	}
	return p
}()

func e5DirectModelPackage(d aiRuntimeDownload) Package {
	var size int64
	for _, f := range e5ModelOfficial.Files {
		size += f.Size
	}
	available := true
	return Package{ID: aiE5ModelPackageID, Series: aiE5ModelPackageID, Kind: "software", Category: "software", Purpose: "ai", Platform: "all", Version: "e5-small-" + e5ModelOfficial.Revision, Publisher: "intfloat", License: "MIT", NL: "Multilingual E5-small · INT8", EN: "Multilingual E5-small · INT8", DescriptionNL: "Gedeeld meertalig embeddingmodel, rechtstreeks van de maker. Eén download voor alle computers; geen chatmodel.", DescriptionEN: "Shared multilingual embedding model downloaded directly from its author. One download for all computers; not a chat model.", URL: e5ModelOfficial.Files[0].URL, Digest: d.ManifestSHA256, Size: size, UnpackedSize: d.UnpackedSize, DownloadAvailable: &available, SourceURL: "https://huggingface.co/intfloat/multilingual-e5-small/tree/" + e5ModelOfficial.Revision}
}
func e5DirectStage(f e5ModelUpstreamFile) string {
	return "Updates/staging/packages/e5-model-" + f.SHA256 + ".part"
}
func (l *Library) e5ModelReceived() int64 {
	var total int64
	for _, f := range e5ModelOfficial.Files {
		name := e5DirectStage(f)
		if l.safe(name, false) != nil {
			continue
		}
		if st, e := l.root.Lstat(name); e == nil && st.Mode().IsRegular() && st.Size() <= f.Size {
			total += st.Size()
		}
	}
	return total
}

func (l *Library) installE5ModelDirect(ctx context.Context, p Package, progress, checked func(int64)) error {
	d, ok := e5Downloads[aiE5ModelPackageID]
	if !ok {
		return fs.ErrInvalid
	}
	expected := e5DirectModelPackage(d)
	// The old release-ZIP offer may survive in an existing queue. Its identity
	// is accepted only when it exactly matches the retained immutable descriptor;
	// execution still uses the author's files and never the obsolete ZIP URL.
	direct := p.Digest == expected.Digest && p.Size == expected.Size && p.URL == expected.URL
	legacy := p.Digest == d.SHA256 && p.Size == d.Size && p.URL == d.URL
	if p.ID != aiE5ModelPackageID || (!direct && !legacy) {
		return fs.ErrInvalid
	}
	if err := l.writer(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if l.aiSetupStatus(expected) == nil {
		return nil
	}
	if transfer.Plan(expected.Size, l.e5ModelReceived(), l.Status().Free, d.UnpackedSize+workspace).Shortage > 0 {
		return errors.New("Onvoldoende schijfruimte voor het zoekmodel")
	}
	allowed, err := runtimeManifestEntries(e5ModelManifest, d)
	if err != nil {
		return err
	}
	if len(allowed) != len(e5ModelOfficial.Files)+3 {
		return fs.ErrInvalid
	}
	for _, f := range e5ModelOfficial.Files {
		v := allowed[f.Path]
		if v.Size != f.Size || v.SHA256 != f.SHA256 {
			return fs.ErrInvalid
		}
	}
	if int64(len(e5ModelNotices)) != d.NoticeSize || e5DirectHash(e5ModelNotices) != d.NoticeSHA256 {
		return transfer.BadDigest
	}
	tree := "Updates/staging/e5-model-tree-" + rand.Text()
	if err = l.safe(tree, true); err != nil {
		return err
	}
	if err = l.root.Mkdir(tree, 0700); err != nil {
		return err
	}
	defer l.root.RemoveAll(tree)
	client := &http.Client{Timeout: 24 * time.Hour, CheckRedirect: expected.checkRedirect}
	var completed int64
	for _, item := range e5ModelOfficial.Files {
		stage := e5DirectStage(item)
		// Reuse already installed, independently verified author bytes while
		// repairing an incomplete tree. Never mutate the current model in place.
		source := e5ModelDirectory + "/" + item.Path
		if l.checkedSetupFile(ctx, source, item.Size, item.SHA256) == nil {
			if err = l.copyE5ModelFile(ctx, source, tree+"/"+item.Path, item.Size); err != nil {
				return err
			}
		} else {
			f, e := l.openSetupStage(stage)
			if e != nil {
				return e
			}
			offset := completed
			update := func(n int64) {
				if progress != nil {
					progress(offset + n)
				}
			}
			err = transfer.Download(ctx, client, f, []string{item.URL}, item.Size, update)
			if err == nil {
				err = transfer.CheckContext(ctx, f, item.Size, item.SHA256, func(n int64) {
					if checked != nil {
						checked(offset + n)
					}
				})
			}
			err = errors.Join(err, f.Sync(), f.Close())
			if err != nil {
				if errors.Is(err, transfer.BadDigest) {
					_ = l.root.Remove(stage)
				}
				return err
			}
			if err = l.copyE5ModelFile(ctx, stage, tree+"/"+item.Path, item.Size); err != nil {
				return err
			}
		}
		completed += item.Size
		if progress != nil {
			progress(completed)
		}
	}
	for name, data := range map[string][]byte{"runtime-manifest.json": e5ModelManifest, aiRuntimeNotice: e5ModelNotices, "PROVENANCE.json": e5ModelProvenance} {
		file := tree + "/" + name
		if err = l.safe(file, true); err != nil {
			return err
		}
		f, e := l.root.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = io.Copy(f, bytes.NewReader(data))
		e = errors.Join(e, f.Sync(), f.Close())
		if e != nil {
			return e
		}
	}
	if err = l.verifyRuntimeTree(ctx, tree, d, true, true); err != nil {
		return err
	}
	if err = l.activateRuntimeTree(ctx, expected, d, tree); err != nil {
		return err
	}
	for _, f := range e5ModelOfficial.Files {
		_ = l.root.Remove(e5DirectStage(f))
	}
	return nil
}
func (l *Library) copyE5ModelFile(ctx context.Context, source, target string, size int64) error {
	if err := l.safe(source, false); err != nil {
		return err
	}
	if err := l.safe(target, true); err != nil {
		return err
	}
	// safe creates intermediate directories and rejects links; os.Root keeps
	// both source and target below the current writer's selected data directory.
	in, err := l.root.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if !transfer.SingleLink(in) {
		return fs.ErrPermission
	}
	out, err := l.root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, indexModelStoreReader{ctx: ctx, reader: io.LimitReader(in, size+1)})
	if err == nil && n != size {
		err = transfer.BadDigest
	}
	return errors.Join(err, out.Sync(), out.Close())
}

func e5DirectHash(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
