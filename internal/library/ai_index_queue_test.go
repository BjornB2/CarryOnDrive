package library

import (
	"reflect"
	"testing"
)

func queueIDs(q []AIIndexQueueItem) []string {
	ids := []string{}
	for _, r := range q {
		ids = append(ids, r.ID)
	}
	return ids
}
func TestAIIndexQueueMatchesActivePlanAndLaterModelGroups(t *testing.T) {
	c := &aiIndexControl{running: true, operation: "index", sourceID: "active", selected: []string{"done", "active", "e5", "later-e5", "later-nomic"}, plan: []string{"done", "active", "e5"}, records: map[string]aiIndexRecord{}, legacyRecords: map[string]aiIndexRecord{"later-nomic": {Fingerprint: "n", Chunks: 1}}}
	c.queue = []aiIndexSource{{ID: "later-e5", Fingerprint: "e"}, {ID: "later-nomic", Fingerprint: "n"}}
	rows := []AIIndexSourceStatus{{ID: "done", Selected: true, State: "complete", Model: aiIndexModel}, {ID: "active", Title: "Z active", Selected: true, State: "running", Model: aiIndexModel}, {ID: "e5", Title: "A next", Selected: true, State: "running", Model: aiE5IndexModel}, {ID: "later-e5", Selected: true, State: "pending", Model: aiE5IndexModel}, {ID: "later-nomic", Selected: true, State: "pending", Model: aiIndexModel}, {ID: "outside", State: "pending", Model: aiE5IndexModel}}
	q := c.queueStatus(rows)
	if !reflect.DeepEqual(queueIDs(q), []string{"active", "e5", "later-nomic", "later-e5"}) {
		t.Fatal("queue does not match actual worker order", q)
	}
	if q[0].State != "active" || q[1].State != "queued" {
		t.Fatal(q)
	}
}
func TestAIIndexQueuePausedRebuildsFromPersistedSelection(t *testing.T) {
	c := &aiIndexControl{selected: []string{"e5", "failed", "old", "done"}}
	rows := []AIIndexSourceStatus{{ID: "e5", Selected: true, State: "pending", Model: aiE5IndexModel}, {ID: "old", Selected: true, State: "paused", Indexed: 7, Model: aiIndexModel}, {ID: "failed", Selected: true, State: "error", Model: aiE5IndexModel}, {ID: "done", Selected: true, State: "complete", Model: aiIndexModel}}
	q := c.queueStatus(rows)
	if !reflect.DeepEqual(queueIDs(q), []string{"old", "e5", "failed"}) || q[0].State != "paused" || q[2].State != "error" {
		t.Fatal(q)
	}
	c.operation = "query"
	c.running = true
	c.sourceID = "old"
	q = c.queueStatus(rows)
	if q[0].State == "active" {
		t.Fatal("query shown as indexing")
	}
	if len((&aiIndexControl{}).queueStatus(nil)) != 0 {
		t.Fatal("phantom empty queue")
	}
}
func TestAIIndexQueueShowsExplicitStartEvenOutsideSavedSelection(t *testing.T) {
	c := &aiIndexControl{running: true, operation: "index", sourceID: "direct", plan: []string{"direct"}}
	q := c.queueStatus([]AIIndexSourceStatus{{ID: "direct", Title: "Direct start", Model: aiE5IndexModel, State: "running"}})
	if len(q) != 1 || q[0].State != "active" {
		t.Fatal("actual worker omitted from queue", q)
	}
}
func TestAIIndexQueueSurvivesReloadAndSelectionRemovalKeepsIndex(t *testing.T) {
	l, w, src := indexTestFixture(t)
	c := &l.indexControl
	c.Lock()
	c.load(l)
	c.selected = []string{src.ID}
	c.legacyRecords[src.ID] = aiIndexRecord{Fingerprint: src.Fingerprint, State: "paused", Indexed: 7, Chunks: 13, Cursor: 9}
	c.persist(l)
	c.loaded = false
	c.Unlock()
	q := w.AIIndexStatus().Queue
	if len(q) != 1 || q[0].ID != src.ID || q[0].State != "paused" || q[0].Model != aiIndexModel {
		t.Fatal("paused queue lost across reload", q)
	}
	if e := w.SetAIIndexSettings(AIIndexSettingsRequest{Mode: "manual", Selected: []string{}}); e != nil {
		t.Fatal(e)
	}
	if len(w.AIIndexStatus().Queue) != 0 || c.legacyRecords[src.ID].Cursor != 9 {
		t.Fatal("removing selection reset index or kept queue")
	}
}
