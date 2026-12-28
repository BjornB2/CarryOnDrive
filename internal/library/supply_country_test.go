package library

import (
	"testing"
	"time"
)

func TestCountryWater(t *testing.T) {
	for c, want := range map[string]float64{"": 42, "NL": 42, "BE": 42, "DE": 28, "NO": 40} {
		p := SupplyPlan{Country: c, Adults: 1, Children: 1, Days: 7, Items: []SupplyItem{{ID: "water", Stock: 2}}}
		got := SupplyReportFor(p, time.Now()).Items[0]
		if got.Target != want || got.Missing != want-2 {
			t.Fatal(c, got)
		}
	}
}
