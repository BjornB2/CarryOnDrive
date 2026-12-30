package library

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestIndexProfilesFreshE5AndLegacyPreservation(t *testing.T) {
	l, w, src := indexTestFixture(t)
	if p := w.indexProfile(); p.Model != aiE5IndexModel || p.Dimensions != 384 {
		t.Fatal("new install not E5", p)
	}
	old := aiIndexDiskState{Version: 1, Model: aiIndexModel, Dimensions: 768, QueryLanguage: "en", Mode: "manual", Selected: []string{src.ID}, Records: map[string]aiIndexRecord{src.ID: {Fingerprint: src.Fingerprint, Indexed: 7, Chunks: 13, Cursor: 9, Complete: true, State: "complete"}}}
	raw, _ := json.Marshal(old)
	if e := l.save(aiIndexStatePath, raw); e != nil {
		t.Fatal(e)
	}
	db := fmt.Sprintf("Indexes/AI/sources/%x.sqlite", sha256.Sum256([]byte(src.ID)))
	original := make([]byte, 8192)
	copy(original, "synthetic immutable old index")
	if e := l.save(db, original); e != nil {
		t.Fatal(e)
	}
	c := &l.indexControl
	c.Lock()
	c.loaded = false
	c.load(l)
	if c.model != aiE5IndexModel || c.legacyRecords[src.ID].Cursor != 9 {
		t.Fatal("lost old state")
	}
	c.persist(l)
	c.Unlock()
	if got, _ := l.read(db); string(got) != string(original) {
		t.Fatal("opening legacy rewrote database")
	}
	if w.AIIndexStatus().Model != aiE5IndexModel {
		t.Fatal("upgrade was forced")
	}
	c.Lock()
	if e := c.upgradeToE5Locked(l, src.ID); e != nil {
		t.Fatal(e)
	}
	c.Unlock()
	if got, _ := l.read(db); string(got) != string(original) {
		t.Fatal("upgrade modified old database")
	}
	if len(c.records) != 0 || c.legacyRecords[src.ID].Chunks != 13 || len(c.selected) != 1 {
		t.Fatal("upgrade lost old progress/selections")
	}
	e5, legacy := w.queryProfileGroups([]aiIndexSource{src})
	if len(e5) != 0 || len(legacy) != 1 {
		t.Fatal("old index unavailable during rebuild")
	}
	newDB := fmt.Sprintf("Indexes/AI/e5-small-v1/sources/%x.sqlite", sha256.Sum256([]byte(src.ID)))
	if e := l.save(newDB, make([]byte, 8192)); e != nil {
		t.Fatal(e)
	}
	c.Lock()
	c.records[src.ID] = aiIndexRecord{Fingerprint: src.Fingerprint, Chunks: 2}
	c.Unlock()
	e5, legacy = w.queryProfileGroups([]aiIndexSource{src})
	if len(legacy) != 1 || len(e5) != 0 {
		t.Fatal("partial new masked old")
	}
	c.Lock()
	r := c.records[src.ID]
	r.Complete = true
	c.records[src.ID] = r
	c.persist(l)
	c.Unlock()
	e5, legacy = w.queryProfileGroups([]aiIndexSource{src})
	if len(e5) != 1 || len(legacy) != 0 {
		t.Fatal("completed E5 not selected")
	}
	restored := &aiIndexControl{}
	restored.load(l)
	if restored.model != aiE5IndexModel || restored.legacyRecords[src.ID].Chunks != 13 || !restored.records[src.ID].Complete {
		t.Fatal("restart lost compatibility state")
	}
	if got, _ := os.ReadFile(filepath.Join(l.state.Path, db)); string(got) != string(original) {
		t.Fatal("old bytes changed")
	}
}
func TestIndexProfilesDetectOrphanAndRejectForeignIdentity(t *testing.T) {
	l, _, _ := indexTestFixture(t)
	if e := l.save("Indexes/AI/sources/orphan.sqlite", make([]byte, 8192)); e != nil {
		t.Fatal(e)
	}
	c := &aiIndexControl{}
	c.load(l)
	if c.model != aiE5IndexModel {
		t.Fatal("orphan index changed new-index default")
	}
	for _, x := range []struct {
		m string
		d int
		l string
	}{{aiE5IndexModel, 768, "multilingual"}, {aiIndexModel, 384, "en"}, {"other", 384, "multilingual"}, {aiE5IndexModel, 384, "en"}} {
		if validIndexProfile(x.m, x.d, x.l) {
			t.Fatal("mixed embedding identity accepted", x)
		}
	}
}
func TestIndexProfileFusionUsesRanksNotForeignCosines(t *testing.T) {
	r := mergeIndexProfileResults([]AIIndexSearchResult{{Hits: []AIIndexHit{{ID: "e5", Score: .8}}, Covered: []string{"e5"}}, {Hits: []AIIndexHit{{ID: "old", Score: .99}}, Covered: []string{"old"}}})
	if len(r.Hits) != 2 || r.Hits[0].Score != r.Hits[1].Score || len(r.Covered) != 2 {
		t.Fatal(r)
	}
}
func TestIndexUpgradeRequiresExplicitConfirmation(t *testing.T) {
	_, w, _ := indexTestFixture(t)
	if w.UpgradeAIIndex(AIIndexUpgradeRequest{}) == nil {
		t.Fatal("implicit reindex allowed")
	}
}
func TestIndexUpgradeSaveFailurePreservesActiveProfile(t *testing.T) {
	l, _, src := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(l)
	c.model = aiE5IndexModel
	c.legacyRecords = map[string]aiIndexRecord{src.ID: {Fingerprint: src.Fingerprint, Chunks: 7}}
	c.persist(l)
	before, _ := l.read(aiIndexStatePath)
	mode := l.state.Mode
	l.state.Mode = "read"
	if c.upgradeToE5Locked(l, src.ID) == nil {
		t.Fatal("readonly upgrade accepted")
	}
	l.state.Mode = mode
	after, _ := l.read(aiIndexStatePath)
	if string(before) != string(after) || c.model != aiE5IndexModel || c.legacyRecords[src.ID].Chunks != 7 {
		t.Fatal("failed save changed profile/progress")
	}
}
func TestIndexProfileLanguageTracksActualLegacyCoverage(t *testing.T) {
	l, w, src := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(l)
	db := fmt.Sprintf("Indexes/AI/sources/%x.sqlite", sha256.Sum256([]byte(src.ID)))
	if e := l.save(db, make([]byte, 8192)); e != nil {
		t.Fatal(e)
	}
	c.legacyRecords = map[string]aiIndexRecord{src.ID: {Fingerprint: src.Fingerprint, Chunks: 9}}
	sources := map[string]aiIndexSource{src.ID: src}
	if !c.usesLegacySources(w, sources, nil) {
		t.Fatal("legacy query needs English")
	}
	e5db := fmt.Sprintf("Indexes/AI/e5-small-v1/sources/%x.sqlite", sha256.Sum256([]byte(src.ID)))
	if e := l.save(e5db, make([]byte, 8192)); e != nil {
		t.Fatal(e)
	}
	c.records[src.ID] = aiIndexRecord{Fingerprint: src.Fingerprint, Chunks: 9, Complete: true}
	if c.usesLegacySources(w, sources, nil) {
		t.Fatal("archived metadata forced English after migration")
	}
	c.records = map[string]aiIndexRecord{}
	c.legacyRecords = nil
	topics := []aiIndexTopic{{Sources: []aiIndexTopicSource{{ID: src.ID}}}}
	if !c.usesLegacySources(w, sources, topics) {
		t.Fatal("topic-only legacy ignored")
	}
}
func TestIndexStatusDuringUpgradeHasConsistentProfile(t *testing.T) {
	l, w, src := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	c.load(l)
	c.model = aiE5IndexModel
	c.legacyRecords[src.ID] = aiIndexRecord{Fingerprint: src.Fingerprint, Chunks: 7}
	c.persist(l)
	c.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			s := w.AIIndexStatus()
			if (s.Model == aiIndexModel && s.Dimensions != 768) || (s.Model == aiE5IndexModel && s.Dimensions != 384) {
				t.Errorf("mixed status identity: %s/%d", s.Model, s.Dimensions)
			}
		}
	}()
	c.Lock()
	e := c.upgradeToE5Locked(l, src.ID)
	c.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	<-done
}
