package library

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAIQuerySkipsUnindexedCatalogue(t *testing.T) {
	sources := make([]aiIndexSource, 105)
	indexed := map[string]bool{}
	for i := range sources {
		sources[i].ID = fmt.Sprint(i)
		if i < 14 {
			indexed[sources[i].ID] = true
		}
	}
	rows := indexedAIQuerySources(sources, indexed)
	if len(rows) != 14 {
		t.Fatal("unindexed catalogue scanned", len(rows))
	}
	for i, row := range rows {
		if row.ID != fmt.Sprint(i) {
			t.Fatal("query scope changed")
		}
	}
}
func TestMetadataDoesNotCancelIndexQuery(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	ctx, cancel, done, e := w.reserveIndexWorker("query")
	if e != nil {
		t.Fatal(e)
	}
	defer cancel()
	defer w.finishIndexWorker(done)
	if e = w.PauseAIIndex(t.Context()); e == nil {
		t.Fatal("metadata interrupted query")
	}
	select {
	case <-ctx.Done():
		t.Fatal("query cancelled")
	default:
	}
	l.indexControl.Lock()
	running := l.indexControl.running
	l.indexControl.Unlock()
	if !running {
		t.Fatal("query reservation lost")
	}
}
func TestAIQueryKeepsStoredIndexFailure(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	c.load(l)
	c.lastError = "Private embedding service HTTP 500"
	c.Unlock()
	_, cancel, done, e := w.reserveIndexWorker("query")
	if e != nil {
		t.Fatal(e)
	}
	cancel()
	w.finishIndexWorker(done)
	c.Lock()
	defer c.Unlock()
	if c.lastError != "Private embedding service HTTP 500" {
		t.Fatal("query erased index failure")
	}
}
func TestEmptyIndexSearchDoesNotPauseIndex(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	ctx, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal(e)
	}
	defer cancel()
	defer w.finishIndexWorker(done)
	result, e := w.SearchAIIndex(t.Context(), AIIndexSearchRequest{Query: "test"})
	if e != nil || len(result.Hits) != 0 {
		t.Fatal(result, e)
	}
	select {
	case <-ctx.Done():
		t.Fatal("empty query interrupted index")
	case <-time.After(time.Millisecond):
	}
	raw, _ := l.read(diagnosticPath)
	if strings.Contains(string(raw), "index.worker_start") {
		t.Fatal("worker started without indexed sources")
	}
}

func TestCancelledPrelaunchDoesNotHoldReservation(t *testing.T) {
	for _, kind := range []string{"semantic", "rank"} {
		t.Run(kind, func(t *testing.T) {
			l, w, _ := indexTestFixture(t)
			if kind == "semantic" {
				l.semantic.Lock()
				defer l.semantic.Unlock()
			} else {
				l.rank.mu.Lock()
				defer l.rank.mu.Unlock()
			}
			ctx, stop := context.WithTimeout(t.Context(), 30*time.Millisecond)
			defer stop()
			start := time.Now()
			if e := w.stopIndexHelpers(ctx); e == nil {
				t.Fatal("cancelled prelaunch accepted")
			}
			if time.Since(start) > time.Second {
				t.Fatal("prelaunch ignored cancellation")
			}
		})
	}
}
