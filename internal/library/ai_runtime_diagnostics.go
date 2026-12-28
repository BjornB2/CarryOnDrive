package library

import (
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
)

// Keep a bounded tail in memory. Persist categories, never runner text.
type aiRuntimeTail struct{ tail []byte }

func (b *aiRuntimeTail) Write(p []byte) (int, error) {
	const limit = 8192
	n := len(p)
	if len(p) > limit {
		p = p[len(p)-limit:]
	}
	b.tail = append(b.tail, p...)
	if len(b.tail) > limit {
		b.tail = b.tail[len(b.tail)-limit:]
	}
	return n, nil
}
func (b *aiRuntimeTail) category() string {
	text := strings.ToLower(string(b.tail))
	for _, g := range []struct {
		name  string
		terms []string
	}{
		{"memory-insufficient", []string{"out of memory", "cannot allocate memory", "failed to allocate", "not enough memory"}},
		{"cpu-instruction-unsupported", []string{"illegal instruction", "unsupported cpu", "sigill"}},
		{"runner-library-missing", []string{"error while loading shared libraries", "cannot open shared object file", "library not loaded", "dll was not found", "glibcxx_"}},
		{"permission-denied", []string{"permission denied", "access is denied"}},
		{"model-load-failed", []string{"failed to load model", "error loading model", "invalid gguf"}},
	} {
		for _, term := range g.terms {
			if strings.Contains(text, term) {
				return g.name
			}
		}
	}
	return "unclassified"
}
func (l *Library) logAIRuntimeError(engine string, err error, tail *aiRuntimeTail) {
	code := "launch"
	if err == fs.ErrInvalid {
		code = "empty-output"
	}
	if e, ok := err.(*exec.ExitError); ok {
		code = strconv.Itoa(e.ExitCode())
	}
	l.LogDiagnostic("ai.runtime_error", "engine="+engine+" exit="+code+" cause="+tail.category())
}
