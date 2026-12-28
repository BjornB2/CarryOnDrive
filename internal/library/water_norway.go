package library

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Metadata only; feature payloads are fetched solely after download selection.
//
//go:embed water-norway.json
var norwegianWaterCatalog []byte

func registryNorwegianPackages() []Package { return waterList(norwegianWaterCatalog) }

const norwayArcGIS = "https://maps.kystverket.cloudgis.no/enterprise/rest/services/PROD/nfs_sistop_ekstern_prod/MapServer/"
const norwayFarled = "https://wfs.geonorge.no/skwms1/wfs.farled"
const norwayNavigationInfo = "https://data.norge.no/en/data-services/b4bb49c4-6831-3132-8964-dca46f59dc43/navigasjonsinstallasjoner-wfs"
const norwayWaterwayInfo = "https://data.norge.no/en/data-services/0156a2ad-2eb2-33dc-895c-bd8431aa5979/hovedled-og-biled-wfs"

func norwegianSource(p Package) (string, url.Values, error) {
	if p.Country != "NOR" || p.Kind != "water" || p.License != "NLOD 2.0" {
		return "", nil, badDefinitions
	}
	if p.Purpose == "waterways" {
		return norwayFarled, url.Values{"service": {"WFS"}, "version": {"2.0.0"}, "request": {"GetFeature"}, "typeNames": {"app:HovedledOgBiled"}, "count": {"10000"}, "srsName": {"urn:ogc:def:crs:OGC:1.3:CRS84"}}, nil
	}
	layer, ok := map[string]int{"lights": 3, "beacons": 9, "buoys": 10, "signs": 15}[p.Purpose]
	if !ok {
		return "", nil, badDefinitions
	}
	fields := "objectid,globalid,navn,sted,beliggenhet,type_id,nfs_status"
	if p.Purpose == "signs" {
		fields = "objectid,globalid,sted,beliggenhet,skilt_type,skilt_tekst,skilt_status,nfs_status"
	}
	return norwayArcGIS + strconv.Itoa(layer) + "/query", url.Values{"where": {"1=1"}, "outFields": {fields}, "outSR": {"4326"}, "resultRecordCount": {"1000"}, "orderByFields": {"objectid ASC"}, "f": {"geojson"}}, nil
}
func fetchNorwegianWater(ctx context.Context, c *http.Client, p Package) ([]byte, error) {
	base, q, e := norwegianSource(p)
	if e != nil {
		return nil, e
	}
	if p.URL != base+"?"+q.Encode() {
		return nil, badDefinitions
	}
	if p.Purpose == "waterways" {
		return fetchNorwegianWaterways(ctx, c, p, base, q)
	}
	remaining := 64 << 20
	get := func(q url.Values) ([]byte, error) {
		raw, e := waterGet(ctx, c, base+"?"+q.Encode())
		remaining -= len(raw)
		if remaining < 0 {
			return nil, badDefinitions
		}
		return raw, e
	}
	idsQuery := url.Values{"where": {"1=1"}, "returnIdsOnly": {"true"}, "f": {"json"}}
	readIDs := func() ([]int64, error) {
		raw, e := get(idsQuery)
		if e != nil {
			return nil, e
		}
		var data struct {
			ObjectIDFieldName string          `json:"objectIdFieldName"`
			ObjectIDs         []int64         `json:"objectIds"`
			Error             json.RawMessage `json:"error"`
		}
		if json.Unmarshal(raw, &data) != nil || len(data.Error) > 0 || data.ObjectIDFieldName != "objectid" || len(data.ObjectIDs) == 0 || len(data.ObjectIDs) > 60000 {
			return nil, badDefinitions
		}
		sort.Slice(data.ObjectIDs, func(i, j int) bool { return data.ObjectIDs[i] < data.ObjectIDs[j] })
		for i, id := range data.ObjectIDs {
			if id <= 0 || i > 0 && id == data.ObjectIDs[i-1] {
				return nil, badDefinitions
			}
		}
		return data.ObjectIDs, nil
	}
	readCount := func() (int, error) {
		raw, e := get(url.Values{"where": {"1=1"}, "returnCountOnly": {"true"}, "f": {"json"}})
		if e != nil {
			return 0, e
		}
		var data struct {
			Count *int `json:"count"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Count == nil || *data.Count <= 0 || *data.Count > 60000 {
			return 0, badDefinitions
		}
		return *data.Count, nil
	}
	count, e := readCount()
	if e != nil {
		return nil, e
	}
	ids, e := readIDs()
	if e != nil || len(ids) != count {
		return nil, badDefinitions
	}
	result := collection{Type: "FeatureCollection"}
	for page := 0; len(result.Features) < count; page++ {
		if page >= 60 {
			return nil, badDefinitions
		}
		q.Set("resultOffset", strconv.Itoa(len(result.Features)))
		raw, e := get(q)
		if e != nil {
			return nil, e
		}
		var fc struct {
			Type     string `json:"type"`
			Features []struct {
				Type     string          `json:"type"`
				ID       json.RawMessage `json:"id"`
				Geometry struct {
					Type        string    `json:"type"`
					Coordinates []float64 `json:"coordinates"`
				} `json:"geometry"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"features"`
			Exceeded   *bool `json:"exceededTransferLimit"`
			Properties struct {
				Exceeded *bool `json:"exceededTransferLimit"`
			} `json:"properties"`
		}
		if json.Unmarshal(raw, &fc) != nil || fc.Type != "FeatureCollection" || len(fc.Features) == 0 || len(fc.Features) > 1000 || len(result.Features)+len(fc.Features) > count {
			return nil, badDefinitions
		}
		for _, feature := range fc.Features {
			var id, objectID int64
			if json.Unmarshal(feature.ID, &id) != nil || json.Unmarshal(feature.Properties["objectid"], &objectID) != nil || id != objectID || id != ids[len(result.Features)] || feature.Type != "Feature" || feature.Geometry.Type != "Point" || !norwayPoint(feature.Geometry.Coordinates) {
				return nil, badDefinitions
			}
			str := func(key string) string {
				var s string
				_ = json.Unmarshal(feature.Properties[key], &s)
				return strings.TrimSpace(s)
			}
			global := strings.ToLower(strings.Trim(str("globalid"), "{}"))
			if !norwayUUID(global) {
				return nil, badDefinitions
			}
			name := str("navn")
			if name == "" {
				name = str("skilt_tekst")
			}
			if name == "" {
				name = str("type_id")
			}
			if name == "" {
				name = str("skilt_type")
			}
			if name == "" {
				name = global
			}
			location := str("beliggenhet")
			if location == "" {
				location = str("sted")
			}
			status := str("nfs_status")
			if status != "" {
				if location != "" {
					location += " · "
				}
				location += status
			}
			properties := norwayProperties(p, global, name, location, norwayNavigationInfo)
			properties["source_object_id"] = strconv.FormatInt(id, 10)
			properties["source_status"] = status
			if kind := str("type_id"); kind != "" {
				properties["source_type"] = kind
			} else if kind = str("skilt_type"); kind != "" {
				properties["source_type"] = kind
			}
			f := waterFeature{ID: "kystverket:" + p.Purpose + ":" + global, Type: "Feature", Properties: properties}
			f.Geometry.Type = "MultiPoint"
			f.Geometry.Coordinates, _ = json.Marshal([][]float64{feature.Geometry.Coordinates})
			result.Features = append(result.Features, f)
		}
		exceeded := fc.Exceeded
		if exceeded == nil {
			exceeded = fc.Properties.Exceeded
		}
		if fc.Exceeded != nil && fc.Properties.Exceeded != nil && *fc.Exceeded != *fc.Properties.Exceeded {
			return nil, badDefinitions
		}
		if exceeded != nil && (*exceeded != (len(result.Features) < count)) {
			return nil, badDefinitions
		}
	}
	after, e := readIDs()
	if e != nil || len(after) != len(ids) {
		return nil, badDefinitions
	}
	for i := range ids {
		if ids[i] != after[i] {
			return nil, badDefinitions
		}
	}
	afterCount, e := readCount()
	if e != nil || afterCount != count {
		return nil, badDefinitions
	}
	return norwegianCanonical(ctx, result)
}
func norwayUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}
func norwayPoint(pt []float64) bool {
	return len(pt) == 2 && !math.IsNaN(pt[0]) && !math.IsNaN(pt[1]) && !math.IsInf(pt[0], 0) && !math.IsInf(pt[1], 0) && pt[0] >= -180 && pt[0] <= 180 && pt[1] >= -90 && pt[1] <= 90
}
func norwayProperties(p Package, id, name, location, info string) map[string]any {
	return map[string]any{"benaming": name, "vaarwater": location, "source": "Kystverket", "source_url": info, "source_country": p.Country, "source_kind": p.Purpose, "source_feature_id": id, "license": p.License, "source_snapshot": p.Version, "source_publisher": p.Publisher}
}
func norwegianCanonical(ctx context.Context, result collection) ([]byte, error) {
	if len(result.Features) == 0 {
		return nil, badDefinitions
	}
	sort.Slice(result.Features, func(i, j int) bool { return result.Features[i].ID < result.Features[j].ID })
	for i := 1; i < len(result.Features); i++ {
		if result.Features[i].ID == result.Features[i-1].ID {
			return nil, badDefinitions
		}
	}
	raw, e := json.Marshal(result)
	if e != nil || len(raw) > 40<<20 {
		return nil, badDefinitions
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, e = z.Write(raw); e != nil {
		return nil, e
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	if buf.Len() > 8<<20 {
		return nil, badDefinitions
	}
	return buf.Bytes(), ctx.Err()
}

type norwegianGML struct {
	XMLName  xml.Name `xml:"http://www.opengis.net/wfs/2.0 FeatureCollection"`
	Matched  string   `xml:"numberMatched,attr"`
	Returned string   `xml:"numberReturned,attr"`
	Members  []struct {
		Feature struct {
			XMLName xml.Name
			LocalID string `xml:"identifikasjon>Identifikasjon>lokalid"`
			Name    string `xml:"farlednavn"`
			Number  string `xml:"farlednummer"`
			Kind    string `xml:"farledtype"`
			Date    string `xml:"datauttaksdato"`
			Lines   []struct {
				SRS       string `xml:"srsName,attr"`
				Dimension string `xml:"srsDimension,attr"`
				Positions string `xml:"posList"`
			} `xml:"lokalisering>LineString"`
		} `xml:"HovedledOgBiled"`
	} `xml:"http://www.opengis.net/wfs/2.0 member"`
}

func fetchNorwegianWaterways(ctx context.Context, c *http.Client, p Package, base string, q url.Values) ([]byte, error) {
	remaining := 64 << 20
	get := func(q url.Values) (norwegianGML, error) {
		var fc norwegianGML
		raw, e := waterGet(ctx, c, base+"?"+q.Encode())
		if e != nil {
			return fc, e
		}
		remaining -= len(raw)
		if remaining < 0 || xml.Unmarshal(raw, &fc) != nil {
			return fc, badDefinitions
		}
		return fc, nil
	}
	hitsQuery := url.Values{}
	for k, v := range q {
		hitsQuery[k] = append([]string{}, v...)
	}
	hitsQuery.Set("resultType", "hits")
	hits, e := get(hitsQuery)
	if e != nil {
		return nil, e
	}
	count, e := strconv.Atoi(hits.Matched)
	if e != nil || count <= 0 || count > 10000 || len(hits.Members) != 0 {
		return nil, badDefinitions
	}
	fc, e := get(q)
	if e != nil {
		return nil, e
	}
	if len(fc.Members) != count {
		return nil, badDefinitions
	}
	if fc.Matched != "unknown" {
		n, e := strconv.Atoi(fc.Matched)
		if e != nil || n != count {
			return nil, badDefinitions
		}
	}
	// This official WFS reports numberReturned=0 with real members (verified
	// publisher behavior). Exact hits before/after and actual unique members,
	// plus the final published output SHA, determine completeness instead.
	if fc.Returned != "0" && fc.Returned != "unknown" && fc.Returned != "" {
		n, e := strconv.Atoi(fc.Returned)
		if e != nil || n != count {
			return nil, badDefinitions
		}
	}
	result := collection{Type: "FeatureCollection"}
	for _, member := range fc.Members {
		f := member.Feature
		if f.XMLName.Space != "http://skjema.geonorge.no/SOSI/produktspesifikasjon/Farled/20210101" || !norwayUUID(f.LocalID) || len(f.Lines) != 1 || f.Name == "" {
			return nil, badDefinitions
		}
		line := f.Lines[0]
		if line.SRS != "urn:ogc:def:crs:OGC:1.3:CRS84" || line.Dimension != "" && line.Dimension != "2" {
			return nil, badDefinitions
		}
		values := strings.Fields(line.Positions)
		if len(values) < 4 || len(values)%2 != 0 || len(values) > 1000000 {
			return nil, badDefinitions
		}
		coords := make([][]float64, 0, len(values)/2)
		for i := 0; i < len(values); i += 2 {
			x, e := strconv.ParseFloat(values[i], 64)
			if e != nil {
				return nil, badDefinitions
			}
			y, e := strconv.ParseFloat(values[i+1], 64)
			if e != nil || !norwayPoint([]float64{x, y}) {
				return nil, badDefinitions
			}
			coords = append(coords, []float64{x, y})
		}
		props := norwayProperties(p, f.LocalID, f.Name, f.Kind+" · "+f.Number, norwayWaterwayInfo)
		props["source_type"] = f.Kind
		props["source_waterway_number"] = f.Number
		props["source_data_date"] = f.Date
		feature := waterFeature{ID: "kystverket:waterways:" + f.LocalID, Type: "Feature", Properties: props}
		feature.Geometry.Type = "MultiLineString"
		feature.Geometry.Coordinates, _ = json.Marshal([][][]float64{coords})
		result.Features = append(result.Features, feature)
	}
	after, e := get(hitsQuery)
	if e != nil || after.Matched != hits.Matched || len(after.Members) != 0 {
		return nil, badDefinitions
	}
	return norwegianCanonical(ctx, result)
}
