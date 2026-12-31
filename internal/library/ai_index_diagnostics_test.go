package library

import (
	"strings"
	"testing"
)

func TestIndexEmbeddingDiagnosticsAreBoundedAndPrivate(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	yes := true
	no := false
	w.logIndexEmbeddingDiagnostic(aiIndexWorkerMessage{Diagnostic: "embedding-capabilities", Capabilities: &indexEmbeddingCapabilities{Backend: "haswell", AVX2: &yes, FMA: &yes, BLAS: &no, Threads: 2, Context: 2048}}, "index")
	w.logIndexEmbeddingDiagnostic(aiIndexWorkerMessage{Diagnostic: "embedding-performance", Performance: &indexEmbeddingPerformance{Engine: "llama-cpu", EmbeddingMS: 20000, CommitMS: 19, Batches: 2, Passages: 8}}, "index")
	before, _ := l.read(diagnosticPath)
	if !strings.Contains(string(before), "embedding_ms=20000 commit_ms=19 batches=2 passages=8") || !strings.Contains(string(before), "backend=haswell avx2=true fma=true blas=false threads=2 context=2048") {
		t.Fatal(string(before))
	}
	for _, msg := range []aiIndexWorkerMessage{
		{Diagnostic: "embedding-capabilities", Capabilities: &indexEmbeddingCapabilities{Backend: "/private/secret-host/prompt"}},
		{Diagnostic: "embedding-capabilities", Capabilities: &indexEmbeddingCapabilities{Threads: 999999}},
		{Diagnostic: "embedding-performance", Performance: &indexEmbeddingPerformance{Engine: "untrusted prompt"}},
		{Diagnostic: "embedding-performance", Performance: &indexEmbeddingPerformance{Engine: "llama-cpu", EmbeddingMS: -1}},
		{Diagnostic: "embedding-performance", Performance: &indexEmbeddingPerformance{Engine: "llama-cpu", Passages: 1e13}},
	} {
		w.logIndexEmbeddingDiagnostic(msg, "index")
	}
	after, _ := l.read(diagnosticPath)
	if string(after) != string(before) {
		t.Fatal("unsafe diagnostic emitted", string(after))
	}
}

func TestE5DiagnosticsAreBoundedAndPrivate(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	w.logIndexEmbeddingDiagnostic(aiIndexWorkerMessage{Diagnostic: "e5-performance", Performance: &indexEmbeddingPerformance{Engine: "e5-cpu", Threads: 4, BatchRows: 16, AvailableMB: 7000, HeadroomMB: 4000, CalibrationMS: 450, EmbeddingMS: 900, StatusMS: 18, CommitMS: 25, Batches: 2, Passages: 16}}, "index")
	before, _ := l.read(diagnosticPath)
	if !strings.Contains(string(before), "engine=e5-cpu threads=4 batch_rows=16 available_mb=7000 headroom_mb=4000 calibration_ms=450 embedding_ms=900 status_ms=18 commit_ms=25 batches=2 passages=16") {
		t.Fatal(string(before))
	}
	for _, p := range []indexEmbeddingPerformance{{Engine: "/private/prompt"}, {Engine: "e5-cpu", Threads: 9}, {Engine: "e5-cpu", BatchRows: 33}, {Engine: "e5-cpu", AvailableMB: -1}, {Engine: "e5-cpu", HeadroomMB: 1e12}, {Engine: "e5-cpu", CalibrationMS: 120001}, {Engine: "e5-cpu", StatusMS: 1e13}} {
		w.logIndexEmbeddingDiagnostic(aiIndexWorkerMessage{Diagnostic: "e5-performance", Performance: &p}, "index")
	}
	w.logIndexEmbeddingDiagnostic(aiIndexWorkerMessage{Diagnostic: "e5-performance", Performance: &indexEmbeddingPerformance{Engine: "e5-cpu"}}, "private prompt")
	after, _ := l.read(diagnosticPath)
	if string(after) != string(before) {
		t.Fatal("unsafe E5 diagnostic emitted")
	}
}
