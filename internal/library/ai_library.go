package library

import (
	"archive/tar"
	"archive/zip"
	"carryondrive/internal/aicatalog"
	"carryondrive/internal/transfer"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ulikunitz/xz"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

const aiRegistryPath = "Config/catalog/ai-library.json"
const aiRegistryLimit = 128 << 20

var errAIEphemeral = errors.New("Deze AI-runtime heeft geen blijvende downloadlink. Een reeds aanwezige gecontroleerde kopie blijft bruikbaar; nieuwe downloads zijn geblokkeerd.")

type aiRegistry struct {
	Entries      map[string]aicatalog.Entry
	Packages     []Package `json:"-"`
	packageIndex map[string]Package
	recipeCache  *sync.Map
}
type AIRequest struct {
	Action, Source, Search, Sort, Cursor, ID string
	IDs                                      []string
	Confirm                                  bool
}
type AIPlanFile struct {
	Name, Path, Integrity string
	Size, Download        int64
}
type AIPlan struct {
	IDs                              []string
	Files                            []AIPlanFile
	Bytes, Download, Workspace, Peak int64
	Warnings                         []string
}

func (l *Library) aiRegistry() *aiRegistry {
	if r := l.aiLibrary.Load(); r != nil {
		return r
	}
	l.aiLibraryMu.Lock()
	defer l.aiLibraryMu.Unlock()
	if r := l.aiLibrary.Load(); r != nil {
		return r
	}
	r := &aiRegistry{Entries: map[string]aicatalog.Entry{}, recipeCache: &sync.Map{}}
	raw, e := l.aiRegistryFile()
	if e == nil {
		var saved aiRegistry
		if json.Unmarshal(raw, &saved) == nil && saved.Entries != nil {
			// Rebuild packages from constrained, revision-pinned metadata. Saved download
			// URLs or dependency strings never become queue authority on their own.
			for k, v := range saved.Entries {
				if aicatalog.ValidEntry(v) {
					r.Entries[k] = v
				}
			}
			r.Packages = l.aiBuildPackages(r.Entries)
		}
	}
	r.packageIndex = map[string]Package{}
	for _, p := range r.Packages {
		r.packageIndex[p.ID] = p
	}
	l.aiLibrary.Store(r)
	return r
}
func (l *Library) aiRegistryFile() ([]byte, error) {
	if e := l.safe(aiRegistryPath, false); e != nil {
		return nil, e
	}
	f, e := l.root.Open(aiRegistryPath)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > aiRegistryLimit {
		return nil, fs.ErrInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(f, aiRegistryLimit+1))
	if len(raw) > aiRegistryLimit {
		return nil, fs.ErrInvalid
	}
	return raw, e
}
func aiEntryKey(r aicatalog.Entry) string          { return r.Source + ":" + r.ID + ":" + r.Scope }
func (l *Library) aiStore(r aicatalog.Entry) error { return l.aiStoreEntries([]aicatalog.Entry{r}) }
func (l *Library) aiStoreEntries(rows []aicatalog.Entry) error {
	if len(rows) == 0 {
		return nil
	}
	for _, r := range rows {
		if !aicatalog.ValidEntry(r) {
			return fs.ErrInvalid
		}
	}
	old := l.aiRegistry()
	l.aiLibraryMu.Lock()
	defer l.aiLibraryMu.Unlock()
	if current := l.aiLibrary.Load(); current != nil {
		old = current
	}
	allKnown := true
	for _, r := range rows {
		raw, _ := json.Marshal(r.Variants)
		key := aiEntryKey(r) + ":" + aicatalog.Hash(string(raw)+r.Card)
		previous, ok := old.Entries[key]
		if !ok || previous.Name != r.Name || previous.Author != r.Author || previous.License != r.License || previous.Type != r.Type {
			allKnown = false
			break
		}
	}
	// Ranking counters are refreshed in the search response and its page cache;
	// unchanged download manifests need no package rebuild or USB rewrite.
	if allKnown {
		return nil
	}
	next := &aiRegistry{Entries: map[string]aicatalog.Entry{}, recipeCache: old.recipeCache}
	if next.recipeCache == nil {
		next.recipeCache = &sync.Map{}
	}
	for k, v := range old.Entries {
		next.Entries[k] = v
	}
	for _, r := range rows {
		revisionData, _ := json.Marshal(r.Variants)
		key := aiEntryKey(r) + ":" + aicatalog.Hash(string(revisionData)+r.Card)
		if previous, ok := next.Entries[key]; ok && previous.License == r.License && previous.Name == r.Name && previous.Author == r.Author {
			r.CheckedAt = previous.CheckedAt
		} else {
			r.CheckedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
		}
		next.Entries[key] = r
	}
	next.Packages = l.aiBuildPackages(next.Entries)
	next.packageIndex = map[string]Package{}
	for _, p := range next.Packages {
		next.packageIndex[p.ID] = p
	}
	data, e := json.Marshal(next)
	if e != nil || len(data) > aiRegistryLimit {
		return fs.ErrInvalid
	}
	if e = l.save(aiRegistryPath, data); e != nil {
		return e
	}
	l.aiLibrary.Store(next)
	return nil
}
func (l *Library) aiBuildPackages(entries map[string]aicatalog.Entry) []Package {
	base, _ := initialPackages()
	byDigest := map[string]Package{}
	for _, p := range base {
		if p.Purpose == "ai" && !isOllamaCatalogModel(p.ID) && aicatalog.DigestRE.MatchString(p.Digest) {
			byDigest[p.Digest] = p
		}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := map[string]Package{}
	for _, k := range keys {
		r := entries[k]
		for _, v := range r.Variants {
			if v.Status == "incomplete" || v.Status == "" {
				continue
			}
			var needs []string
			lines := []string{"CarryOnDrive · AI software library", r.Name + " · " + v.Title, "Source: " + r.Source + " / " + r.ID, "Revision: " + v.Revision, "License: " + r.License, "Completeness: " + v.Status, "Integrity: " + v.Integrity, "Support is documented, not certified on this computer.", v.Warning, "", "OFFLINE INSTALLATION", "Copy the files listed below to one target folder, using their original filenames and subdirectories. Keep all split parts together. Extract full engine archives, preserving all libraries. Install included dependencies before starting the engine. Models and engines are selected independently. No network connection is required for installation.", "The active/default model is only set in CarryOnDrive's existing AI settings.", "", r.Card, "", "FILES (paths relative to your CarryOnDrive library):"}
			for _, f := range v.Files {
				if !aicatalog.ValidFile(f) {
					continue
				}
				hash := f.SHA256
				local := hash == ""
				if local {
					hash = aicatalog.Hash(f.URL + fmt.Sprint(f.Size))
				}
				p, existing := byDigest[f.SHA256]
				if !existing {
					p = Package{ID: "ai-library-file-" + hash, Kind: "software", Category: "software", Purpose: "ai-file", Platform: "all", Series: "ai-library-file-" + hash, NL: f.Name, EN: f.Name, Publisher: r.Author, License: r.License, Version: v.Revision, URL: f.URL, Size: f.Size, Digest: hash, AIFileName: f.Name, AILocalHash: local}
					out[p.ID] = p
				}
				needs = append(needs, p.ID)
				lines = append(lines, f.Name+" <- "+p.Path()+" ["+fmt.Sprint(f.Size)+" bytes; "+v.Integrity+"]")
			}
			text := strings.Join(lines, "\n")
			if len(text) > 1<<20 {
				continue
			}
			hash := aicatalog.Hash(text)
			id := "ai-library-set-" + hash
			out[id] = Package{ID: id, Kind: "software", Purpose: "ai-set", Category: "software", Platform: v.Platform, Series: "ai-library-set-" + v.ID, NL: r.Name + " · " + v.Title, EN: r.Name + " · " + v.Title, DescriptionNL: "Offline installatiepakket · " + v.Status, DescriptionEN: "Offline installation set · " + v.Status, Publisher: r.Author, License: r.License, AIRevision: v.Revision, Version: r.CheckedAt, Size: int64(len(text)), Digest: hash, Requires: strings.Join(needs, ","), AIText: text, text: text}
		}
	}
	sorted := make([]string, 0, len(out))
	for k := range out {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	var result []Package
	for _, k := range sorted {
		result = append(result, out[k])
	}
	return result
}
func (l *Library) aiCandidates() []Package { return l.aiRegistry().Packages }
func aiRecipeKey(r aicatalog.Entry, v aicatalog.Variant) string {
	v.PackageID = ""
	v.Present = false
	v.Builtin = false
	raw, _ := json.Marshal(struct {
		Source, ID, Scope, Name, Author, License, Card string
		Variant                                        aicatalog.Variant
	}{r.Source, r.ID, r.Scope, r.Name, r.Author, r.License, r.Card, v})
	return aicatalog.Hash(string(raw))
}
func (l *Library) aiSet(r aicatalog.Entry, v aicatalog.Variant) (Package, bool) {
	registry := l.aiRegistry()
	key := aiRecipeKey(r, v)
	if registry.recipeCache != nil {
		if cached, ok := registry.recipeCache.Load(key); ok {
			if p, found := registry.packageIndex[cached.(string)]; found {
				return p, true
			}
		}
	}
	r.Variants = []aicatalog.Variant{v}
	for _, p := range l.aiBuildPackages(map[string]aicatalog.Entry{aiEntryKey(r): r}) {
		if p.Purpose == "ai-set" && p.Series == "ai-library-set-"+v.ID && p.AIRevision == v.Revision && p.NL == r.Name+" · "+v.Title {
			if canonical, ok := registry.packageIndex[p.ID]; ok {
				if registry.recipeCache != nil {
					registry.recipeCache.Store(key, p.ID)
				}
				return canonical, true
			}
			return p, true
		}
	}
	return Package{}, false
}
func (l *Library) aiSharedModels() map[string]bool {
	shared := map[string]bool{}
	for _, p := range l.libraryModels() {
		shared[p.Digest] = true
	}
	base, _ := initialPackages()
	for _, p := range base {
		if modelID(p.ID) && l.statusCheck(p) == nil {
			shared[p.Digest] = true
		}
	}
	return shared
}
func (l *Library) aiDecorate(r aicatalog.Entry) aicatalog.Entry {
	return l.aiDecorateShared(r, l.aiSharedModels())
}
func (l *Library) aiDecorateShared(r aicatalog.Entry, shared map[string]bool) aicatalog.Entry {
	r.Variants = append([]aicatalog.Variant{}, r.Variants...)
	for i, v := range r.Variants {
		for _, f := range v.Files {
			if shared[f.SHA256] {
				r.Variants[i].Builtin = true
				break
			}
		}
		if p, ok := l.aiSet(r, v); ok {
			r.Variants[i].PackageID = p.documentID()
			r.Variants[i].Present = l.aiSetReady(p) == nil
		}
	}
	return r
}
func (l *Library) aiSetReady(p Package) error {
	f, e := l.verified(p)
	if e != nil {
		return e
	}
	f.Close()
	all := map[string]Package{}
	base, _ := initialPackages()
	for _, x := range append(base, l.aiCandidates()...) {
		all[x.ID] = x
	}
	for _, id := range strings.Split(p.Requires, ",") {
		x, ok := all[id]
		if !ok {
			return fs.ErrInvalid
		}
		if e := l.statusCheck(x); e != nil {
			return e
		}
	}
	return nil
}
func (w *Kiwix) AILibrary(ctx context.Context, req AIRequest) (any, error) {
	if len(req.Search) > 512 || len(req.Cursor) > 8192 || len(req.ID) > 512 || len(req.IDs) > 1000 {
		return nil, fs.ErrInvalid
	}
	switch req.Action {
	case "search", "inspect":
		source := req.Source
		if source == "" {
			source = "huggingface"
		}
		key := aicatalog.Hash("supported-formats-v2\x00" + source + "\x00" + req.Search + "\x00" + req.Sort + "\x00" + req.Cursor)
		cache := "Config/catalog/ai-search/" + key + ".json"
		provider := "Hugging Face"
		if source == "engines" || source == "sherpa" {
			provider = "GitHub"
		}
		online, cancel, e := w.onlineContext(ctx, provider)
		if e != nil {
			if req.Action == "inspect" {
				for _, r := range w.l.aiRegistry().Entries {
					if aiEntryKey(r) == source+":"+req.ID+":" || source == "piper" && r.Scope == req.ID {
						return w.l.aiDecorate(r), nil
					}
				}
				return nil, e
			}
			var p aicatalog.Page
			raw, err := w.l.definitionFile(cache)
			if err != nil || json.Unmarshal(raw, &p) != nil {
				return aicatalog.Page{Entries: []aicatalog.Entry{}, Cached: true, Warning: errOffline.Error()}, nil
			}
			p.Cached = true
			p.Warning = errOffline.Error()
			for i := range p.Entries {
				p.Entries[i] = w.l.aiDecorate(p.Entries[i])
			}
			return p, nil
		}
		defer cancel()
		client := aicatalog.New()
		cached := map[string]aicatalog.Entry{}
		for _, r := range w.l.aiRegistry().Entries {
			if r.Source == "huggingface" && r.Scope == "" {
				old, ok := cached[r.ID]
				if !ok || r.CheckedAt > old.CheckedAt {
					cached[r.ID] = r
				}
			}
		}
		client.Cached = func(row aicatalog.Entry) (aicatalog.Entry, bool) { r, ok := cached[row.ID]; return r, ok }

		if req.Action == "inspect" {
			r, e := client.Inspect(online, source, req.ID)
			if e != nil {
				if old, ok := w.l.aiCachedEntry(source, req.ID); ok {
					old.Description = "Bron niet bereikbaar; bewaarde revisie / source unavailable; cached revision. " + old.Description
					return w.l.aiDecorate(old), nil
				}
				return nil, e
			}
			if e = w.l.aiStore(r); e != nil {
				return nil, e
			}
			return w.l.aiDecorate(r), nil
		}
		p, e := client.Search(online, aicatalog.Query{Source: source, Search: req.Search, Sort: req.Sort, Cursor: req.Cursor})
		if e != nil {
			var old aicatalog.Page
			raw, err := w.l.definitionFile(cache)
			if err == nil && json.Unmarshal(raw, &old) == nil {
				old.Cached = true
				old.Warning = e.Error()
				return old, nil
			}
			return nil, e
		}
		var store []aicatalog.Entry
		for _, r := range p.Entries {
			if len(r.Variants) > 0 && aicatalog.ValidEntry(r) {
				store = append(store, r)
			}
		}
		if e = w.l.aiStoreEntries(store); e != nil {
			return nil, e
		}
		shared := w.l.aiSharedModels()
		for i, r := range p.Entries {
			if len(r.Variants) > 0 && aicatalog.ValidEntry(r) {
				p.Entries[i] = w.l.aiDecorateShared(r, shared)
			}
		}
		raw, _ := json.Marshal(p)
		if len(raw) <= definitionLimit && w.l.writer() == nil {
			if e = w.l.save(cache, raw); e != nil {
				return nil, e
			}
		}
		return p, nil
	case "installed":
		p := aicatalog.Page{Entries: w.l.aiBuiltinRows()}
		for _, r := range w.l.aiRegistry().Entries {
			r = w.l.aiDecorate(r)
			var vs []aicatalog.Variant
			for _, v := range r.Variants {
				if v.Present {
					vs = append(vs, v)
				}
			}
			if len(vs) > 0 {
				r.Variants = vs
				p.Entries = append(p.Entries, r)
			}
		}
		return p, nil
	case "plan", "enqueue":
		plan, e := w.l.aiPlan(req.IDs)
		if e != nil {
			return nil, e
		}
		if req.Action == "enqueue" {
			if len(plan.Warnings) > 0 && !req.Confirm {
				return nil, errors.New("Bevestig de waarschuwingen voor onzekere modellen.")
			}
			if w.l.Status().Free < plan.Peak {
				return nil, errors.New("Onvoldoende vrije ruimte inclusief werkruimte.")
			}
			if e = w.StartBatch(req.IDs); e != nil {
				return nil, e
			}
		}
		return plan, nil
	case "remove":
		return w.aiRemove(req.IDs, req.Confirm)
	case "verify":
		for _, id := range req.IDs {
			p, ok := w.l.document(id)
			if !ok {
				return nil, fs.ErrInvalid
			}
			if p.Purpose == "ai" && modelID(p.ID) {
				if ollamaModelTag(p.ID) != "" {
					if e := w.verifyOllamaModel(ctx, p.ID); e != nil {
						return nil, e
					}
				} else {
					f, e := w.l.verified(p)
					if e != nil {
						return nil, e
					}
					f.Close()
				}
				continue
			}
			if p.Purpose != "ai-set" {
				return nil, fs.ErrInvalid
			}
			if e := w.l.aiVerifySet(ctx, p); e != nil {
				return nil, e
			}
		}
		return true, nil
	}
	return nil, fs.ErrInvalid
}
func (l *Library) aiPlan(ids []string) (AIPlan, error) {
	plan := AIPlan{IDs: ids, Files: []AIPlanFile{}, Warnings: []string{}}
	if len(ids) == 0 || len(ids) > 1000 {
		return plan, fs.ErrInvalid
	}
	all, _ := l.packages()
	byID := map[string]Package{}
	for _, p := range all {
		byID[p.ID] = p
	}
	seen := map[string]bool{}
	for _, id := range ids {
		p, ok := l.document(id)
		if !ok || p.Purpose != "ai-set" {
			return plan, fs.ErrInvalid
		}
		for _, r := range l.aiRegistry().Entries {
			for _, v := range r.Variants {
				set, ok := l.aiSet(r, v)
				if ok && set.ID == p.ID && v.Status != "complete" {
					plan.Warnings = append(plan.Warnings, v.Warning)
				}
			}
		}
		for _, name := range append(strings.Split(p.Requires, ","), p.ID) {
			f, ok := byID[name]
			if !ok {
				return plan, fs.ErrInvalid
			}
			if seen[f.Path()] {
				continue
			}
			seen[f.Path()] = true
			n := max(int64(0), f.Size-l.received(f))
			if l.statusCheck(f) == nil {
				n = 0
			}
			integrity := "source-sha256"
			if f.AILocalHash {
				integrity = "local-sha256"
			}
			plan.Files = append(plan.Files, AIPlanFile{Name: f.NL, Path: f.Path(), Integrity: integrity, Size: f.Size, Download: n})
			plan.Bytes += f.Size
			plan.Download += n
			if strings.HasSuffix(f.AIFileName, ".zip") || strings.Contains(f.AIFileName, ".tar.") {
				plan.Workspace += 4 * f.Size
			}
		}
	}
	plan.Peak = plan.Download + plan.Workspace + workspace
	return plan, nil
}
func (l *Library) aiExpand(ids []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	all, _ := l.packages()
	byID := map[string]Package{}
	for _, p := range all {
		byID[p.ID] = p
	}
	for _, id := range ids {
		p, ok := l.document(id)
		if ok && p.Purpose == "ai-set" {
			for _, name := range strings.Split(p.Requires, ",") {
				p, ok := byID[name]
				if !ok {
					return nil, fs.ErrInvalid
				}
				dep := p.documentID()
				if !seen[dep] {
					out = append(out, dep)
					seen[dep] = true
				}
			}
		}
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out, nil
}

// Check archive CRCs and every member without extracting or running anything.
func checkAIArchive(ctx context.Context, f *os.File, name string) error {
	if _, e := f.Seek(0, 0); e != nil {
		return e
	}
	safe := func(name string) bool {
		return fs.ValidPath(strings.TrimSuffix(strings.TrimPrefix(name, "./"), "/")) && !strings.ContainsAny(name, "\\\x00:")
	}
	var total int64
	seen := map[string]bool{}
	count := 0
	check := func(name string, size int64) error {
		count++
		// Archives stay intact; Linux terminfo legitimately has case-distinct names.
		normalized := path.Clean(strings.TrimPrefix(name, "./"))
		if seen[normalized] {
			return fs.ErrInvalid
		}
		seen[normalized] = true
		if count > 100000 || size < 0 || size > 1<<36 || total > 1<<37-size || !safe(name) {
			return fs.ErrInvalid
		}
		total += size
		return ctx.Err()
	}
	if strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".whl") {
		st, e := f.Stat()
		if e != nil {
			return e
		}
		z, e := zip.NewReader(f, st.Size())
		if e != nil {
			return e
		}
		for _, x := range z.File {
			if x.Mode()&os.ModeSymlink != 0 {
				return fs.ErrInvalid
			}
			if e = check(x.Name, int64(x.UncompressedSize64)); e != nil {
				return e
			}
			if x.FileInfo().IsDir() {
				continue
			}
			r, e := x.Open()
			if e != nil {
				return e
			}
			_, e = io.Copy(io.Discard, io.LimitReader(aiContextReader{ctx, r}, int64(x.UncompressedSize64)+1))
			e = errors.Join(e, r.Close())
			if e != nil {
				return e
			}
		}
		return nil
	}
	var reader io.Reader = f
	if strings.HasSuffix(name, ".tar.gz") {
		g, e := gzip.NewReader(f)
		if e != nil {
			return e
		}
		defer g.Close()
		reader = g
	} else if strings.HasSuffix(name, ".tar.bz2") {
		reader = bzip2.NewReader(f)
	} else if strings.HasSuffix(name, ".tar.xz") {
		x, e := xz.NewReader(f)
		if e != nil {
			return e
		}
		reader = x
	} else {
		return nil
	}
	t := tar.NewReader(reader)
	for {
		h, e := t.Next()
		if e == io.EOF {
			n, e := io.Copy(io.Discard, io.LimitReader(aiContextReader{ctx, reader}, (1<<20)+1))
			if n > 1<<20 {
				return fs.ErrInvalid
			}
			return e
		}
		if e != nil {
			return e
		}
		if e = check(h.Name, h.Size); e != nil {
			return e
		}
		if h.Typeflag == tar.TypeSymlink || h.Typeflag == tar.TypeLink {
			if strings.ContainsAny(h.Linkname, "\\:") || path.IsAbs(h.Linkname) || strings.HasPrefix(path.Clean(path.Join(path.Dir(h.Name), h.Linkname)), "../") {
				return fs.ErrInvalid
			}
			continue
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeXHeader && h.Typeflag != tar.TypeXGlobalHeader {
			return fs.ErrInvalid
		}
		if _, e = io.Copy(io.Discard, aiContextReader{ctx, t}); e != nil {
			return e
		}
	}
}
func (l *Library) aiCheck(ctx context.Context, f *os.File, p Package, progress func(int64)) error {
	if !p.AILocalHash {
		return transfer.CheckContext(ctx, f, p.Size, p.Digest, progress)
	}
	// Model data only. Executables never use this path or acquire source trust.
	if p.Purpose != "ai-file" || !strings.HasPrefix(p.URL, "https://huggingface.co/") {
		return fs.ErrPermission
	}
	if _, e := f.Seek(0, 0); e != nil {
		return e
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(aiContextReader{ctx, f}, p.Size+1))
	if e != nil || n != p.Size {
		return transfer.BadDigest
	}
	sum := hex.EncodeToString(h.Sum(nil))
	key := "Config/ai-local-hashes/" + p.ID + ".txt"
	old, e := l.read(key)
	if e == nil && string(old) != sum {
		return transfer.BadDigest
	}
	if errors.Is(e, fs.ErrNotExist) && strings.HasSuffix(f.Name(), p.Digest+".part") {
		return l.save(key, []byte(sum))
	}
	return e
}

type aiContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r aiContextReader) Read(b []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(b)
}

// Release references before considering content deletion. Shared files and any
// file registered with the built-in AI remain owned by their other users.
func (l *Library) aiRemovalPlan(ids []string) (AIPlan, error) {
	p, e := l.aiPlan(ids)
	if e != nil {
		return p, e
	}
	selected := map[string]bool{}
	for _, id := range ids {
		set, ok := l.document(id)
		if ok {
			selected[set.ID] = true
		}
	}
	referenced := map[string]bool{}
	for _, set := range l.aiCandidates() {
		if set.Purpose != "ai-set" || selected[set.ID] {
			continue
		}
		f, e := l.verified(set)
		if e == nil {
			f.Close()
			for _, id := range strings.Split(set.Requires, ",") {
				referenced[id] = true
			}
		}
	}
	for id, pkg := range l.libraryModels() {
		if l.aiModelReferenced(id) {
			referenced[pkg.ID] = true
		}
	}
	l.ai.mu.Lock()
	active := l.ai.stop != nil
	l.ai.mu.Unlock()
	if active {
		return p, errors.New("Stop eerst de actieve AI-vraag voordat je modelbestanden verwijdert.")
	}
	base, _ := initialPackages()
	for _, pkg := range base {
		if pkg.Purpose == "ai" {
			referenced[pkg.ID] = true
		}
	}
	p.Download = 0
	for i := range p.Files {
		p.Files[i].Download = 0
		for _, pkg := range l.aiCandidates() {
			if pkg.Path() == p.Files[i].Path && !referenced[pkg.ID] && l.statusCheck(pkg) == nil {
				p.Files[i].Download = pkg.Size
				p.Download += pkg.Size
			}
		}
	}
	return p, nil
}
func (w *Kiwix) aiRemove(ids []string, confirm bool) (any, error) {
	if !confirm {
		return w.l.aiRemovalPlan(ids)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stop != nil || len(w.state.Queue) > 0 || w.state.Audit.Running {
		return nil, errors.New("Rond de wachtrij en controles eerst af.")
	}
	l := w.l
	l.packageMu.Lock()
	defer l.packageMu.Unlock()
	plan, e := l.aiRemovalPlan(ids)
	if e != nil {
		return nil, e
	}
	if e = l.writer(); e != nil {
		return nil, e
	}
	for _, file := range plan.Files {
		if file.Download == 0 {
			continue
		}
		for _, p := range l.aiCandidates() {
			if p.Path() != file.Path {
				continue
			}
			if e = l.safe(p.Path(), false); e != nil {
				return nil, e
			}
			if e = l.root.Remove(p.Path()); e != nil && !errors.Is(e, fs.ErrNotExist) {
				return nil, e
			}
			if l.safe(p.receipt(), false) == nil {
				_ = l.root.Remove(p.receipt())
			}
			l.checks.Delete(p.Path())
			break
		}
	}
	return true, nil
}
func (l *Library) aiFileReferenced(p Package) bool {
	if l.aiModelReferenced("ai-library-model-" + p.Digest) {
		return true
	}
	for _, set := range l.aiCandidates() {
		if set.Purpose != "ai-set" {
			continue
		}
		if slicesContains(strings.Split(set.Requires, ","), p.ID) {
			f, e := l.verified(set)
			if e == nil {
				f.Close()
				return true
			}
		}
	}
	return false
}
func slicesContains(a []string, b string) bool {
	for _, v := range a {
		if v == b {
			return true
		}
	}
	return false
}
func (w *Kiwix) refreshAILibrary(ctx context.Context) error {
	// Refresh only sources with a locally installed set, not the whole model hub.
	known := map[string]aicatalog.Entry{}
	for _, r := range w.l.aiRegistry().Entries {
		for _, v := range r.Variants {
			p, ok := w.l.aiSet(r, v)
			if ok && w.l.statusCheck(p) == nil {
				known[aiEntryKey(r)] = r
				break
			}
		}
	}
	c := aicatalog.New()
	var errs []error
	enginesLoaded := false
	for _, r := range known {
		if r.Source == "engines" {
			if enginesLoaded {
				continue
			}
			enginesLoaded = true
			page, e := c.Engines(ctx)
			if e != nil {
				errs = append(errs, e)
				continue
			}
			for _, candidate := range page.Entries {
				for _, old := range known {
					if old.Source == "engines" && old.ID == candidate.ID && aicatalog.ValidEntry(candidate) {
						if e = w.l.aiStore(candidate); e != nil {
							errs = append(errs, e)
						}
					}
				}
			}
			continue
		}
		source, id := r.Source, r.ID
		if r.Scope != "" {
			source = "piper"
			id = r.Scope
		}
		fresh, e := c.Inspect(ctx, source, id)
		if e != nil {
			errs = append(errs, e)
			continue
		}
		if e = w.l.aiStore(fresh); e != nil {
			errs = append(errs, e)
		}
	}
	return errors.Join(errs...)
}

func (l *Library) aiVerifySet(ctx context.Context, p Package) error {
	f, e := l.verified(p)
	if e != nil {
		return e
	}
	f.Close()
	all, _ := l.packages()
	byID := map[string]Package{}
	for _, p := range all {
		byID[p.ID] = p
	}
	for _, id := range strings.Split(p.Requires, ",") {
		file, ok := byID[id]
		if !ok {
			return fs.ErrInvalid
		}
		f, e := l.verified(file)
		if e != nil {
			return e
		}
		if file.AIFileName != "" {
			e = checkAIArchive(ctx, f, file.AIFileName)
		}
		f.Close()
		if e != nil {
			return e
		}
	}
	return nil
}

func (l *Library) aiCachedEntry(source, id string) (aicatalog.Entry, bool) {
	var latest aicatalog.Entry
	found := false
	for _, r := range l.aiRegistry().Entries {
		if aiEntryKey(r) == source+":"+id+":" || source == "piper" && r.Scope == id {
			if !found || r.Modified > latest.Modified {
				latest = r
				found = true
			}
		}
	}
	return latest, found
}

func (l *Library) aiBuiltinRows() []aicatalog.Entry {
	base, _ := initialPackages()
	var rows []aicatalog.Entry
	for _, p := range base {
		if !modelID(p.ID) || l.statusCheck(p) != nil {
			continue
		}
		format := "GGUF"
		if isMLX(p.ID) {
			format = "MLX"
		}
		rows = append(rows, aicatalog.Entry{ID: p.ID, Source: "builtin", Name: p.NL, Author: p.Publisher, Type: "llm", License: p.License, Card: p.DescriptionNL + "\n\nAanwezig via de ingebouwde AI. De bestaande modelregistratie en voorkeur blijven behouden. / Present through built-in AI. Its registration and preference are preserved.", Variants: []aicatalog.Variant{{ID: aicatalog.Hash("builtin-" + p.ID), Title: p.NL, Builtin: true, Format: format, Status: "complete", Integrity: "source-sha256", Revision: p.Version, Engines: []string{"CarryOnDrive"}, Files: []aicatalog.File{{Name: path.Base(p.Path()), URL: p.URL, SHA256: p.Digest, Size: p.Size}}, Size: p.Size, PackageID: p.documentID(), Present: true}}})
	}
	return rows
}

func (l *Library) aiPayloadSignature(p Package) string {
	all, _ := l.packages()
	byID := map[string]Package{}
	for _, p := range all {
		byID[p.ID] = p
	}
	var ids []string
	for _, id := range strings.Split(p.Requires, ",") {
		file := byID[id]
		name := strings.ToLower(path.Base(file.AIFileName))
		if name == "readme.md" || name == "model_card" || strings.HasPrefix(name, "license") {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// Model choices travel with the drive; protect references from every computer.
func (l *Library) aiModelReferenced(id string) bool {
	if l.portableAIOptions().Model == id {
		return true
	}
	entries, err := fs.ReadDir(l.root.FS(), "Config/ai-model-hosts")
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := l.read("Config/ai-model-hosts/" + entry.Name())
		var options AIOptions
		if err != nil || json.Unmarshal(raw, &options) != nil {
			return true
		}
		if options.Model == id {
			return true
		}
	}
	return false
}
