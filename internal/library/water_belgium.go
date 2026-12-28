package library

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
)

// Metadata only, with the per-layer Flemish free-reuse model licence verified.
//
//go:embed water-belgium.json
var belgianWaterCatalog []byte

func registryBelgianPackages() []Package { return waterList(belgianWaterCatalog) }
func belgianSources() map[string]britishSource {
	out := map[string]britishSource{}
	for _, x := range []struct{ ID, Layer, Geometry, Name, Description, Kind string }{{"water-flanders-moving-bridges", "ato:overbruggen_beweegbare_bruggen", "Point", "naam__kunstwerk", "waterweg", "bridge"}, {"water-flanders-fixed-bridges", "ato:overbruggen_vaste_bruggen", "Point", "naam", "gemeente", "bridge"}, {"water-flanders-scheldt-fairway", "amt:vaargeul", "MultiLineString", "naam", "versie", "fairway"}} {
		q := url.Values{"service": {"WFS"}, "version": {"2.0.0"}, "request": {"GetFeature"}, "typeNames": {x.Layer}, "outputFormat": {"application/json"}, "srsName": {"CRS:84"}, "count": {"1000"}}
		out[x.ID] = britishSource{"https://geoserver.gis.cloud.mow.vlaanderen.be/geoserver/wfs?" + q.Encode(), "wfs", x.Geometry, x.Name, x.Description, x.Kind, "Departement Mobiliteit en Openbare Werken"}
	}
	return out
}
func belgianCoordinates(kind string, raw json.RawMessage) (json.RawMessage, string, error) {
	var groups [][][]float64
	switch kind {
	case "Point":
		var point []float64
		if json.Unmarshal(raw, &point) != nil {
			return nil, "", badDefinitions
		}
		groups = [][][]float64{{point}}
	case "MultiLineString":
		if json.Unmarshal(raw, &groups) != nil || len(groups) == 0 {
			return nil, "", badDefinitions
		}
	default:
		return nil, "", badDefinitions
	}
	for _, line := range groups {
		if len(line) == 0 || kind == "MultiLineString" && len(line) < 2 {
			return nil, "", badDefinitions
		}
		for _, p := range line {
			if len(p) < 2 || len(p) > 3 || p[0] < 1 || p[0] > 7 || p[1] < 49 || p[1] > 53 {
				return nil, "", badDefinitions
			}
		}
	}
	if kind == "Point" {
		data, e := json.Marshal(groups[0])
		return data, "MultiPoint", e
	}
	return raw, kind, nil
}
func fetchBelgianWater(ctx context.Context, c *http.Client, p Package) ([]byte, error) {
	src, ok := belgianSources()[p.ID]
	if !ok || p.URL != src.URL || p.Country != "BEL" {
		return nil, badDefinitions
	}
	client := *c
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }
	result := collection{Type: "FeatureCollection"}
	seen := map[string]bool{}
	expected := int64(-1)
	total := 0
	link := src.URL
	for page := 0; link != ""; page++ {
		if page >= 100 {
			return nil, badDefinitions
		}
		data, e := waterGet(ctx, &client, link)
		if e != nil {
			return nil, e
		}
		total += len(data)
		if total > 64<<20 {
			return nil, badDefinitions
		}
		var fc britishPage
		if json.Unmarshal(data, &fc) != nil || fc.Type != "FeatureCollection" || len(fc.Features) == 0 || len(fc.Features) > 1000 || fc.NumberMatched == nil || *fc.NumberMatched <= 0 || *fc.NumberMatched > 100000 || fc.NumberReturned == nil || *fc.NumberReturned != int64(len(fc.Features)) {
			return nil, badDefinitions
		}
		if expected < 0 {
			expected = *fc.NumberMatched
		} else if expected != *fc.NumberMatched {
			return nil, badDefinitions
		}
		for _, f := range fc.Features {
			id, e := britishID(f.ID)
			if e != nil || seen[id] || f.Type != "Feature" || f.Properties == nil || f.Geometry.Type != src.Geometry {
				return nil, badDefinitions
			}
			seen[id] = true
			coords, geometry, e := belgianCoordinates(f.Geometry.Type, f.Geometry.Coordinates)
			if e != nil {
				return nil, e
			}
			name := britishText(f.Properties, src.Name)
			if name == "" {
				name = id
			}
			row := waterFeature{ID: p.ID + "/" + id, Type: "Feature", Properties: map[string]any{"benaming": name, "vaarwater": britishText(f.Properties, src.Description), "kind": src.Kind, "source": src.Publisher, "source_id": id, "source_url": src.URL, "license": "Vlaamse Modellicentie Gratis Hergebruik 1.0"}}
			row.Geometry.Type = geometry
			row.Geometry.Coordinates = coords
			result.Features = append(result.Features, row)
		}
		got := int64(len(result.Features))
		if got > expected {
			return nil, badDefinitions
		}
		link = ""
		if got < expected {
			if len(fc.Features) != 1000 {
				return nil, badDefinitions
			}
			u, _ := url.Parse(src.URL)
			q := u.Query()
			q.Set("startIndex", strconv.FormatInt(got, 10))
			u.RawQuery = q.Encode()
			link = u.String()
		}
	}
	if int64(len(result.Features)) != expected {
		return nil, badDefinitions
	}
	sort.Slice(result.Features, func(i, j int) bool { return result.Features[i].ID < result.Features[j].ID })
	raw, e := json.Marshal(result)
	if e != nil || len(raw) > 40<<20 {
		return nil, badDefinitions
	}
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, e = w.Write(raw); e != nil {
		return nil, e
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	if out.Len() > 8<<20 {
		return nil, badDefinitions
	}
	return out.Bytes(), ctx.Err()
}
