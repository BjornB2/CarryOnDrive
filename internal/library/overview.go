package library

import (
	"carryondrive/internal/catalog"
	"encoding/json"
	"errors"
	"golang.org/x/text/language"
	"io/fs"
	"regexp"
	"strings"
)

// A recommendation refers to a series, never to a download URL.
type Series struct {
	Name, Category, Title, Language string
	Installed                       bool
}
type ModuleOverview struct {
	ID                            string
	Installed, Updates, Available int
	Series                        map[string]Series
	Coverage                      map[string][]string
	InvalidCoverage               bool
}

var seriesName = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,159}$")

func (l *Library) coverage() (map[string][]string, bool) {
	base := map[string][]string{"NL": {"maps_en_netherlands"}, "BE": {"maps_en_belgium"}, "150": {"maps_en_europe", "wikivoyage_en_europe"},
		"142": {"maps_en_asia"}, "002": {"maps_en_africa"}, "009": {"maps_en_australia-oceania"},
		"021": {"maps_en_north-america"}, "013": {"maps_en_central-america"}, "005": {"maps_en_south-america"}}
	const path = "Config/kiwix-countries.json"
	if l.safe(path, false) != nil {
		return base, false
	}
	data, err := l.read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return base, true
	}
	var extra map[string][]string
	if err != nil || json.Unmarshal(data, &extra) != nil || extra == nil {
		return base, false
	}
	known := catalog.Countries()
	for code, names := range extra {
		if known[code] == "" || len(names) == 0 {
			return base, false
		}
		for _, name := range names {
			if !seriesName.MatchString(name) {
				return base, false
			}
		}
	}
	for code, names := range extra {
		base[code] = append(base[code], names...)
	}
	return base, true
}

func (w *Kiwix) Overview() ModuleOverview {
	state := w.LibraryState()
	coverage, ok := w.l.coverage()
	out := ModuleOverview{ID: "kiwix", Installed: len(state.Installed), Updates: len(state.Updates), Available: len(state.Books), Series: map[string]Series{}, Coverage: coverage, InvalidCoverage: !ok}
	wanted := map[string]bool{}
	for _, names := range coverage {
		for _, name := range names {
			wanted[name] = true
		}
	}
	local := map[string]bool{}
	for _, b := range state.Installed {
		local[b.Name] = true
	}
	for _, b := range state.Books {
		if b.Format != "" && b.Country != "" && !strings.Contains(b.Name, ":") {
			for _, code := range strings.Fields(b.Country) {
				// Map regions retain their three-letter/subregion key for the viewer,
				// but country preferences use the canonical two-letter ISO code.
				if b.Format == "PMTILES" {
					base := strings.SplitN(code, "-", 2)[0]
					if region, err := language.ParseRegion(base); err == nil && region.IsCountry() {
						code = region.String()
					}
				}
				coverage[code] = append(coverage[code], b.Name)
			}
			wanted[b.Name] = true
		}
		if wanted[b.Name] || (b.Category == "wikipedia" && strings.HasSuffix(b.Name, "_all")) {
			out.Series[b.Name] = Series{b.Name, b.Category, b.Title, b.Language, local[b.Name]}
		}
	}
	return out
}
