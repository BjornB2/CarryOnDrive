package library

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestDiagnosticsRotateAndRedactPaths(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	l.LogDiagnostic("index.error", l.state.Path+" test failure")
	raw, e := l.read(diagnosticPath)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(raw), l.state.Path) || !strings.Contains(string(raw), "[CarryOnData]") {
		t.Fatal(string(raw))
	}
	for i := 0; i < 4; i++ {
		if e = l.root.WriteFile(diagnosticPath, []byte(strings.Repeat("x", diagnosticLimit)), 0600); e != nil {
			t.Fatal(e)
		}
		l.LogDiagnostic("index.error", "HTTP 500")
	}
	for _, path := range []string{diagnosticPath, diagnosticPath + ".1", diagnosticPath + ".2"} {
		st, e := l.root.Stat(path)
		if e != nil || st.Size() > diagnosticLimit {
			t.Fatal(path, st, e)
		}
	}
	if _, e = l.root.Stat(diagnosticPath + ".3"); !os.IsNotExist(e) {
		t.Fatal("too many rotated logs", e)
	}
}
func TestIndexFailureSurvivesReopen(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	c := &aiIndexControl{}
	c.load(l)
	c.lastError = "Private embedding service HTTP 500"
	c.persist(l)
	var disk aiIndexDiskState
	raw, e := l.read(aiIndexStatePath)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, &disk); e != nil {
		t.Fatal(e)
	}
	restored := &aiIndexControl{}
	restored.load(l)
	if restored.lastError != c.lastError {
		t.Fatal(restored.lastError)
	}
}
func TestDiagnosticsReadOnlyDoesNotWrite(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	l.state.Mode = "read"
	l.LogDiagnostic("test", "read-only")
	if _, e := l.root.Stat(diagnosticPath); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
