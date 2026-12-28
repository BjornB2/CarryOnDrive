package library

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type finnishWaterTransport func(*http.Request) (*http.Response, error)

func (f finnishWaterTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func finnishFixturePackage(id string) Package {
	s := finnishWaterSpecs[id]
	return Package{ID: id, Kind: "water", Country: "FIN", Purpose: s.purpose, License: "CC-BY 4.0", Version: "2026-12-27", URL: finnishWaterURL(s)}
}
func finnishFixtureFeature(layer, id, name, kind, coords string) string {
	return fmt.Sprintf(`{"type":"Feature","id":%q,"geometry":{"type":%q,"coordinates":%s},"properties":{"nimifi":%q,"nimi":%q,"turvalaitetyyppifi":"Poiju","alityyppi":"KELLUVA","vesisto":"Saimaa","not_needed":"ignored"}}`, layer+"."+id, kind, coords, name, name)
}
func finnishFixturePage(total int, rows ...string) string {
	return fmt.Sprintf(`{"type":"FeatureCollection","numberMatched":%d,"numberReturned":%d,"features":[%s]}`, total, len(rows), strings.Join(rows, ","))
}
func finnishFixtureClient(t *testing.T, pages []string, indexes []string) *http.Client {
	t.Helper()
	call := 0
	return &http.Client{Transport: finnishWaterTransport(func(r *http.Request) (*http.Response, error) {
		if call >= len(pages) {
			t.Fatal("unexpected extra request")
			return nil, io.EOF
		}
		if r.URL.Host != "avoinapi.vaylapilvi.fi" || r.URL.Path != "/vaylatiedot/wfs" || r.URL.Query().Get("startIndex") != indexes[call] {
			t.Fatalf("unexpected publisher request: %s", r.URL)
		}
		body := pages[call]
		call++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
}
func TestFinnishWaterCompleteAndGeometry(t *testing.T) {
	for _, id := range []string{"water-fi-navigation-marks-state", "water-fi-locks", "water-fi-opening-bridges", "water-fi-waterways-vl1"} {
		t.Run(id, func(t *testing.T) {
			p := finnishFixturePackage(id)
			s := finnishWaterSpecs[id]
			coords := "[[24,60]]"
			if s.geometry == "Polygon" {
				coords = "[[[24,60],[25,60],[25,61],[24,60]]]"
			}
			if s.geometry == "MultiLineString" {
				coords = "[[[24,60],[25,61]]]"
			}
			a, b := finnishFixtureFeature(s.layer, "1", "A", s.geometry, coords), finnishFixtureFeature(s.layer, "2", "B", s.geometry, coords)
			raw, e := fetchFinnishWater(t.Context(), finnishFixtureClient(t, []string{finnishFixturePage(2, b), finnishFixturePage(2, a)}, []string{"", "1"}), p)
			if e != nil {
				t.Fatal(e)
			}
			same, e := fetchFinnishWater(t.Context(), finnishFixtureClient(t, []string{finnishFixturePage(2, a, b)}, []string{""}), p)
			if e != nil || !bytes.Equal(raw, same) {
				t.Fatal("order-dependent snapshot", e)
			}
			r, e := gzip.NewReader(bytes.NewReader(raw))
			if e != nil {
				t.Fatal(e)
			}
			defer r.Close()
			var fc collection
			if e = json.NewDecoder(r).Decode(&fc); e != nil {
				t.Fatal(e)
			}
			if len(fc.Features) != 2 || fc.Features[0].Geometry.Type != s.geometry || !bytes.Equal(fc.Features[0].Geometry.Coordinates, []byte(coords)) {
				t.Fatal("source geometry changed", fc)
			}
			props := fc.Features[0].Properties
			if props["benaming"] != "A" || props["source_country"] != "FIN" || props["source_snapshot"] != "2026-12-27" || props["license"] != "CC-BY 4.0" || props["not_needed"] != nil {
				t.Fatal(props)
			}
			if s.purpose == "fin-navigation-marks" && (props["type"] != "navigation-mark" || props["source_type"] != "Poiju" || props["alityyppi"] != "KELLUVA") {
				t.Fatal("invented or lost source classification", props)
			}
		})
	}
}
func TestFinnishWaterRejectIncompleteAndAlteredSource(t *testing.T) {
	p := finnishFixturePackage("water-fi-navigation-marks-state")
	s := finnishWaterSpecs[p.ID]
	good := finnishFixtureFeature(s.layer, "1", "A", "MultiPoint", "[[24,60]]")
	for name, pages := range map[string][]string{
		"empty": {finnishFixturePage(0)}, "incomplete": {finnishFixturePage(2, good), finnishFixturePage(2)},
		"changed total": {finnishFixturePage(2, good), finnishFixturePage(3, good)}, "duplicate": {finnishFixturePage(2, good, good)},
		"wrong layer":     {finnishFixturePage(1, strings.Replace(good, s.layer, "unexpected", 1))},
		"bad coordinates": {finnishFixturePage(1, strings.Replace(good, "[[24,60]]", "[[200,60]]", 1))},
		"missing count":   {`{"type":"FeatureCollection","features":[` + good + `]}`},
	} {
		t.Run(name, func(t *testing.T) {
			if _, e := fetchFinnishWater(t.Context(), finnishFixtureClient(t, pages, []string{"", "1"}), p); e == nil {
				t.Fatal("accepted invalid snapshot")
			}
		})
	}
	for _, changed := range []string{p.URL + "&startIndex=1000", p.URL + "&propertyName=geom", strings.Replace(p.URL, "avoinapi.vaylapilvi.fi", "example.invalid", 1), strings.Replace(p.URL, "/vaylatiedot/wfs", "/other", 1)} {
		x := p
		x.URL = changed
		client := &http.Client{Transport: finnishWaterTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("unapproved URL reached network")
			return nil, io.EOF
		})}
		if _, e := fetchFinnishWater(t.Context(), client, x); e == nil {
			t.Fatal("accepted altered source")
		}
	}
	for name, coords := range map[string]string{"unclosed": "[[[24,60],[25,60],[25,61],[24,61]]]", "too short": "[[[24,60],[25,60],[24,60]]]", "bad hole": "[[[24,60],[25,60],[25,61],[24,60]],[[181,60],[182,60],[182,61],[181,60]]]"} {
		if validFinnishWaterGeometry("Polygon", json.RawMessage(coords), "Polygon") {
			t.Fatal("invalid polygon", name)
		}
	}
}

// Review complete, projected publisher datasets only when explicitly requested.
// Output contains package metadata, never built-in source feature bodies.
func TestReviewFinnishWater(t *testing.T) {
	input, output := os.Getenv("COD_FINNISH_WATER_REVIEW_INPUT"), os.Getenv("COD_FINNISH_WATER_REVIEW_OUTPUT")
	if input == "" || output == "" {
		t.Skip("explicit publisher review only")
	}
	raw, e := os.ReadFile(input)
	if e != nil {
		t.Fatal(e)
	}
	var rows []Package
	if e = json.Unmarshal(raw, &rows); e != nil {
		t.Fatal(e)
	}
	for i, p := range rows {
		data, e := fetchFinnishWater(t.Context(), &http.Client{Timeout: 2 * time.Minute, CheckRedirect: p.checkRedirect}, p)
		if e != nil {
			t.Error(p.ID, e)
			continue
		}
		r, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		var fc collection
		e = json.NewDecoder(r).Decode(&fc)
		r.Close()
		if e != nil || len(fc.Features) == 0 {
			t.Fatal(p.ID, "empty/invalid", e)
		}
		rows[i].Size = int64(len(data))
		rows[i].Digest = fmt.Sprintf("%x", sha256.Sum256(data))
		t.Log(p.ID, len(fc.Features), rows[i].Size, rows[i].Digest)
	}
	if t.Failed() {
		return
	}
	raw, e = json.MarshalIndent(rows, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(output, append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
