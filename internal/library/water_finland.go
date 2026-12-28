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

// Metadata only: downloaded features never form part of the application.
//
//go:embed water-finland.json
var finnishWaterCatalog []byte

func registryFinnishPackages() []Package { return waterList(finnishWaterCatalog) }

type finnishWaterSpec struct{ layer, purpose, geometry, fields string }

var finnishWaterSpecs = map[string]finnishWaterSpec{
	"water-fi-navigation-marks-state": {"turvalaitteet_vaylavirasto", "fin-navigation-marks", "MultiPoint", "geom,turvalaitenumero,nimifi,nimisv,alityyppi,turvalaitetyyppifi,vaylan_nimi"},
	"water-fi-navigation-marks-other": {"turvalaitteet_muut_vaylanpitajat", "fin-navigation-marks", "MultiPoint", "geom,turvalaitenumero,nimifi,nimisv,alityyppi,turvalaitetyyppifi,vaylan_nimi"},
	"water-fi-locks":                  {"sulkukanavat_sulut", "fin-locks", "Polygon", "geom,nimi,vesisto,kanavaaluetyyppi,omistaja"},
	"water-fi-opening-bridges":        {"sulkukanavat_avattavat_sillat", "fin-bridges", "Polygon", "geom,nimi,vesisto,kanavaaluetyyppi,omistaja"},
	"water-fi-waterways-vl1":          {"vesivaylat_vl1", "fin-waterways", "MultiLineString", "geom,nimifi,nimisv,vaylaluokkasv,vaylaluokkafi,omistaja"},
	"water-fi-waterways-vl2":          {"vesivaylat_vl2", "fin-waterways", "MultiLineString", "geom,nimifi,nimisv,vaylaluokkasv,vaylaluokkafi,omistaja"},
	"water-fi-waterways-vl3":          {"vesivaylat_vl3", "fin-waterways", "MultiLineString", "geom,nimifi,nimisv,vaylaluokkasv,vaylaluokkafi,omistaja"},
	"water-fi-waterways-vl4":          {"vesivaylat_vl4", "fin-waterways", "MultiLineString", "geom,nimifi,nimisv,vaylaluokkasv,vaylaluokkafi,omistaja"},
	"water-fi-waterways-vl5":          {"vesivaylat_vl5", "fin-waterways", "MultiLineString", "geom,nimifi,nimisv,vaylaluokkasv,vaylaluokkafi,omistaja"},
	"water-fi-waterways-vl6":          {"vesivaylat_vl6", "fin-waterways", "MultiLineString", "geom,nimifi,nimisv,vaylaluokkasv,vaylaluokkafi,omistaja"},
}

func finnishWaterURL(spec finnishWaterSpec) string {
	q := url.Values{"service": {"WFS"}, "version": {"2.0.0"}, "request": {"GetFeature"},
		"typeNames": {"vesivaylatiedot:" + spec.layer}, "outputFormat": {"application/json"}, "srsName": {"CRS:84"}, "count": {"1000"}, "propertyName": {spec.fields}, "sortBy": {"id"}, "CQL_FILTER": {"geom IS NOT NULL"}}
	return "https://avoinapi.vaylapilvi.fi/vaylatiedot/wfs?" + q.Encode()
}

func fetchFinnishWater(ctx context.Context, c *http.Client, p Package) ([]byte, error) {
	spec, ok := finnishWaterSpecs[p.ID]
	if !ok || p.Kind != "water" || p.Country != "FIN" || p.Purpose != spec.purpose || p.License != "CC-BY 4.0" {
		return nil, badDefinitions
	}
	origin, err := url.Parse(p.URL)
	if err != nil {
		return nil, badDefinitions
	}
	expected, _ := url.Parse(finnishWaterURL(spec))
	q, err := url.ParseQuery(origin.RawQuery)
	if err != nil || origin.Scheme != "https" || origin.Host != expected.Host || origin.Path != expected.Path || origin.User != nil || origin.Fragment != "" || q.Encode() != expected.Query().Encode() {
		return nil, badDefinitions
	}
	result := collection{Type: "FeatureCollection"}
	matched := -1
	remaining := 64 << 20
	for page := 0; ; page++ {
		if page >= 60 {
			return nil, badDefinitions
		}
		requestURL := *origin
		if page > 0 {
			q.Set("startIndex", strconv.Itoa(len(result.Features)))
		}
		requestURL.RawQuery = q.Encode()
		raw, e := waterGet(ctx, c, requestURL.String())
		if e != nil {
			return nil, e
		}
		remaining -= len(raw)
		if remaining < 0 {
			return nil, badDefinitions
		}
		var fc struct {
			Type           string         `json:"type"`
			Features       []waterFeature `json:"features"`
			NumberMatched  *int           `json:"numberMatched"`
			TotalFeatures  *int           `json:"totalFeatures"`
			NumberReturned *int           `json:"numberReturned"`
		}
		if json.Unmarshal(raw, &fc) != nil || fc.Type != "FeatureCollection" {
			return nil, badDefinitions
		}
		total := fc.NumberMatched
		if total == nil {
			total = fc.TotalFeatures
		}
		if total == nil || *total <= 0 || *total > 60000 || matched >= 0 && matched != *total || len(fc.Features) == 0 || len(fc.Features) > 1000 || fc.NumberReturned != nil && *fc.NumberReturned != len(fc.Features) {
			return nil, badDefinitions
		}
		matched = *total
		for _, f := range fc.Features {
			if f.Type != "Feature" || f.ID == "" || !strings.HasPrefix(f.ID, spec.layer+".") || f.Properties == nil {
				return nil, badDefinitions
			}
			if spec.geometry == "MultiLineString" && f.Geometry.Type == "LineString" {
				var line [][]float64
				if json.Unmarshal(f.Geometry.Coordinates, &line) != nil {
					return nil, badDefinitions
				}
				f.Geometry.Type = "MultiLineString"
				f.Geometry.Coordinates, _ = json.Marshal([][][]float64{line})
			}
			if !validFinnishWaterGeometry(f.Geometry.Type, f.Geometry.Coordinates, spec.geometry) {
				return nil, badDefinitions
			}
			// Preserve the actual geometry: locks and bridges are polygons, never
			// centroids masquerading as complete source geometries.
			name := firstFinnishString(f.Properties, "nimifi", "nimi", "nimisv")
			if name == "" {
				name = f.ID
			}
			kind := strings.TrimPrefix(spec.purpose, "fin-")
			if kind == "navigation-marks" {
				kind = "navigation-mark"
			}
			if kind == "locks" {
				kind = "lock"
			}
			if kind == "bridges" {
				kind = "bridge"
			}
			if kind == "waterways" {
				kind = "waterway"
			}
			props := map[string]any{"benaming": name, "vaarwater": firstFinnishString(f.Properties, "vesisto"), "type": kind,
				"source": "Väylävirasto", "source_publisher": "Finnish Transport Infrastructure Agency · Väylävirasto",
				"source_url": "https://vayla.fi/vaylista/aineistot/avoindata/rajapinnat", "source_country": "FIN",
				"source_kind": p.Purpose, "source_feature_id": f.ID, "source_snapshot": p.Version, "license": "CC-BY 4.0"}
			for _, key := range []string{"turvalaitenumero", "turvalaitetyyppifi", "alityyppi", "kanavaaluetyyppi", "omistaja", "vaylaluokkafi", "vaylaluokkasv"} {
				if value := firstFinnishString(f.Properties, key); value != "" {
					props[key] = value
				}
			}
			// The publisher's original Finnish subtype is retained; not every
			// floating mark is labelled a buoy and not every fixed mark a beacon.
			if value := firstFinnishString(f.Properties, "turvalaitetyyppifi", "kanavaaluetyyppi", "vaylaluokkafi"); value != "" {
				props["source_type"] = value
			}
			f.Properties = props
			f.ID = "fi:" + f.ID
			result.Features = append(result.Features, f)
		}
		if len(result.Features) > matched {
			return nil, badDefinitions
		}
		if len(result.Features) == matched {
			break
		}
	}
	sort.Slice(result.Features, func(i, j int) bool { return result.Features[i].ID < result.Features[j].ID })
	for i := 1; i < len(result.Features); i++ {
		if result.Features[i-1].ID == result.Features[i].ID {
			return nil, badDefinitions
		}
	}
	raw, err := json.Marshal(result)
	if err != nil || len(raw) > 40<<20 {
		return nil, badDefinitions
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err = w.Write(raw); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > 8<<20 {
		return nil, badDefinitions
	}
	return buf.Bytes(), ctx.Err()
}

func firstFinnishString(properties map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := properties[key].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func validFinnishWaterGeometry(kind string, raw json.RawMessage, want string) bool {
	if kind != want {
		return false
	}
	validPoint := func(p []float64) bool { return len(p) == 2 && p[0] >= -180 && p[0] <= 180 && p[1] >= -90 && p[1] <= 90 }
	switch kind {
	case "MultiPoint":
		var points [][]float64
		if json.Unmarshal(raw, &points) != nil || len(points) == 0 {
			return false
		}
		for _, pt := range points {
			if !validPoint(pt) {
				return false
			}
		}
		return true
	case "MultiLineString":
		var lines [][][]float64
		if json.Unmarshal(raw, &lines) != nil || len(lines) == 0 {
			return false
		}
		for _, line := range lines {
			if len(line) < 2 {
				return false
			}
			for _, pt := range line {
				if !validPoint(pt) {
					return false
				}
			}
		}
		return true
	case "Polygon":
		var rings [][][]float64
		if json.Unmarshal(raw, &rings) != nil || len(rings) == 0 {
			return false
		}
		for _, ring := range rings {
			if len(ring) < 4 {
				return false
			}
			for _, pt := range ring {
				if !validPoint(pt) {
					return false
				}
			}
			first, last := ring[0], ring[len(ring)-1]
			if first[0] != last[0] || first[1] != last[1] {
				return false
			}
		}
		return true
	}
	return false
}
