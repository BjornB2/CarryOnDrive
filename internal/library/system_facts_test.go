package library

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

func TestSystemFactsClock(t *testing.T) {
	instant := time.Date(2026, time.December, 25, 0, 45, 0, 0, time.FixedZone("private", 3600))
	if got := clockFact(instant, true); got != "Volgens de lokale klok is het vrijdag 25 december 2026 om 00:45 (UTC+01:00)." {
		t.Fatal(got)
	}
	if got := clockFact(instant.In(time.FixedZone("private", -3*3600-1800)), false); got != "According to the local clock, it is Thursday 24 December 2026 at 20:15 (UTC-03:30)." {
		t.Fatal(got)
	}
}
func TestSystemFactsStorage(t *testing.T) {
	s := Status{Path: "/private/location", ID: "private-id", Total: 1e12, Free: 635420000000}
	if got := storageFact(s, true); got != "Op de CarryOnDrive-schijf is 635,42 GB vrij van 1.000,00 GB. Er is 364,58 GB in gebruik." {
		t.Fatal(got)
	}
	if got := storageFact(s, false); got != "The CarryOnDrive disk has 635.42 GB free out of 1,000.00 GB. 364.58 GB is in use." {
		t.Fatal(got)
	}
	for _, s := range []Status{{Detached: true, Total: 1e9}, {Total: -1}, {Total: 1, Free: -1}, {Total: 1, Free: 2}} {
		if got := storageFact(s, false); !strings.Contains(got, "unavailable") {
			t.Fatal(got)
		}
	}
	s.Free = 0
	if got := storageFact(s, true); !strings.Contains(got, " 0,00 GB vrij") {
		t.Fatal(got)
	}
	s.Free = 1
	if got := storageFact(s, false); !strings.Contains(got, "< 0.01 GB free") {
		t.Fatal(got)
	}
}
func TestSystemFactsComputer(t *testing.T) {
	if got := computerFact("darwin", "arm64", 24<<30, true); got != "Deze computer gebruikt macOS (arm64) en heeft 24 GiB RAM." {
		t.Fatal(got)
	}
	if got := computerFact("windows", "amd64", 0, false); !strings.Contains(got, "Windows (amd64)") || !strings.Contains(got, "unknown") {
		t.Fatal(got)
	}
	if got := computerFact("linux", "amd64", 15<<30|1<<29, true); !strings.Contains(got, "15,5 GiB RAM") {
		t.Fatal(got)
	}
}
func TestSystemFactsReadOnly(t *testing.T) {
	l := &Library{state: Status{Path: t.TempDir(), ID: "private-id", Mode: "read"}}
	for _, kind := range []string{"clock", "storage", "system"} {
		for _, lang := range []string{"nl", "en"} {
			got, e := l.SystemFacts(kind, lang)
			if e != nil || got == "" || strings.Contains(got, l.state.Path) || strings.Contains(got, l.state.ID) {
				t.Fatal(got, e)
			}
		}
	}
	for _, args := range [][2]string{{"storage /", "en"}, {"delete", "nl"}, {"clock", "??"}} {
		if got, e := l.SystemFacts(args[0], args[1]); got != "" || !errors.Is(e, fs.ErrInvalid) {
			t.Fatal(got, e)
		}
	}
}
