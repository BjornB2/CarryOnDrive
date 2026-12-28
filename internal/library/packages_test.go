package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPackages(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	w := NewKiwix(l)
	ctx := context.Background()
	c, e := l.Catalog()
	if e != nil {
		t.Fatal(e)
	}
	if e = l.installLocal(ctx, c, []string{"map", "map"}); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"map", "map-style", "contact"} {
		x, _ := c.Find(id)
		f, err := l.verified(localPackage(x))
		if (err == nil) != (id != "contact") {
			t.Fatal(id, err)
		}
		if f != nil {
			f.Close()
		}
	}
	testNote(t, l)
	items, _, e := w.Packages(ctx, "install", "local-fr-note")
	if e != nil {
		t.Fatal(e)
	}
	p := items[len(items)-1]
	if !p.Ready {
		t.Fatal("not ready")
	}
	reader := open(t, dir)
	if reader.installPackage(ctx, p.Package) == nil {
		t.Fatal("reader wrote")
	}
	reader.Close()
	w.Close()
	l.Close()
	moved := filepath.Join(t.TempDir(), "Test é")
	if e = os.Rename(dir, moved); e != nil {
		t.Fatal(e)
	}
	// Restore the original name before TempDir cleanup on exFAT, where
	// directory enumeration may normalize accented characters.
	defer func() {
		if err := os.Rename(moved, dir); err != nil {
			t.Error(err)
		}
	}()
	check := func(want bool) {
		html, e := os.ReadFile(filepath.Join(moved, "START-HERE.html"))
		if e != nil || strings.Contains(string(html), p.Path()) != want || !strings.Contains(string(html), "EHBO") {
			t.Fatal("guide", e, want)
		}
	}
	check(true)
	if e = os.WriteFile(filepath.Join(moved, p.Path()), []byte(strings.Repeat("x", int(p.Size))), 0600); e != nil {
		t.Fatal(e)
	}
	l = open(t, moved)
	defer l.Close()
	w = NewKiwix(l)
	defer w.Close()
	check(false)
	if _, _, e = w.Packages(ctx, "open", p.ID); e == nil {
		t.Fatal("opened corrupt")
	}
	if _, _, e = w.Packages(ctx, "install", p.ID); e != nil {
		t.Fatal(e)
	}
	check(true)
	if _, _, e = w.Packages(ctx, "remove", p.ID); e != nil {
		t.Fatal(e)
	}
	check(false)
	if _, _, e = w.Packages(ctx, "install", "../bad"); e == nil {
		t.Fatal("invalid id")
	}
}
func TestPDFSources(t *testing.T) {
	if os.Getenv("COD_GUIDES") != "1" {
		t.Skip("live sources")
	}
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	for _, id := range []string{"nl-denk-vooruit", "be-noodplan", "who-water", "be-first-aid", "who-food", "fao-garden"} {
		t.Run(id, func(t *testing.T) {
			if _, _, e := w.Packages(context.Background(), "install", id); e != nil {
				t.Fatal(e)
			}
			_, f, e := w.Packages(context.Background(), "open", id)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			b := make([]byte, 5)
			if _, e = f.Read(b); e != nil || string(b) != "%PDF-" {
				t.Fatal(e, string(b))
			}
		})
	}
	page, err := l.read("START-HERE.html")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := l.packageStates()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Kind == "pdf" && r.Category == "" && (!r.Ready || !strings.Contains(string(page), r.Path())) {
			t.Fatal("missing offline link", r.ID)
		}
	}

}

func TestCountryTextWithoutCatalogue(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	data, e := os.ReadFile("../catalog/example.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = l.save("Config/catalog/country.json", data); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if _, _, e = w.Packages(ctx, "install", "local-fr-note"); e != nil {
		t.Fatal(e)
	}
	if e = l.root.Remove("Config/catalog/country.json"); e != nil {
		t.Fatal(e)
	}
	rows, _, e := w.Packages(ctx, "", "")
	if e != nil {
		t.Fatal(e)
	}
	last := rows[len(rows)-1]
	if !last.Ready || !last.Archived || last.ID != "local-fr-note" {
		t.Fatal(last)
	}
	_, f, e := w.Packages(ctx, "open", last.ID+":"+last.Digest)
	if e != nil {
		t.Fatal(e)
	}
	f.Close()
	if e = w.guide(); e != nil {
		t.Fatal(e)
	}
	page, e := l.read("START-HERE.html")
	if e != nil || !strings.Contains(string(page), last.Path()) {
		t.Fatal(e)
	}
}

func testNote(t *testing.T, l *Library) Package {
	t.Helper()
	data, e := os.ReadFile("../catalog/example.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = l.save("Config/catalog/country.json", data); e != nil {
		t.Fatal(e)
	}
	c, e := l.Catalog()
	if e != nil {
		t.Fatal(e)
	}
	x, ok := c.Find("local-fr-note")
	if !ok {
		t.Fatal("missing fixture")
	}
	return localPackage(x)
}
func TestInterruptedPackage(t *testing.T) {
	if dir := os.Getenv("COD_CHILD_FIXTURE"); dir != "" {
		l := open(t, dir)
		p := testNote(t, l)
		if e := l.save(p.Path(), []byte(p.text)); e != nil {
			t.Fatal(e)
		}
		os.Exit(37) // simulate termination between payload publication and receipt
	}
	dir := fixture(t)
	child := exec.Command(os.Args[0], "-test.run=^TestInterruptedPackage$")
	child.Env = append(os.Environ(), "COD_CHILD_FIXTURE="+dir)
	if e := child.Run(); e == nil || child.ProcessState.ExitCode() != 37 {
		t.Fatal(e)
	}
	l := open(t, dir)
	defer l.Close()
	p := testNote(t, l)
	if _, e := l.root.Lstat(p.receipt()); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	defer w.Close()
	if _, e := l.read(p.receipt()); e != nil {
		t.Fatal(e)
	}
	page, e := l.read("START-HERE.html")
	if e != nil || !strings.Contains(string(page), p.Path()) {
		t.Fatal(e)
	}
}

// Replace only isolated fixture identity/root while bytes are in flight.
func TestReplacedVolumeDuringTransfer(t *testing.T) {
	for _, probe := range []string{"identity-mismatch", "live-root-rename"} {
		t.Run(probe, func(t *testing.T) {
			dir := fixture(t)
			l := open(t, dir)
			defer l.Close()
			original := testNote(t, l)
			p := original
			var err error
			moved := filepath.Join(t.TempDir(), "remounted")
			if probe == "live-root-rename" {
				// Check OS availability before the transfer opens its stage.
				// A Skip inside the progress callback could bypass its Close.
				renameOpenTestRoot(t, dir, moved)
				if e := os.Rename(moved, dir); e != nil {
					t.Fatal(e)
				}
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(p.text)) }))
			defer server.Close()
			p.URL = server.URL
			switched := false
			var switchErr error
			var restore func()
			err = l.installWithProgress(context.Background(), p, func(n int64) {
				if n == 0 || switched {
					return
				}
				if probe == "live-root-rename" {
					if switchErr = os.Rename(dir, moved); switchErr != nil {
						return
					}
					if switchErr = os.Mkdir(dir, 0700); switchErr != nil {
						return
					}
				} else {
					restore = replaceTestLibraryIdentity(t, l)
				}
				switched = true
			})
			if switchErr != nil {
				t.Fatal(switchErr)
			}
			if !switched || !os.IsPermission(err) {
				t.Fatalf("mounted=%t err=%v", switched, err)
			}
			if probe == "live-root-rename" {
				if files, e := os.ReadDir(dir); e != nil || len(files) != 0 {
					t.Fatal(files, e)
				}
			} else {
				if _, e := l.root.Stat(p.receipt()); !os.IsNotExist(e) {
					t.Fatal("receipt published after identity replacement")
				}
				restore()
				moved = dir
			}
			l.Close()
			again := open(t, moved)
			defer again.Close()
			if _, e := again.root.Stat(p.receipt()); !os.IsNotExist(e) {
				t.Fatal(e)
			}
			if e := again.installPackage(context.Background(), original); e != nil {
				t.Fatal(e)
			}
			f, e := again.verified(original)
			if e != nil {
				t.Fatal(e)
			}
			f.Close()
		})
	}
}

// Opt in only on macOS. Never detach the host volume or a pre-existing mount.
func TestImageInterruption(t *testing.T) {
	if os.Getenv("COD_IMAGE_TEST") != "1" {
		t.Skip("requires hdiutil")
	}
	tmp := t.TempDir()
	image := filepath.Join(tmp, "scratch.dmg")
	mount, e := os.MkdirTemp("/private/tmp", "cod-mount-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(mount)
	run := func(args ...string) {
		if out, e := exec.Command("/usr/bin/hdiutil", args...).CombinedOutput(); e != nil {
			t.Fatalf("%v: %s", e, out)
		}
	}
	run("create", "-size", "96m", "-fs", "HFS+", "-volname", "COD-probe", image)
	attached := false
	attach := func() { run("attach", "-nobrowse", "-mountpoint", mount, image); attached = true }
	defer func() {
		if attached {
			run("detach", mount)
		}
	}()
	attach()
	dir := filepath.Join(mount, "LibraryTest")
	if e := os.MkdirAll(filepath.Join(dir, "Launchers"), 0700); e != nil {
		t.Fatal(e)
	}
	l := open(t, dir)
	defer l.Close()
	identity := l.Status().ID
	p := testNote(t, l)
	if e := l.installPackage(context.Background(), p); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(p.text)) }))
	defer server.Close()
	next := p
	next.ID = "second"
	next.URL = server.URL
	err := l.installWithProgress(context.Background(), next, func(n int64) {
		if attached && n > 0 {
			run("detach", "-force", mount)
			attached = false
		}
	})
	if err == nil || attached {
		t.Fatal("expected interrupted write", err)
	}
	l.Close()
	attach()
	recovered := open(t, dir)
	defer recovered.Close()
	if recovered.Status().ID != identity {
		t.Fatal("identity changed")
	}
	f, e := recovered.verified(p)
	if e != nil {
		t.Fatal(e)
	}
	f.Close()
	if _, e := recovered.root.Stat(next.receipt()); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if e := recovered.installPackage(context.Background(), next); e != nil {
		t.Fatal(e)
	}
}
