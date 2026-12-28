package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"

	"path"
	"strings"
	"sync"
	"time"
)

//go:embed fonts
var fonts embed.FS

// Serve verified client archives on separate origins, without access to the
// launcher's session, filesystem or API. No archive member is written to disk.
type radioServers struct {
	sync.Mutex
	urls   map[string]string
	server *http.Server
}

func (s *radioServers) start(id string, f interface {
	io.Reader
	io.ReaderAt
}, size int64) (string, error) {
	s.Lock()
	defer s.Unlock()
	if id != "meshtastic-web" && id != "meshcore-web" {
		return "", fs.ErrPermission
	}
	if url := s.urls[id]; url != "" {
		return url, nil
	}
	files := map[string][]byte{}
	left := int64(96 << 20)
	add := func(name string, r io.Reader) error {
		if !fs.ValidPath(name) || len(files) >= 2048 || files[name] != nil {
			return fs.ErrInvalid
		}
		data, e := io.ReadAll(io.LimitReader(r, left+1))
		if e != nil {
			return e
		}
		left -= int64(len(data))
		if left < 0 {
			return fs.ErrInvalid
		}
		files[name] = data
		return nil
	}
	if id == "meshcore-web" {
		z, e := zip.NewReader(f, size)
		if e != nil {
			return "", e
		}
		for _, item := range z.File {
			if !item.Mode().IsRegular() || !strings.HasPrefix(item.Name, "web/") {
				continue
			}
			r, e := item.Open()
			if e != nil {
				return "", e
			}
			e = add(strings.TrimPrefix(item.Name, "web/"), r)
			r.Close()
			if e != nil {
				return "", e
			}
		}
		files["assets/fonts/Roboto.ttf"], _ = fonts.ReadFile("fonts/Roboto.ttf")
		files["assets/fonts/Symbols.ttf"], _ = fonts.ReadFile("fonts/Symbols.ttf")
		// Flutter fetches fallback glyphs outside its manifest. Resolve the specific
		// Symbols font locally without enabling any external network access.
		files["index.html"] = bytes.Replace(files["index.html"], []byte("<head>"), []byte(`<head><script>
 const originalFetch = window.fetch.bind(window);
 window.fetch = (input,init) => {
 const url = typeof input === 'string' ? input : input.url || String(input);
 if(url.startsWith('https://tile.openstreetmap.org/'))return Promise.resolve(new Response(null,{status:404}));
 return originalFetch(url.startsWith('https://fonts.gstatic.com/s/notosanssymbols/') ? '/assets/fonts/Symbols.ttf' : input,init);
 };
 </script>`), 1)
		files["assets/FontManifest.json"] = bytes.Replace(files["assets/FontManifest.json"], []byte("["), []byte(`[{"family":"Roboto","fonts":[{"asset":"fonts/Roboto.ttf"}]},`), 1)
		// Use the CanvasKit bundled by the publisher instead of Google's CDN.
		files["index.html"] = bytes.Replace(files["index.html"], []byte("_flutter.loader.load({"), []byte("_flutter.loader.load({config:{canvasKitBaseUrl:'/canvaskit/'}, "), 1)
	} else {
		files["fonts/InterVariable.woff2"], _ = fonts.ReadFile("fonts/InterVariable.woff2")
		tr := tar.NewReader(f)
		for {
			h, e := tr.Next()
			if errors.Is(e, io.EOF) {
				break
			}
			if e != nil {
				return "", e
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			name := strings.TrimPrefix(h.Name, "./")
			if strings.HasSuffix(name, ".gz") {
				r, e := gzip.NewReader(tr)
				if e != nil {
					return "", e
				}
				e = add(strings.TrimSuffix(name, ".gz"), r)
				r.Close()
				if e != nil {
					return "", e
				}
			} else if e = add(name, tr); e != nil {
				return "", e
			}
		}
	}
	if len(files["index.html"]) == 0 {
		return "", fs.ErrInvalid
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return "", e
	}
	host := ln.Addr().String()
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Method != "GET" || r.Header.Get("Service-Worker") != "" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' blob:; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; font-src 'self' data:; worker-src 'self' blob:; object-src 'none'; frame-ancestors 'none'; form-action 'none'; base-uri 'self'")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" || (id == "meshtastic-web" && r.Header.Get("Sec-Fetch-Mode") == "navigate" && path.Ext(name) == "") {
			name = "index.html"
		}
		if strings.HasPrefix(name, "i18n/locales/nl/") {
			name = strings.Replace(name, "/nl/", "/nl-NL/", 1)
		}
		if strings.HasPrefix(name, "fonts/") && strings.HasSuffix(name, "OFL.txt") {
			http.ServeFileFS(w, r, fonts, name)
			return
		}
		b, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		w.Write(b)
	})}
	s.server = server
	go server.Serve(ln)
	if s.urls == nil {
		s.urls = map[string]string{}
	}
	s.urls[id] = "http://" + host + "/"
	return s.urls[id], nil
}
