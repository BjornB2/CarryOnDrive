package library

import (
	"carryondrive/internal/catalog"
	"slices"
	"testing"
)

func TestSelection(t *testing.T) {
	data, e := catalog.Load(nil)
	if e != nil {
		t.Fatal(e)
	}
	c := Selection{Locale: "nl", Languages: []string{"nl"}, Countries: []string{"NL"}, Profiles: []string{"Voyager", "Maritime"}, Manual: map[string]bool{}}
	check := func(expected ...string) {
		t.Helper()
		plan, e := c.Plan(data)
		if e != nil {
			t.Fatal(e)
		}
		var actual []string
		var size int64
		for _, r := range plan.Rows {
			if r.Selected {
				actual = append(actual, r.ID)
				size += r.Size
			}
		}
		if size != plan.Bytes || !slices.Equal(actual, expected) {
			t.Fatal(actual, expected)
		}
	}
	check("eu-trip", "map", "map-style")
	c.Profiles = []string{"Maritime"}
	check("map", "map-style")
	c.Profiles = []string{"Essential"}
	check("nl-neighbourhood", "contact")
	c.Countries = []string{"BE"}
	check("be-neighbourhood", "contact")
	c.Countries = []string{"JP"}
	check("contact")
	c.Locale = "en"
	check("contact")
	c.Manual["contact"] = false
	c.Manual["map"] = true
	check("map", "map-style")
}
