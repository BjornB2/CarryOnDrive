package library

import (
	"context"
	_ "embed"
	"encoding/json"
	"path/filepath"
	"runtime"
)

// E5-only Node/libzim/extractor/SQLite subset. Legacy Nomic/chat directories
// and immutable manifests remain separate and unmodified.
//
//go:embed e5-base-downloads.json
var e5BaseDownloadsJSON []byte
var e5BaseDownloads = func() map[string]aiRuntimeDownload {
	var metadata struct {
		Version  int
		Packages []aiRuntimeDownload
	}
	if json.Unmarshal(e5BaseDownloadsJSON, &metadata) != nil || metadata.Version != 1 || len(metadata.Packages) != 5 {
		panic("invalid bundled E5 base metadata")
	}
	out := map[string]aiRuntimeDownload{}
	for _, d := range metadata.Packages {
		if d.ID != "ai-e5-base-"+d.Target || runtimePlatformLabel(d.Target) == "" || d.URL != "" || !validIndexModelStoreHash(d.SHA256) || !validIndexModelStoreHash(d.ManifestSHA256) || !validIndexModelStoreHash(d.NoticeSHA256) || d.Size <= 0 || d.UnpackedSize <= 0 || d.FileCount < 5 || d.FileCount > 4098 || d.NoticeSize <= 0 || out[d.ID].ID != "" {
			panic("invalid bundled E5 base descriptor")
		}
		out[d.ID] = d
	}
	return out
}()

func e5BaseHostID() string                 { return "ai-e5-base-" + runtime.GOOS + "-" + runtime.GOARCH }
func e5BaseDirectory(target string) string { return "Apps/AI/e5-base-" + target }
func e5BasePackage(d aiRuntimeDownload) Package {
	available := len(bundledIndexRuntimeArchive(d.ID)) > 0
	return Package{ID: d.ID, Series: d.ID, Kind: "software", Category: "software", Purpose: "ai", Platform: runtimePlatformLabel(d.Target), Version: "e5-base-v1", Publisher: "CarryOnDrive and upstream contributors", License: "GPL-3.0-only and retained third-party licenses", NL: "Ingebouwde E5-indexer", EN: "Built-in E5 indexer", Digest: d.SHA256, Size: d.Size, UnpackedSize: d.UnpackedSize, SourceURL: d.SourceURL, DownloadAvailable: &available}
}
func (w *Kiwix) indexRuntimeForModel(model string) (node, worker, helper, models string, ok bool) {
	if model != aiE5IndexModel {
		return w.indexRuntime()
	}
	d, exists := e5BaseDownloads[e5BaseHostID()]
	if !exists {
		return w.indexRuntime()
	}
	base := e5BaseDirectory(d.Target)
	if w.l.verifyRuntimeTree(context.Background(), base, d, true, false) != nil {
		return w.indexRuntime()
	}
	nodeName, helperName := runtimeFileNames(d.Target)
	absolute := func(name string) string { return filepath.Join(w.l.state.Path, filepath.FromSlash(base+"/"+name)) }
	return absolute(nodeName), absolute("worker.mjs"), absolute(helperName), filepath.Join(w.l.state.Path, "Indexes", "NOMAD", "ollama-models"), true
}
