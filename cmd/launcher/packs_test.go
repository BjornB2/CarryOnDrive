package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestOfflinePacks(t *testing.T) {
	dir := os.Getenv("PACK_TEST_ROOT")
	if dir == "" {
		t.Skip("requires downloaded packs")
	}
	p := newPacks()
	for i := range p.defs {
		if e := p.prepare(i, dir, false, func() {}); e != nil {
			t.Fatal(e)
		}
		url := p.states[i].URL
		examples := [][]string{
			{"firmware/2.7.26.54e0d8d/firmware-heltec-v3-2.7.26.54e0d8d.factory.bin", "firmware/2.7.15.567b8ea/firmware-heltec-v3-2.7.15.567b8ea.bin"},
			{"firmware/companion-v1.19.0/Heltec_v3_companion_radio_ble-v1.19.0-a292187-merged.bin", "firmware/companion-v1.18.0/Heltec_v3_companion_radio_ble-v1.18.0-81dbae5-merged.bin"},
		}
		for _, file := range append([]string{"", "LICENSE"}, examples[i]...) {
			r, e := http.Get(url + file)
			if e != nil {
				t.Fatal(e)
			}
			n, err := io.Copy(io.Discard, r.Body)
			r.Body.Close()
			if err != nil || n == 0 {
				t.Fatal(file, err)
			}
			if r.StatusCode != 200 {
				t.Fatal(file, r.StatusCode)
			}
		}
	}
}
func TestPackContents(t *testing.T) {
	p := newPacks()
	for i, expected := range []int{16, 1440} {
		total := p.defs[i].Client.Size + p.defs[i].Android.Size
		seen := map[string]bool{}
		for _, a := range p.defs[i].Files {
			if seen[a.name()] || len(a.Digest) != 71 || a.Size <= 0 {
				t.Fatal(a.name())
			}
			seen[a.name()] = true
			total += a.Size
		}
		for _, a := range p.defs[i].Web {
			total += a.Size
		}
		if len(seen) != expected || total != p.defs[i].Bytes {
			t.Fatal(i, total)
		}
	}
}

func TestOptionalCatalogContainsNoWebApps(t *testing.T) {
	p := newPacks()
	for _, f := range p.web.File {
		for _, ext := range []string{".js", ".html", ".css", ".wasm", ".tar", ".zip"} {
			if strings.HasSuffix(f.Name, ext) {
				t.Fatal(f.Name)
			}
		}
	}
	for i, d := range p.defs {
		if d.Client.Size <= 0 || len(d.Web) == 0 || d.Revision == "" {
			t.Fatal(i)
		}
		for _, a := range append([]asset{d.Client}, d.Web...) {
			if !strings.HasPrefix(a.URL, "https://") || a.Size <= 0 || len(a.Digest) != 71 {
				t.Fatal(a.Name)
			}
		}
	}
}
