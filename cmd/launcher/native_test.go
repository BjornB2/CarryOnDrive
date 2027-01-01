package main

import (
	"carryondrive/internal/library"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeApp(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "Launchers", "CarryOnDrive.app", "Contents", "MacOS", "CarryOnServer")
	if got, e := nativeRoot(exe); e != nil || got != root {
		t.Fatal(got, e)
	}
	if _, e := nativeRoot(filepath.Join(root, "CarryOnServer")); e == nil {
		t.Fatal("wrong path accepted")
	}
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan struct{})
	var out strings.Builder
	if e := nativeSession(r, &out, "http://127.0.0.1:1234/#key", true, func() { close(done) }); e != nil || out.String() != "OFFLINE http://127.0.0.1:1234/#key\n" {
		t.Fatal(e)
	}
	w.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("server did not stop")
	}
}

func TestPortableLayout(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "Map met spaties", "Launchers")
	root := filepath.Join(parent, "CarryOnData")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Start Windows.exe", "Start Windows ARM64.exe", "Start Linux x64", "Start Linux ARM64", "Start macOS.app/Contents/MacOS/CarryOnServer"} {
		exe := filepath.Join(parent, name)
		if got, err := launcherRoot(exe, false); err != nil || got != root {
			t.Fatal(name, got, err)
		}
		if filepath.Base(exe) == "CarryOnServer" {
			if got, err := launcherRoot(exe, true); err != nil || got != root {
				t.Fatal(name, got, err)
			}
		}
	}
	legacy := filepath.Join(parent, "CarryOnDrive-linux-x64")
	if got, err := launcherRoot(legacy, false); err != nil || got != filepath.Dir(parent) {
		t.Fatal(got, err)
	}
	l, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if st := l.Status(); st.Mode != "write" || st.ID == "" {
		t.Fatal(st)
	}
}
func TestPortableNoReinitialization(t *testing.T) {
	parent := t.TempDir()
	exe := filepath.Join(parent, "Start Windows.exe")
	if _, err := launcherRoot(exe, false); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "CarryOnData")
	if err := os.MkdirAll(filepath.Join(root, "Software"), 0700); err != nil {
		t.Fatal(err)
	}
	l, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if l.Status().Mode != "recover" {
		t.Fatal("reinitialized existing data")
	}
}

func TestFreshStarters(t *testing.T) {
	for _, name := range []string{"Start Windows ARM64.exe", "Start Windows.exe", "Start Linux x64", "Start Linux ARM64", "Start macOS", "Start macOS.app/Contents/MacOS/CarryOnServer", "startlinux64", "Start Windows (1).exe", "linux-arm64-custom", "Mac starter (1)", "CarryOnServer", "anything"} {
		parent := t.TempDir()
		exe := filepath.Join(parent, name)
		root, e := launcherRoot(exe, false)
		if e != nil || root != filepath.Join(parent, "CarryOnData") {
			t.Fatal(name, e)
		}
		l, e := library.Open(root)
		if e != nil {
			t.Fatal(e)
		}
		id := l.Status().ID
		l.Close()
		l, e = library.Open(root)
		if e != nil {
			t.Fatal(e)
		}
		if id == "" || l.Status().ID != id {
			t.Fatal(name)
		}
		l.Close()
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "CarryOnData")
	if err := os.WriteFile(f, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := portableRoot(dir); err == nil {
		t.Fatal("file accepted")
	}
	if b, _ := os.ReadFile(f); string(b) != "keep" {
		t.Fatal("overwritten")
	}
}

// Renaming must preserve the identity and contents of an existing portable
// library; it must not redirect to the working directory or bootstrap a new one.
func TestRenamedPortableKeepsExistingLibrary(t *testing.T) {
	for _, folderName := range []string{"My portable drive", "Launchers"} {
		t.Run(folderName, func(t *testing.T) {
			parent := filepath.Join(t.TempDir(), folderName)
			if err := os.Mkdir(parent, 0700); err != nil {
				t.Fatal(err)
			}
			root, err := launcherRoot(filepath.Join(parent, "Start Linux x64"), false)
			if err != nil {
				t.Fatal(err)
			}
			l, err := library.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			id := l.Status().ID
			l.Close()
			original := filepath.Join(root, "Personal", "keep.txt")
			if err := os.MkdirAll(filepath.Dir(original), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(original, []byte("original material"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"startlinux64", "Start Windows (1).exe", "linux-arm64-custom", "Mac starter (1)", "CarryOnServer"} {
				got, err := launcherRoot(filepath.Join(parent, name), false)
				if err != nil || got != root {
					t.Fatal(name, got, err)
				}
				l, err = library.Open(got)
				if err != nil {
					t.Fatal(name, err)
				}
				status := l.Status()
				l.Close()
				if id == "" || status.ID != id || status.Mode != "write" {
					t.Fatal(name, status)
				}
				if b, err := os.ReadFile(original); err != nil || string(b) != "original material" {
					t.Fatal(name, "original changed", err)
				}
			}
		})
	}
}

func TestRenamedLegacyKeepsDataRoot(t *testing.T) {
	root := t.TempDir()
	launchers := filepath.Join(root, "Launchers")
	if err := os.Mkdir(launchers, 0700); err != nil {
		t.Fatal(err)
	}
	l, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	id := l.Status().ID
	l.Close()
	for _, name := range []string{"startlinux64", "Start Windows (1).exe", "CarryOnServer"} {
		got, err := launcherRoot(filepath.Join(launchers, name), false)
		if err != nil || got != root {
			t.Fatal(name, got, err)
		}
		l, err = library.Open(got)
		if err != nil {
			t.Fatal(name, err)
		}
		status := l.Status()
		l.Close()
		if id == "" || status.ID != id || status.Mode != "write" {
			t.Fatal(name, status)
		}
	}
	if _, err := os.Lstat(filepath.Join(launchers, "CarryOnData")); !os.IsNotExist(err) {
		t.Fatal("created a second data directory", err)
	}
}

func TestRenamedPortableRejectsDataFile(t *testing.T) {
	parent := t.TempDir()
	file := filepath.Join(parent, "CarryOnData")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := launcherRoot(filepath.Join(parent, "startlinux64"), false); err == nil {
		t.Fatal("accepted a data file")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "keep" {
		t.Fatal("overwrote data file", err)
	}
	if _, err := launcherRoot(filepath.Join(parent, "CarryOnServer"), true); err == nil {
		t.Fatal("accepted standalone executable as native app")
	}
}
