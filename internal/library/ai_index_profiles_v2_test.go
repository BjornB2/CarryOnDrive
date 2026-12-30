package library

import (
	"bytes"
	"carryondrive/internal/wiki"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"
)

// These are controller/namespace fixtures, not a substitute for the live
// SQLite/vector compatibility acceptance. Literal old database bytes make any
// unintended rewrite/reset visible without requiring models or a runtime.
func indexProfilesV2Fixture(t *testing.T) (*Library, *Kiwix, map[string]aiIndexSource, map[string][]byte) {
	t.Helper()
	l, w, _ := indexTestFixture(t)
	for _, id := range []string{"partial", "fresh"} {
		name := "Library/Wikipedia/" + id + ".zim"
		if err := l.save(name, []byte("bounded synthetic "+id)); err != nil {
			t.Fatal(err)
		}
		st, err := l.root.Lstat(name)
		if err != nil {
			t.Fatal(err)
		}
		w.state.Installed = append(w.state.Installed, wiki.Book{ID: id, Title: id, File: id + ".zim", Category: "wikipedia", Size: st.Size(), Language: "nld", Articles: 80})
	}
	sources := w.indexSources()
	if len(sources) != 3 {
		t.Fatalf("fixture source inventory: %d", len(sources))
	}
	state := aiIndexDiskState{Version: 1, Model: aiIndexModel, Dimensions: 768, QueryLanguage: "en", Mode: "manual", Selected: []string{"fixture", "partial", "fresh"}, Records: map[string]aiIndexRecord{
		"fixture": {Fingerprint: sources["fixture"].Fingerprint, Indexed: 70, Total: 70, Chunks: 121, Cursor: 70, Complete: true, State: "complete"},
		"partial": {Fingerprint: sources["partial"].Fingerprint, Indexed: 19, Total: 80, Chunks: 33, Cursor: 27, State: "paused"},
	}}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.save(aiIndexStatePath, raw); err != nil {
		t.Fatal(err)
	}
	old := map[string][]byte{}
	for _, id := range []string{"fixture", "partial"} {
		name := fmt.Sprintf("Indexes/AI/sources/%x.sqlite", sha256.Sum256([]byte(id)))
		data := make([]byte, 8192)
		copy(data, "immutable synthetic Nomic database: "+id)
		if err = l.save(name, data); err != nil {
			t.Fatal(err)
		}
		old[name] = data
	}
	c := &l.indexControl
	c.Lock()
	c.loaded = false
	c.load(l)
	c.Unlock()
	return l, w, sources, old
}

func assertIndexProfilesV2OldBytes(t *testing.T, l *Library, old map[string][]byte) {
	t.Helper()
	for name, want := range old {
		got, err := l.read(name)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("old Nomic database changed: %s (%v)", name, err)
		}
	}
}

func indexProfilesV2Lock(t *testing.T, c *aiIndexControl) func() {
	t.Helper()
	c.Lock()
	var once sync.Once
	unlock := func() { once.Do(c.Unlock) }
	t.Cleanup(unlock)
	return unlock
}

func TestIndexProfilesV2LegacyLoadDefaultsOnlyNewSourcesToE5(t *testing.T) {
	l, _, sources, old := indexProfilesV2Fixture(t)
	c := &l.indexControl
	unlock := indexProfilesV2Lock(t, c)
	if c.model != aiE5IndexModel || len(c.records) != 0 {
		t.Fatal("legacy opening made E5 the old source identity")
	}
	for _, id := range []string{"fixture", "partial"} {
		if p := c.sourceProfile(sources[id]); p.Model != aiIndexModel || p.Dimensions != 768 {
			t.Errorf("legacy source %s was forced to E5: %+v", id, p)
		}
	}
	if p := c.sourceProfile(sources["fresh"]); p.Model != aiE5IndexModel || p.Dimensions != 384 {
		t.Errorf("new source inherited old installation's model: %+v", p)
	}
	if !c.legacyRecords["fixture"].Complete || c.recordsFor(aiIndexModel)["partial"].Cursor != 27 || c.recordsFor(aiIndexModel)["partial"].Chunks != 33 {
		t.Fatal("legacy checkpoint/progress lost")
	}
	if !slices.Equal(c.selected, []string{"fixture", "partial", "fresh"}) {
		t.Fatal("legacy selection lost")
	}
	// An updated edition is new work, not permission to change the old record.
	changed := sources["fixture"]
	changed.Fingerprint = "new-edition"
	if p := c.sourceProfile(changed); p.Model != aiE5IndexModel {
		t.Errorf("new source edition inherited stale Nomic checkpoint: %+v", p)
	}
	c.persist(l)
	unlock()
	restored := &aiIndexControl{}
	restored.load(l)
	if restored.sourceProfile(sources["fresh"]).Model != aiE5IndexModel || restored.sourceProfile(sources["partial"]).Model != aiIndexModel || restored.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("restart lost per-source model/checkpoint")
	}
	assertIndexProfilesV2OldBytes(t, l, old)
}

func TestIndexProfilesV2ExplicitRebuildAffectsOnlyChosenSource(t *testing.T) {
	l, _, sources, old := indexProfilesV2Fixture(t)
	c := &l.indexControl
	unlock := indexProfilesV2Lock(t, c)
	c.selected = []string{"partial"}
	if err := c.upgradeToE5Locked(l, "fixture"); err != nil {
		t.Fatal(err)
	}
	if !c.rebuild["fixture"] || c.rebuild["partial"] || c.rebuild["fresh"] {
		t.Fatal("one-source rebuild affected other sources")
	}
	if c.sourceProfile(sources["fixture"]).Model != aiE5IndexModel || c.sourceProfile(sources["partial"]).Model != aiIndexModel || c.sourceProfile(sources["fresh"]).Model != aiE5IndexModel {
		t.Fatal("per-source indexing provider incorrect")
	}
	if !slices.Contains(c.selected, "partial") || !slices.Contains(c.selected, "fixture") || slices.Contains(c.selected, "fresh") {
		t.Fatal("rebuild changed unrelated queue selection")
	}
	if c.running || len(c.queue) != 0 {
		t.Fatal("rebuild selection automatically started indexing")
	}
	if c.legacyRecords["fixture"].Chunks != 121 || c.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("rebuild discarded old progress")
	}
	unlock()
	restored := &aiIndexControl{}
	restored.load(l)
	if !restored.rebuild["fixture"] || restored.rebuild["partial"] || restored.sourceProfile(sources["partial"]).Model != aiIndexModel || restored.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("restart changed rebuild choices or partial resume")
	}
	assertIndexProfilesV2OldBytes(t, l, old)
}

func TestIndexProfilesV2QueryKeepsOldIndexUntilSourceReplacementComplete(t *testing.T) {
	l, w, sources, old := indexProfilesV2Fixture(t)
	c := &l.indexControl
	unlock := indexProfilesV2Lock(t, c)
	if err := c.upgradeToE5Locked(l, "fixture"); err != nil {
		t.Fatal(err)
	}
	c.records["fixture"] = aiIndexRecord{Fingerprint: sources["fixture"].Fingerprint, Indexed: 2, Chunks: 3, Cursor: 2}
	unlock()
	newDB := fmt.Sprintf("%s/%x.sqlite", indexProfile(aiE5IndexModel).DBDir, sha256.Sum256([]byte("fixture")))
	if err := l.save(newDB, make([]byte, 8192)); err != nil {
		t.Fatal(err)
	}
	e5, nomic := w.queryProfileGroups([]aiIndexSource{sources["fixture"], sources["partial"]})
	if len(e5) != 0 || len(nomic) != 2 {
		t.Fatal("partial replacement hid usable Nomic results")
	}
	unlock = indexProfilesV2Lock(t, c)
	if !c.usesLegacySources(w, map[string]aiIndexSource{"fixture": sources["fixture"]}, nil) {
		t.Fatal("old query group lost English bridge during rebuild")
	}
	r := c.records["fixture"]
	r.Complete = true
	r.State = "complete"
	c.records["fixture"] = r
	if c.usesLegacySources(w, map[string]aiIndexSource{"fixture": sources["fixture"]}, nil) {
		t.Fatal("archived Nomic metadata forced English after E5 completed")
	}
	if !c.usesLegacySources(w, map[string]aiIndexSource{"partial": sources["partial"]}, nil) {
		t.Fatal("unconverted Nomic source lost English bridge")
	}
	if c.usesLegacySources(w, map[string]aiIndexSource{"fresh": sources["fresh"]}, nil) {
		t.Fatal("new E5 source inherited installation-wide English bridge")
	}
	c.persist(l)
	unlock()
	e5, nomic = w.queryProfileGroups([]aiIndexSource{sources["fixture"], sources["partial"]})
	if len(e5) != 1 || e5[0].ID != "fixture" || len(nomic) != 1 || nomic[0].ID != "partial" {
		t.Fatal("mixed source query groups incorrect")
	}
	restored := &aiIndexControl{}
	restored.load(l)
	if !restored.records["fixture"].Complete || restored.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("completion/restart lost other source checkpoint")
	}
	assertIndexProfilesV2OldBytes(t, l, old)
}

func TestIndexProfilesV2FailedPerSourceChoiceLeavesStateAndBytes(t *testing.T) {
	l, _, sources, old := indexProfilesV2Fixture(t)
	c := &l.indexControl
	unlock := indexProfilesV2Lock(t, c)
	c.persist(l)
	before, err := l.read(aiIndexStatePath)
	if err != nil {
		t.Fatal(err)
	}
	selected := append([]string{}, c.selected...)
	mode := l.state.Mode
	l.state.Mode = "read"
	err = c.upgradeToE5Locked(l, "fixture")
	l.state.Mode = mode
	if err == nil {
		t.Fatal("read-only reindex choice succeeded")
	}
	if c.rebuild["fixture"] || !slices.Equal(c.selected, selected) || c.sourceProfile(sources["fixture"]).Model != aiIndexModel || c.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("failed save changed live selection/profile/progress")
	}
	unlock()
	after, err := l.read(aiIndexStatePath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed save changed durable profile state")
	}
	assertIndexProfilesV2OldBytes(t, l, old)
}

func TestIndexProfilesV2PreviousPrivateE5PartialAndCursorOnlyLegacyResume(t *testing.T) {
	l, _, sources, old := indexProfilesV2Fixture(t)
	c := &l.indexControl
	unlock := indexProfilesV2Lock(t, c)
	state := c.diskState()
	state.Model, state.Dimensions, state.QueryLanguage = aiE5IndexModel, 384, "multilingual"
	// The first private 1.0.6 candidate stored E5 progress before per-source
	// opt-in flags existed. Loading it must not send that source back to Nomic.
	state.Rebuild = nil
	state.Records = map[string]aiIndexRecord{"fixture": {Fingerprint: sources["fixture"].Fingerprint, Indexed: 3, Chunks: 5, Cursor: 4, State: "paused"}}
	state.LegacyRecords = map[string]aiIndexRecord{
		"fixture": {Fingerprint: sources["fixture"].Fingerprint, Indexed: 70, Chunks: 121, Cursor: 70, Complete: true, State: "complete"},
		// A checkpoint can have passed empty/skipped articles without creating
		// any vectors. Its cursor is still meaningful legacy progress.
		"partial": {Fingerprint: sources["partial"].Fingerprint, Cursor: 27, State: "paused"},
	}
	unlock()
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.save(aiIndexStatePath, raw); err != nil {
		t.Fatal(err)
	}
	e5DB := fmt.Sprintf("%s/%x.sqlite", indexProfile(aiE5IndexModel).DBDir, sha256.Sum256([]byte("fixture")))
	e5Bytes := make([]byte, 8192)
	copy(e5Bytes, "immutable synthetic previous-private E5 partial database")
	if err = l.save(e5DB, e5Bytes); err != nil {
		t.Fatal(err)
	}
	restored := &aiIndexControl{}
	restored.load(l)
	if restored.sourceProfile(sources["fixture"]).Model != aiE5IndexModel || restored.records["fixture"].Cursor != 4 || restored.records["fixture"].Chunks != 5 {
		t.Fatal("previous private E5 partial was reset or switched to Nomic")
	}
	if restored.sourceProfile(sources["partial"]).Model != aiIndexModel || restored.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("cursor-only legacy progress was switched to E5")
	}
	if restored.sourceProfile(sources["fresh"]).Model != aiE5IndexModel {
		t.Fatal("unseen source inherited the legacy provider")
	}
	restored.persist(l)
	again := &aiIndexControl{}
	again.load(l)
	if again.sourceProfile(sources["fixture"]).Model != aiE5IndexModel || again.sourceProfile(sources["partial"]).Model != aiIndexModel || again.records["fixture"].Cursor != 4 || again.legacyRecords["partial"].Cursor != 27 {
		t.Fatal("save/restart lost old private or cursor-only checkpoint")
	}
	if got, err := l.read(e5DB); err != nil || !bytes.Equal(got, e5Bytes) {
		t.Fatal("load/save rewrote existing E5 database")
	}
	assertIndexProfilesV2OldBytes(t, l, old)
}
