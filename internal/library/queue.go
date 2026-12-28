package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"errors"
	"io"
	"slices"
)

const queuePath = "Updates/kiwix-queue.json"

func (w *Kiwix) loadQueue() {
	if w.l.safe(queuePath, false) != nil {
		return
	}
	f, err := w.l.root.Open(queuePath)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16<<20))
	var saved transfer.Queue[wiki.Book, Failure]
	if err != nil || saved.Decode(data) != nil {
		return
	}
	seen := map[string]bool{}
	for _, b := range saved.Pending {
		b, valid := w.l.queuedBook(b)
		if _, ok := w.docs[b.ID]; ok || seen[b.ID] || !valid {
			continue
		}
		seen[b.ID] = true
		w.state.Queue = append(w.state.Queue, b)
	}
	for _, f := range saved.Failures {
		book, valid := w.l.queuedBook(f.Book)
		if !valid {
			continue
		}
		f.Book = book
		if _, ok := w.docs[f.Book.ID]; !ok && !seen[f.Book.ID] {
			w.state.Failures = append(w.state.Failures, f)
			seen[f.Book.ID] = true
		}
	}
	if w.state.Job.Status == "paused" && seen[w.state.Job.ID] {
		w.state.Job = Job{Status: "idle"}
	}
	if len(w.state.Queue) > 0 {
		w.pauseHead()
	}
}
func (w *Kiwix) pauseHead() {
	b := w.state.Queue[0]
	j := Job{ID: b.ID, Size: b.Size, Status: "paused"}
	for _, p := range w.state.Pending {
		if p.ID == b.ID {
			j.Received = p.Received
			j.Size = p.Size
		}
	}
	if p, ok := w.l.document(b.ID); ok {
		j.Received = w.l.received(p)
	}
	w.state.Job = j
}
func (w *Kiwix) saveQueue(q []wiki.Book) error {
	return w.persist(q, w.state.Failures)
}
func (w *Kiwix) persist(q []wiki.Book, failures []Failure) error {
	data, e := (transfer.Queue[wiki.Book, Failure]{Pending: q, Failures: failures}).Encode()
	if e != nil {
		return e
	}
	if len(data) > 16<<20 {
		return errors.New("Wachtrij is vol.")
	}
	if e = w.l.save(queuePath, data); e != nil {
		return e
	}
	w.state.Queue = q
	w.state.Failures = failures
	return nil
}
func (w *Kiwix) RemoveQueued(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, b := range w.state.Queue {
		if b.ID != id {
			continue
		}
		if w.ahead != nil && w.ahead.id == id {
			w.ahead.stop()
			<-w.ahead.done
			w.ahead = nil
		}
		if i == 0 && w.stop != nil {
			return errors.New("Pauzeer eerst de download.")
		}
		if e := w.saveQueue(slices.Delete(slices.Clone(w.state.Queue), i, i+1)); e != nil {
			return e
		}
		if i == 0 {
			w.network.waiting = ""
			w.state.Job = Job{Status: "idle"}
			if len(w.state.Queue) > 0 {
				w.pauseHead()
			}
		}
		return nil
	}
	return errors.New("Deze editie staat niet in de wachtrij.")
}
func (w *Kiwix) Start(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.start(id)
}
func (w *Kiwix) start(id string) error {
	if w.state.Audit.Running {
		return errors.New("Wacht tot de huidige taak klaar is.")
	}
	if w.external != nil && (w.external.Running || w.external.New.ID == id) {
		return errors.New("Rond eerst de tijdelijke overdracht af.")
	}
	if w.closing {
		return errors.New("De bibliotheek sluit af.")
	}
	if e := w.l.writer(); e != nil {
		return e
	}
	if _, ok := w.docs[id]; ok {
		return errors.New("Deze editie staat al op de schijf.")
	}
	q := w.state.Queue
	for i, b := range q {
		if b.ID == id {
			if i == 0 && w.stop == nil {
				w.network.waiting = ""
				return w.launch()
			}
			return errors.New("Deze editie staat al in de wachtrij.")
		}
	}
	if p, ok := w.l.document(id); needsRadioBrowsers(id) || ok && (p.Requires != "" || p.DownloadAvailable != nil) {
		return w.startBatch([]string{id})
	}
	var candidate wiki.Book
	for _, b := range w.state.Books {
		if b.ID == id {
			candidate = b
			break
		}
	}
	for _, p := range w.state.Pending {
		if p.ID == id {
			candidate = p.Book
		}
	}
	for _, f := range w.state.Failures {
		if f.Book.ID == id {
			candidate = f.Book
		}
	}
	candidate.ID = id
	candidate, valid := w.l.queuedBook(candidate)
	if !valid {
		return errors.New("Haal de Kiwix-catalogus opnieuw op.")
	}
	if !w.allowed(provider(candidate)) {
		return errOffline
	}
	next := append(slices.Clone(q), candidate)
	if w.remaining(candidate) > w.available()-workspace {
		return errors.New("Onvoldoende schijfruimte voor de wachtrij.")
	}
	failures := slices.DeleteFunc(slices.Clone(w.state.Failures), func(f Failure) bool { return f.Book.ID == id })
	if e := w.persist(next, failures); e != nil {
		return e
	}
	if len(q) == 0 {
		return w.launch()
	}
	return nil
}
