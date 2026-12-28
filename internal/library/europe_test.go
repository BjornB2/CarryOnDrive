package library

import (
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/language"
)

func TestEuropeMapCoverage(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range mapPackages {
		base := strings.SplitN(p.Country, "-", 2)[0]
		if region, e := language.ParseRegion(base); e == nil && region.IsCountry() {
			seen[region.String()] = true
		}
		if p.directMap() {
			if _, e := hex.DecodeString(p.Digest); e != nil || len(p.Digest) != 64 || p.Size < 127 {
				t.Fatal(p.ID)
			}
		}
	}
	for _, cc := range strings.Fields("AT BE BG HR CY CZ DK EE FI FR DE GR HU IE IT LV LT LU MT NL PL PT RO SK SI ES SE") {
		if !seen[cc] {
			t.Errorf("missing EU country %s", cc)
		}
	}
}

func TestFreshLibraryContainsNoEuropeanMaterial(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	state := w.LibraryState()
	if len(state.Installed) != 0 {
		t.Fatalf("fresh library has %d installed items", len(state.Installed))
	}
	var checkEmpty func(string)
	checkEmpty = func(dir string) {
		f, e := l.root.Open(dir)
		if os.IsNotExist(e) {
			return
		}
		if e != nil {
			t.Fatal(e)
		}
		entries, e := f.ReadDir(-1)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		for _, entry := range entries {
			name := path.Join(dir, entry.Name())
			if entry.IsDir() {
				checkEmpty(name)
			} else {
				t.Errorf("fresh library contains material: %s", name)
			}
		}
	}
	for _, dir := range []string{"Maps", "Library", "Software"} {
		checkEmpty(dir)
	}

}

type mapTransport func(*http.Request) (*http.Response, error)

func (f mapTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func testEuropeanDirectMapResumes(t *testing.T, source string) {
	payload := []byte("PMTiles test archive bytes")
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, "archive", time.Time{}, strings.NewReader(string(payload)))
	}))
	defer srv.Close()
	endpoint, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
		next := r.Clone(r.Context())
		u := *r.URL
		u.Scheme = endpoint.Scheme
		u.Host = endpoint.Host
		next.URL = &u
		return http.DefaultTransport.RoundTrip(next)
	})}
	p := Package{Kind: "map", URL: source, Size: int64(len(payload))}
	f, e := os.CreateTemp(t.TempDir(), "partial")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, e = f.Write(payload[:8]); e != nil {
		t.Fatal(e)
	}
	if e = p.mapDownload(t.Context(), client, f, nil); e != nil {
		t.Fatal(e)
	}
	f.Seek(0, 0)
	got, _ := io.ReadAll(f)
	if string(got) != string(payload) || len(ranges) != 1 || ranges[0] != "bytes=8-" {
		t.Fatalf("resume %q %v", got, ranges)
	}
}

func TestEuropeanDirectMapResumes(t *testing.T) {
	for _, source := range []string{
		"https://github.com/p-souto/project-nomad-extra-maps/releases/download/v1/malta.pmtiles",
		"https://github.com/whitespring/project-nomad-maps-europe/releases/download/v1/austria_20260320.pmtiles",
		"https://media.githubusercontent.com/media/travelingnomad1/project-nomad-maps/edd046bf741bde5d4cf54662168418e2a9162ca3/pmtiles/europe/andorra-protomaps.pmtiles",
	} {
		t.Run(source, func(t *testing.T) { testEuropeanDirectMapResumes(t, source) })
	}
}

func TestEuropeanMapsRequirePinnedCollections(t *testing.T) {
	good := "https://media.githubusercontent.com/media/travelingnomad1/project-nomad-maps/edd046bf741bde5d4cf54662168418e2a9162ca3/pmtiles/europe/andorra-protomaps.pmtiles"
	if !(Package{Kind: "map", URL: good}).directMap() {
		t.Fatal("pinned map rejected")
	}
	for _, raw := range []string{strings.Replace(good, "edd046bf741bde5d4cf54662168418e2a9162ca3", "master", 1), strings.Replace(good, "https:", "http:", 1), strings.Replace(good, "media.githubusercontent.com/", "media.githubusercontent.com.example.invalid/", 1)} {
		if (Package{Kind: "map", URL: raw}).directMap() {
			t.Fatal("unpinned map accepted", raw)
		}
	}
}
