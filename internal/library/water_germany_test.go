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

type germanFixtureTransport func(*http.Request) (*http.Response, error)

func (f germanFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func germanFixturePackage(bridges bool) Package {
	id, purpose := "water-de-bkg-locks", "de-locks"
	if bridges {
		id, purpose = "water-de-bkg-bridges", "de-bridges"
	}
	return Package{ID: id, Kind: "water", Country: "DEU", Purpose: purpose, License: "GeoNutzV", Version: "2026-12-27", URL: germanWaterURL(id)}
}
func germanFixtureHits(n int) string {
	return fmt.Sprintf(`<wfs:FeatureCollection xmlns:wfs="http://www.opengis.net/wfs/2.0" numberMatched="%d" numberReturned="0"/>`, n)
}
func germanFixtureFeature(id, kind, coords, crossing string) string {
	return fmt.Sprintf(`{"type":"Feature","id":%q,"geometry":{"type":%q,"coordinates":%s},"properties":{"geographicalName":{"GeographicalName":{"spelling":{"SpellingOfName":{"text":"Test lock"}}}},"type":{"href":%q},"beginLifespanVersion":"2011-07-15T00:00:00"}}`, id, kind, coords, "http://inspire.ec.europa.eu/codelist/CrossingTypeValue/"+crossing)
}
func germanFixturePage(rows ...string) string {
	return `{"type":"FeatureCollection","features":[` + strings.Join(rows, ",") + `]}`
}
func germanFixtureClient(t *testing.T, bodies []string, kinds []string) *http.Client {
	t.Helper()
	call := 0
	return &http.Client{Transport: germanFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if call >= len(bodies) {
			t.Fatal("unexpected extra request")
			return nil, io.EOF
		}
		if r.URL.Host != "sgx.geodatenzentrum.de" || r.URL.Path != "/wfs_dlm250_inspire" {
			t.Fatal("wrong source", r.URL)
		}
		q := r.URL.Query()
		if kinds[call] == "hits" {
			if q.Get("resultType") != "hits" || q.Get("outputFormat") != "" {
				t.Fatal("not a count request", r.URL)
			}
		} else {
			if q.Get("resultType") != "" || q.Get("startIndex") != kinds[call] {
				t.Fatal("wrong page", r.URL)
			}
		}
		body := bodies[call]
		call++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
}
func TestGermanWaterPreservesMixedLockGeometry(t *testing.T) {
	p := germanFixturePackage(false)
	a := germanFixtureFeature("DLM250_Lock_a", "Point", "[10,52]", "")
	b := germanFixtureFeature("DLM250_Lock_b", "LineString", "[[10,52],[10.5,52.5]]", "")
	raw, e := fetchGermanWater(t.Context(), germanFixtureClient(t, []string{germanFixtureHits(2), germanFixturePage(b), germanFixturePage(a), germanFixtureHits(2)}, []string{"hits", "", "1", "hits"}), p)
	if e != nil {
		t.Fatal(e)
	}
	same, e := fetchGermanWater(t.Context(), germanFixtureClient(t, []string{germanFixtureHits(2), germanFixturePage(a, b), germanFixtureHits(2)}, []string{"hits", "", "hits"}), p)
	if e != nil || !bytes.Equal(raw, same) {
		t.Fatal("page/order-dependent output", e)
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
	if len(fc.Features) != 2 || fc.Features[0].Geometry.Type != "MultiPoint" || fc.Features[1].Geometry.Type != "MultiLineString" || string(fc.Features[1].Geometry.Coordinates) != "[[[10,52],[10.5,52.5]]]" {
		t.Fatal(fc)
	}
	p0 := fc.Features[0].Properties
	if p0["benaming"] != "Test lock" || p0["source_data_date"] != "2023-06" || p0["source_scale"] != "1:250000" || p0["type"] != "lock" || p0["vaarwater"] != "Bron 2023-06 · 1:250000" || !strings.Contains(fmt.Sprint(p0["source"]), "© GeoBasis-DE / BKG (2026)") || !strings.Contains(fmt.Sprint(p0["source"]), "COD-normalisatie") {
		t.Fatal(p0)
	}
}
func TestGermanWaterExcludesCulvertsFromBridges(t *testing.T) {
	p := germanFixturePackage(true)
	a := germanFixtureFeature("DLM250_Crossing_a", "LineString", "[[10,52],[10.1,52.1]]", "culvert")
	b := germanFixtureFeature("DLM250_Crossing_b", "LineString", "[[10,52],[10.2,52.2]]", "bridge")
	raw, e := fetchGermanWater(t.Context(), germanFixtureClient(t, []string{germanFixtureHits(2), germanFixturePage(a, b), germanFixtureHits(2)}, []string{"hits", "", "hits"}), p)
	if e != nil {
		t.Fatal(e)
	}
	r, _ := gzip.NewReader(bytes.NewReader(raw))
	defer r.Close()
	var fc collection
	if e = json.NewDecoder(r).Decode(&fc); e != nil {
		t.Fatal(e)
	}
	if len(fc.Features) != 1 || fc.Features[0].ID != "de:DLM250_Crossing_b" || fc.Features[0].Properties["type"] != "bridge" {
		t.Fatal("culvert labelled as bridge", fc)
	}
}
func TestGermanWaterRejectsIncompleteSnapshots(t *testing.T) {
	p := germanFixturePackage(false)
	a := germanFixtureFeature("DLM250_Lock_a", "Point", "[10,52]", "")
	for name, test := range map[string]struct{ bodies, kinds []string }{
		"empty":        {[]string{germanFixtureHits(0)}, []string{"hits"}},
		"changed hits": {[]string{germanFixtureHits(1), germanFixturePage(a), germanFixtureHits(2)}, []string{"hits", "", "hits"}},
		"incomplete":   {[]string{germanFixtureHits(2), germanFixturePage(a), germanFixturePage()}, []string{"hits", "", "1"}},
		"duplicate":    {[]string{germanFixtureHits(2), germanFixturePage(a, a)}, []string{"hits", ""}},
		"axis flipped": {[]string{germanFixtureHits(1), germanFixturePage(strings.Replace(a, "[10,52]", "[52,10]", 1))}, []string{"hits", ""}},
		"wrong layer":  {[]string{germanFixtureHits(1), germanFixturePage(strings.Replace(a, "DLM250_Lock_", "DLM250_Other_", 1))}, []string{"hits", ""}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, e := fetchGermanWater(t.Context(), germanFixtureClient(t, test.bodies, test.kinds), p); e == nil {
				t.Fatal("invalid snapshot accepted")
			}
		})
	}
	for _, changed := range []string{p.URL + "&startIndex=1000", p.URL + "&typeNames=hy-p:WatercourseLink", strings.Replace(p.URL, "sgx.geodatenzentrum.de", "example.invalid", 1)} {
		x := p
		x.URL = changed
		client := &http.Client{Transport: germanFixtureTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("unapproved URL reached network")
			return nil, io.EOF
		})}
		if _, e := fetchGermanWater(t.Context(), client, x); e == nil {
			t.Fatal("unapproved source accepted")
		}
	}
}
func TestReviewGermanWater(t *testing.T) {
	input, output := os.Getenv("COD_GERMAN_WATER_REVIEW_INPUT"), os.Getenv("COD_GERMAN_WATER_REVIEW_OUTPUT")
	if input == "" || output == "" {
		t.Skip("explicit complete publisher review only")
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
		data, e := fetchGermanWater(t.Context(), &http.Client{Timeout: 2 * time.Minute, CheckRedirect: p.checkRedirect}, p)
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
			t.Fatal(p.ID, e)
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

func TestGermanWaterRegistryMetadata(t *testing.T) {
	rows := registryGermanPackages()
	if len(rows) != 2 {
		t.Fatal("missing German source choices", len(rows))
	}
	for _, p := range rows {
		if p.URL != germanWaterURL(p.ID) || p.Size <= 0 || len(p.Digest) != 64 || p.Digest == strings.Repeat("0", 64) || p.Country != "DEU" || p.License != "GeoNutzV" || p.text != "" {
			t.Fatal("unreviewed German metadata", p.ID)
		}
		if !strings.Contains(p.DescriptionEN, "June 2023") || !strings.Contains(p.DescriptionEN, "1:250,000") {
			t.Fatal("source age/scale undisclosed", p.ID)
		}
	}
	if bytes.Contains(germanWaterCatalog, []byte("FeatureCollection")) || bytes.Contains(germanWaterCatalog, []byte("coordinates")) {
		t.Fatal("source features embedded")
	}
}
