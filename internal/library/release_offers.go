package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const releaseOffersPath = "Config/catalog/github-release-offers-v1.json"
const releaseOffersLimit = 4 << 20

type githubReleaseAsset struct {
	Name, State, Digest string
	Size                int64
	URL                 string `json:"browser_download_url"`
}
type githubReleaseMetadata struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []githubReleaseAsset
}
type releaseOfferRecord struct {
	Repo    string
	Release githubReleaseMetadata
}
type releaseOfferSet struct {
	Version  int
	Releases []releaseOfferRecord
	Packages []Package `json:"-"`
}

var wadaBetaTag = regexp.MustCompile(`^beta_[1-9][0-9]{0,8}$`)

// Only these reviewed publishers may replace the exact baseline version token
// in an otherwise identical asset filename. Timestamp/build names have no rule.
var releaseVersionTemplates = map[string]bool{
	"pbatard/rufus": true, "tangency-labs/solidcraft": true, "FreeCAD/FreeCAD": true,
	"OrcaSlicer/OrcaSlicer": true, "balena-io/etcher": true, "raspberrypi/rpi-imager": true,
	"rescuezilla/rescuezilla": true, "tumic0/GPXSee": true, "protomaps/go-pmtiles": true,
	"brave/brave-browser": true, "Ultimaker/Cura": true, "prusa3d/PrusaSlicer": true,
}

func standaloneReleaseSource(p Package) (repo, filename string, ok bool) {
	if p.Kind != "software" || p.Category != "software" || p.Purpose == "ai" || p.Requires != "" || p.ExtractID != "" || cliPlans[p.ID] != nil || (p.Purpose == "radio" && !strings.HasPrefix(p.Series, "wadamesh-")) {
		return
	}
	u, e := url.Parse(p.URL)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
		return
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) != 6 || parts[2] != "releases" || parts[3] != "download" || !softwareFile.MatchString(parts[4]) || !softwareFile.MatchString(parts[5]) {
		return
	}
	repo = parts[0] + "/" + parts[1]
	if repo == "astral-sh/python-build-standalone" || strings.EqualFold(repo, "Bjornb2/CarryOnDrive") {
		return "", "", false
	}
	return repo, parts[5], true
}

func releaseBaselines() (map[string][]Package, error) {
	var items []Package
	if e := json.Unmarshal(software, &items); e != nil {
		return nil, e
	}
	latest := map[string]Package{}
	for _, p := range items {
		if _, _, ok := standaloneReleaseSource(p); !ok {
			continue
		}
		if !validSoftware(p) {
			return nil, fs.ErrInvalid
		}
		k := key(p)
		if old, ok := latest[k]; !ok || versionAfter(p.Version, old.Version) {
			latest[k] = p
		}
	}
	out := map[string][]Package{}
	for _, p := range latest {
		repo, _, _ := standaloneReleaseSource(p)
		out[repo] = append(out[repo], p)
	}
	for repo := range out {
		sort.Slice(out[repo], func(i, j int) bool { return out[repo][i].ID < out[repo][j].ID })
	}
	return out, nil
}

func offerVersion(repo, tag string) string {
	if len(tag) > 64 || !softwareFile.MatchString(tag) {
		return ""
	}
	if repo == "ALLFATHER-BV/wadamesh" && wadaBetaTag.MatchString(tag) {
		return tag
	}
	return releaseVersion(strings.TrimPrefix(tag, "version_"))
}

func releaseAssetName(p Package, repo, version string) string {
	_, name, ok := standaloneReleaseSource(p)
	if !ok {
		return ""
	}
	if strings.Contains(name, p.Version) {
		if !releaseVersionTemplates[repo] || strings.Count(name, p.Version) != 1 {
			return ""
		}
		return strings.Replace(name, p.Version, version, 1)
	}
	return name
}

// A release supplies only a file derived from an embedded standalone blueprint.
// Paths, platform choices, notices and execution are never provided by the API.
func validatedReleaseOffers(repo string, release githubReleaseMetadata) (releaseOfferRecord, []Package, error) {
	record := releaseOfferRecord{Repo: repo, Release: githubReleaseMetadata{Tag: release.Tag}}
	baselines, e := releaseBaselines()
	if e != nil {
		return record, nil, e
	}
	version := offerVersion(repo, release.Tag)
	if len(baselines[repo]) == 0 || version == "" || release.Draft || release.Prerelease || len(release.Assets) > 1024 {
		return record, nil, fs.ErrInvalid
	}
	assets := map[string]githubReleaseAsset{}
	for _, asset := range release.Assets {
		if _, exists := assets[asset.Name]; exists {
			return record, nil, fs.ErrInvalid
		}
		assets[asset.Name] = asset
	}
	out := []Package{}
	used := map[string]bool{}
	for _, base := range baselines[repo] {
		name := releaseAssetName(base, repo, version)
		asset, ok := assets[name]
		if !ok || name == "" {
			continue
		}
		wantURL := "https://github.com/" + repo + "/releases/download/" + release.Tag + "/" + name
		maxSize := int64(8 << 30)
		if base.Purpose == "radio" {
			maxSize = 64 << 20
		}
		if asset.State != "uploaded" || asset.URL != wantURL || asset.Size <= 0 || asset.Size > maxSize || !strings.HasPrefix(asset.Digest, "sha256:") || !validIndexModelStoreHash(strings.TrimPrefix(asset.Digest, "sha256:")) {
			continue
		}
		digest := strings.TrimPrefix(asset.Digest, "sha256:")
		p := base
		p.ID = base.Series + "-release-" + strings.NewReplacer("_", "-", ".", "-", "+", "-").Replace(strings.ToLower(release.Tag)) + "-" + digest
		// receipt() appends '-' + 64 SHA characters + '.json'. Keep that
		// filename component below 255 bytes on portable filesystems.
		if len(p.ID) > 180 {
			return record, nil, fs.ErrInvalid
		}
		p.Version, p.URL, p.Size, p.Digest = version, wantURL, asset.Size, digest
		p.SourceURL = "https://github.com/" + repo + "/tree/" + release.Tag
		p.ManualOnly = true
		p.DownloadAvailable = nil
		p.UnpackedSize = 0
		if !validSoftware(p) || p.Path() == base.Path() || p.Series != base.Series || p.Platform != base.Platform {
			return record, nil, fs.ErrInvalid
		}
		out = append(out, p)
		if !used[name] {
			record.Release.Assets = append(record.Release.Assets, asset)
			used[name] = true
		}
	}
	sort.Slice(record.Release.Assets, func(i, j int) bool { return record.Release.Assets[i].Name < record.Release.Assets[j].Name })
	return record, out, nil
}

// Publisher identity checks must inherit the compiled baseline's independent
// pin, but only after every derived package field matches the validated offer.
func validatedReleaseOfferBase(p Package) (Package, bool) {
	u, e := url.Parse(p.URL)
	if e != nil {
		return Package{}, false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) != 6 {
		return Package{}, false
	}
	repo := parts[0] + "/" + parts[1]
	_, offers, e := validatedReleaseOffers(repo, githubReleaseMetadata{Tag: parts[4], Assets: []githubReleaseAsset{{Name: parts[5], State: "uploaded", Digest: "sha256:" + p.Digest, Size: p.Size, URL: p.URL}}})
	if e != nil {
		return Package{}, false
	}
	for _, offer := range offers {
		if offer != p {
			continue
		}
		baselines, e := releaseBaselines()
		if e != nil {
			break
		}
		for _, base := range baselines[repo] {
			if key(base) == key(p) {
				return base, true
			}
		}
	}
	return Package{}, false
}

func parseReleaseOffers(raw []byte) (*releaseOfferSet, error) {
	if len(raw) > releaseOffersLimit {
		return nil, fs.ErrInvalid
	}
	var saved releaseOfferSet
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&saved) != nil || decoder.Decode(new(any)) != io.EOF || saved.Version != 1 || len(saved.Releases) > 256 {
		return nil, fs.ErrInvalid
	}
	seen, ids := map[string]bool{}, map[string]bool{}
	for _, record := range saved.Releases {
		id := record.Repo + "@" + record.Release.Tag
		if seen[id] {
			return nil, fs.ErrInvalid
		}
		seen[id] = true
		normal, packages, e := validatedReleaseOffers(record.Repo, record.Release)
		if e != nil || len(packages) == 0 || len(normal.Release.Assets) != len(record.Release.Assets) {
			return nil, fs.ErrInvalid
		}
		for _, p := range packages {
			if ids[p.ID] {
				return nil, fs.ErrInvalid
			}
			ids[p.ID] = true
			saved.Packages = append(saved.Packages, p)
		}
		if len(saved.Packages) > 4096 {
			return nil, fs.ErrInvalid
		}
	}
	return &saved, nil
}

func (l *Library) readReleaseOffers() ([]byte, error) {
	if e := l.safe(releaseOffersPath, false); e != nil {
		return nil, e
	}
	f, e := l.root.Open(releaseOffersPath)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > releaseOffersLimit {
		return nil, fs.ErrInvalid
	}
	return io.ReadAll(io.LimitReader(f, releaseOffersLimit+1))
}

func (l *Library) loadReleaseOffers() {
	if raw, e := l.readReleaseOffers(); e == nil {
		if saved, e := parseReleaseOffers(raw); e == nil {
			l.releaseOffers.Store(saved)
		}
	}
}

func (l *Library) releaseOfferPackages() []Package {
	if saved := l.releaseOffers.Load(); saved != nil {
		return append([]Package{}, saved.Packages...)
	}
	return nil
}

func (l *Library) acceptReleaseOffers(repo string, release githubReleaseMetadata) error {
	record, packages, e := validatedReleaseOffers(repo, release)
	if e != nil {
		return e
	}
	if len(packages) == 0 {
		return nil
	}
	if e = l.writer(); e != nil {
		return e
	}
	l.releaseOffersMu.Lock()
	defer l.releaseOffersMu.Unlock()
	saved := l.releaseOffers.Load()
	if saved == nil {
		raw, err := l.readReleaseOffers()
		if err == nil {
			saved, err = parseReleaseOffers(raw)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	next := releaseOfferSet{Version: 1}
	if saved != nil {
		next.Releases = append(next.Releases, saved.Releases...)
	}
	updated := false
	for i, old := range next.Releases {
		if old.Repo == repo && old.Release.Tag == release.Tag {
			merged := append([]githubReleaseAsset{}, old.Release.Assets...)
			byName := map[string]githubReleaseAsset{}
			for _, asset := range merged {
				byName[asset.Name] = asset
			}
			for _, asset := range record.Release.Assets {
				if before, ok := byName[asset.Name]; ok {
					if before != asset {
						return fmt.Errorf("release assets changed for an existing tag")
					}
				} else {
					merged = append(merged, asset)
					byName[asset.Name] = asset
					updated = true
				}
			}
			if !updated {
				return nil
			}
			sort.Slice(merged, func(i, j int) bool { return merged[i].Name < merged[j].Name })
			next.Releases[i].Release.Assets = merged
			break
		}
	}
	if !updated {
		// Do not duplicate an already bundled version merely because /latest
		// has the same tag. Existing cache entries remain loadable for resume.
		baselines, baseErr := releaseBaselines()
		if baseErr != nil {
			return baseErr
		}
		newer := false
		for _, p := range packages {
			for _, base := range baselines[repo] {
				if key(p) == key(base) && versionAfter(p.Version, base.Version) {
					newer = true
				}
			}
		}
		if !newer {
			return nil
		}
		next.Releases = append(next.Releases, record)
	}
	sort.Slice(next.Releases, func(i, j int) bool {
		a, b := next.Releases[i], next.Releases[j]
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		return a.Release.Tag < b.Release.Tag
	})
	raw, e := json.Marshal(next)
	if e != nil {
		return e
	}
	checked, e := parseReleaseOffers(raw)
	if e != nil {
		return e
	}
	if e = l.save(releaseOffersPath, raw); e != nil {
		return e
	}
	l.releaseOffers.Store(checked)
	return nil
}

// Old saved notices may mention an internal seed from an earlier launcher.
// Filter the returned view without rewriting history or touching that runtime.
func standaloneReleaseNotices(rows []ReleaseNotice) []ReleaseNotice {
	out := make([]ReleaseNotice, 0, len(rows))
	for _, row := range rows {
		if row.Repo != "astral-sh/python-build-standalone" {
			out = append(out, row)
		}
	}
	return out
}
