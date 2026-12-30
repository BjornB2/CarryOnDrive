package main

// Optional upstream firmware choices are complete immutable pack recipes. The
// web flasher, clients and APK remain pinned by the signed/embedded baseline.
import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"carryondrive/internal/wiki"
)

const radioOffersPath = "Config/catalog/radio-release-offers-v1.json"
const radioOffersLimit = 32 << 20

func verifiedRadioAsset(root *os.Root, a asset) bool {
	f, e := root.Open(a.name())
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() != a.Size {
		return false
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, a.Size+1))
	return e == nil && n == a.Size && fmt.Sprintf("sha256:%x", h.Sum(nil)) == a.Digest
}

type radioReleaseMetadata struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct {
		Name, State, Digest string
		Size                int64
		URL                 string `json:"browser_download_url"`
	}
}
type radioOfferRecord struct {
	Repo, Base string
	Metadata   json.RawMessage
}
type radioOfferCache struct {
	Version int
	Records []radioOfferRecord
}

var radioTag = regexp.MustCompile(`^(companion-|repeater-|room-server-)?v([0-9]+\.[0-9]+\.[0-9]+)(\.[0-9a-f]{7,12})?$`)
var radioDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var meshCoreVersionToken = regexp.MustCompile(`-v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9a-f]{7,12})?`)
var radioEmbeddedRevisions = sync.OnceValue(func() [2]string { p := newPacks(); return [2]string{p.defs[0].Revision, p.defs[1].Revision} })

func radioRepo(i int) string { return []string{"meshtastic/firmware", "meshcore-dev/MeshCore"}[i] }
func radioBook(i int, d firmwarePack, manual bool) wiki.Book {
	name := []string{"Meshtastic", "MeshCore"}[i]
	return wiki.Book{ID: "radio:" + name + ":" + d.Revision, Title: name, Publisher: "GitHub", Purpose: "radio", Category: "radio", Format: "PACK", Size: d.Bytes, Date: d.Revision, Description: d.Client.Name + " · " + d.Android.Name, ManualOnly: manual}
}
func radioState(i int, d firmwarePack) packState {
	var labels []string
	for _, tag := range d.Versions[[]string{"firmware", "companion"}[i]] {
		tag = strings.TrimPrefix(strings.TrimPrefix(tag, "companion-"), "v")
		parts := strings.Split(tag, ".")
		labels = append(labels, strings.Join(parts[:min(3, len(parts))], "."))
	}
	return packState{Firmware: strings.Join(labels, " · "), ClientVersion: d.Client.Name, APKURL: d.Android.URL, Store: d.Store, AndroidVersion: d.Android.Name, APKSize: d.Android.Size, Total: d.Bytes, Revision: d.Revision}
}
func cloneRadioPack(d firmwarePack) firmwarePack {
	raw, _ := json.Marshal(d)
	var out firmwarePack
	json.Unmarshal(raw, &out)
	return out
}
func newerRadioTag(a, b string) bool {
	x, y := radioTag.FindStringSubmatch(a), radioTag.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i, v := range strings.Split(x[2], ".") {
		av, _ := strconv.ParseUint(v, 10, 32)
		bv, _ := strconv.ParseUint(strings.Split(y[2], ".")[i], 10, 32)
		if av != bv {
			return av > bv
		}
	}
	return x[1] == y[1] && x[3] != "" && y[3] != "" && a != b
}
func radioAssetKey(i int, name, tag string) string {
	if i == 0 {
		token := strings.TrimPrefix(tag, "v")
		if !strings.HasPrefix(name, "firmware-") || !strings.HasSuffix(name, "-"+token+".zip") {
			return ""
		}
		return strings.TrimSuffix(name, "-"+token+".zip") + "-VERSION.zip"
	}
	if strings.Count(name, "-v") != 1 || !meshCoreVersionToken.MatchString(name) {
		return ""
	}
	return meshCoreVersionToken.ReplaceAllString(name, "-VERSION")
}

func deriveRadioOffer(i int, base firmwarePack, raw []byte) (firmwarePack, bool, error) {
	var m radioReleaseMetadata
	if len(raw) > 8<<20 || json.Unmarshal(raw, &m) != nil || m.Draft || m.Prerelease || len(m.Tag) > 64 || len(m.Assets) > 4000 {
		return firmwarePack{}, false, fs.ErrInvalid
	}
	match := radioTag.FindStringSubmatch(m.Tag)
	if match == nil || i == 0 && match[1] != "" || i == 1 && match[1] == "" {
		return firmwarePack{}, false, fs.ErrInvalid
	}
	role := "firmware"
	if i == 1 {
		role = strings.TrimSuffix(match[1], "-")
	}
	tags := base.Versions[role]
	if len(tags) == 0 {
		return firmwarePack{}, false, fs.ErrInvalid
	}
	if m.Tag != tags[0] && (slices.Contains(tags, m.Tag) || !newerRadioTag(m.Tag, tags[0])) {
		return base, false, nil
	}
	byKey := map[string]asset{}
	for _, a := range m.Assets {
		key := radioAssetKey(i, a.Name, m.Tag)
		if key == "" {
			continue
		}
		if path.Base(a.Name) != a.Name || strings.ContainsAny(a.Name, "\\?#%") || a.State != "uploaded" || !radioDigest.MatchString(a.Digest) || a.Size <= 0 || a.Size > 1<<31 || a.URL != "https://github.com/"+radioRepo(i)+"/releases/download/"+m.Tag+"/"+a.Name {
			return firmwarePack{}, false, fs.ErrInvalid
		}
		if _, ok := byKey[key]; ok {
			return firmwarePack{}, false, fs.ErrInvalid
		}
		byKey[key] = asset{Tag: m.Tag, URL: a.URL, Size: a.Size, Digest: a.Digest}
	}
	var replacement []asset
	for _, old := range base.Files {
		if old.Tag != tags[0] {
			continue
		}
		key := radioAssetKey(i, path.Base(old.URL), old.Tag)
		next, ok := byKey[key]
		if key == "" || !ok {
			return firmwarePack{}, false, fmt.Errorf("complete %s firmware release missing %s", role, path.Base(old.URL))
		}
		replacement = append(replacement, next)
	}
	if len(replacement) == 0 {
		return firmwarePack{}, false, fs.ErrInvalid
	}
	if m.Tag == tags[0] {
		var current []asset
		for _, a := range base.Files {
			if a.Tag == tags[0] {
				current = append(current, a)
			}
		}
		if !slices.Equal(current, replacement) {
			return firmwarePack{}, false, fmt.Errorf("existing radio release changed")
		}
		return base, false, nil
	}
	out := cloneRadioPack(base)
	// Retain the former current firmware as fallback, dropping only the oldest
	// generation of this role. Other roles and auxiliary software are unchanged.
	out.Versions[role] = []string{m.Tag, tags[0]}
	out.Files = replacement
	for _, a := range base.Files {
		if !slices.Contains(tags, a.Tag) || a.Tag == tags[0] {
			out.Files = append(out.Files, a)
		}
	}
	out.Bytes = out.Client.Size + out.Android.Size
	for _, a := range append(append([]asset{}, out.Web...), out.Files...) {
		out.Bytes += a.Size
	}
	out.Revision = ""
	encoded, _ := json.Marshal(out)
	sum := sha256.Sum256(encoded)
	out.Revision = fmt.Sprintf("%x", sum[:6])
	return out, true, nil
}

func (p *packs) rememberRadio(i int, d firmwarePack, manual bool) generation {
	if p.offers == nil {
		p.offers = map[string]generation{}
	}
	if p.offerManual == nil {
		p.offerManual = map[string]bool{}
	}
	dir := p.dir
	if d.Revision != radioEmbeddedRevisions()[i] {
		dir = filepath.Join(dir, "LoRa", "versions", fmt.Sprint(i), d.Revision)
	}
	g := generation{dir: dir, def: d, info: radioState(i, d)}
	p.offers[radioBook(i, d, manual).ID] = g
	p.offerManual[radioBook(i, d, manual).ID] = manual
	return g
}
func (p *packs) applyRadioRecord(r radioOfferRecord) (bool, error) {
	i := 0
	if r.Repo == radioRepo(1) {
		i = 1
	} else if r.Repo != radioRepo(0) {
		return false, fs.ErrInvalid
	}
	var base generation
	for id, g := range p.offers {
		if strings.HasPrefix(id, "radio:"+[]string{"Meshtastic", "MeshCore"}[i]+":") && g.def.Revision == r.Base {
			base = g
			break
		}
	}
	if base.def.Revision == "" {
		return false, fmt.Errorf("radio baseline no longer trusted")
	}
	d, changed, e := deriveRadioOffer(i, base.def, r.Metadata)
	if e != nil {
		return false, e
	}
	if !changed {
		return true, nil
	}
	b := radioBook(i, d, true)
	if prior, ok := p.offers[b.ID]; ok {
		a, _ := json.Marshal(prior.def)
		b, _ := json.Marshal(d)
		if !bytes.Equal(a, b) {
			return false, fmt.Errorf("radio recipe revision collision")
		}
	}
	g := p.rememberRadio(i, d, true)
	// Retain older queued recipes after a signed catalogue refresh, but never
	// replace its newer target with an older cache branch during offline replay.
	selectLatest := p.defs[i].Revision == r.Base
	if !selectLatest {
		selectLatest = true
		strict := false
		for role, tags := range p.defs[i].Versions {
			next := d.Versions[role]
			if len(tags) == 0 || len(next) == 0 {
				selectLatest = false
				break
			}
			if tags[0] == next[0] {
				continue
			}
			x, y := radioTag.FindStringSubmatch(next[0]), radioTag.FindStringSubmatch(tags[0])
			if x == nil || y == nil || x[2] == y[2] || !newerRadioTag(next[0], tags[0]) {
				selectLatest = false
				break
			}
			strict = true
		}
		selectLatest = selectLatest && strict
	}
	if selectLatest {
		p.defs[i] = d
		p.latest[i] = g
	}
	return true, nil
}

// AcceptRadioRelease is called only by the library's explicit online metadata
// check. It queues nothing and never starts a flasher or contacts a device.
func (p *packs) AcceptRadioRelease(repo string, metadata []byte) (bool, error) {
	p.Lock()
	defer p.Unlock()
	i := 0
	if repo == radioRepo(1) {
		i = 1
	} else if repo != radioRepo(0) {
		return false, fs.ErrInvalid
	}
	if p.dir == "" {
		return false, fs.ErrInvalid
	}
	if e := p.checkRadioOfferCache(); e != nil {
		return false, e
	}
	var incoming radioReleaseMetadata
	if len(metadata) > 8<<20 || json.Unmarshal(metadata, &incoming) != nil {
		return false, fs.ErrInvalid
	}
	// An already observed tag cannot roll a later queued generation backwards,
	// even when two official Meshtastic builds share the semantic core version.
	for _, record := range p.offerRecords {
		var prior radioReleaseMetadata
		if record.Repo == repo && json.Unmarshal(record.Metadata, &prior) == nil && prior.Tag == incoming.Tag {
			var base generation
			for id, g := range p.offers {
				if strings.HasPrefix(id, "radio:"+[]string{"Meshtastic", "MeshCore"}[i]+":") && g.def.Revision == record.Base {
					base = g
					break
				}
			}
			if base.def.Revision == "" {
				return false, fs.ErrInvalid
			}
			candidate, _, e := deriveRadioOffer(i, base.def, metadata)
			if e != nil {
				return false, e
			}
			stored, _, e := deriveRadioOffer(i, base.def, record.Metadata)
			if e != nil {
				return false, e
			}
			a, _ := json.Marshal(candidate)
			b, _ := json.Marshal(stored)
			if !bytes.Equal(a, b) {
				return false, fmt.Errorf("existing radio release changed")
			}
			return true, nil
		}
	}
	d, changed, e := deriveRadioOffer(i, p.defs[i], metadata)
	if e != nil {
		return false, e
	}
	if !changed {
		return p.offerManual[radioBook(i, d, true).ID], nil
	}
	if len(p.offerRecords) >= 256 {
		return false, fmt.Errorf("radio offer cache is full")
	}
	// Persist only the validated selected assets, not release notes, author data
	// or unrelated binaries. Hundreds of immutable queued plans remain bounded.
	selected := map[string]bool{}
	for _, a := range d.Files {
		if a.Tag == incoming.Tag {
			selected[a.URL] = true
		}
	}
	compact := radioReleaseMetadata{Tag: incoming.Tag}
	for _, a := range incoming.Assets {
		if selected[a.URL] {
			compact.Assets = append(compact.Assets, a)
		}
	}
	canonical, _ := json.Marshal(compact)
	record := radioOfferRecord{Repo: repo, Base: p.defs[i].Revision, Metadata: canonical}
	records := append(append([]radioOfferRecord{}, p.offerRecords...), record)
	raw, e := json.Marshal(radioOfferCache{Version: 1, Records: records})
	if e != nil || len(raw) > radioOffersLimit {
		return false, fs.ErrInvalid
	}
	if p.saveOffers != nil {
		e = p.saveOffers(raw)
	} else {
		e = p.saveRadioOffers(raw)
	}
	if e != nil {
		return false, e
	}
	g := p.rememberRadio(i, d, true)
	p.defs[i] = d
	p.latest[i] = g
	p.offerRecords = records
	return true, nil
}
func (p *packs) checkRadioOfferCache() error {
	r, e := os.OpenRoot(p.dir)
	if e != nil {
		return e
	}
	defer r.Close()
	for _, name := range []string{"Config", "Config/catalog", radioOffersPath} {
		st, e := r.Lstat(name)
		if os.IsNotExist(e) {
			if len(p.offerRecords) == 0 {
				return nil
			}
			return fs.ErrInvalid
		}
		if e != nil {
			return e
		}
		if st.Mode()&os.ModeSymlink != 0 || name == radioOffersPath && !st.Mode().IsRegular() {
			return fs.ErrInvalid
		}
	}
	f, e := r.Open(radioOffersPath)
	if e != nil {
		return e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, radioOffersLimit+1))
	var c radioOfferCache
	if e != nil || len(raw) > radioOffersLimit || json.Unmarshal(raw, &c) != nil || c.Version != 1 {
		return fs.ErrInvalid
	}
	want, _ := json.Marshal(p.offerRecords)
	got, _ := json.Marshal(c.Records)
	if !bytes.Equal(want, got) {
		return fmt.Errorf("radio offer cache was not validated")
	}
	return nil
}
func (p *packs) saveRadioOffers(data []byte) error {
	r, e := os.OpenRoot(p.dir)
	if e != nil {
		return e
	}
	defer r.Close()
	for _, name := range []string{"Config", "Config/catalog"} {
		st, e := r.Lstat(name)
		if os.IsNotExist(e) {
			if e = r.Mkdir(name, 0700); e != nil {
				return e
			}
		} else if e != nil {
			return e
		} else if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return fs.ErrInvalid
		}
	}
	if st, e := r.Lstat(radioOffersPath); e == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
		return fs.ErrInvalid
	} else if e != nil && !os.IsNotExist(e) {
		return e
	}
	tmp := radioOffersPath + ".tmp"
	f, e := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer r.Remove(tmp)
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return r.Rename(tmp, radioOffersPath)
}
func (p *packs) loadRadioOffers() {
	r, e := os.OpenRoot(p.dir)
	if e != nil {
		return
	}
	defer r.Close()
	for _, name := range []string{"Config", "Config/catalog", radioOffersPath} {
		st, e := r.Lstat(name)
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return
		}
	}
	f, e := r.Open(radioOffersPath)
	if e != nil {
		return
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, radioOffersLimit+1))
	var cache radioOfferCache
	if e != nil || len(raw) > radioOffersLimit || json.Unmarshal(raw, &cache) != nil || cache.Version != 1 || len(cache.Records) > 256 {
		return
	}
	// Replay into a private copy first; corrupt caches never partly change the
	// trusted catalogue or erase the user's original bytes.
	q := &packs{dir: p.dir, defs: append([]firmwarePack{}, p.defs...), latest: p.latest, offers: map[string]generation{}, offerManual: map[string]bool{}}
	for id, g := range p.offers {
		q.offers[id] = g
		q.offerManual[id] = p.offerManual[id]
	}
	for _, record := range cache.Records {
		if _, e = q.applyRadioRecord(record); e != nil {
			return
		}
	}
	p.defs, p.latest, p.offers, p.offerRecords = q.defs, q.latest, q.offers, cache.Records
	p.offerManual = q.offerManual
	for i := range p.defs {
		choice, _ := r.ReadFile(radioChoice(i))
		for id, g := range p.offers {
			if strings.HasPrefix(id, "radio:"+[]string{"Meshtastic", "MeshCore"}[i]+":") && g.def.Revision == string(choice) && g.exists(i) {
				p.setLive(i, g)
				break
			}
		}
	}
}

func (p *packs) RadioReleaseSources() map[string]string {
	p.Lock()
	defer p.Unlock()
	out := map[string]string{}
	for i := range p.defs {
		g := p.selected(i, p.dir)
		if g.dir == "" || !g.exists(i) {
			continue
		}
		tags := g.def.Versions[[]string{"firmware", "companion"}[i]]
		if len(tags) > 0 {
			out[radioRepo(i)] = tags[0]
		}
	}
	return out
}
