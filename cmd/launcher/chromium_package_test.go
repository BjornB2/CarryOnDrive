package main

import (
	"archive/zip"
	"bytes"
	"carryondrive/internal/library"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBrowserArchiveSafety(t *testing.T) {
	for _, name := range []string{"../outside", "/private/outside", "C:/outside", "folder\\bad", "x/../../outside"} {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		f.Write([]byte("bad"))
		w.Close()
		z, e := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if e == nil && unpackBrowser(t.Context(), z, t.TempDir()) == nil {
			t.Fatal(name)
		}
	}
}
func TestBrowserDigestRequired(t *testing.T) {
	root := t.TempDir()
	p := library.Package{Kind: "software", ID: "test", Size: 3, URL: "https://example.com/browser.zip", Digest: strings.Repeat("0", 64)}
	file := filepath.Join(root, p.Path())
	os.MkdirAll(filepath.Dir(file), 0700)
	if e := os.WriteFile(file, []byte("bad"), 0600); e != nil {
		t.Fatal(e)
	}
	if x, clean, e := stageChromium(t.Context(), root, p, "chrome"); e == nil || x != "" {
		t.Fatal("untrusted browser")
	} else {
		clean()
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, clean, e := stageChromium(ctx, root, p, "chrome"); e == nil {
		t.Fatal("not cancelled")
	} else {
		clean()
	}
}
func TestStagedBrowserPackages(t *testing.T) {
	root := os.Getenv("COD_BROWSER_ROOT")
	if root == "" {
		t.Skip()
	}
	for _, target := range []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "windows/amd64"} {
		t.Run(target, func(t *testing.T) {
			sys, arch, _ := strings.Cut(target, "/")
			p, ok := library.ChromiumPackage(sys, arch)
			if !ok {
				t.Fatal(target)
			}
			exe, cleanup, e := stageChromium(t.Context(), root, p, chromiumEntry(target))
			if e != nil {
				t.Fatal(e)
			}
			defer cleanup()
			if sys != "windows" {
				if st, e := os.Stat(exe); e != nil || st.Mode().Perm()&0100 == 0 {
					t.Fatal("not executable", exe)
				}
			}
			cleanup()
			if _, e = os.Stat(exe); !os.IsNotExist(e) {
				t.Fatal("temporary files remain")
			}
		})
	}
}

func TestOfflineBrowserWindow(t *testing.T) {
	root := os.Getenv("COD_BROWSER_WINDOW")
	if root == "" {
		t.Skip()
	}
	exe, remove, err := prepareChromium(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	ready, done := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var result string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Log("request", r.URL.Path)
		if r.URL.Path == "/loaded" {
			once.Do(func() { result = r.URL.RawQuery; close(ready) })
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><title>CarryOnDrive</title><p>CarryOnDrive · Offline browsertest</p><script>fetch('/loaded?serial='+('serial' in navigator)+'&secure='+isSecureContext+'&version='+navigator.userAgent.match(/Chrome.[0-9]+/)[0])</script>`)
	}))
	defer srv.Close()
	closeApp, ok := startApp(exe, srv.URL+"/", ready, done, func() {}, 18*time.Second, true)
	if !ok {
		t.Fatal("no local page response")
	}
	close(done)
	closeApp()
	t.Log(result)
	if !strings.Contains(result, "secure=true") {
		t.Fatal("no secure local context")
	}
}
