package library

import "testing"

func TestSupply(t *testing.T) {
	path := fixture(t)
	l := open(t, path)
	p := SupplyPlan{Adults: 1, Days: 3, Items: []SupplyItem{{ID: "water", Stock: 2.5}}}
	if _, e := l.Supply("save", SupplyPlan{}); e == nil {
		t.Fatal("invalid")
	}
	saved, e := l.Supply("save", p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := l.Supply("save", p); e == nil {
		t.Fatal("stale")
	}
	other := open(t, path)
	if _, e := other.Supply("load", p); e == nil {
		t.Fatal("read-only access")
	}
	other.Close()
	l.Close()
	l = open(t, path)
	defer l.Close()
	got, e := l.Supply("load", p)
	if e != nil || got.Revision != saved.Revision || got.Items[0].Stock != 2.5 {
		t.Fatal(got, e)
	}
	if _, e := l.Supply("delete", saved); e != nil {
		t.Fatal(e)
	}
	if got, e := l.Supply("load", p); e != nil || got.Revision != "" {
		t.Fatal(got, e)
	}
}
