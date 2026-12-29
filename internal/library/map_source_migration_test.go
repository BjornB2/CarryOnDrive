package library

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPinnedMapSourceMigration(t *testing.T) {
	_, old, _, _ := extractFixture(t)
	if err := old.validate(); err != nil {
		t.Fatal(err)
	}
	stable := *old
	stable.SourceURL = "https://build.protomaps.com/20260811.pmtiles"
	stable.SourceETag = `"e4343a15fa4bf60f81112ba7784a3f73-512"`
	stable.SourceSize = 137295889397
	stable.SourceHeaderSHA256 = "0ad3d5e1b680c0101399e9ada02355c859039149265ea3d500f93ac45baeed00"
	stable.Country = "WLD"
	stable.MaxZoom = 6
	if err := stable.validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*ExtractPlan){
		func(p *ExtractPlan) { p.SourceETag = old.SourceETag },
		func(p *ExtractPlan) { p.SourceSize = old.SourceSize },
		func(p *ExtractPlan) { p.SourceHeaderSHA256 = old.SourceHeaderSHA256 },
		func(p *ExtractPlan) { p.Ranges = []span{{136944963595, 14}} },
		func(p *ExtractPlan) { p.Country = "NL" },
	} {
		bad := stable
		change(&bad)
		if bad.validate() == nil {
			t.Fatal("mixed source/world identity accepted")
		}
	}
	a := Package{ID: "map-world6", Kind: "map", ExtractID: strings.Repeat("a", 64)}
	b := a
	b.ExtractID = strings.Repeat("b", 64)
	if a.documentID() == b.documentID() || a.stage() == b.stage() {
		t.Fatal("source identities share document or partial")
	}
}

func TestMapSourceRetiredError(t *testing.T) {
	_, plan, _, _ := extractFixture(t)
	for _, code := range []int{404, 410} {
		c := &http.Client{Transport: extractTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("retired"))}, nil
		})}
		_, err := extractRange(context.Background(), c, plan, 0, 127)
		if err == nil || !strings.Contains(err.Error(), "no longer available") {
			t.Fatalf("retired source: %v", err)
		}
	}
}

func TestLegacyMapInstalledOnly(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	prior := mapPackages
	defer func() { mapPackages = prior }()
	payload := []byte("old verified map fixture")
	old := Package{ID: "map-legacy-fixture", Kind: "map", Version: "old", Size: int64(len(payload)), Digest: digestBytes(payload), LegacyMap: true}
	current := old
	current.LegacyMap = false
	current.Version = "new"
	current.Digest = strings.Repeat("d", 64)
	mapPackages = []Package{current, old}
	rows, err := l.packageStates()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.documentID() == old.documentID() {
			t.Fatal("uninstalled legacy advertised")
		}
	}
	if err = l.save(old.Path(), payload); err != nil {
		t.Fatal(err)
	}
	rows, err = l.packageStates()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.documentID() == old.documentID() {
			found = true
			if !r.Ready || !r.Archived || !r.LegacyMap {
				t.Fatal("installed legacy lost identity/state")
			}
		}
	}
	if !found {
		t.Fatal("installed legacy disappeared")
	}
	got, err := l.MapBytes(old.documentID(), 0, int64(len(payload)))
	if err != nil || string(got) != string(payload) {
		t.Fatalf("legacy read: %s %v", got, err)
	}
}

func TestStableMapCoverage127(t *testing.T) {
	countries := map[string]map[string]bool{}
	count, world := 0, 0
	for _, p := range mapPackages {
		if p.LegacyMap {
			continue
		}
		count++
		plan, err := p.extractPlan()
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if plan.SourceURL != "https://build.protomaps.com/20260811.pmtiles" || plan.SourceETag != `"e4343a15fa4bf60f81112ba7784a3f73-512"` || plan.SourceSize != 137295889397 || plan.SourceHeaderSHA256 != "0ad3d5e1b680c0101399e9ada02355c859039149265ea3d500f93ac45baeed00" {
			t.Fatalf("%s: wrong stable source", p.ID)
		}
		if p.Country == "WLD" {
			world++
			if p.ID != "map-world6" || p.Purpose != "world" || plan.MaxZoom != 6 {
				t.Fatal("wrong world choice")
			}
		} else {
			if countries[p.Country] == nil {
				countries[p.Country] = map[string]bool{}
			}
			if countries[p.Country][p.Purpose] {
				t.Fatalf("duplicate %s %s", p.Country, p.Purpose)
			}
			countries[p.Country][p.Purpose] = true
		}
		for _, old := range legacyMapPackages {
			if p.ID == old.ID && (p.documentID() == old.documentID() || p.stage() == old.stage() || p.Path() == old.Path()) {
				t.Fatalf("%s: mixed legacy storage identity", p.ID)
			}
		}
	}
	if count != 127 || world != 1 || len(countries) != 42 {
		t.Fatalf("choices=%d world=%d countries=%d", count, world, len(countries))
	}
	for cc, purposes := range countries {
		if len(purposes) != 3 || !purposes["compact"] || !purposes["standard"] || !purposes["full"] {
			t.Fatalf("%s missing detail levels: %v", cc, purposes)
		}
	}
}

func TestLegacyExtractReceiptPreserved(t *testing.T) {
	p, _, header, payload := extractFixture(t)
	l := open(t, fixture(t))
	defer l.Close()
	var requests []string
	mockExtractSource(t, header, payload, nil, &requests)
	if err := l.installPackage(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	before, err := l.read(p.receipt())
	if err != nil {
		t.Fatal(err)
	}
	old := mapPackages
	defer func() { mapPackages = old }()
	p.LegacyMap = true
	mapPackages = []Package{p}
	rows, err := l.packageStates()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.documentID() == p.documentID() {
			found = true
			if !r.Ready || !r.Archived || !r.LegacyMap {
				t.Fatal("legacy extract state lost")
			}
		}
	}
	if !found {
		t.Fatal("legacy extract lost")
	}
	after, err := l.read(p.receipt())
	if err != nil || string(before) != string(after) {
		t.Fatal("legacy receipt rewritten", err)
	}
	archived := l.archivedExtracts(nil)
	if len(archived) != 1 || !archived[0].LegacyMap || archived[0].documentID() != p.documentID() {
		t.Fatal("orphaned legacy extract not preserved")
	}
}
