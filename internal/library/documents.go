package library

import (
	"carryondrive/internal/wiki"
	"context"
	"errors"
	"golang.org/x/text/language"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Document IDs bind queued work to a published content digest or an exact
// extraction plan. A plan identity is never presented as a content checksum.
// Neither accepts a URL supplied by the browser or a saved queue.
func (p Package) preferenceFile() string { return "Config/software/" + p.Series + ".txt" }
func (p Package) documentID() string     { return "document:" + p.ID + ":" + p.identity() }

func (r PackageState) entry(locale string) wiki.Book {
	p := r.Package
	title, description := p.NL, p.DescriptionNL
	if locale != "nl" {
		title, description = p.EN, p.DescriptionEN
	}
	if p.Kind == "map" && r.Ready {
		title += " · " + description
	}
	var langs []string
	for _, code := range strings.Split(p.Language, " / ") {
		if base, e := language.ParseBase(code); e == nil {
			langs = append(langs, base.ISO3())
		}
	}
	name := p.ID
	if r.Archived {
		name += ":" + p.identity()
	}
	category := p.Category
	if category == "" {
		category = "emergency-plans"
	}
	format := strings.ToUpper(strings.TrimPrefix(path.Ext(p.Path()), "."))
	if isOllamaCatalogModel(p.ID) {
		format = "OLLAMA"
	}
	displayVersion := p.Version
	if p.Purpose == "ai-set" {
		displayVersion = p.AIRevision
	}
	return wiki.Book{SourceCodeURL: p.SourceURL, UnpackedSize: p.UnpackedSize, DownloadAvailable: p.DownloadAvailable, LegacyMap: p.LegacyMap, ManualOnly: p.ManualOnly, AppleDeveloperID: p.requiresAppleID(), Platform: p.Platform, Purpose: p.Purpose, SoftwareSeries: p.Series, ID: p.documentID(), Name: name, Category: category, Title: title, Description: description, Language: strings.Join(langs, ","), Publisher: p.Publisher, License: p.License, Date: displayVersion, File: p.Path(), Size: p.Size, Format: format, Country: p.Country, SourceURL: p.URL, Broken: r.Broken, Requires: p.Requires, Profiles: p.Profiles}
}

// Keep ZIM-specific checks, updates and receipts isolated from the combined view.
func (w *Kiwix) LibraryState() WikiState {
	state := w.Snapshot()
	state.Log.Releases = standaloneReleaseNotices(state.Log.Releases)
	w.mu.Lock()
	state.ReaderPrerequisite = w.readerPrerequisiteStatus()
	w.mu.Unlock()
	if state.AppUpdate != nil && state.AppUpdate.Latest != "" && !state.AppUpdate.Skipped {
		state.Notifications++
	}
	state.LocalApps = w.l.LocalApps()
	state.Loose = w.l.looseFiles()
	state.DefinitionsRevision = w.l.DefinitionsRevision()
	state.RadioRestart = w.l.radioAtStart != string(w.l.RadioIndex())
	rows, err := w.l.packageStates()
	state.PackageWarning = err != nil
	w.mu.Lock()
	free := w.available()
	w.mu.Unlock()
	state.Updates = append(state.Updates, w.l.packageUpdates(rows, free)...)
	if w.l.Radio != nil {
		state.Updates = append(state.Updates, w.l.Radio.Updates(free)...)
	}
	for _, u := range state.Updates {
		i := map[string]int{"documents": 0, "maps": 1, "software": 2, "radio": 3}[module(u.New)]
		if state.Policy.Modes[i] != "manual" {
			state.Notifications++
		}
	}
	lang := w.l.Preferences().Language
	state.Pending = slices.Clip(state.Pending)
	state.Books = slices.Clip(state.Books)
	state.Installed = slices.Clone(state.Installed)
	// The manifest lists recommended builds first. Explicit local choices win.
	preferred := map[string]int{}
	for _, r := range rows {
		b := r.entry(lang)
		// Keep retired regional archives readable and removable on existing drives.
		if r.Kind != "map" || r.Country != "REG" {
			state.Books = append(state.Books, b)
		}
		if r.Ready {
			b.StreetIndex = w.l.indexMap(r.Package)
			if b.StreetIndex == "loading" {
				w.l.streetJobs.Lock()
				b.IndexedTiles = w.l.streetJobs.tiles[r.identity()]
				w.l.streetJobs.Unlock()
			}
			if r.Kind == "software" {
				_, seen := preferred[r.Series]
				choice, _ := w.l.read(r.preferenceFile())
				if !seen || string(choice) == b.ID {
					preferred[r.Series] = len(state.Installed)
				}
			}
			state.Installed = append(state.Installed, b)
		} else if n := w.l.received(r.Package); n > 0 && (r.ID != aiNomicPackageID || w.l.nomicPending()) {
			state.Pending = append(state.Pending, Pending{wiki.Document{Book: b, Digest: r.Digest}, n})
		}
	}
	for _, i := range preferred {
		state.Installed[i].Preferred = true
	}
	w.l.chooseEditions(state.Installed)
	state.Retired = retired(state.Installed, state.Policy.Keep)
	return state
}

func (l *Library) document(id string) (Package, bool) {
	if !strings.HasPrefix(id, "document:") {
		return Package{}, false
	}
	items, _ := l.packages()
	for _, p := range items {
		if p.documentID() == id {
			return p, true
		}
	}
	return Package{}, false
}

type RadioCatalog interface {
	Resolve(string) (wiki.Book, bool)
	Install(context.Context, string, func(int64)) error
	Updates(int64) []Update
}

// Optional radio support validates complete firmware recipes independently of
// signed catalogue definitions. Metadata never starts a download or a flash.
type RadioReleaseCatalog interface {
	AcceptRadioRelease(string, []byte) (bool, error)
}

func (l *Library) queuedBook(b wiki.Book) (wiki.Book, bool) {
	if strings.HasPrefix(b.ID, "radio:") {
		if l.Radio == nil {
			return wiki.Book{}, false
		}
		return l.Radio.Resolve(b.ID)
	}

	if !strings.HasPrefix(b.ID, "document:") {
		return b, b.Valid()
	}
	p, ok := l.document(b.ID)
	if !ok {
		return wiki.Book{}, false
	}
	if p.aiSetupPackage() {
		if l.statusCheck(p) == nil {
			return wiki.Book{}, false
		}
	} else if isOllamaCatalogModel(p.ID) {
		if l.ollamaModelStatus(p.ID) == nil {
			return wiki.Book{}, false
		}
	} else if f, e := l.verified(p); e == nil {
		f.Close()
		return wiki.Book{}, false
	}
	return (PackageState{Package: p}).entry(l.Preferences().Language), true
}
func (l *Library) installDocument(ctx context.Context, id string, progress, checked func(int64)) error {
	l.packageMu.Lock()
	defer l.packageMu.Unlock()
	p, ok := l.document(id)
	if !ok {
		return fs.ErrInvalid
	}
	if strings.HasPrefix(p.ID, "local-") {
		c, err := l.Catalog()
		if err != nil {
			return err
		}
		x, ok := c.Find(p.ID)
		if !ok || x.Hash() != p.Digest {
			return fs.ErrInvalid
		}
		return l.installLocal(ctx, c, []string{p.ID})
	}
	return l.installTracked(ctx, p, progress, checked)
}

func (l *Library) expandLocalDependencies(ids []string) ([]string, error) {
	var result []string
	for _, id := range ids {
		if !strings.HasPrefix(id, "document:local-") {
			result = append(result, id)
			continue
		}
		p, ok := l.document(id)
		if !ok {
			return nil, fs.ErrInvalid
		}
		c, e := l.Catalog()
		if e != nil {
			return nil, e
		}
		tree, e := c.Resolve([]string{p.ID})
		if e != nil {
			return nil, e
		}
		for _, item := range tree {
			if !strings.HasPrefix(item.ID, "local-") {
				return nil, fs.ErrInvalid
			}
			result = append(result, localPackage(item).documentID())
		}
	}
	return result, nil
}

// BuiltinDocuments supplies the same metadata to offline profile reports.
func BuiltinDocuments() ([]wiki.Book, error) {
	packages, e := initialPackages()
	if e != nil {
		return nil, e
	}
	var books []wiki.Book
	for _, p := range packages {
		books = append(books, (PackageState{Package: p}).entry("nl"))
	}
	return books, nil
}

// Resolve all built-in prerequisites before queue persistence. One selected file
// can require many files, but shared prerequisites are counted and queued once.
func (l *Library) expandDependencies(ids []string) ([]string, error) {
	ids, err := l.aiExpand(ids)
	if err != nil {
		return nil, err
	}
	expanded, err := l.expandLocalDependencies(ids)
	if err != nil {
		return nil, err
	}
	items, e := l.packages()
	if e != nil {
		return nil, e
	}
	byName := map[string]Package{}
	for _, p := range items {
		byName[p.ID] = p
	}
	visiting, done := map[string]bool{}, map[string]bool{}
	var result []string
	var visit func(string) error
	visit = func(id string) error {
		if done[id] {
			return nil
		}
		if visiting[id] {
			return fs.ErrInvalid
		}
		visiting[id] = true
		if p, ok := l.document(id); ok {
			if !p.downloadAllowed() && l.statusCheck(p) != nil {
				return errors.New("Deze runtime-download is nog niet gepubliceerd")
			}
			for _, dep := range strings.Split(p.Requires, ",") {
				dep = strings.TrimSpace(dep)
				if dep == "" {
					continue
				}
				if !strings.HasPrefix(dep, "document:") {
					required, ok := byName[dep]
					if !ok {
						return fs.ErrInvalid
					}
					dep = required.documentID()
				}
				if _, ok := l.document(dep); !ok {
					return fs.ErrInvalid
				}
				if e := visit(dep); e != nil {
					return e
				}
			}
		}
		visiting[id] = false
		done[id] = true
		result = append(result, id)
		return nil
	}
	for _, id := range expanded {
		if err = visit(id); err != nil {
			return nil, err
		}
	}
	return result, nil
}
