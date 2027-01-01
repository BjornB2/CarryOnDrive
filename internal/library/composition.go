package library

import (
	"carryondrive/internal/aicatalog"
	"carryondrive/internal/wiki"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"slices"
)

const compositionPath = "Config/composition.json"

// Overrides use stable series keys, independent of the current edition date.
type Override struct {
	Selected bool
	Variant  string
}

var profileLanguage = regexp.MustCompile("^[a-z]{2,3}(-[a-zA-Z0-9]{1,8})*$")

type Composition struct {
	Models    []string `json:",omitempty"`
	Languages []string
	Level     string
	Levels    map[string]string `json:",omitempty"`
	Profiles  []string
	Manual    map[string]Override
}

func (c Composition) valid() bool {
	if !slices.Contains([]string{"compact", "standard", "extended"}, c.Level) || c.Manual == nil || c.Profiles == nil || len(c.Profiles) > 12 {
		return false
	}
	if c.Languages != nil && len(c.Languages) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, name := range c.Models {
		if !modelID(name) || seen[name] {
			return false
		}
		seen[name] = true
	}
	for _, code := range c.Languages {
		if len(code) > 32 || !profileLanguage.MatchString(code) || seen[code] {
			return false
		}
		seen[code] = true
	}
	profiles := []string{"Starter", "Essential", "Voyager", "Maritime", "Off-grid", "Preparedness", "Maker", "Education", "Radio", "Medical", "IT & Computing", "Books & Culture"}
	for key, level := range c.Levels {
		if !slices.Contains(profiles, key) || !slices.Contains([]string{"compact", "standard", "extended"}, level) {
			return false
		}
	}
	for _, key := range c.Profiles {
		if key != "Complete" && !slices.Contains(profiles, key) {
			return false
		}
	}
	for k, v := range c.Manual {
		if len(k) == 0 || len(k) > 512 || len(v.Variant) > 128 {
			return false
		}
	}
	return true
}

func (l *Library) Composition() (Composition, error) {
	initial := Composition{Level: "standard", Profiles: []string{}, Manual: map[string]Override{}}
	if e := l.safe(compositionPath, false); e != nil {
		return initial, e
	}
	raw, e := l.read(compositionPath)
	if errors.Is(e, fs.ErrNotExist) {
		return initial, nil
	}
	var c Composition
	if e != nil || json.Unmarshal(raw, &c) != nil || !c.valid() {
		return initial, fs.ErrInvalid
	}
	return c, nil
}
func (l *Library) SaveComposition(c Composition) error {
	data, e := json.Marshal(c)
	if e != nil || len(data) > 65536 || !c.valid() {
		return fs.ErrInvalid
	}
	return l.save(compositionPath, data)
}

// Validate the whole batch against the current catalogue and free space before
// persisting a single queue change. Do not resume a separately paused queue.
func (w *Kiwix) StartBatch(ids []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.startBatch(ids)
}
func (w *Kiwix) startBatch(ids []string) error {
	if err := w.l.writer(); err != nil {
		return err
	}
	if len(ids) == 0 || w.closing || w.state.Audit.Running || w.external != nil && w.external.Running {
		return fs.ErrInvalid
	}
	available := w.available() - workspace
	books := map[string]wiki.Book{}
	for _, b := range w.state.Books {
		books[b.ID] = b
	}
	queued := map[string]bool{}
	next := slices.Clone(w.state.Queue)
	for _, b := range next {
		queued[b.ID] = true
	}
	// Include prerequisites before budgeting, even for a single manual download.
	expanded, err := w.l.expandDependencies(ids)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(expanded, needsRadioBrowsers) {
		extra, _, _, e := w.radioInstallers()
		if e != nil {
			return e
		}
		expanded = append(expanded, extra...)
	}
	for _, id := range expanded {
		if _, ok := w.docs[id]; ok || queued[id] {
			continue
		}
		b := books[id]
		b.ID = id
		if p, exists := w.l.document(id); exists {
			if p.aiSetupPackage() {
				if w.l.statusCheck(p) == nil {
					continue
				}
			} else if isOllamaCatalogModel(p.ID) {
				if w.l.ollamaModelStatus(p.ID) == nil {
					continue
				}
			} else if f, e := w.l.verified(p); e == nil {
				f.Close()
				continue
			}
			if p.Purpose == "ai" && aicatalog.EphemeralDownload(p.URL) {
				return errAIEphemeral
			}
		}
		b, ok := w.l.queuedBook(b)
		if !ok || w.external != nil && w.external.New.ID == id {
			return fs.ErrInvalid
		}
		if !w.allowed(provider(b)) {
			return errOffline
		}
		n := w.remaining(b)
		if n < 0 || n > available {
			return errors.New("Onvoldoende schijfruimte voor de wachtrij.")
		}
		available -= n
		next = append(next, b)
		queued[id] = true
	}
	if len(next) == len(w.state.Queue) {
		return nil
	}
	start := len(w.state.Queue) == 0 && w.stop == nil
	failures := slices.DeleteFunc(slices.Clone(w.state.Failures), func(f Failure) bool { return queued[f.Book.ID] })
	if err := w.persist(next, failures); err != nil {
		return err
	}
	if start {
		return w.launch()
	}
	return nil
}
