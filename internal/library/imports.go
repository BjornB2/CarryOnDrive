package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"crypto/rand"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

const ownApps = "Software/Local"

func destination(name string) string {
	if name == "" || len(name) > 220 || !utf8.ValidString(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\:*?\"<>|") || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return ""
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".epub", ".pdf":
		return looseDir
	case ".zip", ".gz", ".xz", ".7z", ".msi", ".exe", ".dmg", ".pkg", ".deb", ".rpm", ".appimage", ".apk", ".iso", ".img":
		return ownApps
	}
	return ""
}

func (w *Kiwix) CheckImport(name string, size int64) string {
	l := w.l
	dir := destination(name)
	if dir == "" || size <= 0 || dir == looseDir && (size > maxDoc || strings.ToLower(path.Ext(name)) == ".txt" && size > maxText) {
		return "format"
	}
	w.mu.Lock()
	free := w.available()
	w.mu.Unlock()
	if size > free {
		return "space"
	}
	target := dir + "/" + name
	if l.writer() != nil || l.safe(target, true) != nil {
		return "drive"
	}
	if _, e := l.root.Lstat(target); e == nil {
		return "exists"
	}
	return "ok"
}

// Check again under the write lock. The initial check avoids transferring a large
// browser request body when the destination already exists.
func (w *Kiwix) Import(name string, size int64, src io.Reader) string {
	l := w.l
	l.importMu.Lock()
	defer l.importMu.Unlock()
	if code := w.CheckImport(name, size); code != "ok" {
		return code
	}
	dir := destination(name)
	target := dir + "/" + name
	tmp := dir + "/.import-" + rand.Text()
	f, e := l.root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "drive"
	}
	defer l.root.Remove(tmp)
	n, e := io.CopyN(f, src, size)
	syncErr := f.Sync()
	closeErr := f.Close()
	if e != nil || n != size || syncErr != nil || closeErr != nil || l.writer() != nil {
		return "drive"
	}
	// Reserve the final name only after the staging file is durable.
	marker, e := l.root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(e) {
		return "exists"
	}
	if e != nil {
		return "drive"
	}
	if marker.Close() != nil || l.root.Rename(tmp, target) != nil {
		_ = l.root.Remove(target)
		return "drive"
	}
	return "ok"
}

type LocalInfo struct{ ID, Title, Language, Subject, Platform, Version string }

func metaPath(id string) string { return "Config/local/" + strings.SplitN(id, ":", 2)[1] + ".json" }
func (l *Library) enrich(b *wiki.Book) {
	var m LocalInfo
	data, e := l.read(metaPath(b.ID))
	if e != nil || json.Unmarshal(data, &m) != nil || m.ID != b.ID {
		return
	}
	if m.Title != "" {
		b.Title = m.Title
	}
	b.Language = m.Language
	b.Tags = m.Subject
	b.Platform = m.Platform
	b.Date = m.Version
}
func (l *Library) LocalApps() []wiki.Book {
	var result []wiki.Book
	if l.safe(ownApps+"/probe", false) != nil {
		return nil
	}
	entries, _ := fs.ReadDir(l.root.FS(), ownApps)
	for _, entry := range entries {
		name := entry.Name()
		if destination(name) != ownApps {
			continue
		}
		st, e := entry.Info()
		if e != nil || !st.Mode().IsRegular() {
			continue
		}
		b := wiki.Book{ID: "app:" + strings.TrimPrefix(looseID(name, st), "loose:"), Category: "software", Name: name, File: name, Title: name, Format: strings.ToUpper(path.Ext(name)[1:]), Size: st.Size(), Preferred: true}
		l.enrich(&b)
		result = append(result, b)
	}
	return result
}
func (l *Library) SaveLocal(m LocalInfo) error {
	for _, s := range []string{m.Title, m.Language, m.Subject, m.Platform, m.Version} {
		if len(s) > 240 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return fs.ErrInvalid
		}
	}
	for _, b := range append(l.looseFiles(), l.LocalApps()...) {
		if b.ID == m.ID {
			data, _ := json.Marshal(m)
			return l.save(metaPath(m.ID), data)
		}
	}
	return fs.ErrNotExist
}
func (l *Library) AppCopy(id string) (*os.File, string, error) {
	for _, b := range l.LocalApps() {
		if b.ID != id {
			continue
		}
		name := ownApps + "/" + b.File
		if l.safe(name, false) != nil {
			break
		}
		f, e := l.root.Open(name)
		if e != nil {
			break
		}
		st, e := f.Stat()
		if e == nil && st.Mode().IsRegular() && transfer.SingleLink(f) && "app:"+strings.TrimPrefix(looseID(b.File, st), "loose:") == id {
			return f, b.File, nil
		}
		f.Close()
	}
	return nil, "", fs.ErrInvalid
}
