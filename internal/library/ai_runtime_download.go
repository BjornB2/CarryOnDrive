package library

import (
	"archive/zip"
	"bytes"
	"carryondrive/internal/transfer"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"
)

const aiNomicPackageID = "ai-nomic-embed-text-v15"
const aiNomicRegistry = "https://registry.ollama.ai/v2/library/nomic-embed-text/"
const aiRuntimeNotice = "COD-DISTRIBUTION-NOTICES.txt"

// These are immutable package identities. Publishing their assets is a separate
// maintainer action, never an application-start or question-side download.
//
//go:embed ai-runtime-downloads.json
var aiRuntimeDownloadsJSON []byte

//go:embed nomic-v15-manifest.json
var aiNomicManifest []byte

type aiRuntimeDownload struct {
	ID, Target, Platform, URL, Filename, SourceURL, SHA256, ManifestSHA256 string
	NoticeSHA256                                                           string
	Size, UnpackedSize, NoticeSize                                         int64
	FileCount                                                              int
}

var aiRuntimeDownloads struct {
	Version    int
	Published  bool
	ReleaseTag string
	Packages   []aiRuntimeDownload
}
var aiRuntimePackages = func() map[string]aiRuntimeDownload {
	if err := json.Unmarshal(aiRuntimeDownloadsJSON, &aiRuntimeDownloads); err != nil {
		panic("invalid runtime download metadata")
	}
	if aiRuntimeDownloads.Version != 1 || len(aiRuntimeDownloads.Packages) != len(aiIndexManifestPins) || aiRuntimeDownloads.ReleaseTag == "" || strings.ContainsAny(aiRuntimeDownloads.ReleaseTag, "/\\?#") {
		panic("invalid runtime release metadata")
	}
	out := map[string]aiRuntimeDownload{}
	for _, d := range aiRuntimeDownloads.Packages {
		target := d.Target
		if target == "" {
			target = d.Platform
		}
		d.Target = target
		if d.ID != "ai-indexer-"+target || aiIndexManifestPins[target] == "" || !validIndexModelStoreHash(d.ManifestSHA256) || aiIndexManifestPins[target] != d.ManifestSHA256 || !validIndexModelStoreHash(d.SHA256) || d.Size <= 0 || d.UnpackedSize <= 0 || d.FileCount < 5 || d.FileCount > 4098 || out[d.ID].ID != "" {
			panic("invalid runtime download descriptor")
		}
		if d.Filename != "CarryOnDrive-ai-indexer-"+target+".zip" || d.URL != "https://github.com/Bjornb2/CarryOnDrive/releases/download/"+aiRuntimeDownloads.ReleaseTag+"/"+d.Filename || d.NoticeSize <= 0 || d.NoticeSize > 8<<20 || !validIndexModelStoreHash(d.NoticeSHA256) {
			panic("invalid runtime source or notice descriptor")
		}
		out[d.ID] = d
	}
	return out
}()

func defaultIndexModelStorePins() indexModelStorePins {
	return indexModelStorePins{
		ManifestSHA256:       "8688dbc0926c1dfdc1b8b7489034e1fedb06f6ac66472dd2d7f0ed6d7d23ba29",
		LegacyManifestSHA256: "0a109f422b47e3a30ba2b10eca18548e944e8a23073ee3f3e947efcf3c45e59f", LegacyManifestSize: 708,
		ModelSHA256: "970aa74c0a90ef7482477cf803618e776e173c007bf957f635f1015bfcfef0e6", ModelSize: 274290656,
	}
}
func aiRuntimePackageID(target string) string { return "ai-indexer-" + target }
func aiHostRuntimeID() string                 { return aiRuntimePackageID(runtime.GOOS + "-" + runtime.GOARCH) }
func runtimePlatformLabel(target string) string {
	return map[string]string{"darwin-arm64": "macOS arm64", "darwin-amd64": "macOS x64", "windows-amd64": "Windows x64", "linux-amd64": "Linux x64", "linux-arm64": "Linux ARM64"}[target]
}
func runtimePackageTitle(target string) string {
	return "CarryOnDrive AI · " + map[string]string{"darwin-arm64": "Mac Apple Silicon", "darwin-amd64": "Mac Intel", "windows-amd64": "Windows x64", "linux-amd64": "Linux x64", "linux-arm64": "Linux ARM64"}[target]
}
func runtimeDownloadPackage(d aiRuntimeDownload) Package {
	available := aiRuntimeDownloads.Published
	return Package{ID: d.ID, Series: d.ID, Kind: "software", Category: "software", Purpose: "ai", Platform: runtimePlatformLabel(d.Target), Version: aiRuntimeDownloads.ReleaseTag, Publisher: "CarryOnDrive and upstream contributors", License: "GPL-3.0-only and retained third-party licenses", NL: runtimePackageTitle(d.Target), EN: runtimePackageTitle(d.Target), DescriptionNL: "Technische runtime voor lokaal indexeren; op Apple Silicon ook voor Ollama MLX. Geen modellen of bibliotheekinhoud.", DescriptionEN: "Technical local indexing runtime; also used by Ollama MLX on Apple Silicon. Contains no models or library content.", URL: d.URL, Digest: d.SHA256, Size: d.Size, UnpackedSize: d.UnpackedSize, DownloadAvailable: &available, SourceURL: d.SourceURL}
}
func nomicDownloadPackage() Package {
	descriptors, err := indexModelStoreDescriptors(aiNomicManifest, defaultIndexModelStorePins())
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(aiNomicManifest)) != defaultIndexModelStorePins().LegacyManifestSHA256 {
		panic("invalid pinned Nomic manifest")
	}
	var size int64
	for _, d := range descriptors {
		size += d.Size
	}
	available := true
	return Package{ID: aiNomicPackageID, Series: aiNomicPackageID, Kind: "software", Category: "software", Purpose: "ai", Platform: "all", Version: "v1.5", Publisher: "Nomic AI", License: "Apache-2.0", NL: "Nomic Embed Text v1.5", EN: "Nomic Embed Text v1.5", DescriptionNL: "Gedeeld embeddingmodel voor alle computers. Alleen downloaden na jouw keuze.", DescriptionEN: "Shared embedding model for all computers. Downloaded only when selected.", URL: aiNomicRegistry + "manifests/v1.5", Digest: defaultIndexModelStorePins().LegacyManifestSHA256, Size: size, DownloadAvailable: &available, SourceURL: "https://huggingface.co/nomic-ai/nomic-embed-text-v1.5"}
}
func aiSetupDownloadPackages() []Package {
	ids := make([]string, 0, len(aiRuntimePackages))
	for id := range aiRuntimePackages {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]Package, 0, len(ids)+1)
	for _, id := range ids {
		out = append(out, runtimeDownloadPackage(aiRuntimePackages[id]))
	}
	out = append(out, nomicDownloadPackage())
	out = append(out, windowsPrerequisitePackage())
	return append(out, e5DownloadPackages()...)
}
func aiSetupPackage(id string) (Package, bool) {
	if d, ok := e5BaseDownloads[id]; ok {
		return e5BasePackage(d), true
	}
	if id == aiWindowsPrerequisiteID {
		return windowsPrerequisitePackage(), true
	}
	if id == aiNomicPackageID {
		return nomicDownloadPackage(), true
	}
	d, ok := aiRuntimePackages[id]
	if ok {
		return runtimeDownloadPackage(d), true
	}
	return e5SetupPackage(id)
}
func (p Package) aiSetupPackage() bool  { _, ok := aiSetupPackage(p.ID); return ok }
func (p Package) downloadAllowed() bool { return p.DownloadAvailable == nil || *p.DownloadAvailable }
func (p Package) runtimeDirectory() string {
	if d, ok := e5BaseDownloads[p.ID]; ok {
		return e5BaseDirectory(d.Target)
	}
	if d, ok := e5Downloads[p.ID]; ok {
		if p.ID == aiE5ModelPackageID {
			return e5ModelDirectory
		}
		return "Apps/AI/e5-runtime-" + d.Target
	}
	d, ok := aiRuntimePackages[p.ID]
	if !ok {
		return ""
	}
	return "Apps/AI/indexer-" + d.Target
}
func (l *Library) aiSetupStatus(p Package) error {
	if p.ID == aiWindowsPrerequisiteID {
		return l.windowsPrerequisiteStatus(context.Background())
	}
	if p.ID == aiNomicPackageID {
		return l.nomicStatus(context.Background())
	}
	d, ok := aiRuntimeDescriptor(p.ID)
	if !ok {
		return fs.ErrInvalid
	}
	return l.verifyRuntimeTree(context.Background(), p.runtimeDirectory(), d, true, false)
}

// Every file is checked before caching. The cache is invalidated by object,
// size or modification-time changes, not merely by trusting a receipt.
func (l *Library) checkedSetupFile(ctx context.Context, name string, size int64, digest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := l.safe(name, false); err != nil {
		return err
	}
	st, err := l.root.Lstat(name)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() != size {
		return transfer.BadDigest
	}
	key := "ai-setup:" + digest + ":" + name
	if value, ok := l.checks.Load(key); ok {
		c := value.(fileCheck)
		if c.err == nil && os.SameFile(st, c.info) && st.Size() == c.info.Size() && st.ModTime() == c.info.ModTime() {
			return nil
		}
	}
	f, err := l.root.Open(name)
	if err != nil {
		return err
	}
	if !transfer.SingleLink(f) {
		f.Close()
		return fs.ErrPermission
	}
	err = transfer.CheckContext(ctx, f, size, digest, nil)
	after, se := l.root.Lstat(name)
	err = errors.Join(err, f.Close(), se)
	if err != nil {
		return err
	}
	if !os.SameFile(st, after) || st.ModTime() != after.ModTime() {
		return fs.ErrPermission
	}
	l.checks.Store(key, fileCheck{info: after, at: time.Now()})
	return nil
}
func (l *Library) nomicStatus(ctx context.Context) error {
	name := indexModelStoreSource + "/" + indexModelStoreManifest
	raw, err := l.read(name)
	if err != nil {
		return err
	}
	descriptors, err := indexModelStoreDescriptors(raw, defaultIndexModelStorePins())
	if err != nil {
		return err
	}
	for _, d := range descriptors {
		if err = l.checkedSetupFile(ctx, indexModelStoreSource+"/blobs/sha256-"+strings.TrimPrefix(d.Digest, "sha256:"), d.Size, strings.TrimPrefix(d.Digest, "sha256:")); err != nil {
			return err
		}
	}
	return nil
}

const nomicDownloadIntent = "nomic-download-v1"

func (l *Library) nomicPending() bool {
	raw, err := l.read(nomicDownloadPackage().stage())
	return err == nil && string(raw) == nomicDownloadIntent
}

func (l *Library) nomicReceived() int64 {
	ds, err := indexModelStoreDescriptors(aiNomicManifest, defaultIndexModelStorePins())
	if err != nil {
		return 0
	}
	var n int64
	for _, d := range ds {
		name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(d.Digest, "sha256:")
		if l.checkedSetupFile(context.Background(), name, d.Size, strings.TrimPrefix(d.Digest, "sha256:")) == nil {
			n += d.Size
			continue
		}
		if l.safe(name+".partial", false) == nil {
			if st, e := l.root.Lstat(name + ".partial"); e == nil && st.Mode().IsRegular() && st.Size() <= d.Size {
				n += st.Size()
			}
		}
	}
	return n
}
func (l *Library) installNomicPackage(ctx context.Context, p Package, progress, checked func(int64)) error {
	return l.installNomicWithManifest(ctx, p, aiNomicManifest, defaultIndexModelStorePins(), aiNomicRegistry, &http.Client{Timeout: 24 * time.Hour, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 6 || req.URL.Scheme != "https" || req.URL.User != nil {
			return fs.ErrPermission
		}
		return nil
	}}, progress, checked)
}
func (l *Library) installNomicWithManifest(ctx context.Context, p Package, raw []byte, pins indexModelStorePins, registry string, client *http.Client, progress, checked func(int64)) error {
	if err := l.writer(); err != nil {
		return err
	}
	ds, err := indexModelStoreDescriptors(raw, pins)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = l.save(p.stage(), []byte(nomicDownloadIntent)); err != nil {
		return err
	}
	var done int64
	for _, d := range ds {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(d.Digest, "sha256:")
		if l.checkedSetupFile(ctx, name, d.Size, strings.TrimPrefix(d.Digest, "sha256:")) != nil {
			tmp := name + ".partial"
			if err = l.safe(tmp, true); err != nil {
				return err
			}
			f, e := l.openSetupStage(tmp)
			if e != nil {
				return e
			}
			e = transfer.Download(ctx, client, f, []string{registry + "blobs/" + d.Digest}, d.Size, func(n int64) {
				if progress != nil {
					progress(done + n)
				}
			})
			if e == nil {
				e = transfer.CheckContext(ctx, f, d.Size, strings.TrimPrefix(d.Digest, "sha256:"), nil)
			}
			e = errors.Join(e, f.Sync(), f.Close())
			if e != nil {
				if errors.Is(e, transfer.BadDigest) {
					_ = l.root.Remove(tmp)
				}
				return e
			}
			if e = l.writer(); e != nil {
				return e
			}
			if e = ctx.Err(); e != nil {
				return e
			}
			if e = l.safe(name, true); e != nil {
				return e
			}
			// Shared Qwen blobs and all unreferenced provider files remain untouched.
			if e = l.root.Rename(tmp, name); e != nil {
				return e
			}
			if e = l.checkedSetupFile(ctx, name, d.Size, strings.TrimPrefix(d.Digest, "sha256:")); e != nil {
				return e
			}
		}
		done += d.Size
		if progress != nil {
			progress(done)
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if checked != nil {
		checked(done)
	}
	// The manifest is the commit marker and is installed last. Existing valid
	// migrated manifests need not be replaced and remain byte-identical.
	existing, e := l.read(indexModelStoreSource + "/" + indexModelStoreManifest)
	if e != nil {
		if !errors.Is(e, fs.ErrNotExist) {
			return e
		}
	} else if existingDescriptors, parseErr := indexModelStoreDescriptors(existing, pins); parseErr == nil {
		valid := true
		for _, descriptor := range existingDescriptors {
			name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(descriptor.Digest, "sha256:")
			// A migrated provider manifest additionally references the original
			// immutable 708-byte manifest. Repair that metadata locally, never
			// replace a valid legacy layout or download a mutable manifest.
			if descriptor.Digest == "sha256:"+pins.LegacyManifestSHA256 && descriptor.Size == int64(len(raw)) && l.checkedSetupFile(ctx, name, descriptor.Size, pins.LegacyManifestSHA256) != nil {
				if saveErr := l.save(name, raw); saveErr != nil {
					return saveErr
				}
			}
			if l.checkedSetupFile(ctx, name, descriptor.Size, strings.TrimPrefix(descriptor.Digest, "sha256:")) != nil {
				valid = false
				break
			}
		}
		if valid {
			_ = l.root.Remove(p.stage())
			return l.recordPackage(p)
		}
	}
	if err = l.save(indexModelStoreSource+"/"+indexModelStoreManifest, raw); err != nil {
		return err
	}
	_ = l.root.Remove(p.stage())
	return l.recordPackage(p)
}
func (l *Library) openSetupStage(name string) (*os.File, error) {
	if err := l.safe(name, true); err != nil {
		return nil, err
	}
	before, e := l.root.Lstat(name)
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return nil, e
	}
	if e == nil && !before.Mode().IsRegular() {
		return nil, fs.ErrPermission
	}
	f, e := l.root.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	after, e := f.Stat()
	if e != nil {
		f.Close()
		return nil, e
	}
	current, nameErr := l.root.Lstat(name)
	if nameErr != nil || !current.Mode().IsRegular() || !os.SameFile(current, after) {
		f.Close()
		return nil, fs.ErrPermission
	}
	if e != nil || !transfer.SingleLink(f) || (before != nil && !os.SameFile(before, after)) {
		f.Close()
		return nil, fs.ErrPermission
	}
	return f, nil
}
func runtimeFileNames(target string) (string, string) {
	suffix := ""
	if strings.HasPrefix(target, "windows-") {
		suffix = ".exe"
	}
	return "node/bin/node" + suffix, "sqlite-rag" + suffix
}
func runtimeManifestEntries(raw []byte, d aiRuntimeDownload) (map[string]aiIndexRuntimeFile, error) {
	if len(raw) > 2<<20 || fmt.Sprintf("%x", sha256.Sum256(raw)) != d.ManifestSHA256 {
		return nil, transfer.BadDigest
	}
	var manifest struct {
		Version int
		Files   []aiIndexRuntimeFile
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&manifest) != nil || decoder.Decode(new(any)) != io.EOF || manifest.Version != 1 || len(manifest.Files) < 3 || len(manifest.Files) > 4096 {
		return nil, fs.ErrInvalid
	}
	out := map[string]aiIndexRuntimeFile{}
	var total int64
	for _, f := range manifest.Files {
		if !fs.ValidPath(f.Path) || f.Path == "runtime-manifest.json" || strings.ContainsAny(f.Path, "\\:\x00") || !validIndexModelStoreHash(f.SHA256) || f.Size < 0 || f.Size > 2<<30 || out[f.Path].Path != "" {
			return nil, fs.ErrInvalid
		}
		// Cross-platform portable archives may not alias files on case-folding media.
		for old := range out {
			if strings.EqualFold(old, f.Path) || strings.HasPrefix(strings.ToLower(old)+"/", strings.ToLower(f.Path)+"/") || strings.HasPrefix(strings.ToLower(f.Path)+"/", strings.ToLower(old)+"/") {
				return nil, fs.ErrInvalid
			}
		}
		out[f.Path] = f
		total += f.Size
	}
	node, helper := runtimeFileNames(d.Target)
	if strings.HasPrefix(d.ID, "ai-e5-base-") {
		for _, name := range []string{node, helper, "worker.mjs", "extractor.mjs"} {
			if out[name].Path == "" {
				return nil, fs.ErrInvalid
			}
		}
	} else if strings.HasPrefix(d.ID, "ai-e5-") {
		required := []string{"package.json", helper}
		if d.ID == aiE5ModelPackageID {
			required = []string{"onnx/model_qint8_avx512_vnni.onnx", "tokenizer.json", "tokenizer_config.json", "config.json"}
		}
		for _, name := range required {
			if out[name].Path == "" {
				return nil, fs.ErrInvalid
			}
		}
	} else if out[node].Path == "" || out[helper].Path == "" || out["worker.mjs"].Path == "" {
		return nil, fs.ErrInvalid
	}
	out["runtime-manifest.json"] = aiIndexRuntimeFile{Path: "runtime-manifest.json", Size: int64(len(raw)), SHA256: d.ManifestSHA256}
	total += int64(len(raw))
	if d.NoticeSize > 0 {
		if !validIndexModelStoreHash(d.NoticeSHA256) || d.NoticeSize > 8<<20 || out[aiRuntimeNotice].Path != "" {
			return nil, fs.ErrInvalid
		}
		out[aiRuntimeNotice] = aiIndexRuntimeFile{Path: aiRuntimeNotice, Size: d.NoticeSize, SHA256: d.NoticeSHA256}
		total += d.NoticeSize
	}
	if d.FileCount != len(out) || d.UnpackedSize != total {
		return nil, fs.ErrInvalid
	}
	return out, nil
}
func (l *Library) verifyRuntimeTree(ctx context.Context, base string, d aiRuntimeDownload, hashFiles, strict bool) error {
	if err := l.safe(base+"/runtime-manifest.json", false); err != nil {
		return err
	}
	f, err := l.root.Open(base + "/runtime-manifest.json")
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	entries, err := runtimeManifestEntries(raw, d)
	if err != nil {
		return err
	}
	for name, item := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		if hashFiles {
			err = l.checkedSetupFile(ctx, base+"/"+name, item.Size, item.SHA256)
		} else {
			var st fs.FileInfo
			st, err = l.root.Lstat(base + "/" + name)
			if err == nil && (!st.Mode().IsRegular() || st.Size() != item.Size) {
				err = transfer.BadDigest
			}
		}
		if err != nil {
			if name == aiRuntimeNotice && !strict && errors.Is(err, fs.ErrNotExist) {
				if _, receiptErr := l.root.Lstat(runtimeDownloadPackage(d).receipt()); errors.Is(receiptErr, fs.ErrNotExist) {
					continue
				}
			}
			return err
		}
	}
	if strict {
		return fs.WalkDir(l.root.FS(), base, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			relative := strings.TrimPrefix(name, base+"/")
			if _, ok := entries[relative]; !ok {
				return fs.ErrInvalid
			}
			return nil
		})
	}
	return nil
}
func runtimeArchiveMode(f *zip.File) bool {
	mode := f.Mode().Perm()
	if mode == 0644 {
		return true
	}
	if mode != 0755 {
		return false
	}
	return slices.Contains([]string{"node", "node.exe", "ollama", "ollama.exe", "sqlite-rag", "sqlite-rag.exe", "llama-server", "llama-server.exe", "llama-quantize", "llama-quantize.exe"}, path.Base(f.Name))
}
func (l *Library) extractRuntime(ctx context.Context, archive *os.File, stage string, d aiRuntimeDownload) error {
	info, err := archive.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return err
	}
	if len(zr.File) != d.FileCount {
		return fs.ErrInvalid
	}
	var manifest *zip.File
	seen := map[string]bool{}
	for _, f := range zr.File {
		if f.Name == "runtime-manifest.json" {
			if manifest != nil {
				return fs.ErrInvalid
			}
			manifest = f
		}
	}
	if manifest == nil || manifest.UncompressedSize64 > 2<<20 {
		return fs.ErrInvalid
	}
	reader, err := manifest.Open()
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(reader, (2<<20)+1))
	err = errors.Join(err, reader.Close())
	if err != nil {
		return err
	}
	allowed, err := runtimeManifestEntries(raw, d)
	if err != nil {
		return err
	}
	// Validate the entire central directory before writing even the first file.
	for _, f := range zr.File {
		item, ok := allowed[f.Name]
		if !ok || seen[strings.ToLower(f.Name)] || !runtimeArchiveMode(f) || !f.Mode().IsRegular() || f.Mode()&os.ModeType != 0 || f.UncompressedSize64 != uint64(item.Size) || strings.ContainsAny(f.Name, "\\:\x00") || !fs.ValidPath(f.Name) {
			return fs.ErrInvalid
		}
		seen[strings.ToLower(f.Name)] = true
	}
	if err = l.root.Mkdir(stage, 0700); err != nil {
		return err
	}
	for _, f := range zr.File {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := stage + "/" + f.Name
		if err = l.safe(name, true); err != nil {
			return err
		}
		mode := os.FileMode(0600)
		// The entire archive digest is pinned as well as file contents. Preserve
		// its reviewed executable flags, including provider subprocess binaries.
		if f.Mode()&0111 != 0 {
			mode = 0700
		}
		out, e := l.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if e != nil {
			return e
		}
		in, e := f.Open()
		if e != nil {
			out.Close()
			return e
		}
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(out, h), indexModelStoreReader{ctx: ctx, reader: io.LimitReader(in, allowed[f.Name].Size+1)})
		if e == nil && (n != allowed[f.Name].Size || hex.EncodeToString(h.Sum(nil)) != allowed[f.Name].SHA256) {
			e = transfer.BadDigest
		}
		e = errors.Join(e, in.Close(), out.Sync(), out.Close())
		if e != nil {
			return e
		}
	}
	return l.verifyRuntimeTree(ctx, stage, d, true, true)
}
func (l *Library) installRuntimePackage(ctx context.Context, p Package, progress, checked func(int64)) error {
	if p.ID == aiE5ModelPackageID {
		return l.installE5ModelDirect(ctx, p, progress, checked)
	}
	d, ok := aiRuntimeDescriptor(p.ID)
	if !ok || p.Digest != d.SHA256 || p.Size != d.Size {
		return fs.ErrInvalid
	}
	if err := l.writer(); err != nil {
		return err
	}
	if l.aiSetupStatus(p) == nil {
		// Recognizing an existing frozen runtime must not write a new managed
		// receipt that would retroactively require distribution-only notices.
		return nil
	}
	if !p.downloadAllowed() {
		return errors.New("Deze runtime-download is nog niet gepubliceerd")
	}
	if transfer.Plan(p.Size, l.received(p), l.Status().Free, d.UnpackedSize+workspace).Shortage > 0 {
		return errors.New("Onvoldoende schijfruimte voor de runtime")
	}
	stage := p.stage()
	f, err := l.openSetupStage(stage)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 24 * time.Hour, CheckRedirect: p.checkRedirect}
	err = transfer.Download(ctx, client, f, []string{p.URL}, p.Size, progress)
	if err == nil {
		err = transfer.CheckContext(ctx, f, p.Size, p.Digest, checked)
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		f.Close()
		if errors.Is(err, transfer.BadDigest) {
			_ = l.root.Remove(stage)
		}
		return err
	}
	tree := "Updates/staging/runtime-" + p.ID + "-" + rand.Text()
	if err = l.safe(tree+"/probe", true); err != nil {
		f.Close()
		return err
	}
	if err = l.root.Remove(tree); err != nil {
		f.Close()
		return err
	}
	defer l.root.RemoveAll(tree)
	err = l.extractRuntime(ctx, f, tree, d)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = l.activateRuntimeTree(ctx, p, d, tree); err == nil {
		_ = l.root.Remove(stage)
	}
	return err
}

// activateRuntimeTree atomically activates a fully verified staging tree.
func (l *Library) activateRuntimeTree(ctx context.Context, p Package, d aiRuntimeDownload, tree string) error {
	var err error
	if err = l.writer(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// Same lock order as reserving an index worker. A running or loaded provider
	// must never have its executable tree replaced underneath it.
	l.indexControl.Lock()
	defer l.indexControl.Unlock()
	l.ai.mu.Lock()
	defer l.ai.mu.Unlock()
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = l.writer(); err != nil {
		return err
	}
	if (d.Target == runtime.GOOS+"-"+runtime.GOARCH || p.ID == aiE5ModelPackageID) && (l.indexControl.running || l.ai.stop != nil || l.ai.ollama != nil || l.ai.resident != nil) {
		return errors.New("Stop lokale AI en indexeren voordat je de runtime installeert")
	}
	target := p.runtimeDirectory()
	if err = l.safe(path.Dir(target)+"/probe", true); err != nil {
		return err
	}
	backup := "Updates/damaged/runtime-" + p.ID + "-" + rand.Text()
	old := false
	if current, e := l.root.Lstat(target); e == nil {
		if !current.IsDir() || current.Mode()&os.ModeSymlink != 0 {
			return fs.ErrPermission
		}
		if e = l.safe(backup+"/probe", true); e != nil {
			return e
		}
		if e = l.root.Remove(backup); e != nil {
			return e
		}
		if e = l.root.Rename(target, backup); e != nil {
			return e
		}
		old = true
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if err = l.root.Rename(tree, target); err != nil {
		if old {
			if _, targetErr := l.root.Lstat(target); errors.Is(targetErr, fs.ErrNotExist) {
				err = errors.Join(err, l.root.Rename(backup, target))
			}
		}
		return err
	}
	activated, err := l.root.Lstat(target)
	if err != nil {
		return err
	}
	rollback := func(cause error) error {
		current, e := l.root.Lstat(target)
		if e != nil || !os.SameFile(activated, current) {
			return errors.Join(cause, fs.ErrPermission)
		}
		if e = l.root.RemoveAll(target); e != nil {
			return errors.Join(cause, e)
		}
		if old {
			cause = errors.Join(cause, l.root.Rename(backup, target))
		}
		return cause
	}
	if err = l.verifyRuntimeTree(ctx, target, d, true, true); err != nil {
		return rollback(err)
	}
	if err = l.recordPackage(p); err != nil {
		return rollback(err)
	}
	l.indexControl.runtimeMu.Lock()
	l.indexControl.runtimeValid = false
	l.indexControl.runtimeFiles = nil
	l.indexControl.runtimeMu.Unlock()
	return nil
}

func aiPackageTitle(p Package, locale string) string {
	if locale == "nl" {
		return p.NL
	}
	return p.EN
}

func (l *Library) aiSetupFiles(ids []string) []AIFile {
	result := make([]AIFile, 0, len(ids))
	for _, id := range ids {
		p, ok := aiSetupPackage(id)
		if !ok {
			continue
		}
		f := AIFile{ID: p.documentID(), Name: p.ID, Title: aiPackageTitle(p, l.Preferences().Language), Size: p.Size, UnpackedSize: p.UnpackedSize, Requires: p.Requires, Ready: l.statusCheck(p) == nil, DownloadAvailable: p.DownloadAvailable, SourceCodeURL: p.SourceURL}
		result = append(result, f)
	}
	return result
}

func aiRuntimeDescriptor(id string) (aiRuntimeDownload, bool) {
	if d, ok := e5BaseDownloads[id]; ok {
		return d, true
	}
	if d, ok := aiRuntimePackages[id]; ok {
		return d, true
	}
	d, ok := e5Downloads[id]
	return d, ok
}
