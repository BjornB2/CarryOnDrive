package library

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveNorwegianSnapshots(t *testing.T) {
	if os.Getenv("COD_LIVE_NORWAY") != "1" {
		t.Skip("explicit complete-source normalization opt in")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Minute}
	items := registryNorwegianPackages()
	dir := os.Getenv("COD_NORWAY_CAPTURE_DIR")
	for i, p := range items {
		pinnedClient := *client
		pinnedClient.CheckRedirect = p.checkRedirect
		data, e := fetchNorwegianWater(ctx, &pinnedClient, p)
		if e != nil {
			t.Fatalf("%s: %v", p.ID, e)
		}
		reader, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(reader)
		reader.Close()
		if e != nil {
			t.Fatal(e)
		}
		var fc collection
		if e = json.Unmarshal(raw, &fc); e != nil {
			t.Fatal(e)
		}
		t.Logf("%s: %d features, %d canonical gzip bytes, SHA256 %s", p.ID, len(fc.Features), len(data), digestBytes(data))
		if dir != "" {
			if e = os.MkdirAll(dir, 0700); e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, p.ID+".geojson.gz"), data, 0600); e != nil {
				t.Fatal(e)
			}
			items[i].Size = int64(len(data))
			items[i].Digest = digestBytes(data)
		} else if p.Size != int64(len(data)) || p.Digest != digestBytes(data) {
			t.Fatal("snapshot changed", p.ID)
		}
	}
	if dir != "" {
		raw, e := json.MarshalIndent(items, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "water-norway.json"), append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

type norwegianTransport func(*http.Request) (*http.Response, error)

func (f norwegianTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func norwegianTestPackage(purpose string) Package {
	p := Package{ID: "water-no-" + purpose, Kind: "water", Country: "NOR", License: "NLOD 2.0", Purpose: purpose, Publisher: "Kystverket", Version: "2026-12-27"}
	base, q, e := norwegianSource(p)
	if e != nil {
		panic(e)
	}
	p.URL = base + "?" + q.Encode()
	return p
}
func norwegianTestFeature(id int) string {
	return fmt.Sprintf(`{"type":"Feature","id":%d,"geometry":{"type":"Point","coordinates":[9.8,58.9]},"properties":{"objectid":%d,"globalid":"{00000000-0000-0000-0000-%012d}","navn":"Mark %d","beliggenhet":"Fjord","nfs_status":"Operativ","type_id":"Bøye","unwanted_personal_field":"omitted"}}`, id, id, id, id)
}
func norwegianTestClient(t *testing.T, total int, change func(string, int, string) string) (*http.Client, *[]int) {
	t.Helper()
	idsCalls := 0
	offsets := []int{}
	client := &http.Client{Transport: norwegianTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Scheme != "https" || r.URL.Host != "maps.kystverket.cloudgis.no" {
			t.Fatal(r.URL)
		}
		kind := "page"
		index := 0
		var raw string
		if q.Get("returnCountOnly") == "true" {
			kind = "count"
			raw = fmt.Sprintf(`{"count":%d}`, total)
		} else if q.Get("returnIdsOnly") == "true" {
			kind = "ids"
			idsCalls++
			index = idsCalls
			ids := make([]int, total)
			for i := range ids {
				ids[i] = total - i
			}
			b, _ := json.Marshal(ids)
			raw = fmt.Sprintf(`{"objectIdFieldName":"objectid","objectIds":%s}`, b)
		} else {
			if q.Get("outFields") != "objectid,globalid,navn,sted,beliggenhet,type_id,nfs_status" || q.Get("orderByFields") != "objectid ASC" || q.Get("outSR") != "4326" || q.Get("resultRecordCount") != "1000" {
				t.Fatal("wrong projection", r.URL)
			}
			offset, e := strconv.Atoi(q.Get("resultOffset"))
			if e != nil || offset < 0 {
				t.Fatal("bad offset", r.URL)
			}
			offsets = append(offsets, offset)
			index = offset
			end := min(total, offset+1000)
			rows := []string{}
			for id := offset + 1; id <= end; id++ {
				rows = append(rows, norwegianTestFeature(id))
			}
			raw = fmt.Sprintf(`{"type":"FeatureCollection","features":[%s],"exceededTransferLimit":%t}`, strings.Join(rows, ","), end < total)
		}
		if change != nil {
			raw = change(kind, index, raw)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Header: http.Header{}, Request: r}, nil
	})}
	return client, &offsets
}
func decodeNorwegian(t *testing.T, raw []byte) collection {
	t.Helper()
	z, e := gzip.NewReader(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	var fc collection
	if e = json.NewDecoder(z).Decode(&fc); e != nil {
		t.Fatal(e)
	}
	return fc
}
func TestNorwegianArcGISCompletePagination(t *testing.T) {
	p := norwegianTestPackage("buoys")
	client, offsets := norwegianTestClient(t, 1001, nil)
	data, e := fetchNorwegianWater(t.Context(), client, p)
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(*offsets, []int{0, 1000}) {
		t.Fatal("wrong offsets", *offsets)
	}
	fc := decodeNorwegian(t, data)
	if len(fc.Features) != 1001 {
		t.Fatal("truncated collection")
	}
	f := fc.Features[0]
	if f.Geometry.Type != "MultiPoint" || f.Properties["source"] != "Kystverket" || f.Properties["source_kind"] != "buoys" || f.Properties["license"] != "NLOD 2.0" || f.Properties["unwanted_personal_field"] != nil || f.Properties["source_status"] != "Operativ" {
		t.Fatal(f)
	}
	second, _ := norwegianTestClient(t, 1001, nil)
	again, e := fetchNorwegianWater(t.Context(), second, p)
	if e != nil || !bytes.Equal(data, again) {
		t.Fatal("non-deterministic snapshot", e)
	}
}
func TestNorwegianRejectsIncompleteOrChangedArcGIS(t *testing.T) {
	cases := map[string]func(string, int, string) string{
		"truncated page": func(k string, i int, r string) string {
			if k == "page" {
				return `{"type":"FeatureCollection","features":[]}`
			}
			return r
		},
		"changed IDs": func(k string, i int, r string) string {
			if k == "ids" && i == 2 {
				return `{"objectIdFieldName":"objectid","objectIds":[1,3]}`
			}
			return r
		},
		"duplicate IDs": func(k string, i int, r string) string {
			if k == "ids" {
				return `{"objectIdFieldName":"objectid","objectIds":[1,1]}`
			}
			return r
		},
		"wrong count": func(k string, i int, r string) string {
			if k == "count" {
				return `{"count":3}`
			}
			return r
		},
		"unresolved transfer limit": func(k string, i int, r string) string {
			if k == "page" {
				return strings.Replace(r, `"exceededTransferLimit":false`, `"exceededTransferLimit":true`, 1)
			}
			return r
		},
		"wrong feature ID": func(k string, i int, r string) string {
			if k == "page" {
				return strings.Replace(r, `"id":1`, `"id":3`, 1)
			}
			return r
		},
		"duplicate global ID": func(k string, i int, r string) string {
			if k == "page" {
				return strings.ReplaceAll(r, "000000000002", "000000000001")
			}
			return r
		},
		"bad geometry": func(k string, i int, r string) string {
			if k == "page" {
				return strings.Replace(r, "[9.8,58.9]", "[999,58.9]", 1)
			}
			return r
		},
		"wrong geometry": func(k string, i int, r string) string {
			if k == "page" {
				return strings.Replace(r, `"type":"Point"`, `"type":"LineString"`, 1)
			}
			return r
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			client, _ := norwegianTestClient(t, 2, change)
			if _, e := fetchNorwegianWater(t.Context(), client, norwegianTestPackage("buoys")); e == nil {
				t.Fatal("invalid collection accepted")
			}
		})
	}
	client, _ := norwegianTestClient(t, 1001, func(k string, i int, r string) string {
		if k == "page" && i == 0 {
			return strings.Replace(r, `"exceededTransferLimit":true`, `"exceededTransferLimit":false`, 1)
		}
		return r
	})
	if _, e := fetchNorwegianWater(t.Context(), client, norwegianTestPackage("buoys")); e == nil {
		t.Fatal("premature end-of-pagination accepted")
	}
}

const norwegianTestGML = `<wfs:FeatureCollection xmlns:wfs="http://www.opengis.net/wfs/2.0" xmlns:gml="http://www.opengis.net/gml/3.2" xmlns:app="http://skjema.geonorge.no/SOSI/produktspesifikasjon/Farled/20210101" numberMatched="unknown" numberReturned="0"><wfs:member><app:HovedledOgBiled><app:identifikasjon><app:Identifikasjon><app:lokalid>370f8e40-c263-4d13-8878-6bfe8927f941</app:lokalid></app:Identifikasjon></app:identifikasjon><app:datauttaksdato>2026-01-01T22:00:57</app:datauttaksdato><app:lokalisering><gml:LineString srsName="urn:ogc:def:crs:OGC:1.3:CRS84"><gml:posList>8.1 63.2 8.2 63.3</gml:posList></gml:LineString></app:lokalisering><app:farlednavn>Fjord</app:farlednavn><app:farlednummer>2495</app:farlednummer><app:farledtype>Biled</app:farledtype></app:HovedledOgBiled></wfs:member></wfs:FeatureCollection>`

func norwegianGMLClient(t *testing.T, body string, changeAfter bool) *http.Client {
	t.Helper()
	hits := 0
	return &http.Client{Transport: norwegianTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "wfs.geonorge.no" || r.URL.Path != "/skwms1/wfs.farled" || r.URL.Query().Get("srsName") != "urn:ogc:def:crs:OGC:1.3:CRS84" {
			t.Fatal(r.URL)
		}
		raw := body
		if r.URL.Query().Get("resultType") == "hits" {
			hits++
			n := 1
			if changeAfter && hits == 2 {
				n = 2
			}
			raw = fmt.Sprintf(`<wfs:FeatureCollection xmlns:wfs="http://www.opengis.net/wfs/2.0" numberMatched="%d" numberReturned="0"/>`, n)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Header: http.Header{}, Request: r}, nil
	})}
}
func TestNorwegianWaterwaysCRS84AndCompleteHits(t *testing.T) {
	p := norwegianTestPackage("waterways")
	raw, e := fetchNorwegianWater(t.Context(), norwegianGMLClient(t, norwegianTestGML, false), p)
	if e != nil {
		t.Fatal(e)
	}
	fc := decodeNorwegian(t, raw)
	if len(fc.Features) != 1 {
		t.Fatal(fc)
	}
	f := fc.Features[0]
	var coords [][][]float64
	if json.Unmarshal(f.Geometry.Coordinates, &coords) != nil || f.Geometry.Type != "MultiLineString" || coords[0][0][0] != 8.1 || coords[0][0][1] != 63.2 || f.Properties["source_kind"] != "waterways" || f.Properties["source_waterway_number"] != "2495" || f.Properties["code"] != nil {
		t.Fatal("wrong geometry/axis or fake CEMT", f)
	}
	for name, body := range map[string]string{"axis": strings.Replace(norwegianTestGML, "urn:ogc:def:crs:OGC:1.3:CRS84", "urn:ogc:def:crs:EPSG::4326", 1), "bad coordinate": strings.Replace(norwegianTestGML, "8.1 63.2 8.2 63.3", "999 63.2 8.2 63.3", 1), "odd coordinate count": strings.Replace(norwegianTestGML, "8.1 63.2 8.2 63.3", "8.1 63.2 8.2", 1), "wrong count": strings.Replace(norwegianTestGML, `numberMatched="unknown"`, `numberMatched="2"`, 1), "missing members": `<wfs:FeatureCollection xmlns:wfs="http://www.opengis.net/wfs/2.0" numberMatched="unknown" numberReturned="0"/>`} {
		t.Run(name, func(t *testing.T) {
			if _, e := fetchNorwegianWater(t.Context(), norwegianGMLClient(t, body, false), p); e == nil {
				t.Fatal("invalid GML accepted")
			}
		})
	}
	if _, e = fetchNorwegianWater(t.Context(), norwegianGMLClient(t, norwegianTestGML, true), p); e == nil {
		t.Fatal("changing WFS count accepted")
	}
}
func TestNorwegianRejectsOtherSources(t *testing.T) {
	called := false
	c := &http.Client{Transport: norwegianTransport(func(r *http.Request) (*http.Response, error) { called = true; return nil, io.EOF })}
	for _, change := range []func(*Package){func(p *Package) { p.URL += "&where=objectid%3D1" }, func(p *Package) { p.Country = "SWE" }, func(p *Package) { p.Kind = "software" }, func(p *Package) { p.License = "unknown" }, func(p *Package) { p.Purpose = "bridges" }, func(p *Package) { p.URL = "https://example.org/query" }} {
		p := norwegianTestPackage("buoys")
		change(&p)
		if _, e := fetchNorwegianWater(t.Context(), c, p); e == nil {
			t.Fatal("unsupported source accepted")
		}
	}
	if called {
		t.Fatal("invalid source caused network request")
	}
}

func TestNorwegianCatalogMetadata(t *testing.T) {
	packages := registryNorwegianPackages()
	if len(packages) != 5 {
		t.Fatal("wrong source catalog", len(packages))
	}
	purposes := map[string]bool{}
	for _, p := range packages {
		base, q, e := norwegianSource(p)
		if e != nil || p.URL != base+"?"+q.Encode() || p.Size <= 0 || p.Size > 8<<20 || !validSHA(p.Digest) || p.ExtractID != "" || p.Country != "NOR" || p.Publisher != "Kystverket" || p.NL == "" || p.EN == "" || p.Version != "2026-12-27" || purposes[p.Purpose] {
			t.Fatal(p, e)
		}
		purposes[p.Purpose] = true
	}
	for _, purpose := range []string{"buoys", "beacons", "lights", "signs", "waterways"} {
		if !purposes[purpose] {
			t.Fatal("missing supported layer", purpose)
		}
	}
	if purposes["bridges"] || purposes["locks"] {
		t.Fatal("unverified source layer offered")
	}
}
