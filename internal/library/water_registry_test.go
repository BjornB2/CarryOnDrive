package library

import (
	"errors"
	"net/http"
	"testing"
)

// Exercise the real installer dispatch, not just individual source adapters.
func TestNationalWaterRegistryDispatch(t *testing.T) {
	groups := [][]Package{registryFinnishPackages(), registryNorwegianPackages(), registryBritishPackages(), registryBelgianPackages(), registryGermanPackages()}
	expected := []int{10, 5, 4, 3, 2}
	for i, rows := range groups {
		if len(rows) != expected[i] {
			t.Fatalf("national registry %d: got %d choices, want %d", i, len(rows), expected[i])
		}
	}
	stop := errors.New("fixture transport stop")
	registered := map[string]Package{}
	for _, p := range waterPackages {
		if _, duplicate := registered[p.ID]; duplicate {
			t.Fatal("duplicate water ID", p.ID)
		}
		registered[p.ID] = p
	}
	for _, group := range groups {
		for _, p := range group {
			t.Run(p.ID, func(t *testing.T) {
				got, ok := registered[p.ID]
				if !ok || got.URL != p.URL || got.Digest != p.Digest || got.Size != p.Size {
					t.Fatal("registry missing or changed")
				}
				calls := 0
				client := &http.Client{Transport: waterEuropeTransport(func(r *http.Request) (*http.Response, error) { calls++; return nil, stop })}
				if _, err := p.fetchWater(t.Context(), client); !errors.Is(err, stop) || calls != 1 {
					t.Fatal("valid source not dispatched", calls, err)
				}
				calls = 0
				p.URL = "https://example.invalid/unapproved-layer"
				if _, err := p.fetchWater(t.Context(), client); err == nil || calls != 0 {
					t.Fatal("source adapter bypassed", calls, err)
				}
			})
		}
	}
}
