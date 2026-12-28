package library

import (
	"os"
	"strings"
	"testing"
)

func TestAIRuntimeDiagnosticsPrivateAndBounded(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	tail := &aiRuntimeTail{}
	tail.Write([]byte(strings.Repeat("private source text ", 2000) + "\nerror while loading shared libraries: /private/personal/libmissing.so"))
	if len(tail.tail) > 8192 || tail.category() != "runner-library-missing" {
		t.Fatal("wrong bounded classification")
	}
	l.logAIRuntimeError("ai-llama-ubuntu-x64", os.ErrPermission, tail)
	raw, err := l.root.ReadFile(diagnosticPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "runner-library-missing") || strings.Contains(text, "private source") || strings.Contains(text, "personal") || strings.Contains(text, "libmissing") {
		t.Fatal("raw runner data logged", text)
	}
}
