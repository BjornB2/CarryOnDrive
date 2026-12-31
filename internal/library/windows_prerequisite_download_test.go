package library

import (
	"carryondrive/internal/reader"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestWindowsPrerequisitePortableChoiceAndPins(t *testing.T) {
	p := windowsPrerequisitePackage()
	if p.Platform != "all" || p.URL != reader.PrerequisiteURL || p.Path() != windowsPrerequisitePath || p.Size != reader.PrerequisiteSize || !validWindowsPrerequisitePackage(p) {
		t.Fatal("wrong portable prerequisite")
	}
	if !slices.Contains(e5SetupIDs(), aiWindowsPrerequisiteID) {
		t.Fatal("missing offline Windows preparation")
	}
	found, ok := aiSetupPackage(aiWindowsPrerequisiteID)
	if !ok || found.URL != p.URL {
		t.Fatal("missing setup catalog")
	}
	for _, alter := range []func(*Package){func(p *Package) { p.URL = "https://untrusted.invalid/installer.exe" }, func(p *Package) { p.Digest = strings.Repeat("0", 64) }, func(p *Package) { p.Size++ }} {
		q := p
		alter(&q)
		l := open(t, fixture(t))
		err := l.installPackage(context.Background(), q)
		l.Close()
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatal("changed installer identity accepted", err)
		}
	}
}
func TestWindowsPrerequisiteCacheRejectsChangedAndLinkedFiles(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	if err := l.save(windowsPrerequisitePath, []byte("not a Microsoft installer")); err != nil {
		t.Fatal(err)
	}
	if l.windowsPrerequisiteStatus(context.Background()) == nil {
		t.Fatal("bad bytes accepted")
	}
	if err := l.root.Remove(windowsPrerequisitePath); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.exe")
	if err := os.WriteFile(target, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(l.state.Path, windowsPrerequisitePath)); err != nil {
		t.Skip(err)
	}
	if l.windowsPrerequisiteStatus(context.Background()) == nil {
		t.Fatal("linked installer accepted")
	}
}

// Optional real official bytes fetched separately from Microsoft. This test never
// executes the installer and can run on a Mac. Network is an isolated adapter.
func TestWindowsPrerequisiteActualOfficialResumeAndOfflineReadiness(t *testing.T) {
	name := os.Getenv("COD_VCREDIST_FIXTURE")
	if name == "" {
		t.Skip("official installer fixture not supplied")
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	l := open(t, fixture(t))
	defer l.Close()
	p := windowsPrerequisitePackage()
	half := len(data) / 2
	if int64(len(data)) != p.Size {
		t.Fatal("wrong official fixture")
	}
	if err = l.save(p.stage(), data[:half]); err != nil {
		t.Fatal(err)
	}
	calls := 0
	setupTransport(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != reader.PrerequisiteURL || req.Header.Get("Range") != "bytes="+strconv.Itoa(half)+"-" {
			t.Fatal("unexpected source or resume range")
		}
		return setupReply(req, data, half), nil
	})
	if err = l.installPackage(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || l.windowsPrerequisiteStatus(context.Background()) != nil {
		t.Fatal("not ready after official verified download")
	}
	setup := l.aiSetupFiles([]string{aiWindowsPrerequisiteID})
	if len(setup) != 1 || !setup[0].Ready {
		t.Fatal("setup not marked ready")
	}
	if err = l.installPackage(context.Background(), p); err != nil || calls != 1 {
		t.Fatal("verified cache redownloaded", err)
	}
	w := NewKiwix(l)
	defer w.Close()
	w.readerPrerequisiteCheck = func() reader.PrerequisiteStatus { return reader.PrerequisiteStatus{Required: true} }
	if !w.readerPrerequisiteStatus().OfflineReady {
		t.Fatal("official cache not available for offline Windows installation")
	}
}
