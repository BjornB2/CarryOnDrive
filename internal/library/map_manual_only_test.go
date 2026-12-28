package library

import (
	"carryondrive/internal/wiki"
	"encoding/json"
	"encoding/xml"
	"testing"
)

func TestMapManualOnlyAPIMetadata(t *testing.T) {
	for _, tc := range []struct {
		name string
		flag string
		want bool
	}{
		{"manual regional choice", `,"ManualOnly":true`, true},
		{"existing definition defaults to automatic", "", false},
		{"explicit automatic choice", `,"ManualOnly":false`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Parse definition metadata, convert it to the API book and serialize
			// that book without creating a library or installing any map payload.
			raw := `{"ID":"map-eu-extra-test15","Kind":"map","Country":"FRA-EXTRA-N","Purpose":"full","Version":"20260320","Language":"mul","NL":"Extra streek","EN":"Additional region","Size":1024` + tc.flag + `}`
			var p Package
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatal(err)
			}
			book := (PackageState{Package: p}).entry("en")
			if p.ManualOnly != tc.want || book.ManualOnly != tc.want || book.Format != "PMTILES" || book.Country != p.Country || book.Name != p.ID || book.Purpose != "full" {
				t.Fatalf("definition/API mismatch: %#v -> %#v", p, book)
			}
			data, err := json.Marshal(book)
			if err != nil {
				t.Fatal(err)
			}
			var api map[string]json.RawMessage
			if err = json.Unmarshal(data, &api); err != nil {
				t.Fatal(err)
			}
			flag, present := api["ManualOnly"]
			if present != tc.want || tc.want && string(flag) != "true" {
				t.Fatalf("unexpected API flag: %s", data)
			}
			var decoded wiki.Book
			if err = json.Unmarshal(data, &decoded); err != nil || decoded.ManualOnly != tc.want {
				t.Fatalf("API round trip: %#v, %v", decoded, err)
			}
		})
	}
}

func TestMapManualOnlyNotImportedFromKiwixXML(t *testing.T) {
	// This local curation flag must not be enabled by an OPDS/XML field.
	var book wiki.Book
	if err := xml.Unmarshal([]byte(`<entry><id>example</id><ManualOnly>true</ManualOnly></entry>`), &book); err != nil {
		t.Fatal(err)
	}
	if book.ManualOnly {
		t.Fatal("local-only map metadata was imported from XML")
	}
}
