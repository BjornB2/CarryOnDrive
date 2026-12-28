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
	"time"
)

const externalFile = "Updates/kiwix-external.json"

type External struct {
	Old, New                               wiki.Book
	Path, Digest, Error                    string
	Ready, Running, OldRemoved, NeedDelete bool
	Received, Shortage                     int64
}

func (w *Kiwix) loadExternal() {
	if w.l.safe(externalFile, false) != nil {
		return
	}
	data, e := w.l.read(externalFile)
	var x External
	if e == nil && json.Unmarshal(data, &x) == nil && x.Old.Valid() && x.New.Valid() && series(x.Old) == series(x.New) && filepath.IsAbs(x.Path) {
		x.Running = false
		if _, exists := w.docs[x.Old.ID]; !exists {
			x.OldRemoved = true
		}
		w.external = &x
	}
}
func (w *Kiwix) saveExternal(x External) error {
	raw, e := json.Marshal(x)
	if e != nil {
		return e
	}
	if e = w.l.save(externalFile, raw); e != nil {
		return e
	}
	w.external = &x
	return nil
}
func (w *Kiwix) discard(x External) error {
	l := w.l
	if e := l.writer(); e != nil {
		return e
	}
	if x.Digest != "" {
		if e := transfer.DiscardStage(l.state.Path, x.Path, l.state.ID, x.Digest); e != nil && !errors.Is(e, fs.ErrNotExist) {
			return e
		}
	}
	if e := l.root.Remove(externalFile); e != nil {
		return e
	}
	w.external = nil
	return nil
}
func (w *Kiwix) SpaceChoice(action, id, path, confirm string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if (action == "stage" || action == "erase-first") && !w.allowed("Kiwix") {
		return errOffline
	}

	if e := w.l.writer(); e != nil {
		return e
	}
	if w.closing || w.stop != nil {
		return errors.New("Wacht tot de huidige taak klaar is.")
	}
	var x External
	if w.external != nil {
		x = *w.external
		if x.New.ID != id {
			return fs.ErrInvalid
		}
		if action == "discard-stage" && confirm == x.New.File {
			return w.discard(x)
		}
		if action != "transfer" && (action != "stage" || path != x.Path) {
			return fs.ErrInvalid
		}
	} else {
		for _, u := range w.updates() {
			if u.New.ID == id {
				x = External{Old: u.Old, New: u.New, Path: path}
				break
			}
		}
		if x.New.ID == "" {
			return fs.ErrInvalid
		}
		for _, b := range w.state.Queue {
			if b.ID == id {
				return errors.New("Deze editie staat al in de wachtrij.")
			}
		}
		if action == "erase-first" {
			if confirm != x.Old.File || w.available() < 0 || w.available()+x.Old.Size < w.remaining(x.New)+workspace {
				return errors.New("Onvoldoende ruimte na verwijdering of ongeldige bevestiging.")
			}
			if !reader.Available(w.l.state.Path) {
				return errors.New("Haal eerst de Kiwix-lezer op.")
			}
			if _, e := w.l.root.Lstat(bookPath(x.New)); !errors.Is(e, fs.ErrNotExist) {
				return fs.ErrExist
			}
			previous := w.state.Queue
			if err := w.saveQueue(append([]wiki.Book{x.New}, previous...)); err != nil {
				return err
			}
			if err := w.deleteInstalled(x.Old.ID, confirm); err != nil {
				return errors.Join(err, w.saveQueue(previous))
			}
			return w.launch()
		}
		if action != "stage" || !filepath.IsAbs(path) {
			return errors.New("Kies een bestaande map via een absoluut pad.")
		}
	}
	if action == "transfer" && !x.Ready {
		return fs.ErrInvalid
	}
	if !reader.Available(w.l.state.Path) {
		return errors.New("Haal eerst de Kiwix-lezer op.")
	}
	x.Running = true
	x.Error = ""
	if e := w.saveExternal(x); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
	w.stop = cancel
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()
		var err error
		if action == "stage" {
			err = w.stage(ctx, &x)
		} else {
			err = w.copyStage(ctx, &x, confirm)
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		w.stop = nil
		x.Running = false
		if err == nil && action == "transfer" {
			w.scan()
			w.state.Audit = Audit{}
			w.restore()
			if e := w.guide(); e != nil {
				err = e
			} else {
				err = w.discard(x)
				if err == nil {
					return
				}
			}
		}
		if err != nil {
			x.Error = err.Error()
		}
		if e := w.saveExternal(x); e != nil {
			x.Error = e.Error()
			w.external = &x
		}
	}()
	return nil
}
func (w *Kiwix) stage(ctx context.Context, x *External) error {
	ctx, release, err := w.onlineContext(ctx, "Kiwix")
	if err != nil {
		return err
	}
	defer release()
	l := w.l
	d, sources, e := w.verify(ctx, x.New)
	if e != nil {
		return e
	}
	if x.Digest != "" && x.Digest != d.Digest {
		return wiki.BadDigest
	}
	x.New = d.Book
	x.Digest = d.Digest
	w.mu.Lock()
	e = w.saveExternal(*x)
	w.mu.Unlock()
	if e != nil {
		return e
	}
	f, e := transfer.OpenStage(l.state.Path, x.Path, l.state.ID, d.Digest, d.Size, true)
	if e != nil {
		return e
	}
	defer f.Close()
	bind, e := transfer.StageBinding(f)
	if e != nil {
		return e
	}
	bound := false
	if e = d.Download(ctx, f, sources, func(n int64) {
		if n > 0 && !bound {
			bound = bind() == nil
		}
		x.Received = n
		w.mu.Lock()
		w.external.Received = n
		w.mu.Unlock()
	}); e != nil {
		return e
	}
	if e = bind(); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = transfer.CheckContext(ctx, f, d.Size, d.Digest, nil); e != nil {
		return e
	}
	if e = reader.Probe(l.state.Path, f.Name()); e != nil {
		return e
	}
	x.Ready = true
	return nil
}
func (w *Kiwix) copyStage(ctx context.Context, x *External, confirm string) error {
	l := w.l
	d := wiki.Document{Book: x.New, Digest: x.Digest}
	if !d.Valid() {
		return fs.ErrInvalid
	}
	src, e := transfer.OpenStage(l.state.Path, x.Path, l.state.ID, d.Digest, d.Size, false)
	if e != nil {
		return e
	}
	defer src.Close()
	if e = transfer.CheckContext(ctx, src, d.Size, d.Digest, nil); e != nil {
		if errors.Is(e, transfer.BadDigest) {
			x.Ready = false
		}
		return e
	}
	if e = reader.Probe(l.state.Path, src.Name()); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	target := bookPath(d.Book)
	temp := "Updates/staging/" + d.Digest + ".copy-" + rand.Text()
	if e = l.writer(); e != nil {
		return e
	}
	if e = l.safe(target, true); e != nil {
		return e
	}
	if e = l.safe(temp, true); e != nil {
		return e
	}
	if _, e = l.root.Lstat(target); e == nil {
		if e = w.localCheck(ctx, target, d); e != nil {
			return e
		}
	} else if errors.Is(e, fs.ErrNotExist) {
		if e = w.ensureSpace(x, confirm); e != nil {
			return e
		}
		dst, err := l.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		defer l.root.Remove(temp)
		if err = errors.Join(transfer.Copy(ctx, src, dst, nil), dst.Close()); err != nil {
			return err
		}
		if e = w.localCheck(ctx, temp, d); e != nil {
			return e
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
	} else {
		return e
	}
	return l.receipt(d)
}
func (w *Kiwix) ensureSpace(x *External, confirm string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	free := w.available()
	if free >= x.New.Size+workspace {
		return nil
	}
	if x.OldRemoved || free < 0 || free+x.Old.Size < x.New.Size+workspace || confirm != x.Old.File {
		return errors.New("Controleer de doelruimte en bevestig het verwijderen van de oude editie.")
	}
	if e := w.deleteInstalled(x.Old.ID, confirm); e != nil {
		return e
	}
	x.OldRemoved = true
	if e := w.saveExternal(*x); e != nil {
		return e
	}
	if w.available() < x.New.Size+workspace {
		return errors.New("Onvoldoende vrije ruimte.")
	}
	return nil
}
