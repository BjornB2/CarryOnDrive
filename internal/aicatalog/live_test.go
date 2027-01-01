package aicatalog

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestLivePublicCatalogues(t *testing.T) {
	if os.Getenv("COD_AI_CATALOG_LIVE") != "1" {
		t.Skip("explicit network-only metadata check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c := New()
	report := map[string]any{}
	p, e := c.Engines(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range p.Entries {
		complete := 0
		for _, v := range r.Variants {
			if v.Status == "complete" {
				complete++
			}
		}
		if !ValidEntry(r) {
			t.Fatalf("invalid engine source %s", r.Name)
		}
		t.Log(r.Name, len(r.Variants), complete)
		report[r.Name] = r
	}
	p, e = c.Search(ctx, Query{Source: "huggingface", Search: "Qwen GGUF", Sort: "downloads"})
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Entries) == 0 {
		t.Fatal("no Hub results")
	}
	report["hub-search"] = p
	r, e := c.Inspect(ctx, "huggingface", p.Entries[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	if !ValidEntry(r) || len(r.Variants) == 0 {
		t.Fatalf("no variants for %s", r.ID)
	}
	report["hub-detail"] = r
	t.Log("model", r.ID, len(r.Variants))
	p, e = c.Piper(ctx, "pim")
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Entries) == 0 {
		t.Fatal("no Pim voice")
	}
	r, e = c.Inspect(ctx, "piper", p.Entries[0].ID)
	if e != nil || !ValidEntry(r) || len(r.Variants) == 0 {
		t.Fatalf("Piper %v %v", r, e)
	}
	report["piper"] = r
	t.Log("piper", len(r.Variants), r.License)
	p, e = c.Sherpa(ctx, "zipformer-en")
	if e != nil {
		t.Fatal(e)
	}
	report["sherpa"] = p
	t.Log("Sherpa", len(p.Entries))
	raw, _ := json.MarshalIndent(report, "", "  ")
	if filename := os.Getenv("COD_AI_CATALOG_REPORT"); filename != "" {
		if e = os.WriteFile(filename, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestLiveSearchCacheTiming(t *testing.T) {
	if os.Getenv("COD_AI_CATALOG_LIVE") != "1" {
		t.Skip("explicit metadata-only network check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c := New()
	var calls atomic.Int64
	c.HTTP.Transport = transport(func(r *http.Request) (*http.Response, error) { calls.Add(1); return http.DefaultTransport.RoundTrip(r) })
	query := Query{Source: "huggingface", Search: "Qwen GGUF", Sort: "downloads"}
	started := time.Now()
	cold, err := c.Search(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	coldTime := time.Since(started)
	coldCalls := calls.Load()
	byID := map[string]Entry{}
	complete := 0
	for _, r := range cold.Entries {
		byID[r.ID] = r
		for _, v := range r.Variants {
			if v.Status == "complete" {
				complete++
				break
			}
		}
	}
	c.Cached = func(row Entry) (Entry, bool) { r, ok := byID[row.ID]; return r, ok }
	calls.Store(0)
	started = time.Now()
	warm, err := c.Search(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	warmTime := time.Since(started)
	warmCalls := calls.Load()
	if len(warm.Entries) == 0 || warmCalls >= coldCalls || complete == 0 {
		t.Fatal("verified cache did not reduce work or no complete results")
	}
	t.Logf("Metadata only: %d repositories, %d with complete variants; cold %v / %d HTTP requests; warm %v / %d HTTP requests", len(cold.Entries), complete, coldTime, coldCalls, warmTime, warmCalls)
}
