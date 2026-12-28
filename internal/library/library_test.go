package library

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Launchers"), 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}
func open(t *testing.T, path string) *Library {
	t.Helper()
	l, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	return l
}

// Invoke only inside a dedicated probe subtest, so an unavailable OS operation
// never skips the independent storage/identity assertions in its parent.
func renameOpenTestRoot(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		var code syscall.Errno
		if runtime.GOOS == "windows" && errors.As(err, &code) && (code == 5 || code == 32 || code == 33) {
			t.Skipf("open-root rename unavailable on Windows (win32=%d); Unix live-rename probe only, not native USB detach evidence", code)
		}
		t.Fatal(err)
	}
}

func symlinkTestProbe(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		var code syscall.Errno
		if runtime.GOOS == "windows" && errors.As(err, &code) && (code == 1314 || code == 50 || code == 1) {
			t.Skipf("symlink creation unavailable on Windows (win32=%d); no privileges or OS protections changed", code)
		}
		t.Fatal(err)
	}
}

// Change only the isolated fixture's on-disk identity. This exercises the
// portable identity guard without pretending to detach a Windows volume.
func replaceTestLibraryIdentity(t *testing.T, l *Library) func() {
	t.Helper()
	const name = "Config/library.json"
	original, err := l.read(name)
	if err != nil {
		t.Fatal(err)
	}
	var id Identity
	if err := json.Unmarshal(original, &id); err != nil {
		t.Fatal(err)
	}
	id.ID += "-replacement"
	raw, err := json.Marshal(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.save(name, raw); err != nil {
		t.Fatal(err)
	}
	return func() {
		// Simulate restoring the fixture medium; the app correctly refuses
		// writes through l.save while its on-disk identity does not match.
		if err := os.WriteFile(filepath.Join(l.state.Path, filepath.FromSlash(name)), original, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func TestMove(t *testing.T) {
	a, b := fixture(t), fixture(t)
	l, other := open(t, a), open(t, b)
	defer other.Close()
	s := l.Status()
	if s.ID == "" || s.ID == other.Status().ID || s.Mode != "write" || s.Total <= 0 || s.Free < 0 {
		t.Fatal(s)
	}
	reader := open(t, a)
	if reader.Status().Mode != "read" || !reader.Status().OtherSession {
		t.Fatal("second writer")
	}
	reader.Close()
	l.Close()
	moved := filepath.Join(t.TempDir(), "Andere naam é")
	if e := os.Rename(a, moved); e != nil {
		t.Fatal(e)
	}
	// Restore the original spelling before exFAT normalizes the accented name during cleanup.
	defer func() {
		if e := os.Rename(moved, a); e != nil {
			t.Error(e)
		}
	}()
	next := open(t, moved)
	defer next.Close()
	if next.Status().ID != s.ID || next.Status().Path != moved {
		t.Fatal("identity changed")
	}
}
func TestIncomplete(t *testing.T) {
	path := fixture(t)
	l := open(t, path)
	id := l.Status().ID
	l.Close()
	name := filepath.Join(path, "Config", "settings.json")
	if e := os.Remove(name); e != nil {
		t.Fatal(e)
	}
	l = open(t, path)
	defer l.Close()
	if l.Status().Mode != "recover" || l.Status().ID != id {
		t.Fatal(l.Status())
	}
	if _, e := os.Stat(name); !os.IsNotExist(e) {
		t.Fatal("silently recreated")
	}
}
func TestNoReinitialize(t *testing.T) {
	for _, name := range []string{"Personal", "Library", "Config", "Maps"} {
		path := fixture(t)
		if e := os.Mkdir(filepath.Join(path, name), 0700); e != nil {
			t.Fatal(e)
		}
		l := open(t, path)
		defer l.Close()
		if l.Status().Mode != "recover" || l.Status().ID != "" {
			t.Fatal(name)
		}
	}
}

func TestWikiStorage(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	if e := l.save("Config/catalog/wikipedia.xml", []byte("broken")); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	defer w.Close()
	if len(w.State().Books) != 0 || w.Start("unknown") == nil {
		t.Fatal("accepted damaged catalog")
	}
	if e := os.Mkdir(filepath.Join(dir, "Personal"), 0700); e != nil {
		t.Fatal(e)
	}
	t.Run("symlink-rejected", func(t *testing.T) {
		link := filepath.Join(dir, "Updates")
		symlinkTestProbe(t, "Personal", link)
		defer os.Remove(link)
		if e := l.save("Updates/staging/fake", []byte("test")); e == nil {
			t.Fatal("followed symlink")
		}
	})
	if runtime.GOOS == "windows" {
		t.Run("directory-junction-rejected", func(t *testing.T) {
			link := filepath.Join(dir, "Updates")
			// A directory junction needs no symlink privilege or security change.
			cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", link, filepath.Join(dir, "Personal"))
			if err := cmd.Run(); err != nil {
				t.Fatalf("directory-junction fixture creation failed: %v", err)
			}
			defer os.Remove(link) // Remove the junction itself, never its target.
			if e := l.save("Updates/staging/fake", []byte("test")); e == nil {
				t.Fatal("followed directory junction")
			}
			if _, e := os.Stat(filepath.Join(dir, "Personal", "staging")); !os.IsNotExist(e) {
				t.Fatal("junction target changed")
			}
		})
	}
	if e := os.Rename(filepath.Join(dir, "Config", "write.lock"), filepath.Join(dir, "Config", "lost.lock")); e != nil {
		t.Fatal(e)
	}
	if e := l.save("Config/should-not-write", nil); e == nil {
		t.Fatal("lost lock")
	}
}
