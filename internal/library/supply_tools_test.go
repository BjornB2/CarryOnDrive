package library

import (
	"errors"
	"io/fs"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestSupplyReportFor(t *testing.T) {
	now := time.Date(2026, 3, 15, 0, 1, 0, 0, time.FixedZone("local", 3600))
	p := SupplyPlan{Adults: 2, Children: 1, Pets: 2, Days: 3, Items: []SupplyItem{
		{ID: "water", Goal: 1, Stock: 4.15, Date: "2026-03-15"},
		{ID: "food", Goal: 2, Stock: 20, Date: "2026-03-14"},
		{ID: "warm", Goal: 1, Stock: 4, Date: "2026-04-14"},
		{ID: "brush", Goal: 2, Date: "2026-04-15"},
		{ID: "custom", Goal: 3, Stock: 1},
		{ID: "pet", Goal: 2, Stock: 1.75},
	}}
	got := SupplyReportFor(p, now)
	if len(got.Items) != 6 {
		t.Fatal(got)
	}
	for j, target := range []float64{27, 18, 3, 6, 3, 12} {
		line := got.Items[j]
		if line.Target != target || line.Missing != []float64{22.85, 18, 0, 6, 2, 10.25}[j] || line.Expired != (j == 1) || line.Expiring != (j == 0 || j == 2) || line.SupplyItem != p.Items[j] {
			t.Fatal(line)
		}
	}
	p.Pets = 0
	if len(SupplyReportFor(p, now).Items) != 5 {
		t.Fatal("hidden pet line")
	}
}

func TestSupplyStockUpdate(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	p, err := l.Supply("save", SupplyPlan{Adults: 2, Days: 3, Items: []SupplyItem{{ID: "water", Goal: 1, Stock: 2, Date: "2027-01-01"}, {ID: "extra", Name: "Beker", Stock: 3, Goal: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id    string
		stock float64
	}{{"water", -1}, {"water", 1.001}, {"water", 1000000}, {"water", math.NaN()}, {"extra", 1.5}, {"unknown", 2}} {
		if _, err := l.UpdateSupplyStock(p.Revision, c.id, c.stock); err == nil {
			t.Fatal(c)
		}
	}
	saved, err := l.UpdateSupplyStock(p.Revision, "water", 3.14)
	if err != nil || saved.Revision == p.Revision {
		t.Fatal(saved, err)
	}
	if _, err := l.UpdateSupplyStock(p.Revision, "water", 1); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	p.Items[0].Stock = 3.14
	p.Revision = saved.Revision
	got, err := l.Supply("load", SupplyPlan{})
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatal(got, err)
	}
}
