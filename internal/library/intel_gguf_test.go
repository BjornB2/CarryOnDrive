package library

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIntelRuntimePackage(t *testing.T) {
	p := aiPackages()[intelEngine]
	if p.ID != intelEngine || p.URL != "https://github.com/Bjornb2/CarryOnDrive/releases/download/"+aiRuntimeDownloads.ReleaseTag+"/"+intelArchive || p.Size <= 0 || len(p.Digest) != 64 || p.Path() != "Software/"+intelEngine+"/"+intelArchive {
		t.Fatal(p)
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" && (engineID(false) != intelEngine || engineID(true) != intelEngine) {
		t.Fatal("Intel CPU runtime not selected")
	}
}

// Run on Intel or with Rosetta. The directory must contain the local archive
// and the catalog-pinned GGUF. The test only reads those inputs.
func TestIntelGGUFOffline(t *testing.T) {
	root := os.Getenv("COD_INTEL_GGUF")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "amd64" {
		t.Skip()
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	id := "ai-qwen-35-4b"
	pkgs := aiPackages()
	for _, key := range []string{id, intelEngine} {
		p := pkgs[key]
		dest := filepath.Join(dir, p.Path())
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("cp", "-c", filepath.Join(root, filepath.Base(dest)), dest).Run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetAI(AIOptions{Model: id}); err != nil {
		t.Fatal(err)
	}
	if info := w.AIInfo(); info.Active != id {
		t.Fatalf("active %q available %d", info.Active, info.Available)
	}
	a, err := w.Ask(t.Context(), Question{Language: "nl", Mode: "chat", Question: "Geef uitsluitend de naam van de hoofdstad van Frankrijk."})
	if ex, ok := err.(*exec.ExitError); ok {
		t.Log(string(ex.Stderr))
	}
	if err != nil || !strings.Contains(strings.ToLower(a), "par") {
		t.Fatalf("%q %v", a, err)
	}
	t.Log(a)
}

func TestVMStatPhysicalPageSize(t *testing.T) {
	for input, want := range map[string]int64{"Mach Virtual Memory Statistics: (page size of 16384 bytes)": 16384, "page size of 4096 bytes": 4096, "": 0} {
		if got := vmStatPageSize(input); got != want {
			t.Fatalf("%q: got %d want %d", input, got, want)
		}
	}
}

func TestIntelRuntimePublishedGateAndCatalogRoute(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	published := aiRuntimeDownloads.Published
	aiRuntimeDownloads.Published = false
	t.Cleanup(func() { aiRuntimeDownloads.Published = published })
	p := intelPackage()
	if p.DownloadAvailable == nil || *p.DownloadAvailable {
		t.Fatal("unpublished Intel runtime offered as available")
	}
	resolved, ok := l.document(p.documentID())
	if !ok || resolved.URL != p.URL || resolved.Path() != p.Path() {
		t.Fatal("Intel runtime missing from normal catalog/queue route")
	}
	if _, e := l.expandDependencies([]string{p.documentID()}); e == nil {
		t.Fatal("unpublished Intel runtime queued")
	}
	if e := l.installTracked(t.Context(), p, nil, nil); e == nil {
		t.Fatal("unpublished Intel runtime fetched")
	}
	aiRuntimeDownloads.Published = true
	p = intelPackage()
	ids, e := l.expandDependencies([]string{p.documentID()})
	if e != nil || len(ids) != 1 || ids[0] != p.documentID() {
		t.Fatal("published Intel catalog route broken", e, ids)
	}
	info := (&Kiwix{l: l}).AIInfo()
	found := false
	for _, f := range info.Packages {
		if f.Name == intelEngine {
			found = true
			if f.DownloadAvailable == nil || !*f.DownloadAvailable || f.SourceCodeURL == "" {
				t.Fatal("Intel download/source info missing")
			}
		}
	}
	if !found {
		t.Fatal("Intel runtime absent from cross-platform AI choices")
	}
}
