package main

import (
	"carryondrive/internal/library"
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"
)

// All navigation targets come from the already verified local pack server.
type flashWindow struct {
	index                 int
	key                   string
	ready, done, finished chan struct{}
	cancel                context.CancelFunc
	once                  sync.Once
}

func portableBrowser(dir string) bool {
	pkg, ok := library.ChromiumPackage(runtime.GOOS, runtime.GOARCH)
	if !ok {
		return false
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return false
	}
	defer root.Close()
	st, e := root.Lstat(pkg.Path())
	return e == nil && st.Mode().IsRegular() && st.Size() == pkg.Size
}
func (p *packs) closeFlashBrowser() {
	p.Lock()
	p.closing = true
	f := p.window
	p.Unlock()
	if f != nil {
		f.cancel()
		<-f.finished
	}
}
func (p *packs) launchFlash(i int, ping func()) int {
	p.Lock()
	if i < 0 || i >= len(p.states) || p.closing || p.window != nil || p.states[i].Busy || !p.states[i].Ready || p.servers[i] == nil || p.states[i].URL == "" {
		p.Unlock()
		return http.StatusConflict
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &flashWindow{i, rand.Text(), make(chan struct{}), make(chan struct{}), make(chan struct{}), cancel, sync.Once{}}
	p.window = f
	target := p.states[i].URL + "__carryon/" + f.key
	p.Unlock()
	result := make(chan int, 1)
	go func() {
		defer func() { cancel(); p.Lock(); p.window = nil; p.Unlock(); close(f.finished) }()
		prep, stop := context.WithTimeout(ctx, 2*time.Minute)
		exe, remove, err := prepareChromium(prep, p.dir)
		stop()
		defer remove()
		if err != nil || ctx.Err() != nil {
			result <- 503
			return
		}
		// Always isolate the flasher from external networking, even in online mode.
		cleanup, ok := startApp(exe, target, f.ready, ctx.Done(), func() { close(f.done) }, 35*time.Second, true)
		if !ok {
			result <- 503
			return
		}
		defer cleanup()
		if ctx.Err() != nil {
			result <- 503
			return
		}
		result <- 200
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-f.done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				ping()
			}
		}
	}()
	return <-result
}

// Probe inside the new Chromium window. Never request device permissions here.
func (p *packs) probeFlash(i int, w http.ResponseWriter, r *http.Request) bool {
	p.Lock()
	f := p.window
	p.Unlock()
	if f == nil || f.index != i || r.Method != "GET" {
		return false
	}
	if r.URL.Path == "/__carryon/"+f.key {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, `<!doctype html><meta charset=utf-8><title>%s</title><p>Web Serial controleren…</p><script>
 const supported=isSecureContext && typeof navigator.serial?.requestPort==='function';
 if(supported)location.replace('/?carryon='+location.pathname.split('/').pop());
 else document.querySelector('p').textContent='Web Serial is niet beschikbaar. Sluit dit venster en kies een geschikte browser.';
 </script>`, []string{"Meshtastic", "MeshCore"}[i])
		return true
	}
	if r.URL.Path == "/" && r.URL.Query().Get("carryon") == f.key {
		f.once.Do(func() { close(f.ready) })
	}
	return false
}
