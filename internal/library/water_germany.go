package library

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/url"
	"sort"
	"strconv"
)

// Metadata only, not the downloaded source features.
//
//go:embed water-germany.json
var germanWaterCatalog []byte

func registryGermanPackages() []Package { return waterList(germanWaterCatalog) }

const germanWaterProduct = "https://gdz.bkg.bund.de/index.php/default/inspire/inspire-verkehrsnetze/inspire-wfs-digital-landscape-model-1-250-000-wfs-dlm250-inspire.html"

func germanWaterQuery(id string) url.Values {
	layer := ""
	switch id {
	case "water-de-bkg-locks":
		layer = "Lock"
	case "water-de-bkg-bridges":
		layer = "Crossing"
	default:
		return nil
	}
	return url.Values{"service": {"WFS"}, "version": {"2.0.0"}, "request": {"GetFeature"}, "typeNames": {"hy-p:" + layer}, "outputFormat": {"application/geo+json"}, "srsName": {"urn:ogc:def:crs:OGC:1.3:CRS84"}, "count": {"1000"}}
}
func germanWaterURL(id string) string {
	return "https://sgx.geodatenzentrum.de/wfs_dlm250_inspire?" + germanWaterQuery(id).Encode()
}

func germanWaterHits(ctx context.Context, c *http.Client, origin *url.URL, q url.Values) (int, error) {
	hits := url.Values{}
	for k, v := range q {
		hits[k] = append([]string(nil), v...)
	}
	hits.Del("outputFormat")
	hits.Del("count")
	hits.Del("srsName")
	hits.Set("resultType", "hits")
	u := *origin
	u.RawQuery = hits.Encode()
	raw, e := waterGet(ctx, c, u.String())
	if e != nil {
		return 0, e
	}
	var fc struct {
		XMLName  xml.Name
		Matched  string `xml:"numberMatched,attr"`
		Returned string `xml:"numberReturned,attr"`
	}
	if xml.Unmarshal(raw, &fc) != nil || fc.XMLName.Space != "http://www.opengis.net/wfs/2.0" || fc.XMLName.Local != "FeatureCollection" || fc.Returned != "0" {
		return 0, badDefinitions
	}
	n, e := strconv.Atoi(fc.Matched)
	if e != nil || n <= 0 || n > 10000 {
		return 0, badDefinitions
	}
	return n, nil
}

func fetchGermanWater(ctx context.Context, c *http.Client, p Package) ([]byte, error) {
	expected := germanWaterQuery(p.ID)
	if expected == nil || p.Kind != "water" || p.Country != "DEU" || p.License != "GeoNutzV" ||
		p.ID == "water-de-bkg-locks" && p.Purpose != "de-locks" || p.ID == "water-de-bkg-bridges" && p.Purpose != "de-bridges" {
		return nil, badDefinitions
	}
	origin, e := url.Parse(p.URL)
	if e != nil {
		return nil, badDefinitions
	}
	q, e := url.ParseQuery(origin.RawQuery)
	if e != nil || origin.Scheme != "https" || origin.Host != "sgx.geodatenzentrum.de" || origin.Path != "/wfs_dlm250_inspire" || origin.User != nil || origin.Fragment != "" || q.Encode() != expected.Encode() {
		return nil, badDefinitions
	}
	total, e := germanWaterHits(ctx, c, origin, q)
	if e != nil {
		return nil, e
	}
	sourceRows := 0
	remaining := 64 << 20
	seen := map[string]bool{}
	result := collection{Type: "FeatureCollection"}
	for page := 0; sourceRows < total; page++ {
		if page >= 20 {
			return nil, badDefinitions
		}
		u := *origin
		if page > 0 {
			q.Set("startIndex", strconv.Itoa(sourceRows))
		}
		u.RawQuery = q.Encode()
		raw, e := waterGet(ctx, c, u.String())
		if e != nil {
			return nil, e
		}
		remaining -= len(raw)
		if remaining < 0 {
			return nil, badDefinitions
		}
		var fc collection
		if json.Unmarshal(raw, &fc) != nil || fc.Type != "FeatureCollection" || len(fc.Features) == 0 || len(fc.Features) > 1000 || sourceRows+len(fc.Features) > total {
			return nil, badDefinitions
		}
		sourceRows += len(fc.Features)
		for _, f := range fc.Features {
			prefix, kind := "DLM250_Lock_", "lock"
			if p.ID == "water-de-bkg-bridges" {
				prefix, kind = "DLM250_Crossing_", "bridge"
			}
			if f.Type != "Feature" || len(f.ID) <= len(prefix) || f.ID[:len(prefix)] != prefix || seen[f.ID] || f.Properties == nil {
				return nil, badDefinitions
			}
			seen[f.ID] = true
			if p.ID == "water-de-bkg-bridges" {
				code := germanWaterString(f.Properties, "type", "href")
				if code == "http://inspire.ec.europa.eu/codelist/CrossingTypeValue/culvert" {
					continue
				}
				if code != "http://inspire.ec.europa.eu/codelist/CrossingTypeValue/bridge" {
					return nil, badDefinitions
				}
			}
			switch f.Geometry.Type {
			case "Point":
				var point []float64
				if json.Unmarshal(f.Geometry.Coordinates, &point) != nil || !germanWaterPoint(point) {
					return nil, badDefinitions
				}
				f.Geometry.Type = "MultiPoint"
				f.Geometry.Coordinates, _ = json.Marshal([][]float64{point})
			case "LineString":
				var line [][]float64
				if json.Unmarshal(f.Geometry.Coordinates, &line) != nil || len(line) < 2 {
					return nil, badDefinitions
				}
				for _, point := range line {
					if !germanWaterPoint(point) {
						return nil, badDefinitions
					}
				}
				f.Geometry.Type = "MultiLineString"
				f.Geometry.Coordinates, _ = json.Marshal([][][]float64{line})
			default:
				return nil, badDefinitions
			}
			name := germanWaterString(f.Properties, "geographicalName", "GeographicalName", "spelling", "SpellingOfName", "text")
			if name == "" {
				name = f.ID
			}
			props := map[string]any{"benaming": name, "vaarwater": "Bron 2023-06 · 1:250000", "type": kind, "source": "© GeoBasis-DE / BKG (2026) · DLM250 · COD-normalisatie", "source_publisher": "Bundesamt für Kartographie und Geodäsie",
				"source_url": germanWaterProduct, "source_country": "DEU", "source_kind": p.Purpose, "source_feature_id": f.ID, "source_snapshot": p.Version, "source_data_date": "2023-06", "source_scale": "1:250000", "license": "GeoNutzV"}
			if date := germanWaterString(f.Properties, "beginLifespanVersion"); date != "" {
				props["source_begin_lifespan_version"] = date
			}
			f.Properties = props
			f.ID = "de:" + f.ID
			result.Features = append(result.Features, f)
		}
	}
	// The GeoJSON formatter omits numberMatched: independent WFS hits surround
	// the complete source read. Culverts count toward source completeness only.
	check, e := germanWaterHits(ctx, c, origin, expected)
	if e != nil {
		return nil, e
	}
	if check != total || sourceRows != total || len(seen) != total || len(result.Features) == 0 {
		return nil, badDefinitions
	}
	sort.Slice(result.Features, func(i, j int) bool { return result.Features[i].ID < result.Features[j].ID })
	raw, e := json.Marshal(result)
	if e != nil || len(raw) > 40<<20 {
		return nil, badDefinitions
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, e = w.Write(raw); e != nil {
		return nil, e
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	if buf.Len() > 8<<20 {
		return nil, badDefinitions
	}
	return buf.Bytes(), ctx.Err()
}
func germanWaterString(value map[string]any, path ...string) string {
	var current any = value
	for _, key := range path {
		m, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = m[key]
	}
	s, _ := current.(string)
	return s
}
func germanWaterPoint(point []float64) bool {
	// The advertised national source envelope is safely inside these generous
	// bounds; this also rejects a latitude/longitude axis-order mistake.
	return len(point) == 2 && point[0] >= 5 && point[0] <= 16 && point[1] >= 46 && point[1] <= 56
}
