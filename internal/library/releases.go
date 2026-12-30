package library

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Notices remain advisory unless an independently validated standalone asset
// is added to the explicit, checksum-pinned download catalogue. Never execute it.
type ReleaseNotice struct {
	Repo, Version, Latest string
	Failed                bool
}

var githubSource = regexp.MustCompile("^https://github[.]com/([a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+)/releases/download/")
var stableTag = regexp.MustCompile("^(companion-|repeater-|room-server-)?v?([0-9]+([.][0-9]+){1,3})([.][0-9a-f]{7,12})?$")

func releaseVersion(tag string) string {
	m := stableTag.FindStringSubmatch(tag)
	if m == nil {
		return ""
	}
	return m[2]
}
func (w *Kiwix) releases(parent context.Context) []ReleaseNotice {
	return w.releasesForRepos(parent, nil)
}
func (w *Kiwix) releasesForRepos(parent context.Context, only map[string]bool) []ReleaseNotice {
	rows, _ := w.l.packageStates()
	repos := map[string]string{}
	known := map[string]string{}
	for _, r := range rows {
		if r.Archived || r.Kind != "software" || r.Purpose == "ai" || (r.Purpose == "radio" && !strings.HasPrefix(r.Series, "wadamesh-")) {
			continue
		}
		m := githubSource.FindStringSubmatch(r.URL)
		if r.ID == "mint-cinnamon-x64" {
			m = []string{"", mintRepo}
		}
		if m == nil {
			continue
		}
		if known[m[1]] == "" || versionAfter(r.Version, known[m[1]]) {
			known[m[1]] = r.Version
		}
		if !r.Ready {
			continue
		}
		if repos[m[1]] == "" || versionAfter(r.Version, repos[m[1]]) {
			repos[m[1]] = r.Version
		}
	}
	for i, repo := range []string{"meshtastic/firmware", "meshcore-dev/MeshCore"} {
		if _, e := w.l.root.Lstat([]string{"LoRa/meshtastic-webflasher.zip", "LoRa/meshcore-webflasher.zip"}[i]); e == nil {
			repos[repo] = []string{"2.7.26", "1.19.0"}[i]
		}
	}
	if radio, ok := w.l.Radio.(interface{ RadioReleaseSources() map[string]string }); ok {
		for repo, version := range radio.RadioReleaseSources() {
			if radioReleaseRepo(repo) && version != "" {
				repos[repo] = version
			}
		}
	}
	if only != nil {
		for repo := range repos {
			if !only[repo] {
				delete(repos, repo)
			}
		}
	}
	if len(repos) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	result := make(chan ReleaseNotice, len(repos))
	slots := make(chan struct{}, 3)
	for repo, v := range repos {
		go func() {
			n := ReleaseNotice{Repo: repo, Version: v, Failed: true}
			defer func() { result <- n }()
			slots <- struct{}{}
			defer func() { <-slots }()
			if repo == mintRepo {
				n.Latest = mintLatest(ctx, &client)
				n.Failed = n.Latest == ""
				if !versionAfter(n.Latest, v) || !versionAfter(n.Latest, known[repo]) {
					n.Latest = ""
				}
				return
			}
			if radio, ok := w.l.Radio.(RadioReleaseCatalog); ok && radioReleaseRepo(repo) {
				n = w.radioReleases(ctx, &client, repo, v, radio)
				return
			}
			req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
			if err != nil {
				return
			}
			req.Header.Set("Accept", "application/vnd.github+json")
			req.Header.Set("User-Agent", "CarryOnDrive/"+AppVersion)
			res, err := client.Do(req)
			if err != nil {
				return
			}
			defer res.Body.Close()
			var item githubReleaseMetadata
			raw, readErr := io.ReadAll(io.LimitReader(res.Body, releaseOffersLimit+1))
			if res.StatusCode != 200 || readErr != nil || len(raw) > releaseOffersLimit || json.Unmarshal(raw, &item) != nil || item.Draft || item.Prerelease {
				return
			}
			tag := strings.TrimSpace(item.Tag)
			n.Latest = releaseVersion(strings.TrimPrefix(tag, "version_"))
			if repo == "ALLFATHER-BV/wadamesh" && regexp.MustCompile("^beta_[0-9]+$").MatchString(tag) {
				n.Latest = tag
			}
			n.Failed = n.Latest == ""
			if !n.Failed && (versionAfter(n.Latest, known[repo]) || n.Latest == known[repo]) {
				baselines, baseErr := releaseBaselines()
				if baseErr != nil {
					n.Failed = true
					return
				}
				if len(baselines[repo]) > 0 {
					if offerErr := w.l.acceptReleaseOffers(repo, item); offerErr != nil {
						n.Failed = true
						return
					}
				}
			}
			if !versionAfter(n.Latest, v) || known[repo] != "" && !versionAfter(n.Latest, known[repo]) {
				n.Latest = ""
			}
		}()
	}
	var out []ReleaseNotice
	for range repos {
		n := <-result
		if n.Failed || n.Latest != "" {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out
}

const mintRepo = "Linux Mint Cinnamon"

func mintLatest(ctx context.Context, c *http.Client) string {
	const base = "https://mirrors.edge.kernel.org/linuxmint/stable/"
	read := func(s string) string {
		req, e := http.NewRequestWithContext(ctx, "GET", base+s, nil)
		if e != nil {
			return ""
		}
		res, e := c.Do(req)
		if e != nil {
			return ""
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return ""
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 512<<10))
		if e != nil {
			return ""
		}
		return string(b)
	}
	latest := "0"
	for _, m := range regexp.MustCompile(`href="([0-9]{1,3}(?:[.][0-9]{1,3})?)/"`).FindAllStringSubmatch(read(""), -1) {
		if versionAfter(m[1], latest) {
			latest = m[1]
		}
	}
	if latest != "0" && strings.Contains(read(latest+"/"), `href="linuxmint-`+latest+`-cinnamon-64bit.iso"`) {
		return latest
	}
	return ""
}
