package library

import (
	"carryondrive/internal/reader"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

const aiE5IndexModel = "multilingual-e5-small:int8"

type aiIndexProfile struct {
	Model, QueryLanguage, DBDir string
	Dimensions                  int
}

func indexProfile(model string) aiIndexProfile {
	if model == aiIndexModel {
		return aiIndexProfile{aiIndexModel, aiIndexQueryLanguage, "Indexes/AI/sources", aiIndexDimensions}
	}
	return aiIndexProfile{aiE5IndexModel, "multilingual", "Indexes/AI/e5-small-v1/sources", 384}
}
func validIndexProfile(model string, dims int, language string) bool {
	if model != aiIndexModel && model != aiE5IndexModel {
		return false
	}
	p := indexProfile(model)
	return dims == p.Dimensions && language == p.QueryLanguage
}
func e5SetupIDs() []string {
	base := aiHostRuntimeID()
	if len(bundledIndexRuntimeArchive(e5BaseHostID())) > 0 {
		base = e5BaseHostID()
	}
	return []string{base, e5HostRuntimeID(), aiE5ModelPackageID, aiWindowsPrerequisiteID}
}
func (p aiIndexProfile) SetupIDs() []string {
	if p.Model == aiIndexModel {
		return []string{aiHostRuntimeID(), aiNomicPackageID}
	}
	return e5SetupIDs()
}
func (c *aiIndexControl) profile() aiIndexProfile { return indexProfile(c.model) }
func (w *Kiwix) indexProfile() aiIndexProfile {
	c := &w.l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(w.l)
	return c.profile()
}
func (c *aiIndexControl) diskState() aiIndexDiskState {
	p := c.profile()
	return aiIndexDiskState{LastError: boundedIndexText(c.lastError, 512), Version: 1, Mode: c.mode, Model: p.Model, Dimensions: p.Dimensions, QueryLanguage: p.QueryLanguage, Selected: c.selected, Records: c.records, Calibration: c.calibration, E5NoticeDismissed: c.upgradeNoticeDismissed, ExplanationDismissed: c.explanationDismissed, LegacyRecords: c.legacyRecords, Rebuild: c.rebuildIDs()}
}

// Missing/damaged state must not silently replace an existing index.
func (l *Library) hasLegacyIndex() bool {
	if l.root == nil {
		return false
	}
	for _, name := range []string{aiIndexStatePath, "Indexes/AI/topic-indexes.json"} {
		if l.safe(name, false) == nil {
			if st, e := l.root.Lstat(name); e == nil && st.Mode().IsRegular() {
				return true
			}
		}
	}
	if l.safe("Indexes/AI/sources/probe", false) != nil {
		return false
	}
	f, e := l.root.Open("Indexes/AI/sources")
	if e != nil {
		return false
	}
	defer f.Close()
	entries, e := f.ReadDir(-1)
	if e != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".sqlite") {
			return true
		}
	}
	return false
}
func (l *Library) indexModelStatus(ctx context.Context, model string) error {
	if model == aiIndexModel {
		return l.nomicStatus(ctx)
	}
	return l.e5Status(ctx)
}

type AIIndexUpgradeRequest struct {
	Confirm bool
	IDs     []string
}

// Explicit opt-in changes only the target namespace, never an old database.
func (w *Kiwix) UpgradeAIIndex(q AIIndexUpgradeRequest) error {
	if !q.Confirm || len(q.IDs) == 0 {
		return fs.ErrInvalid
	}
	if e := w.l.writer(); e != nil {
		return e
	}
	if _, _, _, _, ok := w.indexRuntimeForModel(aiE5IndexModel); !ok {
		return errors.New("Download eerst de indexer-runtime")
	}
	if !w.indexPrerequisiteReady() {
		return errors.New("Installeer eerst Microsoft Visual C++")
	}
	if e := w.l.e5Status(context.Background()); e != nil {
		return errors.New("Download eerst E5-small en de bijbehorende runtime")
	}
	sources := w.indexSources()
	if _, e := selectIndexIDs(q.IDs, sources); e != nil {
		return e
	}
	topics := w.topicIndexes(sources)
	c := &w.l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(w.l)
	if c.stateErr != nil {
		return c.stateErr
	}
	if c.closed {
		return fs.ErrClosed
	}
	if c.running {
		return errors.New("Pauzeer eerst het indexeren")
	}
	for _, id := range q.IDs {
		eligible := false
		s := sources[id]
		r := c.legacyRecords[id]
		if r.Fingerprint == s.Fingerprint && (r.Indexed > 0 || r.Chunks > 0) && w.indexDBExists(indexProfile(aiIndexModel), id) {
			eligible = true
		}
		for _, topic := range topics {
			for _, ts := range topic.Sources {
				if ts.ID == id {
					eligible = true
				}
			}
		}
		if !eligible {
			return fs.ErrInvalid
		}
	}
	return c.upgradeToE5Locked(w.l, q.IDs...)
}
func (c *aiIndexControl) upgradeToE5Locked(l *Library, ids ...string) error {
	if len(ids) == 0 {
		return fs.ErrInvalid
	}
	next := c.diskState()
	next.LastError = ""
	rebuild := map[string]bool{}
	for _, id := range next.Rebuild {
		rebuild[id] = true
	}
	selected := map[string]bool{}
	for _, id := range next.Selected {
		selected[id] = true
	}
	next.Selected = append([]string{}, next.Selected...)
	for _, id := range ids {
		rebuild[id] = true
		if !selected[id] {
			next.Selected = append(next.Selected, id)
			selected[id] = true
		}
	}
	next.Rebuild = nil
	for id := range rebuild {
		next.Rebuild = append(next.Rebuild, id)
	}
	sort.Strings(next.Rebuild)
	raw, e := json.Marshal(next)
	if e != nil {
		return e
	}
	if len(raw) > 2<<20 {
		return fs.ErrInvalid
	}
	if e = l.save(aiIndexStatePath, raw); e != nil {
		return e
	}
	c.rebuild = rebuild
	c.selected = next.Selected
	c.lastError = ""
	c.forecast = indexForecast{}
	return nil
}
func (c *aiIndexControl) rebuildIDs() []string {
	ids := []string{}
	for id, on := range c.rebuild {
		if on {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
func (c *aiIndexControl) recordsFor(model string) map[string]aiIndexRecord {
	if model == aiIndexModel {
		if c.legacyRecords == nil {
			c.legacyRecords = map[string]aiIndexRecord{}
		}
		return c.legacyRecords
	}
	return c.records
}
func (c *aiIndexControl) activeRecords() map[string]aiIndexRecord { return c.recordsFor(c.activeModel) }
func (c *aiIndexControl) sourceProfile(s aiIndexSource) aiIndexProfile {
	if r, ok := c.records[s.ID]; ok && r.Fingerprint == s.Fingerprint {
		return indexProfile(aiE5IndexModel)
	}
	if !c.rebuild[s.ID] {
		if r := c.legacyRecords[s.ID]; r.Fingerprint == s.Fingerprint && (r.Indexed > 0 || r.Chunks > 0 || r.Cursor > 0 || r.Complete) {
			return indexProfile(aiIndexModel)
		}
	}
	return indexProfile(aiE5IndexModel)
}

func (w *Kiwix) indexDBExists(profile aiIndexProfile, id string) bool {
	name := fmt.Sprintf("%s/%x.sqlite", profile.DBDir, sha256.Sum256([]byte(id)))
	if w.l.safe(name, false) != nil {
		return false
	}
	st, e := w.l.root.Lstat(name)
	return e == nil && st.Mode().IsRegular() && st.Size() >= 4096
}

// A partial E5 rebuild never masks a usable old index.
func (w *Kiwix) queryProfileGroups(sources []aiIndexSource) (e5, legacy []aiIndexSource) {
	c := &w.l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(w.l)
	for _, s := range sources {
		current := c.records[s.ID]
		old := c.legacyRecords[s.ID]
		hasNew := current.Fingerprint == s.Fingerprint && (current.Chunks > 0 || current.Indexed > 0) && w.indexDBExists(indexProfile(aiE5IndexModel), s.ID)
		hasOld := old.Fingerprint == s.Fingerprint && (old.Chunks > 0 || old.Indexed > 0) && w.indexDBExists(indexProfile(aiIndexModel), s.ID)
		if hasNew && (current.Complete || !hasOld) {
			e5 = append(e5, s)
		} else if hasOld {
			legacy = append(legacy, s)
		} else if hasNew {
			e5 = append(e5, s)
		} else {
			legacy = append(legacy, s)
		}
	}
	return
}
func mergeIndexProfileResults(parts []AIIndexSearchResult) AIIndexSearchResult {
	result := AIIndexSearchResult{Hits: []AIIndexHit{}, Covered: []string{}}
	if len(parts) == 1 {
		return parts[0]
	}
	seen := map[string]bool{}
	for _, part := range parts {
		for _, id := range part.Covered {
			if !seen[id] {
				seen[id] = true
				result.Covered = append(result.Covered, id)
			}
		}
		for rank, hit := range part.Hits {
			hit.Score = 1 / float64(60+rank+1)
			result.Hits = append(result.Hits, hit)
		}
	}
	sort.SliceStable(result.Hits, func(i, j int) bool { return result.Hits[i].Score > result.Hits[j].Score })
	if len(result.Hits) > 6 {
		result.Hits = result.Hits[:6]
	}
	sort.Strings(result.Covered)
	return result
}
func (w *Kiwix) queryIndexProfiles(ctx context.Context, sources []aiIndexSource, query string) (AIIndexSearchResult, error) {
	e5, legacy := w.queryProfileGroups(sources)
	parts := []AIIndexSearchResult{}
	for _, group := range []struct {
		profile aiIndexProfile
		sources []aiIndexSource
	}{{indexProfile(aiE5IndexModel), e5}, {indexProfile(aiIndexModel), legacy}} {
		if len(group.sources) == 0 {
			continue
		}
		if e := ctx.Err(); e != nil {
			return mergeIndexProfileResults(parts), e
		}
		result, e := w.runIndexWorkerProfile(ctx, "query", group.sources, query, group.profile)
		if e != nil {
			return mergeIndexProfileResults(parts), e
		}
		parts = append(parts, result)
	}
	return mergeIndexProfileResults(parts), nil
}

func (c *aiIndexControl) usesLegacySources(w *Kiwix, sources map[string]aiIndexSource, topics []aiIndexTopic) bool {
	for id, s := range sources {
		r := c.records[id]
		if r.Complete && r.Fingerprint == s.Fingerprint && w.indexDBExists(indexProfile(aiE5IndexModel), id) {
			continue
		}
		old := c.legacyRecords[id]
		if old.Fingerprint == s.Fingerprint && (old.Chunks > 0 || old.Indexed > 0) && w.indexDBExists(indexProfile(aiIndexModel), id) {
			return true
		}
		for _, topic := range topics {
			for _, source := range topic.Sources {
				if source.ID == id {
					return true
				}
			}
		}
	}
	return false
}

func (w *Kiwix) indexPrerequisiteStatus() reader.PrerequisiteStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.readerPrerequisiteStatus()
}

func (w *Kiwix) indexPrerequisiteReady() bool {
	s := w.indexPrerequisiteStatus()
	return s.Ready && !s.Running && !s.RestartRequired
}
