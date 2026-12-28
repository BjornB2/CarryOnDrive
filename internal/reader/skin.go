package reader

import (
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Extend static assets from the pinned reader at runtime. Never use ZIM content.
//
//go:embed toolbar.css
var toolbarCSS string

//go:embed results.css
var resultsCSS string

//go:embed article.css
var articleCSS string

//go:embed results.js
var resultsJS string

const resourceEnv = "KIWIX_SERVE_CUSTOMIZED_RESOURCES"
const marker = "--carryondrive-reader"

var theme struct {
	sync.Mutex
	styles map[string]string
}

func resource(base, path string) (string, error) {
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(base + path)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("resource %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if len(b) >= 512<<10 {
		return "", os.ErrInvalid
	}
	return string(b), err
}

func styles(base string) map[string]string {
	html, err := resource(base, "/viewer")
	if err != nil {
		return nil
	}
	for _, key := range []string{"kiwixtoolbar", "kiwixsearchbox", "kiwix_centered", "content_iframe", "skin/taskbar.css"} {
		if !strings.Contains(html, key) {
			return nil
		}
	}
	bar, err := resource(base, "/skin/taskbar.css")
	if err != nil || !strings.Contains(bar, "#kiwixtoolbar") || !strings.Contains(bar, "#kiwixsearchbox") {
		return nil
	}
	files := map[string]string{"taskbar.css": bar + "\n" + toolbarCSS}
	if strings.Contains(html, "skin/viewer.js") {
		if js, e := resource(base, "/skin/viewer.js"); e == nil && strings.Contains(js, "content_iframe") && !strings.Contains(js, base) {
			files["viewer.js"] = js + "\n;" + resultsJS
			files["cod-results.css"] = resultsCSS
			files["cod-article.css"] = articleCSS
		}
	}
	return files
}

// StartViewer decorates interactive sessions only. All readers in a launcher
// process use the same pinned binary. Re-discover its styles after a restart.
func StartViewer(root, file string) (*Server, error) {
	theme.Lock()
	defer theme.Unlock()
	if theme.styles == nil {
		original, err := Start(root, file)
		if err != nil {
			return nil, err
		}
		base, _, _ := strings.Cut(original.URL, "/viewer#")
		theme.styles = styles(base)
		if len(theme.styles) == 0 {
			theme.styles = map[string]string{}
			return original, nil
		}
		original.Close()
	}
	if len(theme.styles) > 0 {
		if s := customViewer(root, file, theme.styles); s != nil {
			return s, nil
		}
	}
	return Start(root, file)
}

func customViewer(root, file string, files map[string]string) *Server {
	dir, err := os.MkdirTemp("", "carryondrive-reader-")
	if err != nil {
		return nil
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	var config strings.Builder
	for name, css := range files {
		if os.WriteFile(filepath.Join(dir, name), []byte(css), 0600) != nil {
			return nil
		}
		mime := "text/css"
		if name == "viewer.js" {
			mime = "application/javascript"
		}
		fmt.Fprintf(&config, "/skin/%s %s %s\n", name, mime, name)
	}
	if os.WriteFile(filepath.Join(dir, "resources.txt"), []byte(config.String()), 0600) != nil {
		return nil
	}
	s, err := start(root, file, dir)
	if err != nil {
		return nil
	}
	base, _, _ := strings.Cut(s.URL, "/viewer#")
	css, err := resource(base, "/skin/taskbar.css")
	if err != nil || !strings.Contains(css, marker) {
		s.Close()
		return nil
	}
	keep = true
	return s
}
