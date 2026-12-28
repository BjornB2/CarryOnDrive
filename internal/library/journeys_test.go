package library

import "testing"

func TestJourneys(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	if err := l.save("Personal/existing.txt", []byte("existing")); err != nil {
		t.Fatal(err)
	}
	first, e := l.Journeys(nil)
	if e != nil {
		t.Fatal(e)
	}
	stale := first
	first.Items = []Journey{{"Hoorn", "point", [][]float64{{5, 52}}}, {"Test", "route", [][]float64{{4, 52}, {5, 52}}}}
	saved, e := l.Journeys(&first)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = l.Journeys(&stale); e == nil {
		t.Fatal("stale")
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	loaded, e := l.Journeys(nil)
	if e != nil || loaded.Revision != saved.Revision || len(loaded.Items) != 2 {
		t.Fatal(loaded, e)
	}
	loaded.Items[0].Points[0][1] = 100
	if _, e = l.Journeys(&loaded); e == nil {
		t.Fatal("invalid latitude")
	}
	loaded.Items = nil
	if _, e = l.Journeys(&loaded); e != nil {
		t.Fatal(e)
	}
}
