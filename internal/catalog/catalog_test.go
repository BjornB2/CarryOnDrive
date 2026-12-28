package catalog

import (
	"bytes"
	"os"
	"testing"
)

func TestCountry(t *testing.T) {
	b, e := os.ReadFile("example.json")
	if e != nil {
		t.Fatal(e)
	}
	c, e := Load(b)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Countries["FR"]) != 1 || Countries()["NL"] != "Europe" || Countries()["JP"] != "World" {
		t.Fatal("coverage")
	}
	plan, e := c.Resolve([]string{"map", "map-style", "map"})
	if e != nil || len(plan) != 2 || plan[0].ID != "map-style" {
		t.Fatal(plan, e)
	}
	for _, bad := range [][]byte{[]byte("{}"), bytes.ReplaceAll(b, []byte("local-fr-note"), []byte("../x")), bytes.Replace(b, []byte("local-fr-note"), []byte("local-other"), 1), bytes.Replace(b, []byte(`"needs": []`), []byte(`"needs": ["local-fr-note"]`), 1)} {
		if _, e = Load(bad); e == nil {
			t.Fatal("accepted invalid catalog")
		}
	}
}

func TestGeographicRegions(t *testing.T) {
	regions := GeographicRegions()
	for country, region := range map[string]string{"NL": "150", "BE": "150", "JP": "142", "KE": "002", "CA": "021", "PA": "013", "BR": "005", "AU": "009"} {
		if regions[country] != region {
			t.Errorf("%s: %s", country, regions[country])
		}
	}
	if len(regions) != len(Countries()) {
		t.Fatal("country list mismatch")
	}
}
