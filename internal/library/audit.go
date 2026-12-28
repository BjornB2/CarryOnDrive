package library

import (
	"carryondrive/internal/reader"
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Issue struct {
	original                        fs.FileInfo
	ID, File, Title, Status, Reason string
	CanRestore, CanDownload         bool
	doc                             wiki.Document
}
type Audit struct {
	Running                  bool
	Current, Finished, Error string
	Checked, Total           int
	Items                    []Issue
}

const proofs = "Updates/verified/kiwix"

func (l *Library) receipt(d wiki.Document) error {
	data, e := json.Marshal(d)
	if e != nil {
		return e
	}
	if e = l.save(proofs+"/"+d.Digest+".json", data); e != nil {
		return e
	}
	return l.save(receipts+"/"+d.Digest+".json", data)
}
func (l *Library) listDocs(folder string) []wiki.Document {
	var out []wiki.Document
	if l.safe(folder+"/entry", false) != nil {
		return nil
	}
	entries, _ := fs.ReadDir(l.root.FS(), folder)
	for _, entry := range entries {
		path := folder + "/" + entry.Name()
		if !strings.HasSuffix(path, ".json") || l.safe(path, false) != nil {
			continue
		}
		data, e := l.read(path)
		var d wiki.Document
		if e == nil && json.Unmarshal(data, &d) == nil && d.Valid() && entry.Name() == d.Digest+".json" {
			out = append(out, d)
		}
	}
	return out
}
func (w *Kiwix) inventory() []Issue {
	l := w.l
	found := map[string]Issue{}
	for _, folder := range []string{"Config/receipts/wikipedia", receipts} {
		for _, d := range l.listDocs(folder) {
			found[bookPath(d.Book)] = Issue{ID: d.ID, File: d.File, Title: d.Title, doc: d}
		}
	}
	known := map[string]wiki.Document{}
	for _, b := range w.state.Books {
		known[bookPath(b)] = wiki.Document{Book: b}
	}
	for _, d := range l.listDocs(proofs) {
		known[bookPath(d.Book)] = d
	}
	if l.safe("Library/entry", false) == nil {
		folders, _ := fs.ReadDir(l.root.FS(), "Library")
		for _, folder := range folders {
			dir := "Library/" + folder.Name()
			if !folder.IsDir() || l.safe(dir+"/entry", false) != nil {
				continue
			}
			files, _ := fs.ReadDir(l.root.FS(), dir)
			for _, file := range files {
				path := dir + "/" + file.Name()
				if _, ok := found[path]; ok || !strings.HasSuffix(file.Name(), ".zim") || l.safe(path, false) != nil {
					continue
				}
				d, ok := known[path]
				id, title := d.ID, d.Title
				if !ok {
					id = path
					title = file.Name()
				}
				found[path] = Issue{ID: id, Title: title, File: file.Name(), Status: "unregistered", CanRestore: ok, doc: d}
			}
		}
	}
	items := make([]Issue, 0, len(found))
	for _, item := range found {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].File < items[j].File })
	return items
}
func (w *Kiwix) AuditAction(action, id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closing || w.stop != nil {
		return errors.New("Wacht tot de huidige taak klaar is.")
	}
	var selected Issue
	items := w.inventory()
	if action != "audit" {
		if e := w.l.writer(); e != nil {
			return e
		}
		for _, it := range w.state.Audit.Items {
			if it.ID == id {
				selected = it
				break
			}
		}
		if selected.ID == "" || !(action == "restore" && selected.CanRestore || action == "repair" && selected.CanDownload) {
			return fs.ErrInvalid
		}
		for _, it := range items {
			if it.ID == id && it.File != selected.File {
				return fs.ErrInvalid
			}
		}
		items = append([]Issue{}, w.state.Audit.Items...)
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.stop = cancel
	a := Audit{Running: true, Total: len(items)}
	if action != "audit" {
		a.Current = selected.File
		a.Total = 1
	}
	w.state.Audit = a
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()
		var err error
		for i, it := range items {
			if action != "audit" && it.ID != id {
				continue
			}
			if err = ctx.Err(); err != nil {
				break
			}
			w.mu.Lock()
			w.state.Audit.Current = it.File
			w.mu.Unlock()
			if action != "audit" {
				if err = w.fix(ctx, action, it); err != nil {
					break
				}
				it.Status = "ok"
				it.Reason = ""
				it.CanDownload = false
				it.CanRestore = false
			} else if it.Status != "unregistered" {
				w.inspect(ctx, &it)
			}
			items[i] = it
			w.mu.Lock()
			w.state.Audit.Checked++
			w.mu.Unlock()
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			w.state.Audit.Error = err.Error()
		}
		if err == nil || action != "audit" {
			w.state.Audit.Items = items
		}
		w.state.Audit.Current = ""
		w.state.Audit.Running = false
		w.state.Audit.Finished = time.Now().UTC().Format(time.RFC3339)
		w.stop = nil
		w.scan()
		w.restore()
		if action != "audit" && err == nil {
			if e := w.guide(); e != nil {
				w.state.Audit.Error = e.Error()
			}
		}
	}()
	return nil
}
func (w *Kiwix) inspect(ctx context.Context, it *Issue) {
	d := it.doc
	l := w.l
	path := bookPath(d.Book)
	e := l.safe(path, false)
	if e == nil {
		it.original, e = l.root.Lstat(path)
	}
	if errors.Is(e, fs.ErrNotExist) {
		it.Status = "missing"
		it.CanDownload = true
		return
	}
	if e == nil {
		e = w.localCheck(ctx, path, d)
	}
	if errors.Is(e, transfer.BadDigest) {
		it.Status = "damaged"
		it.CanDownload = true
		return
	}
	if e != nil {
		it.Status = "unreadable"
		it.Reason = e.Error()
		return
	}
	it.Status = "ok"
	if l.writer() == nil {
		backup := proofs + "/" + d.Digest + ".json"
		if _, e = l.root.Lstat(backup); errors.Is(e, fs.ErrNotExist) {
			raw, _ := json.Marshal(d)
			_ = l.save(backup, raw)
		}
	}
}
func (w *Kiwix) localCheck(ctx context.Context, path string, d wiki.Document) error {
	if err := w.l.safe(path, false); err != nil {
		return err
	}
	f, err := w.l.root.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = transfer.CheckContext(ctx, f, d.Size, d.Digest, nil); err != nil {
		return err
	}
	return reader.Probe(w.l.state.Path, filepath.Join(w.l.state.Path, path))
}
func (w *Kiwix) fix(ctx context.Context, action string, it Issue) error {
	l := w.l
	d := it.doc
	path := bookPath(d.Book)
	if e := l.safe(path, true); e != nil {
		return e
	}
	if action != "restore" || !d.Valid() {
		online, release, err := w.onlineContext(ctx, "Kiwix")
		if err != nil {
			return err
		}
		defer release()
		ctx = online
	}
	if action == "restore" {
		if !d.Valid() {
			var e error
			d, _, e = w.verify(ctx, d.Book)
			if e != nil {
				return e
			}
		}
		if e := w.localCheck(ctx, path, d); e != nil {
			return e
		}
		return l.receipt(d)
	}
	current, sources, e := w.verify(ctx, d.Book)
	if e != nil {
		return e
	}
	if d.Digest != current.Digest {
		return transfer.BadDigest
	}

	temp := "Updates/staging/" + d.Digest + ".repair"
	if e = l.safe(temp, true); e != nil {
		return e
	}
	var received int64
	if st, err := l.root.Lstat(temp); err == nil {
		received = st.Size()
	}
	if l.Status().Free < d.Size-received+workspace {
		return errors.New("Onvoldoende schijfruimte voor herstel.")
	}
	f, e := l.root.OpenFile(temp, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	if e = errors.Join(d.Download(ctx, f, sources, func(int64) {}), f.Sync(), f.Close()); e != nil {
		return e
	}
	if e = w.localCheck(ctx, temp, d); e != nil {
		if errors.Is(e, transfer.BadDigest) && l.writer() == nil {
			l.root.Rename(temp, temp+".invalid-"+rand.Text())
		}
		return e
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = l.writer(); e != nil {
		return e
	}
	if e = l.safe(path, true); e != nil {
		return e
	}
	var backup string
	st, e := l.root.Lstat(path)
	if e == nil {
		if it.Status != "damaged" || it.original == nil || !os.SameFile(st, it.original) || st.Size() != it.original.Size() || !st.ModTime().Equal(it.original.ModTime()) {
			return fs.ErrExist
		}
		if w.viewing == it.ID {
			w.viewer.Close()
			w.viewer = nil
			w.viewing = ""
		}
		backup = "Updates/recovery/" + rand.Text() + "-" + d.File
		if e = l.safe(backup, true); e != nil {
			return e
		}
		if e = l.root.Rename(path, backup); e != nil {
			return e
		}
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if e = l.root.Rename(temp, path); e != nil {
		if backup != "" {
			return errors.Join(e, l.root.Rename(backup, path))
		}
		return e
	}
	return l.receipt(d)
}
