package library

import (
	"carryondrive/internal/wiki"
	"context"
	"testing"
	"time"
)

func TestCentralVersions(t *testing.T) {
	if !versionAfter("2.10.1", "2.9.9") || versionAfter("2025-01", "2025-03") {
		t.Fatal("order")
	}
	l := open(t, fixture(t))
	defer l.Close()
	a := Package{ID: "test", Version: "1.9", Kind: "software", Series: "app", Platform: "mac", URL: "https://example.org/a", Digest: "old", Size: 100}
	b := a
	b.Version = "1.10"
	b.URL += "b"
	b.Digest = "new"
	c := b
	c.Platform = "win"
	c.Version = "3"
	u := l.packageUpdates([]PackageState{{Package: a, Ready: true}, {Package: b}, {Package: c}}, 9999999)
	if len(u) != 1 || u[0].New.Date != "1.10" {
		t.Fatal(u)
	}
}

func TestRetainNewest(t *testing.T) {
	a, b := editions()
	if len(retired([]wiki.Book{a, b}, "1")) != 0 {
		t.Fatal("keep one")
	}
	if rows := retired([]wiki.Book{a, b}, "0"); len(rows) != 1 || rows[0].ID != a.ID {
		t.Fatal(rows)
	}
}
func TestDailyCheck(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	w := NewKiwix(l)
	w.Schedule()
	now := time.Now()
	if w.state.Policy.Due(now, now.Add(24*time.Hour-time.Second)) || !w.state.Policy.Due(now, now.Add(24*time.Hour)) {
		t.Fatal("24h")
	}
	w.state.Log.Attempt = now.UTC().Format(time.RFC3339Nano)
	w.saveLog()
	w.Close()
	w = NewKiwix(l)
	defer w.Close()
	w.Schedule()
	if w.state.Log.Attempt == "" || w.checkUpdates(context.Background(), true) != nil || w.state.Log.Success != "" {
		t.Fatal("duplicate startup")
	}
	w.state.Checking = true
	if w.Refresh(context.Background()) == nil {
		t.Fatal("duplicate manual check")
	}
}

func TestAutoLimits(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	old, next := seedOld(t, l)
	w := NewKiwix(l)
	defer w.Close()
	w.Schedule()
	w.state.Books = []wiki.Book{next}
	w.state.Policy.Modes[0] = "auto"
	w.state.Policy.LimitGB = 1
	w.state.Log.Day = time.Now().UTC().Format("2006-01-02")
	w.state.Log.Used = 1e9
	w.state.Queue = []wiki.Book{old}
	list := w.updates()
	if len(list) != 1 {
		t.Fatal(list)
	}
	run := func() { w.autoQueue(list, time.Now().UTC()) }
	run()
	if len(w.state.Queue) != 1 {
		t.Fatal("daily limit")
	}
	w.state.Log.Used = 0
	w.state.Policy.Metered = true
	run()
	if len(w.state.Queue) != 1 {
		t.Fatal("metered")
	}
	w.state.Policy.Metered = false
	w.state.Policy.ReserveGB = 1000000
	run()
	if len(w.state.Queue) != 1 {
		t.Fatal("reserve")
	}
	w.state.Policy.ReserveGB = 0
	run()
	if len(w.state.Queue) != 2 || w.state.Log.Used != next.Size {
		t.Fatal("automatic queue", w.state.Log.Used)
	}
}

func TestCleanupProtection(t *testing.T) {
	for _, format := range []string{"PDF", "PMTILES", "DMG", ""} {
		a, b := editions()
		a.Format = format
		b.Format = format
		if format == "DMG" {
			a.SoftwareSeries = "app"
			b.SoftwareSeries = "app"
		}
		books := []wiki.Book{a, b}
		if len(retired(books, "0")) != 1 {
			t.Fatal(format)
		}
		for _, keep := range []string{"", "1", "2", "-1", "bad"} {
			if len(retired(books, keep)) != 0 {
				t.Fatal(format, keep)
			}
		}
		books[0].Preferred = true
		if len(retired(books, "0")) != 0 {
			t.Fatal("active proposed", format)
		}
		books[0].Preferred = false
		books[1].Broken = true
		if len(retired(books, "0")) != 0 {
			t.Fatal("last intact version proposed", format)
		}
	}
}
