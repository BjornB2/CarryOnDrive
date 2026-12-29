// Package reader runs the pinned platform Kiwix binary as an isolated local viewer.
package reader

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Server struct {
	URL  string
	cmd  *exec.Cmd
	done chan struct{}
	stop sync.Once
}

func (s *Server) Close() {
	if s == nil {
		return
	}
	s.stop.Do(func() { _ = s.cmd.Process.Kill(); <-s.done })
}

func (s *Server) Alive() bool {
	if s == nil {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Check validates the OS-specific executable before any content is opened.
func Check(root string) error {
	return native.check(root)
}
func (p packageSpec) check(root string) error {
	if p.file == "" {
		return unsupported
	}
	dir := filepath.Join(root, "Apps")
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() {
		return errors.New("De map Apps ontbreekt of is ongeldig")
	}
	name := filepath.Join(dir, p.file)
	info, e = os.Lstat(name)
	if e != nil || !info.Mode().IsRegular() || info.Size() != p.installedSize {
		return errors.New("Kiwix ontbreekt of heeft een onbekende versie")
	}
	f, e := os.Open(name)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return e
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != p.digest {
		return errors.New("Kiwix-integriteitscontrole mislukt")
	}
	return nil
}

// Keep the signed-off ZIP on the drive. Extract only its viewer and ICU DLLs
// to a fresh local directory so unrelated drive DLLs are never loaded as ICU.
func (p packageSpec) unpackWindows(root string) (string, error) {
	f, e := os.Open(filepath.Join(root, "Apps", p.file))
	if e != nil {
		return "", e
	}
	defer f.Close()
	blob, e := io.ReadAll(io.LimitReader(f, p.size+1))
	if e != nil {
		return "", e
	}
	if int64(len(blob)) != p.size || fmt.Sprintf("%x", sha256.Sum256(blob)) != p.sha {
		return "", errors.New("Kiwix-integriteitscontrole mislukt")
	}
	ar, e := zip.NewReader(bytes.NewReader(blob), p.size)
	if e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp("", "carryon-kiwix-*")
	if e != nil {
		return "", e
	}
	for _, name := range []string{"kiwix-serve.exe", "icudt74.dll", "icuuc74.dll", "icuin74.dll", "icuio74.dll", "icutu74.dll"} {
		src, err := ar.Open(name)
		if err != nil {
			os.RemoveAll(dir)
			return "", err
		}
		dst, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err == nil {
			_, err = io.Copy(dst, src)
			err = errors.Join(err, dst.Close())
		}
		err = errors.Join(err, src.Close())
		if err != nil {
			os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}

// Start only accepts an already validated local ZIM. Never pass a browser-supplied path.
func Start(root, filename string) (*Server, error) {
	return start(root, filename, "")
}
func start(root, filename, skin string) (*Server, error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(filename) || filepath.Ext(filename) != ".zim" {
		return nil, os.ErrInvalid
	}
	rel, e := filepath.Rel(root, filename)
	if e != nil || !filepath.IsLocal(rel) {
		return nil, os.ErrInvalid
	}
	p := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		p = filepath.Join(p, part)
		info, e := os.Lstat(p)
		if e != nil || info.Mode()&os.ModeSymlink != 0 || p == filename && !info.Mode().IsRegular() {
			return nil, os.ErrInvalid
		}
	}
	return startFile(root, filename, skin)
}

// Probe only gets a path to a verified file selected by the storage layer.
func Probe(root, filename string) error {
	s, err := startFile(root, filename, "")
	if err == nil {
		s.Close()
	}
	return err
}
func startFile(root, filename, skin string) (*Server, error) {
	if e := Check(root); e != nil {
		return nil, e
	}
	if prerequisite := CheckPrerequisite(); prerequisite.Required && !prerequisite.Ready {
		return nil, ErrPrerequisiteMissing
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	host := ln.Addr().String()
	port := ln.Addr().(*net.TCPAddr).Port
	prefix := "/" + rand.Text()
	base := "http://" + host + prefix
	book := url.PathEscape(strings.ToLower(strings.TrimSuffix(filepath.Base(filename), ".zim")))
	exe := filepath.Join(root, "Apps", native.file)
	cleanup := func() {}
	if native.file == native.archive {
		dir, err := native.unpackWindows(root)
		if err != nil {
			ln.Close()
			return nil, err
		}
		exe = filepath.Join(dir, "kiwix-serve.exe")
		cleanup = func() { _ = os.RemoveAll(dir) }
	}
	cmd := exec.Command(exe, "--address=127.0.0.1", "--port="+strconv.Itoa(port), "--urlRootLocation="+prefix, "--blockexternal", "--nolibrarybutton", "--attachToProcess="+strconv.Itoa(os.Getpid()), filename)
	cmd.Dir = filepath.Dir(exe)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, resourceEnv+"=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if skin != "" {
		cmd.Dir = skin
		cmd.Env = append(cmd.Env, resourceEnv+"=resources.txt")
	}
	if e = ln.Close(); e != nil {
		cleanup()
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		cleanup()
		return nil, e
	}
	server := &Server{URL: base + "/viewer#" + book, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		cleanup()
		if skin != "" {
			os.RemoveAll(skin)
		}
		close(server.done)
	}()
	client := http.Client{Timeout: 700 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-server.done:
			return nil, errors.New("Kiwix kon dit ZIM-bestand niet openen")
		case <-time.After(60 * time.Millisecond):
		}
		res, e := client.Get(base + "/content/" + book)
		if e == nil {
			res.Body.Close()
			if res.StatusCode >= 200 && res.StatusCode < 400 && server.Alive() {
				return server, nil
			}
		}
	}
	server.Close()
	return nil, errors.New("Kiwix reageert niet op het lokale adres")
}
func Available(root string) bool { return Check(root) == nil }
