package library

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"strings"
	"testing"
)

func TestFinnishWaterLineWrapperKeepsVertices(t *testing.T) {
	p := finnishFixturePackage("water-fi-waterways-vl4")
	s := finnishWaterSpecs[p.ID]
	f := finnishFixtureFeature(s.layer, "4", "Saimaa", "LineString", "[[24,60],[24.5,60.5],[25,61]]")
	raw, e := fetchFinnishWater(t.Context(), finnishFixtureClient(t, []string{finnishFixturePage(1, f)}, []string{""}), p)
	if e != nil {
		t.Fatal(e)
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
	if len(fc.Features) != 1 || fc.Features[0].Geometry.Type != "MultiLineString" || string(fc.Features[0].Geometry.Coordinates) != "[[[24,60],[24.5,60.5],[25,61]]]" {
		t.Fatal("line geometry lost or simplified", fc)
	}
}

func TestFinnishWaterPolygonHolesRemainAreas(t *testing.T) {
	p := finnishFixturePackage("water-fi-locks")
	s := finnishWaterSpecs[p.ID]
	coords := "[[[24,60],[26,60],[26,62],[24,62],[24,60]],[[24.5,60.5],[25.5,60.5],[25.5,61.5],[24.5,61.5],[24.5,60.5]]]"
	f := finnishFixtureFeature(s.layer, "5", "Lock area", "Polygon", coords)
	raw, e := fetchFinnishWater(t.Context(), finnishFixtureClient(t, []string{finnishFixturePage(1, f)}, []string{""}), p)
	if e != nil {
		t.Fatal(e)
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
	if fc.Features[0].Geometry.Type != "Polygon" || string(fc.Features[0].Geometry.Coordinates) != coords {
		t.Fatal("polygon rings replaced with a representative point")
	}
}

func TestFinnishWaterRegistryIsReviewedMetadataOnly(t *testing.T) {
	rows := registryFinnishPackages()
	if len(rows) != 10 {
		t.Fatal("missing Finnish choices", len(rows))
	}
	seen := map[string]bool{}
	for _, p := range rows {
		spec, ok := finnishWaterSpecs[p.ID]
		if !ok || seen[p.ID] || p.Country != "FIN" || p.Kind != "water" || p.Purpose != spec.purpose || p.URL != finnishWaterURL(spec) || p.Size <= 0 || p.Size > 8<<20 || len(p.Digest) != 64 || p.Digest == strings.Repeat("0", 64) || p.text != "" {
			t.Fatal("unreviewed or inconsistent Finnish package", p.ID)
		}
		if !strings.Contains(p.DescriptionEN, "without geometry are absent") || p.License != "CC-BY 4.0" {
			t.Fatal("missing coverage/licence disclosure", p.ID)
		}
		seen[p.ID] = true
	}
	if bytes.Contains(finnishWaterCatalog, []byte("FeatureCollection")) || bytes.Contains(finnishWaterCatalog, []byte("coordinates")) {
		t.Fatal("feature bodies embedded")
	}
}
