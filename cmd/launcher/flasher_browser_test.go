package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFlashWindowRejectsInvalid(t *testing.T) {
	p := newPacks()
	for _, i := range []int{-1, 0, 1, 2} {
		if p.launchFlash(i, func() {}) != http.StatusConflict {
			t.Fatal(i)
		}
	}
	p.window = &flashWindow{index: 1, key: "local", ready: make(chan struct{})}
	for _, check := range []struct {
		i   int
		url string
	}{{0, "/?carryon=local"}, {1, "/?carryon=wrong"}} {
		p.probeFlash(check.i, httptest.NewRecorder(), httptest.NewRequest("GET", check.url, nil))
	}
	select {
	case <-p.window.ready:
		t.Fatal("wrong pack or key")
	default:
	}
}

// Opt-in. Use real pinned flasher assets and a disposable Chromium profile.
// No firmware, hardware access, downloads, or changes to the user's library.
func TestOfflineFlashWindows(t *testing.T) {
	usb, fixture, client := os.Getenv("COD_FLASH_USB"), os.Getenv("COD_FLASH_FIXTURE"), os.Getenv("COD_FLASH_MT_CLIENT")
	if usb == "" || fixture == "" || client == "" {
		t.Skip("requires local flasher fixtures and portable Chromium")
	}
	for i, name := range []string{"Meshtastic", "MeshCore"} {
		t.Run(name, func(t *testing.T) {
			p := newPacks()
			p.dir = usb
			dir := t.TempDir()
			d := &p.defs[i]
			d.Files = nil
			d.Android = d.Client // unrelated Android download is not part of this test
			source := usb
			clientPath := filepath.Join(usb, d.Client.name())
			if i == 0 {
				source = fixture
				clientPath = client
			}
			for dst, src := range map[string]string{webPath(i): filepath.Join(source, webPath(i)), d.Client.name(): clientPath} {
				b, e := os.ReadFile(src)
				if e != nil {
					t.Fatal(e)
				}
				f := filepath.Join(dir, dst)
				if e = os.MkdirAll(filepath.Dir(f), 0700); e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(f, b, 0600); e != nil {
					t.Fatal(e)
				}
			}
			if e := p.prepare(i, dir, false, func() {}); e != nil {
				t.Fatal(e)
			}
			defer p.stop(i)
			p.states[i].Ready = true
			// Observe the real handler without modifying its response or the flasher.
			loaded := make(chan struct{})
			var once sync.Once
			handler := p.servers[i].Handler
			host := strings.TrimSuffix(strings.TrimPrefix(p.states[i].URL, "http://"), "/")
			probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Host = host
				handler.ServeHTTP(w, r)
				if strings.HasSuffix(r.URL.Path, ".js") {
					once.Do(func() { close(loaded) })
				}
			}))
			defer probe.Close()
			p.states[i].URL = probe.URL + "/"
			defer p.closeFlashBrowser()
			if code := p.launchFlash(i, func() {}); code != 200 {
				t.Fatal("launch", code)
			}
			if p.launchFlash(i, func() {}) != http.StatusConflict {
				t.Fatal("second window allowed")
			}
			select {
			case <-loaded:
				t.Log("Web Serial probe passed and flasher JavaScript requested")
			case <-time.After(12 * time.Second):
				t.Fatal("flasher script not requested")
			}
		})
	}
}

// Exercise the real pinned flashers in the locally installed browsers using
// disposable Playwright profiles. Never request a port or write firmware.
func TestT16OfflineBrowserFlashers(t *testing.T) {
	usb, fixture, client := os.Getenv("COD_T16_USB"), os.Getenv("COD_FLASH_FIXTURE"), os.Getenv("COD_FLASH_MT_CLIENT")
	if usb == "" || fixture == "" || client == "" {
		t.Skip("requires offline local fixtures")
	}
	p := newPacks()
	args := []string{"../../tests/m7-radio.mjs"}
	for i := range p.defs {
		dir := t.TempDir()
		d := &p.defs[i]
		d.Files = nil
		d.Android = d.Client
		source := usb
		clientPath := filepath.Join(usb, d.Client.name())
		if i == 0 {
			source = fixture
			clientPath = client
		}
		for dst, src := range map[string]string{webPath(i): filepath.Join(source, webPath(i)), d.Client.name(): clientPath} {
			b, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(dir, dst)
			if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(dest, b, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.prepare(i, dir, false, func() {}); err != nil {
			t.Fatal(err)
		}
		defer p.stop(i)
		args = append(args, p.states[i].URL, p.states[i].ClientURL)
	}
	c := exec.CommandContext(t.Context(), "node", args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
}
