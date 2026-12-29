package library

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// Explicit bounded provider acceptance. Uses only a temporary empty library;
// no user drive, installed maps, preferences or other material are accessed.
func TestRetainedMapLiveDownload(t *testing.T) {
	if os.Getenv("COD_MAP_RETAINED_LIVE") != "1" {
		t.Skip("live retained-map acceptance opt in")
	}
	var selected []Package
	var total int64
	for _, p := range mapPackages {
		if !p.LegacyMap && p.Country == "AND" {
			selected = append(selected, p)
			total += p.Size
		}
	}
	if len(selected) != 3 || total > 64<<20 {
		t.Fatalf("unexpected bounded test selection: %d / %d", len(selected), total)
	}
	l := open(t, fixture(t))
	defer l.Close()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Minute)
	defer stop()
	for _, p := range selected {
		t.Run(p.Purpose, func(t *testing.T) {
			started := time.Now()
			plan, err := p.extractPlan()
			if err != nil {
				t.Fatal(err)
			}
			if p.Purpose == "full" {
				pause, cancel := context.WithCancel(ctx)
				err = l.installTracked(pause, p, func(n int64) {
					if n > int64(len(plan.Head)) {
						cancel()
					}
				}, nil)
				cancel()
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected bounded pause: %v", err)
				}
			}
			if err = l.installPackage(ctx, p); err != nil {
				t.Fatal(err)
			}
			if err = l.extractStatus(p); err != nil {
				t.Fatal(err)
			}
			r, err := l.readExtractReceipt(p)
			if err != nil || !validSHA(r.ObservedSHA256) {
				t.Fatalf("verified receipt: %v", err)
			}
			head, err := l.MapBytes(p.documentID(), 0, 8)
			if err != nil || string(head) != "PMTiles\x03" {
				t.Fatalf("read installed map: %v", err)
			}
			t.Logf("PASS retained source %s: %d bytes, verified install/read, elapsed %s", p.Purpose, p.Size, time.Since(started).Round(time.Millisecond))
		})
	}
}

func TestRetainedWorldLiveDownload(t *testing.T) {
	if os.Getenv("COD_MAP_RETAINED_LIVE") != "1" {
		t.Skip("live retained-map acceptance opt in")
	}
	l := open(t, fixture(t))
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	found := false
	for _, p := range mapPackages {
		if p.LegacyMap || p.Country != "WLD" {
			continue
		}
		if found || p.Size > 64<<20 {
			t.Fatal("unexpected bounded world choice")
		}
		found = true
		started := time.Now()
		if e := l.installPackage(ctx, p); e != nil {
			t.Fatal(e)
		}
		if e := l.extractStatus(p); e != nil {
			t.Fatal(e)
		}
		plan, e := p.extractPlan()
		if e != nil {
			t.Fatal(e)
		}
		if e = extractStructure(plan.Head, p.Size, 6); e != nil {
			t.Fatal(e)
		}
		b, e := l.MapBytes(p.documentID(), 0, 8)
		if e != nil || string(b) != "PMTiles\x03" {
			t.Fatalf("world read %v", e)
		}
		t.Logf("PASS retained world: %d bytes, verified install/read, elapsed %s", p.Size, time.Since(started).Round(time.Millisecond))
	}
	if !found {
		t.Fatal("world choice missing")
	}
}
