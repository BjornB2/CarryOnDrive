package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
)

type Failure struct {
	Book  wiki.Book
	Error string
}

func (w *Kiwix) ChangeQueue(action, id, confirm string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.l.writer(); err != nil {
		return err
	}
	if w.closing || w.state.Audit.Running || w.external != nil && w.external.Running {
		return fs.ErrPermission
	}
	var b wiki.Book
	index := -1
	for i, item := range w.state.Queue {
		if item.ID == id {
			b = item
			index = i
			break
		}
	}
	if action == "up" || action == "down" {
		delta := 1
		if action == "up" {
			delta = -1
		}
		next, e := transfer.Move(w.state.Queue, index, delta)
		if e != nil {
			return e
		}
		return w.saveQueue(next)
	}
	if index < 0 {
		if p, ok := w.l.document(id); ok && w.l.received(p) > 0 {
			b.File = p.Path()
		}
		for _, item := range w.state.Failures {
			if item.Book.ID == id {
				b = item.Book
			}
		}
		for _, item := range w.state.Pending {
			if item.ID == id {
				b = item.Book
			}
		}
	}
	if action != "cancel" || id == "" || confirm == "" || confirm != b.File {
		return fs.ErrInvalid
	}
	if index == 0 && w.stop != nil {
		w.cancelID = id
		w.stop()
		return nil
	}
	if w.ahead != nil && w.ahead.id == id {
		w.ahead.stop()
		<-w.ahead.done
		w.ahead = nil
	}
	return w.cancelQueued(id)
}
func (w *Kiwix) cancelQueued(id string) error {
	l := w.l
	if e := l.writer(); e != nil {
		return e
	}
	if p, ok := l.document(id); ok && p.ID == aiNomicPackageID {
		descriptors, err := indexModelStoreDescriptors(aiNomicManifest, defaultIndexModelStorePins())
		if err != nil {
			return err
		}
		shared := map[string]bool{}
		for _, queued := range w.state.Queue {
			if queued.ID == id {
				continue
			}
			if other, ok := l.document(queued.ID); ok {
				if m, ok := pinnedModels[other.ID]; ok {
					for _, b := range m.blobs {
						shared[b.Digest] = true
					}
				}
			}
		}
		for _, d := range descriptors {
			if shared[d.Digest] {
				continue
			}
			name := indexModelStoreSource + "/blobs/sha256-" + strings.TrimPrefix(d.Digest, "sha256:") + ".partial"
			if err = l.safe(name, false); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return err
			}
			if err = l.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	if p, ok := l.document(id); ok && p.resumable() && l.safe(p.stage(), false) == nil {
		if err := l.root.Remove(p.stage()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if p.ExtractID != "" && l.safe(p.stage()+".checkpoint", false) == nil {
			_ = l.root.Remove(p.stage() + ".checkpoint")
		}
	}
	for _, p := range w.state.Pending {
		if p.ID != id || strings.HasPrefix(p.ID, "document:") {
			continue
		}
		name := partial(p.Document)
		if l.safe(name, false) == nil {
			if err := l.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		for _, path := range []string{latest, jobs + "/" + p.Digest + ".json"} {
			if l.safe(path, false) != nil {
				continue
			}
			raw, err := l.read(path)
			var d wiki.Document
			if err == nil && json.Unmarshal(raw, &d) == nil && d.ID == id && d.Digest == p.Digest {
				if err = l.root.Remove(path); err != nil {
					return err
				}
			}
		}
	}
	q := slices.DeleteFunc(slices.Clone(w.state.Queue), func(b wiki.Book) bool { return b.ID == id })
	failures := slices.DeleteFunc(slices.Clone(w.state.Failures), func(f Failure) bool { return f.Book.ID == id })
	if err := w.persist(q, failures); err != nil {
		return err
	}
	w.state.Pending = slices.DeleteFunc(slices.Clone(w.state.Pending), func(p Pending) bool { return p.ID == id })
	if w.state.Job.ID == id {
		w.state.Job = Job{Status: "idle"}
		if len(q) > 0 {
			w.pauseHead()
		}
	}
	return nil
}
