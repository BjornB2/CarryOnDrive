package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

func TestAIIndexNoticesPersistIndependentlyAndKeepOldIndexes(t *testing.T) {
	l, w, src := indexTestFixture(t)
	old := aiIndexDiskState{Version: 1, Model: aiIndexModel, Dimensions: 768, QueryLanguage: "en", Mode: "manual", Selected: []string{src.ID}, Records: map[string]aiIndexRecord{src.ID: {Fingerprint: src.Fingerprint, Indexed: 7, Chunks: 13, Cursor: 9, Complete: true, State: "complete"}}}
	raw, _ := json.Marshal(old)
	if e := l.save(aiIndexStatePath, raw); e != nil {
		t.Fatal(e)
	}
	db := fmt.Sprintf("Indexes/AI/sources/%x.sqlite", sha256.Sum256([]byte(src.ID)))
	original := make([]byte, 8192)
	copy(original, "immutable old synthetic index")
	if e := l.save(db, original); e != nil {
		t.Fatal(e)
	}
	if e := w.DismissAIIndexNotice(AIIndexNoticeDismissRequest{Dismissed: true}); e != nil {
		t.Fatal(e)
	}
	status := w.AIIndexStatus()
	if !status.UpgradeNoticeDismissed || status.ExplanationDismissed || !status.UpgradeAvailable {
		t.Fatal("dismissal hid action or other explanation", status)
	}
	reloaded := &aiIndexControl{}
	reloaded.load(l)
	if !reloaded.upgradeNoticeDismissed || reloaded.explanationDismissed || reloaded.legacyRecords[src.ID].Cursor != 9 || len(reloaded.selected) != 1 {
		t.Fatal("dismissal lost state or did not persist")
	}
	if e := w.DismissAIIndexNotice(AIIndexNoticeDismissRequest{Dismissed: true, Notice: "explanation"}); e != nil {
		t.Fatal(e)
	}
	reloaded = &aiIndexControl{}
	reloaded.load(l)
	if !reloaded.upgradeNoticeDismissed || !reloaded.explanationDismissed || reloaded.legacyRecords[src.ID].Chunks != 13 {
		t.Fatal("independent dismissals not retained")
	}
	if got, _ := l.read(db); !bytes.Equal(got, original) {
		t.Fatal("dismissal changed index bytes")
	}
	if e := w.DismissAIIndexNotice(AIIndexNoticeDismissRequest{Dismissed: true}); e != nil {
		t.Fatal("repeat dismissal not idempotent", e)
	}
}
func TestAIIndexNoticeDismissalInvalidAndReadonlyPreservesState(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	c.load(l)
	c.persist(l)
	c.Unlock()
	before, _ := l.read(aiIndexStatePath)
	for _, q := range []AIIndexNoticeDismissRequest{{}, {Dismissed: false, Notice: "explanation"}, {Dismissed: true, Notice: "unknown"}} {
		if w.DismissAIIndexNotice(q) == nil {
			t.Fatal("invalid dismissal accepted")
		}
	}
	mode := l.state.Mode
	l.state.Mode = "read"
	if w.DismissAIIndexNotice(AIIndexNoticeDismissRequest{Dismissed: true}) == nil {
		t.Fatal("readonly dismissal accepted")
	}
	l.state.Mode = mode
	after, _ := l.read(aiIndexStatePath)
	if !bytes.Equal(before, after) || c.upgradeNoticeDismissed || c.explanationDismissed {
		t.Fatal("failed dismissal changed state")
	}
}
func TestAIIndexNoticesCanBeDismissedWithoutPausingWorker(t *testing.T) {
	l, w, src := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	c.load(l)
	c.selected = []string{src.ID}
	c.records[src.ID] = aiIndexRecord{Fingerprint: src.Fingerprint, Indexed: 7, Chunks: 13}
	c.Unlock()
	ctx, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal(e)
	}
	defer cancel()
	defer w.finishIndexWorker(done)
	if e = w.DismissAIIndexNotice(AIIndexNoticeDismissRequest{Dismissed: true, Notice: "explanation"}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-ctx.Done():
		t.Fatal("dismissal cancelled indexer")
	default:
	}
	c.Lock()
	defer c.Unlock()
	if !c.running || !c.explanationDismissed || c.records[src.ID].Chunks != 13 {
		t.Fatal("dismissal changed active job")
	}
}
func TestAIIndexDismissalNeverReplacesUnreadableExistingState(t *testing.T) {
	valid := `{"Version":1,"Model":"nomic-embed-text:v1.5","Dimensions":768,"QueryLanguage":"en","Records":{}}`
	cases := map[string][]byte{"truncated": []byte(`{"Version":1,`), "future": []byte(`{"Version":99,"Records":{}}`), "foreign-model": []byte(`{"Version":1,"Model":"future","Records":{}}`), "trailing": []byte(valid + ` unexpected`), "oversize": append([]byte(valid), bytes.Repeat([]byte(" "), 2<<20)...)}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			l, w, _ := indexTestFixture(t)
			if e := l.save(aiIndexStatePath, raw); e != nil {
				t.Fatal(e)
			}
			if e := w.DismissAIIndexNotice(AIIndexNoticeDismissRequest{Dismissed: true}); e == nil {
				t.Fatal("unreadable state dismissed")
			}
			if e := w.SetAIIndexSettings(AIIndexSettingsRequest{Mode: "manual", Selected: []string{}}); e == nil {
				t.Fatal("unreadable state mutated")
			}
			c := &l.indexControl
			c.Lock()
			c.persist(l)
			c.Unlock()
			after, _ := l.root.ReadFile(aiIndexStatePath)
			if !bytes.Equal(raw, after) {
				t.Fatal("unreadable index metadata was overwritten")
			}
			if w.AIIndexStatus().Supported {
				t.Fatal("unreadable index started")
			}
		})
	}
}
