package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

const policyFile = "Config/kiwix-updates.json"
const workspace int64 = 2 << 20

type Update struct {
	Old, New wiki.Book
	transfer.Space
}

func series(b wiki.Book) string {
	if b.Name == "" || b.Date == "" {
		return ""
	}
	return strings.Join([]string{b.Category, b.Name, b.Language, b.Flavour}, "\x00")
}
func newer(a, b wiki.Book) bool {
	x, e := time.Parse(time.RFC3339, a.Date)
	y, f := time.Parse(time.RFC3339, b.Date)
	return e == nil && f == nil && x.After(y)
}
func (w *Kiwix) remaining(b wiki.Book) int64 {
	if p, ok := w.l.document(b.ID); ok && p.aiSetupPackage() {
		return max(0, p.Size-w.l.received(p)) + p.UnpackedSize
	}
	if w.state.Job.ID == b.ID && w.stop != nil {
		return max(0, w.state.Job.Size-w.state.Job.Received)
	}
	for _, p := range w.state.Pending {
		if p.ID == b.ID {
			return p.Size - p.Received
		}
	}
	if p, ok := w.l.document(b.ID); ok {
		return b.Size - w.l.received(p)
	}
	return b.Size
}
func (w *Kiwix) available() int64 {
	free := w.l.Status().Free
	for _, b := range w.state.Queue {
		free -= w.remaining(b)
	}
	return free
}
func (w *Kiwix) updates() []Update {
	var result []Update
	free := w.available()
	for _, pair := range transfer.Newer(w.state.Installed, w.state.Books, series, newer) {
		old, next := pair[0], pair[1]
		if old.ID == next.ID || old.File == next.File {
			continue
		}
		if _, ok := w.docs[next.ID]; ok {
			continue
		}
		result = append(result, Update{old, next, transfer.Plan(w.remaining(next), 0, free, workspace)})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].New.File < result[j].New.File })
	return result
}
func (w *Kiwix) Snapshot() WikiState {
	w.mu.Lock()
	defer w.mu.Unlock()
	state := w.state
	state.AppUpdate = w.appUpdateNotice()
	state.Updates = w.updates()
	if w.external != nil {
		x := *w.external
		free := w.available()
		x.NeedDelete = !x.OldRemoved && free < x.New.Size+workspace

		x.Shortage = max(0, x.New.Size+workspace-free)
		state.External = &x
	}
	return state
}
func (w *Kiwix) SetPolicy(p transfer.Policy) error {
	if !p.Valid() {
		return errors.New("Ongeldig update-interval.")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	data, _ := json.Marshal(p)
	if err := w.l.save(policyFile, data); err != nil {
		return err
	}
	w.state.Policy = p
	return nil
}
func (w *Kiwix) UpdateAll() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.updateAll()
}
func (w *Kiwix) updateAll() error {
	if !w.allowed("Kiwix") {
		return errOffline
	}
	for _, u := range w.updates() {
		if w.external != nil && w.external.New.ID == u.New.ID {
			continue
		}
		if w.available()-workspace < w.remaining(u.New) {
			continue
		}
		found := false
		for _, item := range w.state.Queue {
			if item.ID == u.New.ID {
				found = true
			}
		}
		if !found {
			if err := w.start(u.New.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
func (w *Kiwix) Schedule() {
	w.state.Policy = transfer.Policy{Days: 1, Keep: "0"}
	if data, e := w.l.read(logPath); e == nil {
		var h UpdateLog
		if json.Unmarshal(data, &h) == nil {
			w.state.Log = h
			w.state.CheckError = h.Failure
		}
	}
	if !w.state.Writable {
		return
	}
	if w.l.safe(policyFile, false) == nil {
		if data, err := w.l.read(policyFile); err == nil {
			// Older files omit Keep. An explicit empty string means keep all.
			p := transfer.Policy{Keep: w.state.Policy.Keep}
			if json.Unmarshal(data, &p) == nil && p.Valid() {
				w.state.Policy = p
			}
		}
	}

	if w.state.Policy.Days > 0 {
		w.state.Policy.Days = 1
	}
	w.startupCheck = w.network.ctx != nil
}
func (w *Kiwix) checkUpdates(ctx context.Context, background bool) error {
	w.mu.Lock()
	last, _ := time.Parse(time.RFC3339Nano, w.state.Log.Attempt)
	now := time.Now().UTC()
	if !w.allowed("GitHub") {
		w.mu.Unlock()
		return errOffline
	}
	if w.closing || w.state.Checking || !w.state.Writable {
		w.mu.Unlock()
		return errors.New("Updatecontrole niet beschikbaar.")
	}
	if background && !w.state.Policy.Due(last, now) {
		if w.state.Policy.Days > 0 && w.state.Log.ReleaseOfferSchema < releaseOfferSchema {
			notices := append([]ReleaseNotice{}, w.state.Log.Releases...)
			w.state.Checking = true
			w.state.Background = true
			w.mu.Unlock()
			return w.backfillLegacyReleaseOffers(ctx, notices)
		}
		w.mu.Unlock()
		return nil
	}
	w.state.Checking = true
	w.state.Background = background
	w.state.Log.Attempt = now.Format(time.RFC3339Nano)
	w.saveLog()
	w.mu.Unlock()
	scope, release, e := w.onlineContext(ctx, "GitHub")
	var notices []ReleaseNotice
	err := e
	if e == nil {
		defer release()
		aiErr := w.refreshAILibrary(scope)
		defErr := w.l.refreshDefinitions(scope)
		err = w.fetchCatalog(scope)
		if defErr != nil {
			err = badDefinitions
		}
		if aiErr != nil {
			err = errors.Join(err, aiErr)
		}
		notices = w.releases(scope)
	}
	var list []Update
	if err == nil && background {
		list = w.LibraryState().Updates
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.state.Log.Releases = notices
	if e == nil && ctx.Err() == nil {
		w.state.Log.ReleaseOfferSchema = releaseOfferSchema
	}
	w.state.Checking = false
	w.state.Background = false
	if err != nil {
		w.state.CheckError = err.Error()
	} else {
		partial := false
		for _, n := range notices {
			if n.Failed {
				partial = true
			}
		}
		if !partial {
			w.state.Log.Success = time.Now().UTC().Format(time.RFC3339)
		}
		if background && ctx.Err() == nil {
			w.autoQueue(list, now)
		}
	}
	w.state.Log.Failure = w.state.CheckError
	w.saveLog()
	return err
}
func (w *Kiwix) autoQueue(list []Update, now time.Time) {
	p := w.state.Policy
	if p.Days == 0 || p.Metered {
		return
	}
	h := &w.state.Log
	if day := now.Format("2006-01-02"); h.Day != day {
		h.Day = day
		h.Used = 0
	}
	budget := w.available() - workspace - p.ReserveGB*1e9
	if p.LimitGB > 0 {
		budget = min(budget, p.LimitGB*1e9-h.Used)
	}
	for _, u := range list {
		if u.New.ManualOnly {
			continue
		}
		i := map[string]int{"documents": 0, "maps": 1, "software": 2, "radio": 3}[module(u.New)]
		if p.Modes[i] != "auto" && !(i == 0 && p.Modes[i] == "" && p.Automatic) {
			continue
		}
		if needsRadioBrowsers(u.New.ID) && u.Remaining >= 0 {
			_, extra, _, err := w.radioInstallers()
			if err != nil {
				continue
			}
			u.Remaining += extra
		}
		if u.Remaining > budget || u.Remaining < 0 {
			continue
		}
		ids, e := w.l.expandDependencies([]string{u.New.ID})
		if e != nil || len(ids) != 1 {
			continue
		}
		n := len(w.state.Queue)
		if w.startBatch(ids) == nil && len(w.state.Queue) > n {
			budget -= u.Remaining
			h.Used += u.Remaining
		}
	}
}
