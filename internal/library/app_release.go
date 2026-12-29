package library

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// AppVersion identifies the launcher itself, independently of downloadable material.
const AppVersion = "1.0.3"
const appReleaseAPI = "https://api.github.com/repos/BjornB2/CarryOnDrive/releases/latest"
const appReleasePage = "https://github.com/BjornB2/CarryOnDrive/releases/tag/v"
const appReleaseCache = "Config/app-release.json"
const appReleaseLimit = 256 << 10

// AppUpdateNotice is advisory metadata, never an executable download command.
type AppUpdateNotice struct {
	Current, Latest, URL string
	Checking, Failed     bool
}

var appStableTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$`)
var errAppRelease = errors.New("app release check unavailable")

func appReleaseVersion(tag string) string {
	if len(tag) > 64 {
		return ""
	}
	fields := appStableTag.FindStringSubmatch(tag)
	if fields == nil {
		return ""
	}
	for _, part := range fields[1:] {
		if _, err := strconv.ParseUint(part, 10, 32); err != nil {
			return ""
		}
	}
	return strings.TrimPrefix(tag, "v")
}

func decodeAppRelease(body io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(body, appReleaseLimit+1))
	if err != nil || len(data) > appReleaseLimit {
		return "", errAppRelease
	}
	var item struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if json.Unmarshal(data, &item) != nil || item.Draft || item.Prerelease {
		return "", errAppRelease
	}
	version := appReleaseVersion(item.Tag)
	if version == "" {
		return "", errAppRelease
	}
	return version, nil
}

func fetchAppRelease(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, appReleaseAPI, nil)
	if err != nil {
		return "", errAppRelease
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CarryOnDrive/"+AppVersion)
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return "", errAppRelease
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", errAppRelease
	}
	return decodeAppRelease(response.Body)
}

func appNotice(version string) *AppUpdateNotice {
	n := &AppUpdateNotice{Current: AppVersion}
	if appReleaseVersion("v"+version) != "" && versionAfter(version, AppVersion) {
		n.Latest = version
		n.URL = appReleasePage + version
	}
	return n
}

func (w *Kiwix) loadAppRelease() {
	w.state.AppUpdate = appNotice("")
	if w.l.safe(appReleaseCache, false) != nil {
		return
	}
	data, err := w.l.read(appReleaseCache)
	var cached struct{ Version string }
	if err == nil && len(data) <= 1024 && json.Unmarshal(data, &cached) == nil {
		w.state.AppUpdate = appNotice(cached.Version)
	}
}

func (w *Kiwix) appUpdateNotice() *AppUpdateNotice {
	if w.state.AppUpdate == nil {
		return nil
	}
	n := *w.state.AppUpdate
	return &n
}

// Caller holds w.mu. This check is independent of the daily catalog schedule.
func (w *Kiwix) startAppUpdateCheck() {
	if w.appUpdateStarted || w.closing || !w.state.Writable || w.l.writer() != nil ||
		w.l.Preferences().DisableAppUpdateChecks || w.network.ctx == nil || w.network.ctx.Err() != nil ||
		(w.network.view.State != "online" && w.network.view.State != "limited") || !w.allowed("GitHub") {
		return
	}
	w.appUpdateStarted = true
	ctx, cancel := context.WithTimeout(w.network.ctx, 6*time.Second)
	w.appUpdateCancel = cancel
	notice := w.appUpdateNotice()
	if notice == nil {
		notice = appNotice("")
	}
	notice.Checking = true
	notice.Failed = false
	w.state.AppUpdate = notice
	fetch := w.appReleaseFetch
	if fetch == nil {
		fetch = fetchAppRelease
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()
		version, err := fetch(ctx)
		w.mu.Lock()
		defer w.mu.Unlock()
		prior := w.appUpdateNotice()
		if prior == nil {
			prior = appNotice("")
		}
		prior.Checking = false
		w.appUpdateCancel = nil
		// In-flight responses cannot override opting out, offline mode or shutdown.
		if ctx.Err() != nil || w.closing || w.l.Preferences().DisableAppUpdateChecks ||
			w.l.writer() != nil {
			w.state.AppUpdate = prior
			return
		}
		if err != nil || appReleaseVersion("v"+version) == "" {
			prior.Failed = true
			w.state.AppUpdate = prior
			return
		}
		w.state.AppUpdate = appNotice(version)
		data, _ := json.Marshal(struct{ Version string }{version})
		_ = w.l.save(appReleaseCache, data)
	}()
}
