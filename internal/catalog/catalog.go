// Package catalog handles descriptive metadata. Documents remain inert text.
package catalog

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
)

//go:embed schema.json
var definition []byte

//go:embed starter.json
var starter []byte
var validator = func() *jsonschema.Schema {
	var doc any
	if err := json.Unmarshal(definition, &doc); err != nil {
		panic(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	const uri = "urn:portable-library:catalog:1"
	if err := c.AddResource(uri, doc); err != nil {
		panic(err)
	}
	return c.MustCompile(uri)
}()

type Item struct {
	ID, Kind, Version, Region, Publisher, License, Revised, Audience, Subject, Text string
	Titles                                                                          map[string]string
	Languages, Profiles, Needs                                                      []string
}
type Catalog struct {
	Items     []Item
	Countries map[string][]string
}

func (c Catalog) Find(id string) (Item, bool) {
	for _, item := range c.Items {
		if id == item.ID {
			return item, true
		}
	}
	return Item{}, false
}
func (p Item) Hash() string { return fmt.Sprintf("%x", sha256.Sum256([]byte(p.Text))) }

func Countries() map[string]string {
	result := map[string]string{}
	europe := language.MustParseRegion("150")
	for _, r := range language.Supported.Regions() {
		if r.IsCountry() && len(r.String()) == 2 {
			result[r.String()] = "World"
			if europe.Contains(r) {
				result[r.String()] = "Europe"
			}
		}
	}
	return result
}
func Load(extra []byte) (Catalog, error) {
	var c Catalog
	for i, b := range [][]byte{starter, extra} {
		if i == 1 && b == nil {
			break
		}
		var raw any
		if e := json.Unmarshal(b, &raw); e != nil {
			if s, ok := e.(*json.SyntaxError); ok {
				return c, fmt.Errorf("line %d: %w", bytes.Count(b[:s.Offset], []byte("\n"))+1, e)
			}
			return c, e
		}
		if e := validator.Validate(raw); e != nil {
			return c, e
		}
		var part Catalog
		if e := json.Unmarshal(b, &part); e != nil {
			return c, e
		}
		if i == 0 {
			c = part
			continue
		}
		for _, item := range part.Items {
			if !strings.HasPrefix(item.ID, "local-") || item.Kind != "text" {
				return c, fmt.Errorf("expected local text: %s", item.ID)
			}
		}
		c.Items = append(c.Items, part.Items...)
		for country, ids := range part.Countries {
			c.Countries[country] = append(c.Countries[country], ids...)
		}
	}
	known := Countries()
	ids := map[string]bool{}
	for _, p := range c.Items {
		if ids[p.ID] {
			return c, fmt.Errorf("duplicate id %s", p.ID)
		}
		ids[p.ID] = true
		if (p.Kind == "unavailable") != (p.Text == "") {
			return c, fmt.Errorf("missing or unexpected content for %s", p.ID)
		}
	}
	for country, items := range c.Countries {
		if known[country] == "" {
			return c, fmt.Errorf("unknown country %s", country)
		}
		seen := map[string]bool{}
		for _, id := range items {
			if !ids[id] || seen[id] {
				return c, fmt.Errorf("invalid reference %s/%s", country, id)
			}
			seen[id] = true
		}
	}
	_, e := c.ResolveAll()
	return c, e
}
func (c Catalog) ResolveAll() ([]Item, error) {
	var ids []string
	for _, p := range c.Items {
		ids = append(ids, p.ID)
	}
	return c.Resolve(ids)
}

// Resolve places dependencies before their consumers and emits each ID once.
func (c Catalog) Resolve(ids []string) ([]Item, error) {
	var out []Item
	marks := map[string]byte{}
	var visit func(string) error
	visit = func(id string) error {
		if marks[id] == 2 {
			return nil
		}
		if marks[id] == 1 {
			return fmt.Errorf("cycle at %s", id)
		}
		p, ok := c.Find(id)
		if !ok {
			return fmt.Errorf("unknown item %s", id)
		}
		marks[id] = 1
		for _, dep := range p.Needs {
			if e := visit(dep); e != nil {
				return e
			}
		}
		marks[id] = 2
		out = append(out, p)
		return nil
	}
	for _, id := range ids {
		if e := visit(id); e != nil {
			return nil, e
		}
	}
	return out, nil
}

// GeographicRegions uses UN M49 codes independently of the example package schema.
func GeographicRegions() map[string]string {
	result := map[string]string{}
	for _, code := range []string{"150", "142", "002", "009", "021", "013", "005", "029"} {
		region := language.MustParseRegion(code)
		for _, country := range language.Supported.Regions() {
			if country.IsCountry() && len(country.String()) == 2 {
				if region.Contains(country) {
					result[country.String()] = code
				} else if result[country.String()] == "" {
					result[country.String()] = "001"
				}
			}
		}
	}
	return result
}
