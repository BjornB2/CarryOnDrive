package library

import (
	"fmt"
	"strings"
)

type indexEmbeddingPerformance struct {
	Engine                                                               string
	EmbeddingMS, CommitMS, Batches, Passages                             int64
	StatusMS, Threads, BatchRows, AvailableMB, HeadroomMB, CalibrationMS int64
}
type indexEmbeddingCapabilities struct {
	Backend          string
	AVX2, FMA, BLAS  *bool
	Threads, Context int
}

func (w *Kiwix) logIndexEmbeddingDiagnostic(msg aiIndexWorkerMessage, operation string) {
	if operation != "index" && operation != "query" {
		return
	}
	switch msg.Diagnostic {
	case "embedding-fallback-llama-cpu":
		w.l.LogDiagnostic("index.embedding_fallback", "engine=llama-cpu")
	case "embedding-performance":
		p := msg.Performance
		if p == nil || p.Engine != "llama-cpu" {
			return
		}
		for _, n := range []int64{p.EmbeddingMS, p.CommitMS, p.Batches, p.Passages} {
			if n < 0 || n > 1e12 {
				return
			}
		}
		w.l.LogDiagnostic("index.embedding_performance", fmt.Sprintf("operation=%s engine=llama-cpu embedding_ms=%d commit_ms=%d batches=%d passages=%d", operation, p.EmbeddingMS, p.CommitMS, p.Batches, p.Passages))
	case "e5-performance":
		p := msg.Performance
		if p == nil || p.Engine != "e5-cpu" {
			return
		}
		for _, n := range []int64{p.EmbeddingMS, p.StatusMS, p.CommitMS, p.Batches, p.Passages} {
			if n < 0 || n > 1e12 {
				return
			}
		}
		if p.Threads < 0 || p.Threads > 8 || p.BatchRows < 0 || p.BatchRows > 32 || p.AvailableMB < 0 || p.AvailableMB > 16*1024*1024 || p.HeadroomMB < 0 || p.HeadroomMB > 16*1024*1024 || p.CalibrationMS < 0 || p.CalibrationMS > 120000 {
			return
		}
		w.l.LogDiagnostic("index.e5_performance", fmt.Sprintf("operation=%s engine=e5-cpu threads=%d batch_rows=%d available_mb=%d headroom_mb=%d calibration_ms=%d embedding_ms=%d status_ms=%d commit_ms=%d batches=%d passages=%d", operation, p.Threads, p.BatchRows, p.AvailableMB, p.HeadroomMB, p.CalibrationMS, p.EmbeddingMS, p.StatusMS, p.CommitMS, p.Batches, p.Passages))
	case "embedding-capabilities":
		p := msg.Capabilities
		if p == nil {
			return
		}
		parts := []string{"engine=llama-cpu"}
		if p.Backend != "" {
			switch p.Backend {
			case "x64", "sse42", "sandybridge", "ivybridge", "haswell", "skylakex", "cascadelake", "cooperlake", "cannonlake", "icelake", "alderlake", "sapphirerapids", "piledriver", "zen4":
				parts = append(parts, "backend="+p.Backend)
			default:
				return
			}
		}
		for _, entry := range []struct {
			name  string
			value *bool
		}{{"avx2", p.AVX2}, {"fma", p.FMA}, {"blas", p.BLAS}} {
			if entry.value != nil {
				parts = append(parts, fmt.Sprintf("%s=%t", entry.name, *entry.value))
			}
		}
		if p.Threads < 0 || p.Threads > 4096 || p.Context < 0 || p.Context > 10000000 {
			return
		}
		if p.Threads > 0 {
			parts = append(parts, fmt.Sprintf("threads=%d", p.Threads))
		}
		if p.Context > 0 {
			parts = append(parts, fmt.Sprintf("context=%d", p.Context))
		}
		w.l.LogDiagnostic("index.embedding_capabilities", strings.Join(parts, " "))
	}
}
