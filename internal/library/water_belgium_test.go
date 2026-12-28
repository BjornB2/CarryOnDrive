package library

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBelgianWaterFixtures(t *testing.T) {
	p := Package{ID: "water-flanders-moving-bridges", Country: "BEL"}
	p.URL = belgianSources()[p.ID].URL
	feature := `{"type":"Feature","id":"bridge.1","geometry":{"type":"Point","coordinates":[4.5,51.2]},"properties":{"naam__kunstwerk":"Brug α","waterweg":"Schelde"}}`
	body := `{"type":"FeatureCollection","numberMatched":1,"numberReturned":1,"features":[` + feature + `]}`
	calls := 0
	c := &http.Client{Transport: britishTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Query().Get("srsName") != "CRS:84" {
			t.Fatal(r.URL)
		}
		return britishResponse(body), nil
	})}
	data, e := fetchBelgianWater(context.Background(), c, p)
	if e != nil {
		t.Fatal(e)
	}
	z, _ := gzip.NewReader(bytes.NewReader(data))
	var fc collection
	if e = json.NewDecoder(z).Decode(&fc); e != nil || len(fc.Features) != 1 || fc.Features[0].Geometry.Type != "MultiPoint" || fc.Features[0].Properties["benaming"] != "Brug α" {
		t.Fatal(e, fc)
	}
	for _, badbody := range []string{strings.Replace(body, "[4.5,51.2]", "[450000,200000]", 1), strings.Replace(body, `"numberMatched":1`, `"numberMatched":2`, 1), strings.Replace(body, `"id":"bridge.1"`, `"id":null`, 1)} {
		cc := &http.Client{Transport: britishTransport(func(*http.Request) (*http.Response, error) { return britishResponse(badbody), nil })}
		if _, e := fetchBelgianWater(context.Background(), cc, p); e == nil {
			t.Fatal("bad Belgian feature accepted")
		}
	}
	bad := p
	bad.URL += "&CQL_FILTER=bad"
	if _, e := fetchBelgianWater(context.Background(), c, bad); e == nil || calls != 1 {
		t.Fatal("unapproved URL fetched")
	}
	if _, kind, e := belgianCoordinates("MultiLineString", json.RawMessage(`[[[3.3,51.4,0],[3.4,51.5,0]]]`)); e != nil || kind != "MultiLineString" {
		t.Fatal(e)
	}
}
func TestReviewBelgianWater(t *testing.T) {
	output := os.Getenv("COD_WATER_BELGIUM_REVIEW")
	if output == "" {
		t.Skip("explicit complete-source review only")
	}
	rows := registryBelgianPackages()
	for i, p := range rows {
		data, e := fetchBelgianWater(context.Background(), &http.Client{Timeout: 2 * time.Minute}, p)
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
		t.Log(p.ID, "features", len(fc.Features), "bytes", len(data), rows[i].Digest)
	}
	b, e := json.MarshalIndent(rows, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(output, append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestBelgianRegistryPins(t *testing.T) {
	rows := registryBelgianPackages()
	if len(rows) != 3 {
		t.Fatal(len(rows))
	}
	for _, p := range rows {
		src, ok := belgianSources()[p.ID]
		hash, e := hex.DecodeString(p.Digest)
		if !ok || src.URL != p.URL || p.Size <= 0 || p.Size > 8<<20 || e != nil || len(hash) != 32 || p.Country != "BEL" {
			t.Fatal(p.ID, "invalid reviewed metadata")
		}
	}
}
