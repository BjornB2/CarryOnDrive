package library

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

const radioReleaseListLimit = 16 << 20

// Persist only metadata at this fixed path. The usual writer/library identity,
// path checks and atomic replacement also apply if a drive disconnects while
// an upstream response is being validated by the launcher.
func (l *Library) SaveRadioReleaseOffers(data []byte) error {
	if len(data) > 32<<20 || !json.Valid(data) {
		return fs.ErrInvalid
	}
	return l.save("Config/catalog/radio-release-offers-v1.json", data)
}

func radioReleaseRepo(repo string) bool {
	return repo == "meshtastic/firmware" || repo == "meshcore-dev/MeshCore"
}

// Select one stable release per reviewed channel. A MeshCore /latest response
// alone would silently omit the other two firmware roles.
func radioReleaseCandidates(repo string, data []byte) ([]json.RawMessage, error) {
	if !radioReleaseRepo(repo) || len(data) > radioReleaseListLimit {
		return nil, fs.ErrInvalid
	}
	var rows []json.RawMessage
	if repo == "meshtastic/firmware" {
		rows = []json.RawMessage{data}
	} else if json.Unmarshal(data, &rows) != nil || len(rows) > 10 {
		return nil, fs.ErrInvalid
	}
	tags, selected := map[string]string{}, map[string]json.RawMessage{}
	for _, raw := range rows {
		var meta githubReleaseMetadata
		if len(raw) > releaseOffersLimit || json.Unmarshal(raw, &meta) != nil {
			return nil, fs.ErrInvalid
		}
		if meta.Draft || meta.Prerelease {
			continue
		}
		tag := meta.Tag
		if len(tag) > 64 || strings.TrimSpace(tag) != tag || releaseVersion(tag) == "" {
			continue
		}
		role := "firmware"
		if repo == "meshcore-dev/MeshCore" {
			role = ""
			for _, prefix := range []string{"companion", "repeater", "room-server"} {
				if strings.HasPrefix(tag, prefix+"-v") {
					role = prefix
					break
				}
			}
			if role == "" {
				continue
			}
		} else if !strings.HasPrefix(tag, "v") {
			continue
		}
		if prior := tags[role]; prior == "" || versionAfter(releaseVersion(tag), releaseVersion(prior)) {
			tags[role], selected[role] = tag, raw
		}
	}
	var out []json.RawMessage
	for _, role := range []string{"firmware", "companion", "repeater", "room-server"} {
		if raw := selected[role]; raw != nil {
			out = append(out, raw)
		}
	}
	if len(out) == 0 {
		return nil, fs.ErrInvalid
	}
	return out, nil
}

func (w *Kiwix) radioReleases(ctx context.Context, client *http.Client, repo, current string, radio RadioReleaseCatalog) ReleaseNotice {
	notice := ReleaseNotice{Repo: repo, Version: current, Failed: true}
	endpoint, limit := "/releases/latest", int64(releaseOffersLimit)
	if repo == "meshcore-dev/MeshCore" {
		endpoint, limit = "/releases?per_page=10", radioReleaseListLimit
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+endpoint, nil)
	if err != nil {
		return notice
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CarryOnDrive/"+AppVersion)
	res, err := client.Do(req)
	if err != nil {
		return notice
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return notice
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return notice
	}
	rows, err := radioReleaseCandidates(repo, data)
	if err != nil {
		return notice
	}
	notice.Failed = false
	offered := false
	for _, raw := range rows {
		var meta githubReleaseMetadata
		_ = json.Unmarshal(raw, &meta)
		version := releaseVersion(meta.Tag)
		if notice.Latest == "" || versionAfter(version, notice.Latest) {
			notice.Latest = version
		}
		if ctx.Err() != nil || w.l.writer() != nil {
			notice.Failed = true
			return notice
		}
		accepted, err := radio.AcceptRadioRelease(repo, raw)
		if err != nil {
			notice.Failed = true
			continue
		}
		offered = offered || accepted
	}
	// Complete recipes are shown as ordinary package updates. Leave an advisory
	// only when no complete recipe could be provided for a newer source release.
	installed := releaseVersion(current)
	if installed == "" {
		installed = current
	}
	if offered || !versionAfter(notice.Latest, installed) {
		notice.Latest = ""
	}
	return notice
}
