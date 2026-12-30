package main

import (
	"archive/zip"
	"bytes"
	"carryondrive/internal/library"
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

//go:embed pack-index.zip
var bundle []byte

type asset struct {
	Name, Tag, URL, Digest string
	Size                   int64
}

func (a asset) name() string { return "LoRa/" + a.Tag + "/" + path.Base(a.URL) }
func (a asset) valid(b []byte) bool {
	return int64(len(b)) == a.Size && fmt.Sprintf("sha256:%x", sha256.Sum256(b)) == a.Digest
}

type firmwarePack struct {
	Versions map[string][]string
	Android  asset
	Store    string
	Client   asset
	Revision string
	Web      []asset
	Files    []asset
	Bytes    int64
}
type packState struct {
	BrowserBytes                  int64
	BrowserInstallers             []wiki.Book
	Chromium, ChromiumBusy        bool
	Alternative                   string
	Firmware                      string
	APKURL, Store, AndroidVersion string
	APKSize                       int64
	ClientURL, ClientVersion      string
	Present                       bool
	Action, Revision              string
	Total, Done                   int64
	Busy, Ready, Failed           bool
	URL                           string
}
type packs struct {
	window              *flashWindow
	closing             bool
	latest, live, other [2]generation
	dir                 string
	clients             [2]*radioServers
	sync.Mutex
	servers      [2]*http.Server
	states       [2]packState
	defs         []firmwarePack
	web          *zip.Reader
	offers       map[string]generation
	offerManual  map[string]bool
	offerRecords []radioOfferRecord
	saveOffers   func([]byte) error
}

func newPacks() *packs { return packsFrom(nil) }
func packsFrom(index []byte) *packs {
	z, e := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if e != nil {
		panic(e)
	}
	p := &packs{web: z}
	b, e := fs.ReadFile(z, "packs.json")
	if e != nil {
		panic(e)
	}
	if len(index) > 0 {
		b = index
	}
	if json.Unmarshal(b, &p.defs) != nil || len(p.defs) != 2 {
		panic("invalid packs")
	}
	for i, x := range p.defs {
		tags := x.Versions[[]string{"firmware", "companion"}[i]]
		var labels []string
		for _, tag := range tags {
			tag = strings.TrimPrefix(strings.TrimPrefix(tag, "companion-"), "v")
			parts := strings.Split(tag, ".")
			labels = append(labels, strings.Join(parts[:min(3, len(parts))], "."))
		}
		p.states[i].Firmware = strings.Join(labels, " · ")
		p.states[i].ClientVersion = x.Client.Name
		p.states[i].APKURL = x.Android.URL
		p.states[i].Store = x.Store
		p.states[i].AndroidVersion = x.Android.Name
		p.states[i].APKSize = x.Android.Size
		p.states[i].Total = x.Bytes
		p.states[i].Revision = x.Revision
	}
	return p
}
func (p *packs) api(l *library.Library, w http.ResponseWriter, r *http.Request, ping func(), manager *library.Kiwix) {
	qid := r.URL.Query().Get("id")
	op := r.URL.Query().Get("action")
	// Inventory only. The normal check also starts hardware web services.
	if op == "inventory" {
		p.Lock()
		defer p.Unlock()
		rows := []wiki.Book{}
		for i := range p.defs {
			g := p.selected(i, p.dir)
			root, err := os.OpenRoot(g.dir)
			if err != nil {
				http.Error(w, "LoRa inventory unavailable", 409)
				return
			}
			file, err := root.Lstat(webPath(i))
			root.Close()
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				http.Error(w, "LoRa inventory unavailable", 409)
				return
			}
			if !file.Mode().IsRegular() || file.Size() == 0 {
				continue
			}
			b := p.book(i)
			b.ID = "radio:" + b.Title
			b.Title += " Webflasher"
			b.Date = ""
			b.Size = file.Size()
			rows = append(rows, b)
		}
		json.NewEncoder(w).Encode(rows)
		return
	}
	if qid != "0" && qid != "1" && qid != "" {
		w.WriteHeader(400)
		return
	}
	index := 0
	if qid == "1" {
		index = 1
	}
	if op == "chromium" {
		if qid == "" {
			w.WriteHeader(400)
			return
		}
		if status := p.launchFlash(index, ping); status != 200 {
			w.WriteHeader(status)
			return
		}
		op = ""
	}
	books := p.radioBooksSnapshot()
	if op == "install" || op == "update" {
		if e := manager.StartBatch([]string{books[index].ID}); e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		op = ""
	}
	browserBytes, installers := manager.RadioBrowsers()
	queued := [2]bool{}
	for _, b := range manager.State().Queue {
		for j := range queued {
			if b.ID == books[j].ID {
				queued[j] = true
			}
		}
	}
	if queued[index] && (op == "remove" || op == "switch") {
		w.WriteHeader(409)
		return
	}
	if queued[index] && op == "check" {
		op = ""
	}
	p.Lock()
	defer p.Unlock()
	q := r.URL.Query()
	i := 0
	switch q.Get("id") {
	case "1":
		i = 1
	case "", "0":
	default:
		w.WriteHeader(400)
		return
	}
	action := op
	switch action {
	case "", "check", "install", "update", "remove", "switch":
	default:
		w.WriteHeader(400)
		return
	}
	s := &p.states[i]
	if action != "" && !(action == "check" && (s.Busy || s.Ready)) {
		st := l.Status()
		mutate := action != "check"
		if (p.window != nil && p.window.index == i && mutate) || s.Busy || st.Detached || mutate && (st.Mode != "write" || p.states[1-i].Busy) || action == "remove" && q.Get("confirm") != s.Revision || action == "switch" && (p.other[i].dir == "" || q.Get("confirm") != p.other[i].def.Revision) {
			w.WriteHeader(409)
			return
		}
		selected := p.selected(i, st.Path)
		alternative := p.other[i]
		s.Busy = true
		s.Failed = false
		s.Done = 0
		s.Action = action
		go func() {
			var err error
			if action == "remove" {
				err = p.remove(i, selected.dir, ping)
			} else if action == "switch" {
				err = p.switchGeneration(i, alternative, ping)
			} else {
				err = p.prepare(i, st.Path, mutate, ping)
			}
			p.Lock()
			defer p.Unlock()
			s.Busy = false
			s.Action = ""
			s.Ready = action != "remove" && (err == nil || s.URL != "")
			s.Failed = err != nil && mutate
			if action == "remove" && err == nil {
				s.Present = false
				s.Done = 0
			}
		}()
	}
	rows := p.states
	available := portableBrowser(p.dir)
	for j := range rows {
		rows[j].Chromium = available
		rows[j].BrowserBytes = browserBytes
		rows[j].BrowserInstallers = installers
		rows[j].ChromiumBusy = p.window != nil
	}
	for j, g := range p.other {
		rows[j].Alternative = g.def.Revision
	}
	for j, in := range queued {
		if in && !rows[j].Busy {
			rows[j].Busy = true
			rows[j].Action = "queued"
		}
	}
	json.NewEncoder(w).Encode(rows)
}
func (p *packs) stop(i int) {
	if p.servers[i] != nil {
		p.servers[i].Close()
		p.servers[i] = nil
	}
	p.states[i].URL = ""
	if c := p.clients[i]; c != nil {
		c.server.Close()
		p.clients[i] = nil
	}
	p.states[i].ClientURL = ""
}
func (p *packs) remove(i int, dir string, ping func()) error {
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	p.Lock()
	p.stop(i)
	p.Unlock()
	dirs := map[string]bool{}
	d := p.selected(i, dir).def
	names := []string{webPath(i) + ".revision", webPath(i), d.Android.name(), d.Client.name()}
	dirs[path.Dir(d.Client.name())] = true
	for _, a := range d.Files {
		names = append(names, a.name())
		dirs[path.Dir(a.name())] = true
	}
	for _, name := range names {
		ping()
		for _, suffix := range []string{"", ".part"} {
			if err := root.Remove(name + suffix); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	for dir := range dirs {
		_ = root.Remove(dir)
	}
	_ = root.Remove("LoRa")
	return nil
}
func readAsset(root *os.Root, a asset) ([]byte, error) {
	f, e := root.Open(a.name())
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, a.Size+1))
	if e != nil || !a.valid(b) {
		return nil, fs.ErrInvalid
	}
	return b, nil
}
func downloadAsset(ctx context.Context, a asset) ([]byte, error) {
	c := http.Client{Timeout: 10 * time.Minute}
	req, e := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
	if e != nil {
		return nil, e
	}
	res, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fs.ErrInvalid
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, a.Size+1))
	if e != nil || !a.valid(b) {
		return nil, fs.ErrInvalid
	}
	return b, nil
}
func fetchAsset(root *os.Root, a asset) ([]byte, error) {
	return fetchWithContext(context.Background(), root, a)
}
func fetchWithContext(ctx context.Context, root *os.Root, a asset) ([]byte, error) {
	b, e := downloadAsset(ctx, a)
	if e != nil {
		return nil, e
	}
	if e = root.MkdirAll(path.Dir(a.name()), 0755); e != nil {
		return nil, e
	}
	tmp := a.name() + ".part"
	if e = root.WriteFile(tmp, b, 0600); e != nil {
		return nil, e
	}
	return b, root.Rename(tmp, a.name())
}

type member struct {
	a    asset
	file string
}

func (p *packs) prepare(i int, dir string, install bool, ping func()) error {
	return p.prepareContext(context.Background(), i, dir, install, ping)
}
func (p *packs) prepareContext(ctx context.Context, i int, dir string, install bool, ping func()) error {
	p.Lock()
	g := p.selected(i, dir)
	if install {
		g = p.target(i, dir)
	}
	p.Unlock()
	return p.prepareWith(ctx, i, g, install, ping)
}
func (p *packs) radioBooksSnapshot() [2]wiki.Book {
	p.Lock()
	defer p.Unlock()
	return [2]wiki.Book{p.book(0), p.book(1)}
}
func (p *packs) prepareGeneration(i int, g generation, install bool, ping func()) error {
	return p.prepareWith(context.Background(), i, g, install, ping)
}
func (p *packs) prepareWith(ctx context.Context, i int, g generation, install bool, ping func()) error {
	dir := g.dir
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	files := map[string]member{}
	d := g.def
	progress := func(n int64) { ping(); p.Lock(); p.states[i].Done += n; p.states[i].Present = true; p.Unlock() }
	web, webErr := loadWeb(root, i, d)
	if _, err := root.Stat(webPath(i)); err == nil {
		progress(0)
	}
	if webErr == nil {
		for _, a := range d.Web {
			progress(a.Size)
		}
	}
	if install {
		if err := installFirmware(ctx, root, i, d, progress); err != nil {
			return err
		}
	}
	client, clientErr := readAsset(root, d.Client)
	if clientErr == nil && !install {
		progress(d.Client.Size)
	}
	hasAPK := verifiedRadioAsset(root, d.Android)
	if hasAPK && !install {
		progress(d.Android.Size)
	}
	complete := clientErr == nil && hasAPK
	for _, a := range d.Files {
		ping()
		info, err := root.Stat(a.name())
		if err != nil || !info.Mode().IsRegular() || info.Size() != a.Size {
			complete = false
			continue
		}
		if i == 0 {
			f, err := root.Open(a.name())
			if err != nil {
				return err
			}
			z, e := zip.NewReader(f, a.Size)
			f.Close()
			if e != nil {
				return e
			}
			for _, f := range z.File {
				if f.Mode().IsRegular() {
					files["firmware/"+a.Tag[1:]+"/"+path.Base(f.Name)] = member{a, f.Name}
				}
			}
		} else {
			files["firmware/"+a.Tag+"/"+path.Base(a.URL)] = member{a, ""}
		}
		if !install {
			progress(a.Size)
		}
	}
	if !complete {
		return fs.ErrNotExist
	}
	if webErr != nil && install {
		if e := installWebContext(ctx, root, i, d, progress); e != nil {
			return e
		}
		web, webErr = loadWeb(root, i, d)
	}
	if webErr != nil {
		return webErr
	}
	metadataPath := "localapi/github/firmware/list"
	if i == 1 {
		metadataPath = "releases"
	}
	if _, _, err := p.radioReleaseOverlay(i, g, metadataPath); err != nil {
		return err
	}
	p.Lock()
	defer p.Unlock()
	if p.states[i].URL != "" && p.states[i].Action != "update" && p.states[i].Action != "switch" {
		return nil
	}
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return e
	}
	c := new(radioServers)
	url, err := c.start([]string{"meshtastic-web", "meshcore-web"}[i], bytes.NewReader(client), d.Client.Size)
	if err != nil {
		ln.Close()
		return err
	}
	if p.states[i].Action == "switch" || p.states[i].Action == "update" {
		if p.states[i].Action == "update" {
			if err := root.WriteFile(webPath(i)+".revision", []byte(d.Revision), 0600); err != nil {
				c.server.Close()
				ln.Close()
				return err
			}
		}
		if err := p.saveChoice(i, g); err != nil {
			c.server.Close()
			ln.Close()
			return err
		}
		if p.states[i].Action == "switch" {
			p.other[i] = p.live[i]
			p.setLive(i, g)
		}
	}
	p.stop(i)
	p.clients[i] = c
	p.states[i].ClientURL = url
	host := ln.Addr().String()
	p.states[i].URL = "http://" + host + "/"
	static, _ := fs.Sub(p.web, fmt.Sprint(i))
	srv := http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Method != "GET" && r.Method != "HEAD" || r.Header.Get("Sec-Fetch-Site") == "cross-site" && r.Header.Get("Sec-Fetch-Mode") != "navigate" {
			w.WriteHeader(403)
			return
		}
		ping()
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; worker-src 'self' blob:; connect-src 'self' blob:; frame-ancestors 'none'; object-src 'none'")
		if strings.HasPrefix(r.URL.Path, "/__carryon/") || r.URL.Path == "/" && r.URL.RawQuery != "" {
			if p.probeFlash(i, w, r) {
				return
			}
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		// Firmware archives may themselves contain upstream manifests. Reviewed,
		// generation-bound indexes always take precedence over raw ZIP members.
		if overlay, ok, err := p.radioReleaseOverlay(i, g, name); err != nil {
			http.Error(w, "Radio release metadata unavailable", http.StatusConflict)
			return
		} else if ok {
			if path.Ext(name) == "" {
				w.Header().Set("Content-Type", "application/json")
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(overlay))
			return
		}
		if m, ok := files[name]; ok {
			root, e := os.OpenRoot(dir)
			if e != nil {
				w.WriteHeader(503)
				return
			}
			defer root.Close()
			b, e := readAsset(root, m.a)
			if e != nil {
				w.WriteHeader(409)
				return
			}
			if m.file != "" {
				z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
				if e != nil {
					w.WriteHeader(500)
					return
				}
				b, e = fs.ReadFile(z, m.file)
				if e != nil {
					w.WriteHeader(404)
					return
				}
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
			return
		}
		b, found := web[name]
		var e error
		if !found {
			b, e = fs.ReadFile(static, name)
		}
		if e != nil {
			http.NotFound(w, r)
			return
		}
		if path.Ext(name) == "" {
			w.Header().Set("Content-Type", "application/json")
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
	})}
	p.servers[i] = &srv
	go srv.Serve(ln)
	return nil
}

// Limit parallel requests to the smaller MeshCore files. Meshtastic ZIPs can exceed 150 MB.
func installFirmware(ctx context.Context, root *os.Root, i int, d firmwarePack, progress func(int64)) error {
	n := 1
	if i == 1 {
		n = 5
	}
	var g sync.WaitGroup
	jobs := make(chan asset)
	var once sync.Once
	var failure error
	done := make(chan struct{})
	for range n {
		g.Go(func() {
			for a := range jobs {
				if _, e := readAsset(root, a); e != nil {
					for range 3 {
						if _, e = fetchWithContext(ctx, root, a); e == nil {
							break
						}
					}
					if e != nil {
						once.Do(func() { failure = fmt.Errorf("%s: %w", a.name(), e); close(done) })
						return
					}
				}
				progress(a.Size)
			}
		})
	}
send:
	for _, a := range append([]asset{d.Client, d.Android}, d.Files...) {
		select {
		case jobs <- a:
		case <-done:
			break send
		}
	}
	close(jobs)
	g.Wait()
	return failure
}

func (p *packs) apk(w http.ResponseWriter, r *http.Request, dir string) {
	i := 0
	switch r.PostForm.Get("id") {
	case "1":
		i = 1
	case "0":
	default:
		w.WriteHeader(400)
		return
	}
	p.Lock()
	g := p.selected(i, dir)
	dir = g.dir
	ready := p.states[i].Ready && !p.states[i].Busy
	p.Unlock()
	if !ready {
		w.WriteHeader(409)
		return
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	defer root.Close()
	a := g.def.Android
	f, e := root.Open(a.name())
	if e != nil {
		w.WriteHeader(404)
		return
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, a.Size+1))
	if e != nil || n != a.Size || fmt.Sprintf("sha256:%x", h.Sum(nil)) != a.Digest {
		w.WriteHeader(409)
		return
	}
	name := []string{"Meshtastic", "MeshCore"}[i] + "-" + a.Name + ".apk"
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	http.ServeContent(w, r, name, time.Time{}, f)
}

func (p *packs) book(i int) wiki.Book {
	id := radioBook(i, p.defs[i], false).ID
	return radioBook(i, p.defs[i], p.offerManual[id])
}
func (p *packs) Resolve(id string) (wiki.Book, bool) {
	p.Lock()
	defer p.Unlock()
	for i := range p.defs {
		if b := p.book(i); b.ID == id {
			return b, true
		}
	}
	if g, ok := p.offers[id]; ok {
		i := 0
		if strings.HasPrefix(id, "radio:MeshCore:") {
			i = 1
		}
		return radioBook(i, g.def, p.offerManual[id]), true
	}
	return wiki.Book{}, false
}
func (p *packs) Updates(free int64) []library.Update {
	p.Lock()
	defer p.Unlock()
	var out []library.Update
	for i := range p.defs {
		g := p.selected(i, p.dir)
		root, e := os.OpenRoot(g.dir)
		if e != nil {
			continue
		}
		defer root.Close()
		b := p.book(i)
		if p.other[i].def.Revision == b.Date {
			continue
		}
		if _, e := root.Stat(webPath(i)); e != nil {
			continue
		}
		data, e := root.ReadFile(webPath(i) + ".revision")
		if os.IsNotExist(e) {
			data = embeddedRevision(root, i)
		}
		if len(data) == 0 || len(data) > 256 || string(data) == b.Date {
			continue
		}
		old := b
		old.Date = string(data)
		old.ID = ""
		old.Size = 0
		out = append(out, library.Update{Old: old, New: b, Space: transfer.Plan(b.Size, 0, free, 2<<20)})
	}
	return out
}
func (p *packs) Install(ctx context.Context, id string, report func(int64)) error {
	p.Lock()
	i := 0
	if strings.HasPrefix(id, "radio:MeshCore:") {
		i = 1
	}
	g := p.target(i, p.dir)
	if id != p.book(i).ID {
		var ok bool
		g, ok = p.offers[id]
		if !ok {
			p.Unlock()
			return fs.ErrInvalid
		}
	}
	s := &p.states[i]
	if s.Busy || (p.window != nil && p.window.index == i) {
		p.Unlock()
		return fs.ErrInvalid
	}
	s.Busy = true
	old := p.selected(i, p.dir)
	s.Action = "update"
	s.Done = 0
	s.Failed = false
	p.Unlock()
	base, err := os.OpenRoot(p.dir)
	if err == nil {
		if g.dir != p.dir {
			err = base.MkdirAll(fmt.Sprintf("LoRa/versions/%d/%s", i, g.def.Revision), 0755)
		}
		base.Close()
	}
	if err == nil {
		err = p.prepareWith(ctx, i, g, true, func() { p.Lock(); n := s.Done; p.Unlock(); report(n) })
	}
	p.Lock()
	if err == nil && g.dir != old.dir {
		if old.exists(i) {
			p.other[i] = old
		}
		p.setLive(i, g)
	}
	s.Busy = false
	s.Action = ""
	s.Failed = err != nil
	s.Ready = err == nil || s.URL != ""
	p.Unlock()
	return err
}

// Legacy installations already carry the revision inside the flasher archive.
func embeddedRevision(root *os.Root, i int) []byte {
	f, e := root.Open(webPath(i))
	if e != nil {
		return nil
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil
	}
	z, e := zip.NewReader(f, st.Size())
	if e != nil {
		return nil
	}
	r, e := z.Open("revision")
	if e != nil {
		return nil
	}
	defer r.Close()
	data, e := io.ReadAll(io.LimitReader(r, 13))
	if e != nil || len(data) != 12 {
		return nil
	}
	return data
}
