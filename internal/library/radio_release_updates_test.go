package library

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"testing"

	"carryondrive/internal/wiki"
)

type releaseRadioFixture struct {
	tags   []string
	repos  []string
	accept bool
	err    error
}

func (r *releaseRadioFixture) Resolve(string) (wiki.Book, bool) { return wiki.Book{}, false }
func (r *releaseRadioFixture) Install(context.Context, string, func(int64)) error {
	return fs.ErrInvalid
}
func (r *releaseRadioFixture) Updates(int64) []Update { return nil }
func (r *releaseRadioFixture) RadioReleaseSources() map[string]string {
	return map[string]string{"meshcore-dev/MeshCore": "companion-v1.19.0", "untrusted/other": "9.0.0"}
}
func (r *releaseRadioFixture) AcceptRadioRelease(repo string, raw []byte) (bool, error) {
	var m githubReleaseMetadata
	if json.Unmarshal(raw, &m) != nil {
		return false, fs.ErrInvalid
	}
	r.tags = append(r.tags, m.Tag)
	r.repos = append(r.repos, repo)
	return r.accept, r.err
}

func TestRadioReleaseChecksAllMeshCoreRolesAndGenerationSources(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	radio := &releaseRadioFixture{accept: true}
	l.Radio = radio
	w := NewKiwix(l)
	defer w.Close()
	raw := []byte(`[{"tag_name":"repeater-v1.20.0"},{"tag_name":"companion-v1.19.0"},{"tag_name":"room-server-v1.20.0"},{"tag_name":"companion-v1.20.0"},{"tag_name":"companion-v1.21.0","prerelease":true},{"tag_name":"unknown-v1.22.0"}]`)
	var requests int
	setupTransport(t, func(req *http.Request) (*http.Response, error) {
		requests++
		if req.URL.String() != "https://api.github.com/repos/meshcore-dev/MeshCore/releases?per_page=10" {
			t.Fatalf("unexpected metadata source %s", req.URL)
		}
		return setupReply(req, raw, 0), nil
	})
	if notices := w.releases(context.Background()); len(notices) != 0 {
		t.Fatal("downloadable complete recipes remained advisory-only", notices)
	}
	if requests != 1 || !slices.Equal(radio.tags, []string{"companion-v1.20.0", "repeater-v1.20.0", "room-server-v1.20.0"}) {
		t.Fatal("missing role or unsafe repository requested", requests, radio.tags)
	}
}

func TestRadioReleasePreservesFullMeshtasticTagAndFailureNotice(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	raw := []byte(`{"tag_name":"v2.8.0.abcdef1","assets":[]}`)
	setupTransport(t, func(req *http.Request) (*http.Response, error) { return setupReply(req, raw, 0), nil })
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	radio := &releaseRadioFixture{accept: true}
	n := w.radioReleases(context.Background(), client, "meshtastic/firmware", "v2.7.26.54e0d8d", radio)
	if n.Failed || n.Latest != "" || !slices.Equal(radio.tags, []string{"v2.8.0.abcdef1"}) {
		t.Fatal("full build tag lost or complete download hidden", n, radio.tags)
	}
	radio.accept = false
	n = w.radioReleases(context.Background(), client, "meshtastic/firmware", "2.7.26", radio)
	if n.Failed || n.Latest != "2.8.0" {
		t.Fatal("unavailable complete bundle was falsely downloadable", n)
	}
	radio.err = fs.ErrPermission
	n = w.radioReleases(context.Background(), client, "meshtastic/firmware", "2.7.26", radio)
	if !n.Failed {
		t.Fatal("failed cache persistence was hidden")
	}
}

func TestRadioReleaseMetadataBoundsAndChannels(t *testing.T) {
	for _, row := range []struct{ repo, data string }{
		{"other/firmware", `{"tag_name":"v2.8.0"}`},
		{"meshcore-dev/MeshCore", `[{"tag_name":"other-v1.20.0"}]`},
		{"meshcore-dev/MeshCore", `[{"tag_name":"companion-v1.20.0/escape"}]`},
		{"meshtastic/firmware", `{"tag_name":"v2.8.0","draft":true}`},
		{"meshtastic/firmware", `{"tag_name":"v2.8.0","prerelease":true}`},
		{"meshtastic/firmware", `{"tag_name":"2.8.0"}`},
		{"meshcore-dev/MeshCore", "[" + strings.Repeat(`{"tag_name":"companion-v1.20.0"},`, 10) + `{"tag_name":"repeater-v1.20.0"}]`},
		{"meshcore-dev/MeshCore", `[invalid]`},
	} {
		if _, e := radioReleaseCandidates(row.repo, []byte(row.data)); e == nil {
			t.Fatalf("unsafe candidate accepted for %s", row.repo)
		}
	}
	if _, e := radioReleaseCandidates("meshtastic/firmware", []byte(`{"tag_name":"v2.8.0","body":"`+strings.Repeat("x", releaseOffersLimit)+`"}`)); e == nil {
		t.Fatal("oversized metadata accepted")
	}
}

func TestLegacyRadioAdvisoriesAreEligibleForOneTimeBackfill(t *testing.T) {
	got := legacyReleaseOfferRepos([]ReleaseNotice{{Repo: "meshtastic/firmware", Version: "2.7.0", Latest: "2.8.0"}, {Repo: "meshcore-dev/MeshCore", Version: "1.19.0", Latest: "1.20.0"}, {Repo: "astral-sh/python-build-standalone", Version: "0.32.2", Latest: "20261215"}})
	if len(got) != 2 || !got["meshtastic/firmware"] || !got["meshcore-dev/MeshCore"] {
		t.Fatal("cached radio release notices are still gated for 24 hours", got)
	}
}

func TestRadioReleaseCacheUsesTheLibraryWriterAndAtomicPath(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	const file = "Config/catalog/radio-release-offers-v1.json"
	old := []byte(`{"Version":1,"Records":[]}`)
	if e := l.SaveRadioReleaseOffers(old); e != nil {
		t.Fatal(e)
	}
	l.state.Mode = "read"
	if e := l.SaveRadioReleaseOffers([]byte(`{"Version":1,"Records":[{}]}`)); e == nil {
		t.Fatal("read-only cache update accepted")
	}
	l.state.Mode = "write"
	if e := l.SaveRadioReleaseOffers([]byte(`{"Version":`)); e == nil {
		t.Fatal("invalid cache JSON accepted")
	}
	after, e := l.read(file)
	if e != nil || !bytes.Equal(old, after) {
		t.Fatal("failed cache write changed accepted metadata")
	}
	identity, e := l.read("Config/library.json")
	if e != nil {
		t.Fatal(e)
	}
	if e := l.root.WriteFile("Config/library.json", []byte(`{"Format":"other"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e := l.SaveRadioReleaseOffers([]byte(`{"Version":1,"Records":[{}]}`)); e == nil {
		t.Fatal("replaced library identity accepted")
	}
	if e := l.root.WriteFile("Config/library.json", identity, 0600); e != nil {
		t.Fatal(e)
	}
	after, e = l.read(file)
	if e != nil || !bytes.Equal(old, after) {
		t.Fatal("detached/replaced library metadata was overwritten")
	}
}
