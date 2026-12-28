package library

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type waterEuropeTransport func(*http.Request) (*http.Response, error)

func (f waterEuropeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func europeWaterPackage(country, purpose string) Package {
	p := Package{Kind: "water", Country: country, Purpose: purpose, License: "CC-BY 4.0"}
	layer, filter, _ := p.emodnetWaterSource()
	q := url.Values{"service": {"WFS"}, "version": {"2.0.0"}, "request": {"GetFeature"}, "typeNames": {"emodnet:" + layer}, "outputFormat": {"application/json"}, "srsName": {"CRS:84"}, "count": {"1000"}, "CQL_FILTER": {filter}}
	p.URL = "https://ows.emodnet-humanactivities.eu/wfs?" + q.Encode()
	return p
}
func europeWaterFeature(id, name, country string) string {
	return fmt.Sprintf(`{"type":"Feature","id":%q,"geometry":{"type":"Point","coordinates":[4.2,51.3]},"properties":{"name":%q,"country":%q,"unneeded":"ignored"}}`, id, name, country)
}
func europeWaterPage(matched int, features ...string) string {
	return fmt.Sprintf(`{"type":"FeatureCollection","numberMatched":%d,"numberReturned":%d,"features":[%s]}`, matched, len(features), strings.Join(features, ","))
}
func europeWaterClient(t *testing.T, pages []string, indexes []string) *http.Client {
	t.Helper()
	calls := 0
	return &http.Client{Transport: waterEuropeTransport(func(r *http.Request) (*http.Response, error) {
		if calls >= len(pages) {
			t.Fatal("unexpected extra page")
			return nil, io.EOF
		}
		if r.URL.Host != "ows.emodnet-humanactivities.eu" || r.URL.Path != "/wfs" || r.URL.Query().Get("startIndex") != indexes[calls] {
			t.Fatalf("unexpected page URL: %s", r.URL)
		}
		body := pages[calls]
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
}
func TestWaterEuropeCompleteDeterministicSnapshot(t *testing.T) {
	p := europeWaterPackage("BEL", "marinas")
	a, b, c := europeWaterFeature("a", "Marina A", "Belgium"), europeWaterFeature("b", "Marina B", "Belgium"), europeWaterFeature("c", "Marina C", "Belgium")
	raw, err := p.fetchWater(t.Context(), europeWaterClient(t, []string{europeWaterPage(3, c, a), europeWaterPage(3, b)}, []string{"", "2"}))
	if err != nil {
		t.Fatal(err)
	}
	same, err := p.fetchWater(t.Context(), europeWaterClient(t, []string{europeWaterPage(3, b, c, a)}, []string{""}))
	if err != nil || !bytes.Equal(raw, same) {
		t.Fatal("page order changed canonical snapshot", err)
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var fc collection
	if err = json.NewDecoder(r).Decode(&fc); err != nil {
		t.Fatal(err)
	}
	if len(fc.Features) != 3 || fc.Features[0].ID != "emodnetmarinas:a" || fc.Features[0].Geometry.Type != "MultiPoint" {
		t.Fatal(fc)
	}
	props := fc.Features[0].Properties
	if props["benaming"] != "Marina A" || props["source_country"] != "BEL" || props["license"] != "CC-BY 4.0" || props["unneeded"] != nil {
		t.Fatal(props)
	}
}
func TestWaterEuropeRejectIncompleteOrWrongSource(t *testing.T) {
	good := europeWaterFeature("a", "A", "Belgium")
	for name, pages := range map[string][]string{
		"empty":               {europeWaterPage(0)},
		"incomplete":          {europeWaterPage(2, good), europeWaterPage(2)},
		"changed count":       {europeWaterPage(2, good), europeWaterPage(3, europeWaterFeature("b", "B", "Belgium"))},
		"duplicate ID":        {europeWaterPage(2, good, good)},
		"wrong country":       {europeWaterPage(1, europeWaterFeature("a", "A", "France"))},
		"wrong geometry":      {europeWaterPage(1, strings.Replace(good, `"Point"`, `"Polygon"`, 1))},
		"invalid coordinates": {europeWaterPage(1, strings.Replace(good, `[4.2,51.3]`, `[181,51.3]`, 1))},
		"no matched count":    {`{"type":"FeatureCollection","features":[` + good + `]}`},
	} {
		t.Run(name, func(t *testing.T) {
			indexes := []string{"", "1"}
			p := europeWaterPackage("BEL", "marinas")
			if _, err := p.fetchWater(t.Context(), europeWaterClient(t, pages, indexes)); err == nil {
				t.Fatal("accepted invalid snapshot")
			}
		})
	}
	for _, change := range []string{"&CQL_FILTER=country%3D%27France%27", "&startIndex=1000", "&extra=1"} {
		p := europeWaterPackage("BEL", "marinas")
		p.URL += change
		client := &http.Client{Transport: waterEuropeTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("invalid query reached network")
			return nil, io.EOF
		})}
		if _, err := p.fetchWater(t.Context(), client); err == nil {
			t.Fatal("accepted altered source query")
		}
	}
}
func TestWaterEuropeSourceCountryAliases(t *testing.T) {
	p := europeWaterPackage("GBR", "main-ports")
	_, filter, countries := p.emodnetWaterSource()
	if filter != "country = 'UK' OR country = 'GB'" || len(countries) != 2 {
		t.Fatal(filter, countries)
	}
	p = europeWaterPackage("DNK", "osm-marinas")
	_, filter, _ = p.emodnetWaterSource()
	if filter != "country = 'Denmak'" {
		t.Fatal("publisher spelling must stay exact", filter)
	}
	p = europeWaterPackage("ZZZ", "marinas")
	if layer, _, _ := p.emodnetWaterSource(); layer != "" {
		t.Fatal("unknown country")
	}
}

// Explicit opt-in publisher review. Writes metadata only to the supplied work
// path; it does not install content, write receipts, or touch a drive library.
func TestReviewWaterEurope(t *testing.T) {
	input, output := os.Getenv("COD_WATER_EUROPE_REVIEW_INPUT"), os.Getenv("COD_WATER_EUROPE_REVIEW_OUTPUT")
	if input == "" || output == "" {
		t.Skip("explicit bounded publisher review only")
	}
	raw, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	var rows []Package
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, p := range rows {
		if !strings.HasPrefix(p.ID, "water-eu-") {
			continue
		}
		wg.Add(1)
		go func(i int, p Package) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			data, e := p.fetchWater(t.Context(), &http.Client{Timeout: 45 * time.Second, CheckRedirect: p.checkRedirect})
			if e != nil {
				t.Error(p.ID, e)
				return
			}
			r, e := gzip.NewReader(bytes.NewReader(data))
			if e != nil {
				t.Error(e)
				return
			}
			defer r.Close()
			var fc collection
			if e = json.NewDecoder(r).Decode(&fc); e != nil || len(fc.Features) == 0 {
				t.Error(p.ID, "empty/invalid", e)
				return
			}
			rows[i].Size = int64(len(data))
			rows[i].Digest = fmt.Sprintf("%x", sha256.Sum256(data))
			t.Log(p.ID, len(fc.Features), rows[i].Size, rows[i].Digest)
		}(i, p)
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	raw, err = json.MarshalIndent(rows, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(output, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}
