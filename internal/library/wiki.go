package library

import (
	"bytes"
	"carryondrive/internal/reader"
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const cache = "Config/catalog/kiwix.xml"
const receipts = "Config/receipts/kiwix"

func bookPath(b wiki.Book) string {
	if b.Category == "wikipedia" {
		return "Library/Wikipedia/" + b.File
	}
	return "Library/" + b.Category + "/" + b.File
}

type Job struct {
	NextID                  string
	NextReceived            int64
	Cancelling              bool
	Speed, ETA              int64
	ID, Status, Error       string
	Received, Size, Checked int64
}
type Pending struct {
	wiki.Document
	Received int64
}
type WikiState struct {
	ReaderPrerequisite   reader.PrerequisiteStatus
	AppUpdate            *AppUpdateNotice
	DefinitionsRevision  int64
	RadioRestart         bool
	Retired              []wiki.Book
	Notifications        int
	Log                  UpdateLog
	Checking, Background bool
	PackageWarning       bool
	Failures             []Failure
	Audit                Audit
	External             *External
	Updates              []Update
	Policy               transfer.Policy
	CheckError           string
	Queue                []wiki.Book
	Pending              []Pending
	Books, Installed     []wiki.Book
	LocalApps            []wiki.Book
	Loose                []wiki.Book
	Reader, Writable     bool
	Job                  Job
	Updated              string
}
type Kiwix struct {
	readerPrerequisiteCancel  context.CancelFunc
	readerPrerequisiteBusy    bool
	readerPrerequisiteCheck   func() reader.PrerequisiteStatus
	readerPrerequisiteInstall func(context.Context) (bool, error)
	appUpdateStarted          bool
	appUpdateCancel           context.CancelFunc
	appReleaseFetch           func(context.Context) (string, error)
	startupCheck              bool
	searches                  chan struct{}
	network                   connectionControl
	cancelID                  string
	ahead                     *prefetch
	external                  *External
	verify                    func(context.Context, wiki.Book) (wiki.Document, []string, error)

	closing bool
	l       *Library
	mu      sync.Mutex
	state   WikiState
	docs    map[string]wiki.Document
	stop    context.CancelFunc
	wg      sync.WaitGroup
	viewer  *reader.Server
	viewing string
}

func NewKiwix(l *Library) *Kiwix {
	w := &Kiwix{searches: make(chan struct{}, 2), verify: func(ctx context.Context, b wiki.Book) (wiki.Document, []string, error) { return b.Verify(ctx) }, l: l, docs: map[string]wiki.Document{}}
	if l.state.Mode == "write" {
		if l.writer() == nil {
			_ = l.safe(ownApps+"/probe", true)
			_ = l.safe(looseDir+"/probe", true)
		}
		w.configure(l.Preferences().Connection)
	} else {
		w.configure("offline")
	}
	w.state = WikiState{Books: []wiki.Book{}, Installed: []wiki.Book{}, Job: Job{Status: "idle"}, Writable: l.writer() == nil, Reader: reader.Available(l.state.Path)}
	w.loadAppRelease()
	source := cache
	if _, e := l.root.Lstat(cache); errors.Is(e, fs.ErrNotExist) {
		source = "Config/catalog/wikipedia.xml"
	}
	if l.safe(source, false) == nil {
		if f, e := l.root.Open(source); e == nil {
			defer f.Close()
			if data, e := io.ReadAll(io.LimitReader(f, 12<<20)); e == nil {
				if books, e := wiki.Parse(data); e == nil {
					w.state.Books = books
					if info, e := f.Stat(); e == nil {
						w.state.Updated = info.ModTime().UTC().Format(time.RFC3339)
					}
				}
			}
		}
	}
	w.scan()
	w.restore()
	if len(w.state.Pending) > 0 {
		p := w.state.Pending[0]
		w.state.Job = Job{ID: p.ID, Status: "paused", Received: p.Received, Size: p.Size}
	}
	w.loadQueue()
	w.loadExternal()
	if w.state.Writable {
		_ = w.writeGuide(true)
	}
	return w
}

const jobs = "Updates/jobs/kiwix"
const latest = "Updates/wiki.json"

func (w *Kiwix) restore() {
	l := w.l
	w.state.Pending = nil
	paths := []string{latest}
	if l.safe(jobs+"/entry", false) == nil {
		entries, _ := fs.ReadDir(l.root.FS(), jobs)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				paths = append(paths, jobs+"/"+e.Name())
			}
		}
	}
	seen := map[string]bool{}
	for _, path := range paths {
		if l.safe(path, false) != nil {
			continue
		}
		data, e := l.read(path)
		var d wiki.Document
		if e != nil || json.Unmarshal(data, &d) != nil || !d.Valid() || seen[d.ID] || (path != latest && path != jobs+"/"+d.Digest+".json") {
			continue
		}
		if _, ok := w.docs[d.ID]; ok {
			continue
		}
		name := partial(d)
		if l.safe(name, false) != nil {
			continue
		}
		st, e := l.root.Lstat(name)
		if errors.Is(e, fs.ErrNotExist) && l.safe(bookPath(d.Book), false) == nil {
			st, e = l.root.Lstat(bookPath(d.Book))
			if e == nil && st.Size() != d.Size {
				continue
			}
		}
		if e == nil && st.Size() <= d.Size {
			seen[d.ID] = true
			w.state.Pending = append(w.state.Pending, Pending{d, st.Size()})
		}
	}
}
func partial(d wiki.Document) string { return "Updates/staging/" + d.Digest + ".part" }
func (w *Kiwix) scan() {
	w.docs = map[string]wiki.Document{}
	w.state.Installed = []wiki.Book{}
	w.scanReceipts(receipts)
	w.scanReceipts("Config/receipts/wikipedia")
	sort.Slice(w.state.Installed, func(i, j int) bool { return w.state.Installed[i].File < w.state.Installed[j].File })
}
func (w *Kiwix) scanReceipts(receipts string) {
	if w.l.safe(receipts+"/entry", false) != nil {
		return
	}
	entries, e := fs.ReadDir(w.l.root.FS(), receipts)
	if e != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") || entry.IsDir() {
			continue
		}
		b, e := w.l.read(receipts + "/" + entry.Name())
		var d wiki.Document
		if e != nil || json.Unmarshal(b, &d) != nil || !d.Valid() || entry.Name() != d.Digest+".json" {
			continue
		}
		name := bookPath(d.Book)
		if w.l.safe(name, false) != nil {
			continue
		}
		st, e := w.l.root.Lstat(name)
		if e != nil || st.Size() != d.Size {
			continue
		}
		if _, exists := w.docs[d.ID]; exists {
			continue
		}
		w.docs[d.ID] = d
		w.state.Installed = append(w.state.Installed, d.Book)
	}
}
func (w *Kiwix) State() WikiState {
	w.mu.Lock()
	defer w.mu.Unlock()
	state := w.state
	if a := w.ahead; a != nil {
		state.Job.NextID = a.id
		state.Job.NextReceived = a.received.Load()
	}
	state.Job.Cancelling = w.cancelID != ""
	return state
}
func (w *Kiwix) Refresh(ctx context.Context) error {
	return w.checkUpdates(ctx, false)
}
func (w *Kiwix) fetchCatalog(ctx context.Context) error {
	if e := w.l.writer(); e != nil {
		return e
	}
	ctx, release, e := w.onlineContext(ctx, "Kiwix")
	if e != nil {
		return e
	}
	defer release()
	return w.storeCatalogue(ctx)
}

// SetupCatalogue is a single explicit request during first run. It does not
// enable background connections or mark setup complete.
func (w *Kiwix) SetupCatalogue(ctx context.Context) error {
	if e := w.l.writer(); e != nil {
		return e
	}
	p, configured := w.l.LanguageSettings()
	if configured || p.Connection == "offline" {
		return errOffline
	}
	return w.storeCatalogue(ctx)
}
func (w *Kiwix) storeCatalogue(ctx context.Context) error {
	data, e := wiki.Fetch(ctx)
	if e != nil {
		return e
	}
	books, e := wiki.Parse(data)
	if e != nil {
		return e
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if e = w.l.save(cache, data); e != nil {
		return e
	}
	w.state.Books = books
	w.state.CheckError = ""
	w.state.Updated = time.Now().UTC().Format(time.RFC3339)
	return nil
}
func (w *Kiwix) InstallReader(ctx context.Context) error {
	if err := w.l.writer(); err != nil {
		return err
	}
	if w.l.Status().Free < 12_000_000 {
		return errors.New("Te weinig vrije ruimte voor de Kiwix-lezer.")
	}
	ctx, release, e := w.onlineContext(ctx, "Kiwix")
	if e != nil {
		return e
	}
	defer release()
	if err := reader.Install(ctx, w.l.state.Path); err != nil {
		return err
	}
	if err := reader.Check(w.l.state.Path); err != nil {
		return err
	}
	w.mu.Lock()
	w.state.Reader = true
	w.mu.Unlock()
	return nil
}
func (w *Kiwix) Pause() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.network.interrupted = ""
	w.network.waiting = ""
	w.network.retry = time.Time{}
	if w.stop != nil {
		w.stop()
	}
}
func (w *Kiwix) Close() {
	w.mu.Lock()
	w.closing = true
	if w.readerPrerequisiteCancel != nil {
		w.readerPrerequisiteCancel()
	}
	if w.network.cancel != nil {
		w.network.cancel()
	}

	w.mu.Unlock()
	w.Pause()
	w.wg.Wait()
	if w.viewer != nil {
		w.viewer.Close()
	}
}
func (w *Kiwix) launch() error {
	if w.closing || len(w.state.Queue) == 0 {
		return fs.ErrInvalid
	}
	b := w.state.Queue[0]
	if w.l.writer() != nil {
		return fs.ErrPermission
	}
	if !w.allowed(provider(b)) {
		w.pauseHead()
		if w.network.ctx != nil {
			w.network.waiting = b.ID
			w.network.retry = time.Now()
		}
		return nil
	}
	var prior Pending
	for _, p := range w.state.Pending {
		if p.ID == b.ID {
			prior = p
			b = p.Book
			break
		}
	}
	if p, ok := w.l.document(b.ID); ok {
		prior.Received = w.l.received(p)
	}
	parent := context.Background()
	if provider(b) != "" {
		parent = w.network.ctx
	}
	ctx, cancel := context.WithTimeout(parent, 24*time.Hour)
	w.stop = cancel
	w.state.Job = Job{ID: b.ID, Status: "downloading", Size: b.Size, Received: prior.Received}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()
		updated := false
		for _, u := range w.LibraryState().Updates {
			if u.New.ID == b.ID {
				updated = true
				break
			}
		}
		err := w.install(ctx, b, prior)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.stop = nil
		cancelled := w.cancelID == b.ID
		interrupted := w.network.interrupted == b.ID
		w.network.interrupted = ""
		w.cancelID = ""
		w.restore()
		if p, ok := w.l.document(b.ID); ok && err != nil {
			w.state.Job.Received = w.l.received(p)
		}
		var persistErr error
		switch {
		case err == nil:
			w.network.attempt = 0
			w.network.waiting = ""
			w.scan()
			w.state.Audit = Audit{}
			w.restore()
			w.state.Job.Status = "done"
			w.record(b, updated)
			if e := w.guide(); e != nil {
				w.state.Job.Error = "Leeswijzer kon niet worden bijgewerkt."
			}
			persistErr = w.saveQueue(w.state.Queue[1:])
		case cancelled:
			persistErr = w.cancelQueued(b.ID)
		case (!interrupted && (errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled))) || w.closing:
			w.state.Job.Status = "paused"
			return
		case interrupted || transportFailure(err) && provider(b) != "":
			w.pauseHead()
			if !interrupted {
				w.network.last = time.Time{}
			}
			if b.Format == "" || b.Category == "software" || b.Category == "maps" {
				w.network.waiting = b.ID
				w.network.retry = time.Now()
			} else {
				// Package transfers start over. Keep them for explicit retry and let other work proceed.
				if len(w.state.Queue) > 1 {
					failures := append(slices.Clone(w.state.Failures), Failure{Book: b, Error: err.Error()})
					if w.persist(w.state.Queue[1:], failures) == nil {
						w.pauseHead()
						_ = w.launch()
					}
				}
			}
			return
		default:
			failures := append(slices.Clone(w.state.Failures), Failure{Book: b, Error: err.Error()})
			persistErr = w.persist(w.state.Queue[1:], failures)
			if persistErr == nil {
				w.state.Job = Job{Status: "idle"}
			}
		}
		if persistErr != nil {
			w.state.Job.Status = "error"
			w.state.Job.Error = persistErr.Error()
			return
		}
		if len(w.state.Queue) > 0 {
			w.pauseHead()
			if !w.closing && (cancelled || !errors.Is(ctx.Err(), context.Canceled)) {
				w.launch()
			}
		}
	}()
	return nil
}
func (w *Kiwix) install(ctx context.Context, b wiki.Book, prior Pending) error {
	if strings.HasPrefix(b.ID, "document:") || strings.HasPrefix(b.ID, "radio:") {
		install := func(ctx context.Context, id string, progress func(int64)) error {
			var ahead *prefetch
			defer func() {
				if ahead != nil {
					ahead.stop()
					<-ahead.done
					w.mu.Lock()
					w.ahead = nil
					w.mu.Unlock()
				}
			}()
			started := false
			return w.l.installDocument(ctx, id, progress, func(n int64) {
				w.mu.Lock()
				defer w.mu.Unlock()
				w.state.Job.Status = "verifying"
				w.state.Job.Checked = n
				if !started {
					started = true
					ahead = w.beginNext(ctx, b.ID)
				}
			})
		}
		if strings.HasPrefix(b.ID, "radio:") {
			install = w.l.Radio.Install
		}
		var meter transfer.Meter
		return install(ctx, b.ID, func(n int64) {
			speed, eta := meter.Sample(time.Now(), n, b.Size)
			w.mu.Lock()
			defer w.mu.Unlock()
			w.state.Job.Speed = speed
			w.state.Job.ETA = eta
			w.state.Job.Received = n
			if n == b.Size {
				w.state.Job.Status = "verifying"
			}
		})
	}
	d, sources, e := w.verify(ctx, b)
	if e != nil {
		return e
	}
	if prior.ID != "" && (prior.Digest != d.Digest || prior.Size != d.Size) {
		return errors.New("De bron is gewijzigd. Het deelbestand blijft bewaard.")
	}
	l := w.l
	target := bookPath(d.Book)
	temp := partial(d)
	if e = l.writer(); e != nil {
		return e
	}
	for _, name := range []string{temp, target} {
		if e = l.safe(name, true); e != nil {
			return e
		}
	}
	data, e := json.Marshal(d)
	if e != nil {
		return e
	}
	if _, e = l.root.Lstat(target); errors.Is(e, fs.ErrNotExist) {
		// Keep earlier partial downloads discoverable when the active task changes.
		for _, p := range w.State().Pending {
			if p.ID == d.ID {
				continue
			}
			old, err := json.Marshal(p.Document)
			if err != nil {
				return err
			}
			if err = l.save(jobs+"/"+p.Digest+".json", old); err != nil {
				return err
			}
		}
		if e = l.save(latest, data); e != nil {
			return e
		}
		f, e := l.root.OpenFile(temp, os.O_RDWR|os.O_CREATE, 0600)
		if e != nil {
			return e
		}
		st, e := f.Stat()
		if e != nil {
			f.Close()
			return e
		}
		if l.Status().Free < d.Size-st.Size()+(2<<20) {
			f.Close()
			return errors.New("Onvoldoende schijfruimte voor deze editie en tijdelijke bestanden.")
		}
		w.mu.Lock()
		w.state.Job.Size = d.Size
		w.mu.Unlock()
		var meter transfer.Meter
		e = d.Download(ctx, f, sources, func(n int64) {
			speed, eta := meter.Sample(time.Now(), n, d.Size)
			w.mu.Lock()
			w.state.Job.Speed = speed
			w.state.Job.ETA = eta
			w.state.Job.Received = n
			w.mu.Unlock()
		})
		if e = errors.Join(e, f.Sync(), f.Close()); e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		w.mu.Lock()
		w.state.Job.Status = "verifying"
		w.mu.Unlock()
		if e = w.checkContext(ctx, temp, d); e != nil {
			if errors.Is(e, wiki.BadDigest) && l.writer() == nil {
				l.root.Rename(temp, temp+".invalid-"+time.Now().UTC().Format("20060102150405"))
			}
			return e
		}
		if reader.Available(l.state.Path) {
			if e = reader.Probe(l.state.Path, filepath.Join(l.state.Path, temp)); e != nil {
				return e
			}
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = l.writer(); e != nil {
			return e
		}
		if _, e = l.root.Lstat(target); !errors.Is(e, fs.ErrNotExist) {
			return fs.ErrExist
		}
		if e = l.root.Rename(temp, target); e != nil {
			return e
		}
	} else if e != nil {
		return e
	} else if e = w.check(target, d); e != nil {
		return e
	}
	if e = l.receipt(d); e != nil {
		return e
	}
	if l.writer() == nil {
		if raw, err := l.read(latest); err == nil && bytes.Equal(raw, data) {
			l.root.Remove(latest)
		}
		if l.safe(jobs+"/"+d.Digest+".json", false) == nil {
			l.root.Remove(jobs + "/" + d.Digest + ".json")
		}
	}
	return nil
}
func (w *Kiwix) check(name string, d wiki.Document) error {
	return w.checkContext(context.Background(), name, d)
}
func (w *Kiwix) checkContext(ctx context.Context, name string, d wiki.Document) error {
	if e := w.l.safe(name, false); e != nil {
		return e
	}
	f, e := w.l.root.Open(name)
	if e != nil {
		return e
	}
	defer f.Close()
	return transfer.CheckContext(ctx, f, d.Size, d.Digest, func(n int64) {
		w.mu.Lock()
		w.state.Job.Status = "verifying"
		w.state.Job.Checked = n
		w.mu.Unlock()
	})
}

// Searches run in short-lived readers so the active article stays open.
func (w *Kiwix) Search(ctx context.Context, id, query string) (reader.Results, error) {
	return w.SearchPage(ctx, id, query, 0)
}
func (w *Kiwix) SearchPage(ctx context.Context, id, query string, start int) (reader.Results, error) {
	var results reader.Results
	err := w.withReader(ctx, id, func(server *reader.Server) error {
		var e error
		results, e = server.SearchPage(ctx, query, start)
		return e
	})
	return results, err
}
func (w *Kiwix) Pictures(ctx context.Context, id, article string) ([]reader.Picture, error) {
	var pics []reader.Picture
	err := w.withReader(ctx, id, func(server *reader.Server) error { pics = server.Pictures(ctx, article); return nil })
	return pics, err
}
func (w *Kiwix) withReader(ctx context.Context, id string, fn func(*reader.Server) error) error {
	select {
	case w.searches <- struct{}{}:
		defer func() { <-w.searches }()
	case <-ctx.Done():
		return ctx.Err()
	}
	w.mu.Lock()
	d, ok := w.docs[id]
	if !ok || w.closing {
		w.mu.Unlock()
		return fs.ErrNotExist
	}
	root := w.l.state.Path
	name := bookPath(d.Book)
	err := w.l.safe(name, false)
	if err == nil {
		info, e := w.l.root.Lstat(name)
		if e != nil || info.Size() != d.Size {
			err = fs.ErrInvalid
		}
	}
	if err != nil {
		w.mu.Unlock()
		return err
	}
	w.wg.Add(1)
	w.mu.Unlock()
	defer w.wg.Done()
	server, e := reader.Start(root, filepath.Join(root, filepath.FromSlash(name)))
	if e != nil {
		return e
	}
	defer server.Close()
	return fn(server)
}
func (w *Kiwix) Open(id string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	d, ok := w.docs[id]
	if !ok {
		return "", fs.ErrNotExist
	}
	if w.viewer != nil && w.viewing == id && w.viewer.Alive() {
		return w.viewer.URL, nil
	}
	name := bookPath(d.Book)
	if e := w.l.safe(name, false); e != nil {
		return "", e
	}
	info, e := w.l.root.Lstat(name)
	if e != nil || info.Size() != d.Size {
		return "", fs.ErrInvalid
	}
	next, e := reader.StartViewer(w.l.state.Path, filepath.Join(w.l.state.Path, filepath.FromSlash(name)))
	if e != nil {
		return "", fmt.Errorf("Kiwix: %w", e)
	}
	if w.viewer != nil {
		w.viewer.Close()
	}
	w.viewer = next
	w.viewing = id
	return next.URL, nil
}
func (w *Kiwix) guide() error { return w.writeGuide(false) }
func (w *Kiwix) writeGuide(recoverMissing bool) error {
	rows, err := w.l.packageStates()
	var files, textbooks []PackageState
	topics := map[string]bool{}
	for _, r := range rows {
		if r.Ready {
			if recoverMissing && !r.Archived {
				// A missing receipt requires a full check, even if a listing was cached.
				if _, e := w.l.root.Lstat(r.receipt()); errors.Is(e, fs.ErrNotExist) {
					if r.resumable() {
						f, checkErr := w.l.verified(r.Package)
						if checkErr != nil {
							err = checkErr
							continue
						}
						f.Close()
					}
					if e = w.l.recordPackage(r.Package); e != nil {
						err = e
					}
				}
			}
			if r.resumable() {
				continue
			}
			if r.Category == "textbooks" {
				textbooks = append(textbooks, r)
				continue
			}
			files = append(files, r)
			topics[r.Topic] = true
		}
	}
	for _, b := range w.state.Installed {
		if strings.HasPrefix(b.Name, "ifixit_") {
			topics["repair"] = true
		}
		if b.Name == "energypedia_en_all" {
			topics["energy"] = true
		}
	}
	var gaps []string
	for _, topic := range []struct{ id, title string }{{"planning", "Noodplan / Emergency plan"}, {"water", "Water"}, {"first-aid", "EHBO / First aid"}, {"food", "Voedsel / Food"}, {"shelter", "Onderdak / Shelter"}, {"energy", "Energie / Energy"}, {"gardening", "Tuinieren / Gardening"}, {"repair", "Reparaties / Repairs"}} {
		if !topics[topic.id] {
			gaps = append(gaps, topic.title)
		}
	}
	tmpl := template.Must(template.New("guide").Funcs(template.FuncMap{"bookPath": bookPath}).Parse(strings.Replace(guide, "Deze eerste proef bevat nog geen documenten.", `</p>
<p>Mesh · <a href="Config/RADIO-GUIDE.html#nl">Radio verbinden</a> / <a href="Config/RADIO-GUIDE.html#en">Connect radio</a></p>
<p>USB · <a href="Config/USB-GUIDE.html#nl">Opstartstick maken</a> / <a href="Config/USB-GUIDE.html#en">Create a bootable drive</a></p>
<h2>Noodplannen / Emergency plans</h2>
<p>Open PDF met een PDF-lezer en TXT met een teksteditor. / Open PDFs in a PDF reader and TXT files in a text editor.</p>
{{if .Warning}}<p>Controleer Config/catalog/country.json / Check the local catalogue.</p>{{end}}
<ul>{{range .Files}}<li><a href="{{.Path}}">{{.NL}} / {{.EN}}</a> · {{.Publisher}} · {{.Language}} · {{.Country}} · {{.Version}}</li>{{end}}</ul>
{{if .Gaps}}<h3>Ontbrekende gidsen / Missing guides</h3><ul>{{range .Gaps}}<li>{{.}}</li>{{end}}</ul>{{end}}
<p>Controleer ontbrekende gidsen in Schijf beheren → Pakketten → Starter. Het aanbod hangt af van land en taal. / Check missing guides in Manage drive → Packages → Starter. Availability varies by country and language.</p>
{{if .Textbooks}}<h2>Studieboeken / Textbooks</h2><ul>{{range .Textbooks}}<li><a href="{{.Path}}">{{.EN}}</a> · {{.Publisher}} · {{.Language}} · {{.License}}</li>{{end}}</ul>{{end}}
<h2>Kiwix</h2><p>Open ZIM met Kiwix / Open ZIM files with Kiwix.</p><ul>{{range .Books}}<li>{{.Title}} · {{.Language}} · {{.Flavour}}<br><a href="{{bookPath .}}">{{.File}}</a></li>{{end}}</ul><p>Bron: Kiwix. Bewaar de licentie- en auteursinformatie in het archief.`, 1)))
	var out bytes.Buffer
	if e := tmpl.Execute(&out, map[string]any{"Textbooks": textbooks, "Files": files, "Gaps": gaps, "Books": w.state.Installed, "Warning": err != nil}); e != nil {
		return e
	}
	if e := w.l.save("Config/RADIO-GUIDE.html", RadioGuide); e != nil {
		return e
	}
	if e := w.l.save("Config/USB-GUIDE.html", USBGuide); e != nil {
		return e
	}
	return w.l.save("START-HERE.html", out.Bytes())
}

// DeleteInstalled only operates on the edition named in the confirmation.
func (w *Kiwix) DeleteInstalled(id, file string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state.Audit.Running {
		return fs.ErrPermission
	}
	if w.external != nil && w.external.Old.ID == id {
		return errors.New("Rond eerst de tijdelijke overdracht af.")
	}
	return w.deleteInstalled(id, file)
}
func (w *Kiwix) deleteInstalled(id, file string) error {
	if p, ok := w.l.document(id); ok && p.aiSetupPackage() {
		return errors.New("Deze gedeelde AI-component kan niet afzonderlijk worden verwijderd terwijl andere modellen hem gebruiken")
	}
	if e := w.l.writer(); e != nil {
		return e
	}
	d, ok := w.docs[id]
	if !ok || file != d.File || !d.Valid() {
		return errors.New("De bevestiging hoort niet bij deze editie.")
	}
	name := bookPath(d.Book)
	if e := w.l.safe(name, false); e != nil {
		return e
	}
	st, e := w.l.root.Lstat(name)
	if e != nil || st.Size() != d.Size {
		return errors.New("Het bestand ontbreekt of is gewijzigd.")
	}
	if w.viewing == id {
		w.viewer.Close()
		w.viewer = nil
		w.viewing = ""
	}
	if e = w.l.root.Remove(name); e != nil {
		return e
	}
	var cleanup error
	for _, dir := range []string{receipts, "Config/receipts/wikipedia", proofs} {
		path := dir + "/" + d.Digest + ".json"
		if w.l.safe(path, false) != nil {
			continue
		}
		if e = w.l.root.Remove(path); e != nil && !errors.Is(e, fs.ErrNotExist) {
			cleanup = e
		}
	}
	w.scan()
	w.state.Audit = Audit{}
	if e = w.guide(); e != nil || cleanup != nil {
		return errors.New("Editie verwijderd. De leeswijzer of het installatiebewijs kon niet worden bijgewerkt.")
	}
	return nil
}

func (w *Kiwix) ArticleText(ctx context.Context, id, article string) (string, error) {
	var text string
	err := w.withReader(ctx, id, func(s *reader.Server) error { text = s.ArticleText(ctx, article); return nil })
	return text, err
}

// ArticleLinks exposes only existing same-archive anchors through the same
// verified, short-lived reader used by ArticleText.
func (w *Kiwix) ArticleLinks(ctx context.Context, id, article string) ([]reader.ArticleLink, error) {
	links := []reader.ArticleLink{}
	if strings.TrimSpace(article) == "" || len(article) > 2048 {
		return links, fs.ErrInvalid
	}
	err := w.withReader(ctx, id, func(s *reader.Server) error { links = s.ArticleLinks(ctx, article); return nil })
	return links, err
}
