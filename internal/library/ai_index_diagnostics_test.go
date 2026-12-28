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
