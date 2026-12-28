package library

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type britishTransport func(*http.Request) (*http.Response, error)

func (f britishTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func britishResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}
func britishFixture(id string) string {
	return `{"type":"Feature","id":` + id + `,"geometry":{"type":"Point","coordinates":[-1,52]},"properties":{"asset_name":"Beacon café","asset_sub_type":"Beacon","water_course_name":"River Test","sap_description":"Lock α","waterway_name":"Canal"}}`
}
func TestBritishWaterFixtures(t *testing.T) {
	src := britishSources()["water-england-aims-points"]
	p := Package{ID: "water-england-aims-points", Country: "GBR", URL: src.URL}
	next := strings.Replace(src.URL, "limit=1000", "limit=1000&startIndex=2", 1)
	first := `{"type":"FeatureCollection","numberMatched":3,"numberReturned":2,"features":[` + britishFixture(`"b"`) + `,` + britishFixture(`"a"`) + `],"links":[{"rel":"next","href":"` + next + `"}]}`
	last := `{"type":"FeatureCollection","numberMatched":3,"numberReturned":1,"features":[` + britishFixture(`"c"`) + `]}`
	calls := 0
	c := &http.Client{Transport: britishTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Query().Get("startIndex") == "2" {
			return britishResponse(last), nil
		}
		return britishResponse(first), nil
	})}
	data, e := fetchBritishWater(context.Background(), c, p)
	if e != nil {
		t.Fatal(e)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	z, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	var fc collection
	if e = json.NewDecoder(z).Decode(&fc); e != nil {
		t.Fatal(e)
	}
	if len(fc.Features) != 3 || fc.Features[0].ID != p.ID+"/a" || fc.Features[0].Geometry.Type != "MultiPoint" || fc.Features[0].Properties["source"] != "Environment Agency" {
		t.Fatal(fc)
	}
	for name, body := range map[string]string{"cross-origin": strings.Replace(first, "https://environment.data.gov.uk/", "https://attacker.invalid/", 1), "extra-query": strings.Replace(first, "startIndex=2", "startIndex=2&token=bad", 1), "incomplete": strings.Replace(first, `"numberMatched":3`, `"numberMatched":4`, 1), "duplicate": strings.Replace(first, `"id":"a"`, `"id":"b"`, 1), "bad-coordinate": strings.Replace(first, "[-1,52]", "[400,52]", 1), "wrong-geometry": strings.Replace(first, `"type":"Point"`, `"type":"Polygon"`, 1)} {
		t.Run(name, func(t *testing.T) {
			cc := &http.Client{Transport: britishTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Query().Get("startIndex") == "2" {
					return britishResponse(last), nil
				}
				return britishResponse(body), nil
			})}
			if _, e := fetchBritishWater(context.Background(), cc, p); e == nil {
				t.Fatal("accepted invalid data")
			}
		})
	}
	before := calls
	bad := p
	bad.URL += "&unapproved=1"
	if _, e := fetchBritishWater(context.Background(), c, bad); e == nil || calls != before {
		t.Fatal("unapproved URL fetched")
	}
}
func TestBritishCRTCountAndIDs(t *testing.T) {
	p := Package{ID: "water-england-wales-crt-locks", Country: "GBR"}
	p.URL = britishSources()[p.ID].URL
	counts := 0
	c := &http.Client{Transport: britishTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("returnCountOnly") == "true" {
			counts++
			return britishResponse(`{"count":1}`), nil
		}
		if r.URL.Query().Get("orderByFields") != "OBJECTID" || r.URL.Query().Get("outSR") != "4326" {
			t.Fatal(r.URL)
		}
		return britishResponse(`{"type":"FeatureCollection","features":[` + britishFixture(`9007199254740993`) + `]}`), nil
	})}
	data, e := fetchBritishWater(context.Background(), c, p)
	if e != nil || len(data) == 0 || counts != 2 {
		t.Fatal(e, counts)
	}
	for _, id := range []string{`null`, `1.5`, `-1`, `1e5`, `""`} {
		if _, e := britishID(json.RawMessage(id)); e == nil {
			t.Fatal("invalid ID", id)
		}
	}
	if _, kind, e := britishCoordinates("MultiLineString", json.RawMessage(`[[[-1,52],[-1.1,52.1]]]`)); e != nil || kind != "MultiLineString" {
		t.Fatal(e)
	}
}
func TestReviewBritishWater(t *testing.T) {
	output := os.Getenv("COD_WATER_BRITAIN_REVIEW")
	if output == "" {
		t.Skip("explicit complete-source review only")
	}
	rows := registryBritishPackages()
	proof := []map[string]any{}
	for i, p := range rows {
		client := &http.Client{Timeout: 2 * time.Minute}
		data, e := fetchBritishWater(context.Background(), client, p)
		if e != nil {
			t.Fatal(p.ID, e)
		}
		z, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		var fc collection
		if e = json.NewDecoder(z).Decode(&fc); e != nil {
			t.Fatal(e)
		}
		sum := sha256.Sum256(data)
		rows[i].Size = int64(len(data))
		rows[i].Digest = hex.EncodeToString(sum[:])
		proof = append(proof, map[string]any{"ID": p.ID, "Features": len(fc.Features), "Size": len(data), "Digest": rows[i].Digest})
		t.Log(p.ID, len(fc.Features), len(data), rows[i].Digest)
	}
	b, e := json.MarshalIndent(rows, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(output, append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	b, _ = json.MarshalIndent(proof, "", "  ")
	fmt.Println(string(b))
}

func TestBritishRegistryPins(t *testing.T) {
	rows := registryBritishPackages()
	if len(rows) != 4 {
		t.Fatal(len(rows))
	}
	for _, p := range rows {
		src, ok := britishSources()[p.ID]
		hash, e := hex.DecodeString(p.Digest)
		if !ok || src.URL != p.URL || p.Size <= 0 || p.Size > 8<<20 || e != nil || len(hash) != 32 || p.Country != "GBR" {
			t.Fatal(p.ID, "invalid reviewed metadata")
		}
	}
}
