package library

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Metadata only. Legacy checksums keep existing offline installations readable.
//
//go:embed water.json
var waterCatalog []byte

//go:embed water-legacy.json
var legacyCatalog []byte

func waterList(raw []byte) []Package {
	var rows []Package
	if err := json.Unmarshal(raw, &rows); err != nil {
		panic(err)
	}
	return rows
}

var waterPackages = func() []Package {
	rows := waterList(waterCatalog)
	rows = append(rows, registryFinnishPackages()...)
	rows = append(rows, registryNorwegianPackages()...)
	rows = append(rows, registryBritishPackages()...)
	rows = append(rows, registryBelgianPackages()...)
	rows = append(rows, registryGermanPackages()...)
	return rows
}()
var oldWater = waterList(legacyCatalog)

func (l *Library) waterOnDrive(rows []Package) []Package {
	for i, p := range rows {
		if p.Kind != "water" {
			continue
		}
		for _, old := range oldWater {
			if p.Path() != old.Path() || p.Digest == old.Digest {
				continue
			}
			if st, e := l.root.Lstat(p.Path()); e == nil && st.Size() == old.Size {
				rows[i] = old // statusCheck verifies the selected digest before use.
			}
		}
	}
	return rows
}

type waterFeature struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Geometry struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
	Properties map[string]any `json:"properties"`
}
type collection struct {
	Type     string                       `json:"type"`
	Features []waterFeature               `json:"features"`
	Links    []struct{ Rel, Href string } `json:"links,omitempty"`
}

func waterGet(ctx context.Context, c *http.Client, link string) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", link, nil)
	if e != nil {
		return nil, e
	}
	resp, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("water: HTTP %d", resp.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 24<<20+1))
	if e != nil || len(raw) > 24<<20 {
		return nil, badDefinitions
	}
	return raw, nil
}
func (p Package) fetchWater(ctx context.Context, c *http.Client) ([]byte, error) {
	origin, err := url.Parse(p.URL)
	if err != nil || origin.Scheme != "https" {
		return nil, badDefinitions
	}
	switch {
	case strings.HasPrefix(p.ID, "water-de-bkg-"):
		return fetchGermanWater(ctx, c, p)
	case strings.HasPrefix(p.Purpose, "fin-"):
		return fetchFinnishWater(ctx, c, p)
	case p.Country == "NOR" && strings.HasPrefix(p.ID, "water-no-"):
		return fetchNorwegianWater(ctx, c, p)
	case p.Country == "GBR" && strings.HasPrefix(p.ID, "water-england-"):
		return fetchBritishWater(ctx, c, p)
	case p.Country == "BEL" && strings.HasPrefix(p.ID, "water-flanders-"):
		return fetchBelgianWater(ctx, c, p)
	}
	if origin.Host == "ows.emodnet-humanactivities.eu" || p.Purpose == "main-ports" || p.Purpose == "marinas" || p.Purpose == "osm-marinas" {
		return p.fetchEMODnetWater(ctx, c, origin)
	}
	result := collection{Type: "FeatureCollection"}
	remaining := 64 << 20
	link := p.URL
	for page := 0; link != ""; page++ {
		u, e := url.Parse(link)
		if page >= 60 || e != nil || u.Scheme != "https" || u.Host != origin.Host || u.Path != origin.Path || u.User != nil {
			return nil, badDefinitions
		}
		data, e := waterGet(ctx, c, link)
		if e != nil {
			return nil, e
		}
		remaining -= len(data)
		if remaining < 0 {
			return nil, badDefinitions
		}
		if origin.Host == "www.vaarweginformatie.nl" {
			result.Features, e = risRows(data, p.Purpose)
			if e != nil {
				return nil, e
			}
			break
		}
		var fc collection
		if json.Unmarshal(data, &fc) != nil || fc.Type != "FeatureCollection" {
			return nil, badDefinitions
		}
		result.Features = append(result.Features, fc.Features...)
		link = ""
		if origin.Host == "service.pdok.nl" {
			if len(fc.Features) == 1000 {
				link = p.URL + "&startIndex=" + strconv.Itoa(len(result.Features))
			}
		} else {
			for _, l := range fc.Links {
				if l.Rel == "next" {
					link = l.Href
				}
			}
		}
	}
	rows := result.Features
	if len(rows) == 0 {
		return nil, badDefinitions
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	for i, f := range rows {
		if f.Type != "Feature" || f.ID == "" || i > 0 && rows[i-1].ID == f.ID || f.Properties == nil {
			return nil, badDefinitions
		}
		var groups [][][]float64
		g := f.Geometry
		if p.Purpose == "all-vnds" {
			if g.Type != "MultiLineString" || json.Unmarshal(g.Coordinates, &groups) != nil || len(groups) == 0 {
				return nil, badDefinitions
			}
		} else {
			var coords [][]float64
			if g.Type != "MultiPoint" || json.Unmarshal(g.Coordinates, &coords) != nil {
				return nil, badDefinitions
			}
			groups = [][][]float64{coords}
		}
		for _, line := range groups {
			if len(line) == 0 || g.Type == "MultiLineString" && len(line) < 2 {
				return nil, badDefinitions
			}
			for _, pt := range line {
				if len(pt) < 2 || pt[0] < -180 || pt[0] > 180 || pt[1] < -90 || pt[1] > 90 {
					return nil, badDefinitions
				}
			}
		}
	}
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

// Only these three public, point-based EMODnet collections are supported.
// Source-country spellings are publisher values, not user-supplied expressions.
var emodnetWaterCountries = map[string][2]string{
	"ALB": {"Albania", "AL"}, "AUT": {"Austria", "AT"},
	"BEL": {"Belgium", "BE"}, "BIH": {"Bosnia Herzegovina", "BA"},
	"BGR": {"Bulgaria", "BG"}, "HRV": {"Croatia", "HR"},
	"CYP": {"Cyprus", "CY"}, "CZE": {"Czech Republic", "CZ"},
	"DNK": {"Denmark", "DK"}, "EST": {"Estonia", "EE"},
	"FIN": {"Finland", "FI"}, "FRA": {"France", "FR"},
	"FRO": {"Faroe Islands", "FO"}, "DEU": {"Germany", "DE"},
	"GRC": {"Greece", "GR"}, "GGY": {"Guernsey", "GG"},
	"HUN": {"Hungary", "HU"}, "ISL": {"Iceland", "IS"},
	"IRL": {"Ireland", "IE"}, "ITA": {"Italy", "IT"},
	"JEY": {"Jersey", "JE"}, "LVA": {"Latvia", "LV"},
	"LTU": {"Lithuania", "LT"}, "LUX": {"Luxembourg", "LU"},
	"MLT": {"Malta", "MT"}, "MNE": {"Montenegro", "ME"},
	"NLD": {"Netherlands", "NL"}, "NOR": {"Norway", "NO"},
	"POL": {"Poland", "PL"}, "PRT": {"Portugal", "PT"},
	"ROU": {"Romania", "RO"}, "SVK": {"Slovakia", "SK"},
	"SVN": {"Slovenia", "SI"}, "ESP": {"Spain", "ES"},
	"SWE": {"Sweden", "SE"}, "TUR": {"Turkey", "TR"},
	"UKR": {"Ukraine", "UA"}, "GBR": {"United Kingdom", "UK"},
}

func (p Package) emodnetWaterSource() (layer, filter string, countries []string) {
	name, ok := emodnetWaterCountries[p.Country]
	if !ok || p.Kind != "water" {
		return "", "", nil
	}
	countries = []string{name[0]}
	switch p.Purpose {
	case "main-ports":
		layer, countries = "portlocations", []string{name[1]}
		if p.Country == "GBR" {
			countries = []string{"UK", "GB"}
		}
	case "marinas":
		layer = "emodnetmarinas"
	case "osm-marinas":
		layer = "osmmarinas"
		if p.Country == "DNK" {
			countries = []string{"Denmak"}
		}
	default:
		return "", "", nil
	}
	for i, country := range countries {
		if i > 0 {
			filter += " OR "
		}
		filter += "country = '" + country + "'"
	}
	return layer, filter, countries
}

func (p Package) fetchEMODnetWater(ctx context.Context, c *http.Client, origin *url.URL) ([]byte, error) {
	layer, filter, countries := p.emodnetWaterSource()
	if layer == "" || origin.Scheme != "https" || origin.Host != "ows.emodnet-humanactivities.eu" ||
		origin.Path != "/wfs" || origin.User != nil || origin.Fragment != "" {
		return nil, badDefinitions
	}
	q, err := url.ParseQuery(origin.RawQuery)
	if err != nil {
		return nil, badDefinitions
	}
	want := url.Values{"service": {"WFS"}, "version": {"2.0.0"}, "request": {"GetFeature"},
		"typeNames": {"emodnet:" + layer}, "outputFormat": {"application/json"}, "srsName": {"CRS:84"},
		"count": {"1000"}, "CQL_FILTER": {filter}}
	if q.Encode() != want.Encode() {
		return nil, badDefinitions
	}
	result := collection{Type: "FeatureCollection"}
	remaining, matched := 64<<20, -1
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
			Type     string `json:"type"`
			Features []struct {
				Type     string          `json:"type"`
				ID       json.RawMessage `json:"id"`
				Geometry struct {
					Type        string          `json:"type"`
					Coordinates json.RawMessage `json:"coordinates"`
				} `json:"geometry"`
				Properties map[string]any `json:"properties"`
			} `json:"features"`
			NumberMatched  *int `json:"numberMatched"`
			TotalFeatures  *int `json:"totalFeatures"`
			NumberReturned *int `json:"numberReturned"`
		}
		if json.Unmarshal(raw, &fc) != nil || fc.Type != "FeatureCollection" {
			return nil, badDefinitions
		}
		total := fc.NumberMatched
		if total == nil {
			total = fc.TotalFeatures
		}
		if total == nil || *total <= 0 || *total > 60000 || matched >= 0 && matched != *total ||
			len(fc.Features) == 0 || len(fc.Features) > 1000 ||
			fc.NumberReturned != nil && *fc.NumberReturned != len(fc.Features) {
			return nil, badDefinitions
		}
		matched = *total
		for _, f := range fc.Features {
			country, ok := f.Properties["country"].(string)
			if !ok {
				return nil, badDefinitions
			}
			allowed := false
			for _, expected := range countries {
				if country == expected {
					allowed = true
				}
			}
			if !allowed || f.Type != "Feature" || f.Geometry.Type != "Point" {
				return nil, badDefinitions
			}
			var coords []float64
			if json.Unmarshal(f.Geometry.Coordinates, &coords) != nil || len(coords) != 2 ||
				coords[0] < -180 || coords[0] > 180 || coords[1] < -90 || coords[1] > 90 {
				return nil, badDefinitions
			}
			var sourceID string
			if json.Unmarshal(f.ID, &sourceID) != nil || sourceID == "" {
				return nil, badDefinitions
			}
			name, _ := f.Properties["name"].(string)
			if layer == "portlocations" {
				name, _ = f.Properties["port"].(string)
			}
			if strings.TrimSpace(name) == "" {
				name = sourceID
			}
			properties := map[string]any{"benaming": name, "vaarwater": "", "source": "EMODnet Human Activities",
				"source_url": "https://emodnet.ec.europa.eu/en/human-activities", "source_country": p.Country,
				"source_kind": p.Purpose, "source_feature_id": sourceID, "license": p.License,
				"source_snapshot": p.Version, "source_publisher": p.Publisher}
			if publisher, ok := f.Properties["source"].(string); ok && publisher != "" {
				properties["source_publisher"] = publisher
			}
			if p.Purpose == "osm-marinas" {
				osmID, ok := f.Properties["osm_id"].(string)
				if !ok || osmID == "" {
					return nil, badDefinitions
				}
				properties["osm_id"] = osmID
				properties["source"] = "OpenStreetMap contributors · EMODnet"
			}
			feat := waterFeature{ID: layer + ":" + sourceID, Type: "Feature", Properties: properties}
			feat.Geometry.Type = "MultiPoint"
			feat.Geometry.Coordinates, _ = json.Marshal([][]float64{coords})
			result.Features = append(result.Features, feat)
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

// Read only shared strings and the first worksheet. Never extract files.
func risRows(raw []byte, kind string) ([]waterFeature, error) {
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, e
	}
	var ss []string
	var rows []waterFeature
	for _, part := range []string{"xl/sharedStrings.xml", "xl/worksheets/sheet1.xml"} {
		f, e := z.Open(part)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		d := xml.NewDecoder(io.LimitReader(f, 100<<20))
		for {
			t, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, e
			}
			tag, ok := t.(xml.StartElement)
			if !ok {
				continue
			}
			switch tag.Name.Local {
			case "si":
				var s struct {
					Text string   `xml:"t"`
					Runs []string `xml:"r>t"`
				}
				if e = d.DecodeElement(&s, &tag); e != nil {
					return nil, e
				}
				ss = append(ss, s.Text+strings.Join(s.Runs, ""))
			case "row":
				var r struct {
					Cells []struct {
						Ref   string `xml:"r,attr"`
						Kind  string `xml:"t,attr"`
						Value string `xml:"v"`
					} `xml:"c"`
				}
				if e = d.DecodeElement(&r, &tag); e != nil {
					return nil, e
				}
				m := map[string]string{}
				for _, c := range r.Cells {
					v := c.Value
					if v == "" {
						continue
					}
					if c.Kind == "s" {
						i, e := strconv.Atoi(v)
						if e != nil || i < 0 || i >= len(ss) {
							return nil, badDefinitions
						}
						v = ss[i]
					}
					m[strings.TrimRight(c.Ref, "0123456789")] = v
				}
				if m["G"] != kind {
					continue
				}
				x, ex := strconv.ParseFloat(m["R"], 64)
				y, ey := strconv.ParseFloat(m["Q"], 64)
				if ex != nil || ey != nil || x <= 3 || x >= 8 || y <= 50 || y >= 54 {
					return nil, badDefinitions
				}
				name := m["I"]
				if name == "" {
					name = m["H"]
				}
				if name == "" {
					name = m["F"]
				}
				place := m["L"]
				if place == "" {
					place = m["K"]
				}
				desc := m["J"]
				if place != "" {
					if desc != "" {
						desc += " · "
					}
					desc += place
				}
				feat := waterFeature{ID: m["F"], Type: "Feature", Properties: map[string]any{"benaming": name, "vaarwater": desc}}
				feat.Geometry.Type = "MultiPoint"
				feat.Geometry.Coordinates, _ = json.Marshal([][]float64{{x, y}})
				rows = append(rows, feat)
			}
		}
	}
	return rows, nil
}
