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
	"strings"
)

// Metadata only; feature data is fetched after an explicit download.
//
//go:embed water-britain.json
var britishWaterCatalog []byte

func registryBritishPackages() []Package { return waterList(britishWaterCatalog) }

type britishSource struct{ URL, Mode, Geometry, Name, Description, Kind, Publisher string }

const britishAIMS = "https://environment.data.gov.uk/geoservices/datasets/d94b1866-b001-4a53-bb91-4016d05b48b8/ogc/features/v1/collections/"
const britishCRT = "https://services.arcgis.com/DknzyjEEie5tEW0u/arcgis/rest/services/"

func britishSources() map[string]britishSource {
	out := map[string]britishSource{}
	for _, x := range []struct{ ID, Collection, Geometry string }{{"water-england-aims-points", "AIMS_Aid_to_Navigation_Point", "Point"}, {"water-england-aims-lines", "AIMS_Aid_to_Navigation_Line", "MultiLineString"}} {
		out[x.ID] = britishSource{britishAIMS + x.Collection + "/items?f=application%2Fgeo%2Bjson&limit=1000", "ogc", x.Geometry, "asset_name", "water_course_name", "navigation-aid", "Environment Agency"}
	}
	for _, x := range []struct{ ID, Service, Kind string }{{"water-england-wales-crt-locks", "Canal_And_River_Trust_Locks_View", "lock"}, {"water-england-wales-crt-bridges", "Canal_And_River_Trust_Bridges_View", "bridge"}} {
		q := url.Values{"where": {"1=1"}, "outFields": {"OBJECTID,sap_func_loc,sap_description,sap_object_type,waterway_name"}, "outSR": {"4326"}, "orderByFields": {"OBJECTID"}, "resultOffset": {"0"}, "resultRecordCount": {"1000"}, "f": {"geojson"}}
		out[x.ID] = britishSource{britishCRT + x.Service + "/FeatureServer/0/query?" + q.Encode(), "arcgis", "Point", "sap_description", "waterway_name", x.Kind, "Canal & River Trust"}
	}
	return out
}

type britishFeature struct {
	Type     string          `json:"type"`
	ID       json.RawMessage `json:"id"`
	Geometry struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
	Properties map[string]any `json:"properties"`
}
type britishPage struct {
	Type           string                       `json:"type"`
	Features       []britishFeature             `json:"features"`
	NumberMatched  *int64                       `json:"numberMatched"`
	NumberReturned *int64                       `json:"numberReturned"`
	Links          []struct{ Rel, Href string } `json:"links"`
	Error          json.RawMessage              `json:"error"`
}

func britishID(raw json.RawMessage) (string, error) {
	var s string
	if len(raw) == 0 {
		return "", badDefinitions
	}
	if raw[0] == '"' {
		if json.Unmarshal(raw, &s) != nil || strings.TrimSpace(s) == "" || len(s) > 256 {
			return "", badDefinitions
		}
		return s, nil
	}
	s = string(raw)
	n, e := strconv.ParseUint(s, 10, 64)
	if e != nil || strconv.FormatUint(n, 10) != s {
		return "", badDefinitions
	}
	return s, nil
}
func britishText(p map[string]any, k string) string {
	s, _ := p[k].(string)
	if s == "Not Available" || s == "Unknown" {
		return ""
	}
	return strings.TrimSpace(s)
}
func britishCoordinates(kind string, raw json.RawMessage) (json.RawMessage, string, error) {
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
		for _, pt := range line {
			if len(pt) != 2 || pt[0] < -8.8 || pt[0] > 2.5 || pt[1] < 49.5 || pt[1] > 56.2 {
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
func fetchBritishWater(ctx context.Context, c *http.Client, p Package) ([]byte, error) {
	src, ok := britishSources()[p.ID]
	if !ok || p.URL != src.URL || p.Country != "GBR" {
		return nil, badDefinitions
	}
	client := *c
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }
	totalBytes := 0
	get := func(link string) ([]byte, error) {
		data, e := waterGet(ctx, &client, link)
		totalBytes += len(data)
		if totalBytes > 64<<20 {
			return nil, badDefinitions
		}
		return data, e
	}
	count := func() (int64, error) {
		u, _ := url.Parse(src.URL)
		u.RawQuery = url.Values{"where": {"1=1"}, "returnCountOnly": {"true"}, "f": {"json"}}.Encode()
		data, e := get(u.String())
		if e != nil {
			return 0, e
		}
		var d struct {
			Count *int64          `json:"count"`
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(data, &d) != nil || d.Count == nil || *d.Count <= 0 || *d.Count > 100000 || len(d.Error) > 0 {
			return 0, badDefinitions
		}
		return *d.Count, nil
	}
	expected := int64(-1)
	var err error
	if src.Mode == "arcgis" {
		expected, err = count()
		if err != nil {
			return nil, err
		}
	}
	result := collection{Type: "FeatureCollection"}
	seen := map[string]bool{}
	link := src.URL
	for page := 0; link != ""; page++ {
		if page >= 100 {
			return nil, badDefinitions
		}
		data, e := get(link)
		if e != nil {
			return nil, e
		}
		var fc britishPage
		if json.Unmarshal(data, &fc) != nil || fc.Type != "FeatureCollection" || len(fc.Error) > 0 || len(fc.Features) == 0 || len(fc.Features) > 1000 {
			return nil, badDefinitions
		}
		if src.Mode == "ogc" {
			if fc.NumberMatched == nil || *fc.NumberMatched <= 0 || *fc.NumberMatched > 100000 || fc.NumberReturned == nil || *fc.NumberReturned != int64(len(fc.Features)) {
				return nil, badDefinitions
			}
			if expected < 0 {
				expected = *fc.NumberMatched
			} else if expected != *fc.NumberMatched {
				return nil, badDefinitions
			}
		}
		for _, f := range fc.Features {
			id, e := britishID(f.ID)
			if e != nil || seen[id] || f.Type != "Feature" || f.Properties == nil || f.Geometry.Type != src.Geometry {
				return nil, badDefinitions
			}
			seen[id] = true
			coords, geometry, e := britishCoordinates(f.Geometry.Type, f.Geometry.Coordinates)
			if e != nil {
				return nil, e
			}
			name := britishText(f.Properties, src.Name)
			if name == "" {
				name = britishText(f.Properties, "asset_sub_type")
			}
			if name == "" {
				name = id
			}
			info := britishText(f.Properties, src.Description)
			subtype := britishText(f.Properties, "asset_sub_type")
			if subtype != "" {
				if info != "" {
					info += " · "
				}
				info += subtype
			}
			row := waterFeature{ID: p.ID + "/" + id, Type: "Feature", Properties: map[string]any{"benaming": name, "vaarwater": info, "kind": src.Kind, "source": src.Publisher, "source_id": id, "source_url": src.URL, "license": "OGL-3.0"}}
			row.Geometry.Type = geometry
			row.Geometry.Coordinates = coords
			result.Features = append(result.Features, row)
		}
		got := int64(len(result.Features))
		if got > expected {
			return nil, badDefinitions
		}
		link = ""
		if src.Mode == "ogc" {
			for _, l := range fc.Links {
				if l.Rel != "next" {
					continue
				}
				if link != "" {
					return nil, badDefinitions
				}
				u, e := url.Parse(l.Href)
				origin, _ := url.Parse(src.URL)
				q := url.Values{"f": {"application/geo+json"}, "limit": {"1000"}, "startIndex": {strconv.FormatInt(got, 10)}}
				if e != nil || u.Scheme != "https" || u.Host != origin.Host || u.Path != origin.Path || u.User != nil || u.Fragment != "" || u.RawQuery == "" || u.Query().Encode() != q.Encode() {
					return nil, badDefinitions
				}
				link = u.String()
			}
			if (got < expected) != (link != "") {
				return nil, badDefinitions
			}
		} else if got < expected {
			if len(fc.Features) != 1000 {
				return nil, badDefinitions
			}
			u, _ := url.Parse(src.URL)
			q := u.Query()
			q.Set("resultOffset", strconv.FormatInt(got, 10))
			u.RawQuery = q.Encode()
			link = u.String()
		}
	}
	if int64(len(result.Features)) != expected {
		return nil, badDefinitions
	}
	if src.Mode == "arcgis" {
		n, e := count()
		if e != nil {
			return nil, e
		}
		if n != expected {
			return nil, badDefinitions
		}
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
