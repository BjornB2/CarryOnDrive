package library

import (
	"os"
	"runtime"
	"testing"
)

func TestNativeSolidCLI(t *testing.T) {
	file, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if nativeSolidCLI(file, "386") || nativeSolidCLI(file, "amd64") != (runtime.GOOS == "darwin" && runtime.GOARCH == "amd64") || nativeSolidCLI(file, "arm64") != (runtime.GOOS == "darwin" && runtime.GOARCH == "arm64") {
		t.Fatal("unexpected native architecture")
	}
}
