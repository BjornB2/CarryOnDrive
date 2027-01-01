// Package library owns the portable directory. Paths are relative to its root.
package library

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

type Identity struct {
	Format  string
	ID      string
	Created time.Time
}

const format = "portable-library/1"

type Status struct {
	Path, ID, Mode string
	Detached       bool
	OtherSession   bool
	Total, Free    int64
}
type Library struct {
	aiLibrary       atomic.Pointer[aiRegistry]
	aiLibraryMu     sync.Mutex
	diagnosticMu    sync.Mutex
	indexControl    aiIndexControl
	indexAssets     indexAssetCache
	ollamaChecks    sync.Map
	rank            rankControl
	chatMu          sync.Mutex
	semantic        semanticEngine
	ai              AIControl
	importMu        sync.Mutex
	loose           atomic.Pointer[looseIndex]
	radioAtStart    string
	definitions     atomic.Pointer[Definitions]
	releaseOffers   atomic.Pointer[releaseOfferSet]
	releaseOffersMu sync.Mutex
	Radio           RadioCatalog
	streetJobs      indexJobs
	checks          sync.Map
	settingsMu      sync.Mutex
	packageMu       sync.Mutex
	root            *os.Root
	lock            *os.File
	state           Status
}

func (l *Library) Close() {
	l.indexControl.close()
	l.indexAssets.close()
	l.rank.close()
	l.ai.close()
	l.semantic.close()
	l.streetJobs.Lock()
	l.streetJobs.closed = true
	l.streetJobs.Unlock()
	l.streetJobs.wg.Wait()
	l.LogDiagnostic("launcher.closed", "")
	if l.lock != nil {
		l.lock.Close()
	}
	l.root.Close()
}
func (l *Library) Status() Status {
	s := l.state
	if s.Mode == "write" && l.writer() != nil {
		s.Detached = true
		s.Free = -1
		s.Total = -1
		return s
	}
	s.Total, s.Free = capacity(s.Path)
	if s.Total <= 0 || s.Free < 0 || s.Free > s.Total {
		s.Total = -1
		s.Free = -1
	}
	return s
}

func (l *Library) read(name string) ([]byte, error) {
	info, err := l.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, fs.ErrInvalid
	}
	f, err := l.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 65537))
}

func (l *Library) initialize() error {
	who := Identity{format, rand.Text(), time.Now().UTC()}
	b, err := json.Marshal(who)
	if err != nil {
		return err
	}
	for _, item := range []struct{ name, data string }{
		{"START-HERE.html", guide},
		{"Config/settings.json", "{}"},
		{"Config/library.json", string(b)},
	} {
		f, err := l.root.OpenFile(item.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(item.data)
		if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func Open(path string) (*Library, error) {
	r, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	l := &Library{root: r, state: Status{Path: path, Mode: "recover"}}
	config, err := r.Lstat("Config")
	fresh := errors.Is(err, fs.ErrNotExist)
	if fresh {
		// Never silently initialize a disconnected mount or an existing content tree.
		launch, e := r.Lstat("Launchers")
		if e != nil || !launch.IsDir() {
			if filepath.Base(path) != "CarryOnData" || !errors.Is(e, fs.ErrNotExist) {
				return l, nil
			}
			// New zip layout has no nested launchers. Only bootstrap a pristine
			// directory, never recreate the index of a damaged installation.
			entries, readErr := fs.ReadDir(r.FS(), ".")
			if readErr != nil {
				return l, nil
			}
			for _, item := range entries {
				if !item.Type().IsRegular() || (item.Name() != ".DS_Store" && item.Name() != "Thumbs.db") {
					return l, nil
				}
			}
		}
		for _, name := range []string{"Library", "Personal", "Maps", "Updates", "Communication", "AI", "Installers", "Indexes", "START-HERE.html"} {
			if _, e = r.Lstat(name); !errors.Is(e, fs.ErrNotExist) {
				return l, nil
			}
		}
		if e = r.Mkdir("Config", 0700); e != nil {
			return l, nil
		}
	} else if err != nil || !config.IsDir() {
		return l, nil
	}

	if !fresh && !l.load() {
		return l, nil
	}
	info, err := r.Lstat("Config/write.lock")
	if err == nil && !info.Mode().IsRegular() {
		return l, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	f, err := r.OpenFile("Config/write.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err == nil {
		if locked, busy := exclusive(f); locked {
			l.lock = f
		} else {
			l.state.OtherSession = busy
			f.Close()
		}
	}
	if fresh && (l.lock == nil || l.initialize() != nil) {
		return l, nil
	}
	if !l.load() {
		return l, nil
	}
	l.loadDefinitions()
	l.loadReleaseOffers()
	l.radioAtStart = string(l.RadioIndex())
	l.state.Mode = "read"
	if l.lock != nil {
		l.state.Mode = "write"
	}
	return l, nil
}
func (l *Library) load() bool {
	b, err := l.read("Config/library.json")
	var who Identity
	if err != nil || json.Unmarshal(b, &who) != nil || who.Format != format || who.ID == "" || who.Created.IsZero() {
		return false
	}
	if l.state.ID != "" && l.state.ID != who.ID {
		return false
	}
	l.state.ID = who.ID
	b, err = l.read("Config/settings.json")
	var settings map[string]any
	return err == nil && json.Unmarshal(b, &settings) == nil && settings != nil
}

const guide = `<!doctype html><html lang="nl"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>CarryOnDrive · Leeswijzer</title><style>body{overflow-wrap:anywhere;max-width:38em;margin:10vh auto;padding:0 6%;font:18px/1.6 system-ui;color:#23282c;background:#fafaf8}a{color:#355a70}</style>
<h1>CarryOnDrive</h1><p>Open de starter voor je computer naast de map CarryOnData. Bij oudere versies vind je de starter in de map Launchers. Houd de starters en de gegevens bij elkaar als je de bibliotheek verplaatst.</p><p>Als de computer starten blokkeert, laat de beveiliging ingeschakeld. Deze eerste proef bevat nog geen documenten.</p></html>`
