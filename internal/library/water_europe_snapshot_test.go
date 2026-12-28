package library

import (
	"carryondrive/internal/transfer"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestWaterEuropeSnapshotIntegrity(t *testing.T) {
	p := europeWaterPackage("BEL", "marinas")
	p.Publisher = "EMODnet Human Activities"
	p.Version = "2026-12-27"
	raw, err := p.fetchWater(t.Context(), europeWaterClient(t, []string{europeWaterPage(1, europeWaterFeature("marina.1", "Antwerp marina", "Belgium"))}, []string{""}))
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	const golden = "11ddbf32f8d809bddb7fa27db041c7989eb4cce2f35b6b327818bdc4c0cd980d"
	if digest != golden {
		t.Fatalf("canonical water snapshot changed: %d bytes %s", len(raw), digest)
	}
	f, err := os.CreateTemp(t.TempDir(), "water.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err = transfer.CheckContext(t.Context(), f, int64(len(raw)), golden, nil); err != nil {
		t.Fatal("production integrity check rejected valid water fixture", err)
	}
	raw[len(raw)/2] ^= 1
	if _, err = f.WriteAt(raw, 0); err != nil {
		t.Fatal(err)
	}
	if err = transfer.CheckContext(t.Context(), f, int64(len(raw)), golden, nil); err == nil {
		t.Fatal("changed water snapshot passed production checksum check")
	}
}

func TestWaterEuropeCatalogueAndDutchPins(t *testing.T) {
	original := map[string]struct {
		size   int64
		digest string
	}{
		"water-drijvend": {1483963, "47fed0ca602e775c918115c6d20269d581699a92bb53b2ddc673d9c8d0d4d285"},
		"water-vast":     {1302351, "23b65516e09e0bfb118c7f5ac310b8f1a8687a63397d1dafb5c38f8bbf23b842"},
		"water-all-vnds": {1091912, "452f8bade001c87f701027ce6352eb022368e3a2ea99ad861af8167b74ed8e1d"},
		"water-brgare":   {120520, "6dded1b71f6175530bc25b5b1a24b1eb4acaac614cd153560cab056b34104838"},
		"water-lokare":   {16106, "13de352ac54671b7e00b3a98bc8630e7216c67959d0036f3afd5325aa1ec5495"},
		"water-hrbbsn":   {63206, "0fb3b80f1cabb9e9a9d83b6d95675fc89faf56b4386db8ee810a98509c29200e"},
	}
	countries, choices := map[string]bool{}, 0
	for _, p := range waterList(waterCatalog) {
		if old, ok := original[p.ID]; ok {
			if p.Country != "NLD" || p.Size != old.size || p.Digest != old.digest {
				t.Fatal("Dutch pin changed", p.ID)
			}
			delete(original, p.ID)
			continue
		}
		if !strings.HasPrefix(p.ID, "water-eu-") {
			continue
		}
		if p.Size <= 0 || p.Size > 8<<20 || len(p.Digest) != 64 || p.Digest == strings.Repeat("0", 64) || p.Version != "2026-12-27" || p.text != "" {
			t.Fatal("unreviewed water metadata", p.ID)
		}
		layer, filter, _ := p.emodnetWaterSource()
		if layer == "" || filter == "" {
			t.Fatal("unregistered European source", p.ID)
		}
		if p.Purpose == "osm-marinas" && !strings.Contains(p.License, "ODbL") {
			t.Fatal("OSM attribution lost", p.ID)
		}
		countries[p.Country] = true
		choices++
	}
	if len(original) != 0 || choices < 76 || len(countries) < 38 {
		t.Fatal("missing Dutch or reviewed European choices", len(original), choices, len(countries))
	}
	for _, country := range strings.Fields("ALB AUT BEL BIH BGR HRV CYP CZE DNK EST FIN FRA FRO DEU GRC GGY HUN ISL IRL ITA JEY LVA LTU LUX MLT MNE NLD NOR POL PRT ROU SVK SVN ESP SWE TUR UKR GBR") {
		if !countries[country] {
			t.Fatal("missing nonempty country", country)
		}
	}
}
