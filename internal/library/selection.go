package library

import (
	"carryondrive/internal/catalog"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

type Selection struct {
	Locale                         string
	Countries, Languages, Profiles []string
	Manual                         map[string]bool
}
type Row struct {
	ID, Kind, Region, Version   string
	Titles                      map[string]string
	Languages, Profiles, Needs  []string
	Selected, Required, Missing bool
	Size                        int64
}
type Plan struct {
	Rows      []Row
	Regions   map[string]string
	Local     []string
	Selection Selection
	Bytes     int64
}

func (l *Library) Catalog() (catalog.Catalog, error) {
	const name = "Config/catalog"
	st, e := l.root.Lstat(name)
	if errors.Is(e, fs.ErrNotExist) {
		return catalog.Load(nil)
	}
	if e != nil || !st.IsDir() {
		return catalog.Catalog{}, fs.ErrInvalid
	}
	b, e := l.read(name + "/country.json")
	if errors.Is(e, fs.ErrNotExist) {
		return catalog.Load(nil)
	}
	if e != nil {
		return catalog.Catalog{}, e
	}
	return catalog.Load(b)
}
func overlaps(a, b []string) bool {
	for _, v := range a {
		if slices.Contains(b, v) {
			return true
		}
	}
	return false
}
func (c Selection) Plan(data catalog.Catalog) (Plan, error) {
	plan := Plan{Selection: c, Regions: catalog.Countries(), Local: []string{}}
	if c.Locale != "nl" && c.Locale != "en" {
		return plan, fs.ErrInvalid
	}
	for _, country := range c.Countries {
		if plan.Regions[country] == "" {
			return plan, fmt.Errorf("unknown country %s", country)
		}
	}
	for country := range data.Countries {
		plan.Local = append(plan.Local, country)
	}
	slices.Sort(plan.Local)
	var ids []string
	visible := map[string]bool{}
	for _, p := range data.Items {
		match := p.Region == "World"
		for _, cc := range c.Countries {
			if slices.Contains(data.Countries[cc], p.ID) || plan.Regions[cc] == p.Region {
				match = true
			}
		}
		manual, override := c.Manual[p.ID]
		if !match && !manual {
			continue
		}
		visible[p.ID] = true
		chosen := overlaps(c.Profiles, p.Profiles) || slices.Contains(c.Profiles, "Complete")
		if len(p.Languages) > 0 && !overlaps(p.Languages, c.Languages) {
			chosen = false
		}
		if override {
			chosen = manual
		}
		if chosen && p.Kind != "style" && p.Kind != "unavailable" {
			ids = append(ids, p.ID)
		}
	}
	items, e := data.Resolve(ids)
	if e != nil {
		return plan, e
	}
	selected, required := map[string]bool{}, map[string]bool{}
	for _, p := range items {
		selected[p.ID] = true
		for _, dep := range p.Needs {
			required[dep] = true
		}
	}
	for _, p := range data.Items {
		if !visible[p.ID] && !selected[p.ID] || p.Kind == "style" && !required[p.ID] {
			continue
		}
		size := int64(len(p.Text))
		plan.Rows = append(plan.Rows, Row{p.ID, p.Kind, p.Region, p.Version, p.Titles, p.Languages, p.Profiles, p.Needs, selected[p.ID], required[p.ID], p.Kind == "unavailable", size})
		if selected[p.ID] {
			plan.Bytes += size
		}
	}
	slices.SortStableFunc(plan.Rows, func(a, b Row) int {
		rank := func(s string) int { return slices.Index([]string{"Local", "Europe", "World"}, s) }
		return rank(a.Region) - rank(b.Region)
	})
	return plan, nil
}
