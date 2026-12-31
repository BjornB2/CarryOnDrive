package library

import (
	"context"
	_ "embed"
	"encoding/json"
	"io/fs"
	"runtime"
	"slices"
	"strings"
)

const aiE5ModelPackageID = "ai-e5-small-model"
const e5ModelDirectory = "Apps/AI/e5-small-model"

// Separate add-ons leave all previously published indexer/model pins intact.
// There is no model download during launch, query or migration selection.
//
//go:embed ai-e5-downloads.json
var aiE5DownloadsJSON []byte

var aiE5Downloads struct {
	Version    int
	Published  bool
	ReleaseTag string
	Packages   []aiRuntimeDownload
}

var e5Downloads = func() map[string]aiRuntimeDownload {
	if json.Unmarshal(aiE5DownloadsJSON, &aiE5Downloads) != nil || aiE5Downloads.Version != 1 || len(aiE5Downloads.Packages) != 6 || aiE5Downloads.ReleaseTag == "" || strings.ContainsAny(aiE5Downloads.ReleaseTag, "/\\?#") {
		panic("invalid E5 download metadata")
	}
	out := map[string]aiRuntimeDownload{}
	for _, d := range aiE5Downloads.Packages {
		model := d.ID == aiE5ModelPackageID
		if (model && d.Target != "all") || (!model && (d.ID != "ai-e5-runtime-"+d.Target || runtimePlatformLabel(d.Target) == "")) || out[d.ID].ID != "" {
			panic("invalid E5 download identity")
		}
		filename := "CarryOnDrive-e5-runtime-" + d.Target + ".zip"
		if model {
			filename = "CarryOnDrive-e5-small-model.zip"
		}
		if d.Filename != filename || d.URL != "https://github.com/Bjornb2/CarryOnDrive/releases/download/"+aiE5Downloads.ReleaseTag+"/"+filename || d.SourceURL != "https://github.com/Bjornb2/CarryOnDrive/releases/download/"+aiE5Downloads.ReleaseTag+"/CarryOnDrive-source-"+aiE5Downloads.ReleaseTag+".tar.gz" || !validIndexModelStoreHash(d.SHA256) || !validIndexModelStoreHash(d.ManifestSHA256) || !validIndexModelStoreHash(d.NoticeSHA256) || d.Size <= 0 || d.UnpackedSize <= 0 || d.FileCount < 5 || d.FileCount > 4098 || d.NoticeSize <= 0 || d.NoticeSize > 8<<20 {
			panic("invalid E5 download descriptor")
		}
		out[d.ID] = d
	}
	return out
}()

func e5HostRuntimeID() string    { return "ai-e5-runtime-" + runtime.GOOS + "-" + runtime.GOARCH }
func e5RuntimeDirectory() string { return "Apps/AI/e5-runtime-" + runtime.GOOS + "-" + runtime.GOARCH }

func e5DownloadPackage(d aiRuntimeDownload) Package {
	if d.ID == aiE5ModelPackageID {
		return e5DirectModelPackage(d)
	}
	available := aiE5Downloads.Published
	model := d.ID == aiE5ModelPackageID
	title := "E5-small · " + runtimePackageTitle(d.Target)
	platform := runtimePlatformLabel(d.Target)
	nl, en := "CPU-runtime voor E5-small; geen modellen of bibliotheekinhoud.", "CPU runtime for E5-small; no models or library content."
	publisher, license := "Microsoft, Hugging Face and CarryOnDrive", "GPL-3.0-only, MIT and Apache-2.0; retained third-party notices"
	if model {
		title, platform = "Multilingual E5-small · INT8", "all"
		nl, en = "Licht meertalig embeddingmodel voor nieuwe indexen. Geschikt vanaf 8 GB totaal RAM; geen chatmodel.", "Light multilingual embedding model for new indexes. Designed for systems with 8 GB total RAM or more; not a chat model."
		publisher, license = "intfloat", "MIT"
	}
	return Package{ID: d.ID, Series: d.ID, Kind: "software", Category: "software", Purpose: "ai", Platform: platform, Version: aiE5Downloads.ReleaseTag, Publisher: publisher, License: license, NL: title, EN: title, DescriptionNL: nl, DescriptionEN: en, URL: d.URL, Digest: d.SHA256, Size: d.Size, UnpackedSize: d.UnpackedSize, DownloadAvailable: &available, SourceURL: d.SourceURL}
}

func e5DownloadPackages() []Package {
	ids := make([]string, 0, len(e5Downloads))
	for id := range e5Downloads {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]Package, 0, len(ids))
	for _, id := range ids {
		out = append(out, e5DownloadPackage(e5Downloads[id]))
	}
	return out
}

func e5SetupPackage(id string) (Package, bool) {
	d, ok := e5Downloads[id]
	if !ok {
		return Package{}, false
	}
	return e5DownloadPackage(d), true
}

func (l *Library) e5Status(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, id := range []string{e5HostRuntimeID(), aiE5ModelPackageID} {
		d, ok := e5Downloads[id]
		if !ok {
			return fs.ErrInvalid
		}
		base := e5RuntimeDirectory()
		if id == aiE5ModelPackageID {
			base = e5ModelDirectory
		}
		if err := l.verifyRuntimeTree(ctx, base, d, true, false); err != nil {
			return err
		}
	}
	return nil
}
