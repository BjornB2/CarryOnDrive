package library

import (
	"carryondrive/internal/wiki"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func indexTestFixture(t *testing.T) (*Library, *Kiwix, aiIndexSource) {
	t.Helper()
	l := open(t, fixture(t))
	t.Cleanup(l.Close)
	const name = "Library/Wikipedia/fixture.zim"
	if e := l.save(name, []byte("local immutable fixture only")); e != nil {
		t.Fatal(e)
	}
	st, e := l.root.Lstat(name)
	if e != nil {
		t.Fatal(e)
	}
	w := &Kiwix{l: l, docs: map[string]wiki.Document{}, state: WikiState{Installed: []wiki.Book{{ID: "fixture", Title: "Fixture", File: "fixture.zim", Category: "wikipedia", Size: st.Size(), Language: "fra", Articles: 100}}}}
	s, ok := w.indexSources()["fixture"]
	if !ok {
		t.Fatal("trusted fixture omitted")
	}
	return l, w, s
}
func TestAIIndexSettingsAndInventoryBoundary(t *testing.T) {
	l, w, src := indexTestFixture(t)
	if status := w.AIIndexStatus(); status.Mode != "manual" || status.Running || status.QueryLanguage != "multilingual" {
		t.Fatal(status)
	}
	for _, q := range []AIIndexSettingsRequest{{Mode: "other"}, {Mode: "auto", Selected: []string{src.ID}}, {Mode: "auto", Selected: []string{"../../Personal/secret"}}, {Mode: "manual", Selected: []string{src.ID, src.ID}}} {
		if w.SetAIIndexSettings(q) == nil {
			t.Fatalf("invalid settings accepted %+v", q)
		}
	}
	if e := w.SetAIIndexSettings(AIIndexSettingsRequest{Mode: "manual", Selected: []string{src.ID}}); e != nil {
		t.Fatal(e)
	}
	c := &aiIndexControl{}
	c.load(l)
	if c.mode != "manual" || len(c.selected) != 1 || c.selected[0] != src.ID {
		t.Fatal("settings did not persist")
	}
	if _, e := selectIndexIDs([]string{"not-listed"}, map[string]aiIndexSource{src.ID: src}); !errors.Is(e, fs.ErrInvalid) {
		t.Fatal("untrusted ID accepted", e)
	}
	if src.Fingerprint == indexFingerprint(src.ID, src.Size+1, src.ModTime) || src.Fingerprint == indexFingerprint(src.ID, src.Size, src.ModTime+1) {
		t.Fatal("fingerprint ignores source edition")
	}
	if s := w.AIIndexStatus().Sources[0]; s.Language != "fra" || s.IndexLanguage != "" {
		t.Fatal("language profile hidden", s)
	}
}
func TestAIIndexTopicNeverClaimsFullCoverage(t *testing.T) {
	l, w, src := indexTestFixture(t)
	db := "Indexes/AI/topic.sqlite"
	if e := l.save(db, make([]byte, 8192)); e != nil {
		t.Fatal(e)
	}
	topic := aiIndexTopic{DB: db, Model: aiIndexModel, Dimensions: 768, QueryLanguage: "en", Scope: "topic", Title: "Limited topic", Sources: []aiIndexTopicSource{{ID: src.ID, Size: src.Size, ModTime: src.ModTime, Fingerprint: src.Fingerprint, Indexed: 3, Chunks: 7}}}
	write := func(v aiIndexTopic) {
		b, _ := json.Marshal(aiIndexTopics{Version: 1, Indexes: []aiIndexTopic{v}})
		if e := l.save("Indexes/AI/topic-indexes.json", b); e != nil {
			t.Fatal(e)
		}
	}
	write(topic)
	s := w.AIIndexStatus()
	if len(s.Sources) != 1 || s.Sources[0].State != "partial" || s.Sources[0].Scope != "topic" || s.Sources[0].Indexed != 3 {
		t.Fatal("topic misrepresented", s)
	}
	for _, change := range []func(*aiIndexTopic){func(x *aiIndexTopic) { x.DB = "Config/unsafe.sqlite" }, func(x *aiIndexTopic) { x.Model = "another-model" }, func(x *aiIndexTopic) { x.Dimensions = 1024 }, func(x *aiIndexTopic) { x.QueryLanguage = "fr" }, func(x *aiIndexTopic) { x.Sources[0].Size++ }, func(x *aiIndexTopic) { x.Sources[0].Fingerprint = "stale" }} {
		x := topic
		x.Sources = append([]aiIndexTopicSource{}, topic.Sources...)
		change(&x)
		write(x)
		if got := w.topicIndexes(map[string]aiIndexSource{src.ID: src}); len(got) != 0 {
			t.Fatal("stale or foreign topic accepted", got)
		}
	}
	if e := os.Symlink(filepath.Join(l.state.Path, db), filepath.Join(l.state.Path, "Indexes/AI/link.sqlite")); e == nil {
		topic.DB = "Indexes/AI/link.sqlite"
		write(topic)
		if len(w.topicIndexes(map[string]aiIndexSource{src.ID: src})) != 0 {
			t.Fatal("symlink topic accepted")
		}
	}
}
func TestAIIndexModelReservationAndPause(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	l.ai.mu.Lock()
	l.ai.stop = func() {}
	l.ai.mu.Unlock()
	if _, _, _, e := w.reserveIndexWorker("index"); e == nil {
		t.Fatal("indexing overlapped active answer")
	}
	l.ai.mu.Lock()
	l.ai.stop = nil
	l.ai.mu.Unlock()
	ctx, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal(e)
	}
	defer cancel()
	if _, _, _, e = w.reserveIndexWorker("query"); e == nil {
		t.Fatal("two workers reserved")
	}
	go func() { <-ctx.Done(); w.finishIndexWorker(done) }()
	timeout, end := context.WithTimeout(t.Context(), time.Second)
	defer end()
	if e = w.PauseAIIndex(timeout); e != nil {
		t.Fatal(e)
	}
	l.indexControl.Lock()
	running, cooldown := l.indexControl.running, l.indexControl.cooldown
	l.indexControl.Unlock()
	if running || cooldown.Before(time.Now()) {
		t.Fatal("foreground pause did not release helper or reserve quiet window")
	}
	w.StopAIIndex()
	l.indexControl.Lock()
	paused := l.indexControl.paused
	l.indexControl.Unlock()
	if !paused {
		t.Fatal("manual stop lost user intent")
	}
}
func TestAIIndexResourceGuardBoundaries(t *testing.T) {
	now := time.Now()
	base := indexResources{FreePercent: 20, WiredGiB: 13, SwapMiB: 356, Pressure: 1}
	if indexResourceExceeded(base, 100, time.Time{}, now) {
		t.Fatal("boundary should be allowed")
	}
	for _, bad := range []indexResources{{FreePercent: 19.9, Pressure: 1}, {FreePercent: 40, WiredGiB: 13.1, Pressure: 1}, {FreePercent: 40, SwapMiB: 356.1, Pressure: 1}, {FreePercent: 40, Pressure: 3}} {
		if !indexResourceExceeded(bad, 100, time.Time{}, now) {
			t.Fatal("resource violation allowed", bad)
		}
	}
	base.Pressure = 2
	if indexResourceExceeded(base, 100, now.Add(-14*time.Second), now) || !indexResourceExceeded(base, 100, now.Add(-15*time.Second), now) {
		t.Fatal("warning grace changed")
	}
}
func TestAIIndexBoundedEstimatesAndSearchValidation(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	data := `{"Version":1,"Sources":[{"ID":"fixture","EstimateSeconds":10,"EstimateLowSeconds":5,"EstimateHighSeconds":20},{"ID":"zero","EstimateSeconds":0,"EstimateLowSeconds":0,"EstimateHighSeconds":0},{"ID":"huge","EstimateSeconds":9999999999,"EstimateLowSeconds":1,"EstimateHighSeconds":9999999999}]}`
	if e := l.save("Indexes/AI/source-estimates.json", []byte(data)); e != nil {
		t.Fatal(e)
	}
	est := w.indexEstimates()
	if len(est) != 1 || est["fixture"].EstimateSeconds != 10 {
		t.Fatal(est)
	}
	for _, q := range []AIIndexSearchRequest{{}, {Query: strings.Repeat("q", 6001)}, {Query: "x", IDs: []string{"outside"}}, {Query: "x", Language: "../../bad"}, {Query: "x", QueryLanguage: "../../bad"}} {
		if _, e := w.SearchAIIndex(t.Context(), q); e == nil {
			t.Fatalf("bad search accepted %+v", q)
		}
	}
	for _, v := range []string{"fr", "pl-PL", "de", "pt-BR", ""} {
		if !validIndexLanguage(v) {
			t.Fatal("generic language rejected", v)
		}
	}
	if boundedIndexText("ééé", 5) != "éé" || math.IsNaN(w.AIIndexStatus().Sources[0].EstimateSeconds) {
		t.Fatal("invalid bounded metadata")
	}
}

func TestAIIndexAlwaysLoadsManualMode(t *testing.T) {
	l, _, source := indexTestFixture(t)
	old := aiIndexDiskState{Version: 1, Mode: "auto", Model: aiIndexModel, Dimensions: aiIndexDimensions, QueryLanguage: aiIndexQueryLanguage, Selected: []string{source.ID}, Records: map[string]aiIndexRecord{}}
	raw, _ := json.Marshal(old)
	if err := l.save(aiIndexStatePath, raw); err != nil {
		t.Fatal(err)
	}
	c := &aiIndexControl{}
	c.load(l)
	if c.mode != "manual" || len(c.selected) != 1 {
		t.Fatal("persisted auto mode was revived or source selection lost")
	}
}
func TestAIIndexResourceReadRecoversTransientErrors(t *testing.T) {
	calls := 0
	value, err := readIndexResource(t.Context(), func(context.Context, string, ...string) (string, error) {
		calls++
		if calls == 1 {
			return "", context.DeadlineExceeded
		}
		return "valid reading", nil
	}, "/usr/bin/vm_stat")
	if err != nil || value != "valid reading" || calls != 2 {
		t.Fatal("transient reading did not recover", value, err, calls)
	}
	calls = 0
	_, err = readIndexResource(t.Context(), func(context.Context, string, ...string) (string, error) {
		calls++
		return "Operation not permitted", errors.New("exit status 1")
	}, "/usr/sbin/sysctl", "vm.swapusage")
	if err == nil || calls != 3 || !strings.Contains(err.Error(), "sysctl") || !strings.Contains(err.Error(), "Operation not permitted") {
		t.Fatal("persistent failure lost diagnostics or retry bound", err, calls)
	}
}
func TestAIIndexPressureStatusAndParsing(t *testing.T) {
	run := func(_ context.Context, name string, args ...string) (string, error) {
		switch name {
		case "/usr/bin/memory_pressure":
			return "System-wide memory free percentage: 55%", errors.New("exit status 2")
		case "/usr/bin/vm_stat":
			return "Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages wired down: 40000.", nil
		case "/usr/sbin/sysctl":
			if len(args) > 0 && args[0] == "-n" {
				return "2\n", nil
			}
			return "vm.swapusage: total = 2.00G used = 1.50G free = 0.50G", nil
		}
		return "", errors.New("unexpected command")
	}
	value, err := sampleIndexResourcesWithSwap(t.Context(), run, func(context.Context) (float64, error) { return 1536, nil })
	if err != nil || value.FreePercent != 55 || value.Pressure != 2 || value.SwapMiB != 1536 || value.WiredGiB < 0.6 || value.WiredGiB > 0.7 {
		t.Fatal("valid pressure-status output rejected", value, err)
	}
	if _, err = parseIndexMemory("free percentage: 101%", "page size of 16384 bytes\nPages wired down: 4.", "1"); err == nil {
		t.Fatal("invalid percentage accepted")
	}
	if _, err = parseIndexMemory("free percentage: 55%", "page size of 16384 bytes\nPages wired down: 4.", "permission denied"); err == nil {
		t.Fatal("unknown pressure treated as healthy")
	}
}
func TestAIIndexResourceCancellationWinsOverValidOutput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	_, err := readIndexResource(ctx, func(context.Context, string, ...string) (string, error) {
		calls++
		cancel()
		return "free percentage: 55%", nil
	}, "/usr/bin/memory_pressure", "-Q")
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("cancelled read became memory failure or healthy measurement", err, calls)
	}
	calls = 0
	_, err = readIndexResource(ctx, func(context.Context, string, ...string) (string, error) { calls++; return "", nil }, "/usr/bin/vm_stat")
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal("cancelled request started resource command", err, calls)
	}
}

func TestAIIndexDarwinSwapBinaryDecode(t *testing.T) {
	raw := make([]byte, 32)
	binary.NativeEndian.PutUint64(raw[0:8], 4<<30)
	binary.NativeEndian.PutUint64(raw[8:16], 3<<29)
	binary.NativeEndian.PutUint64(raw[16:24], 5<<29)
	for _, length := range []int{31, 32} {
		value, err := decodeIndexDarwinSwap(raw[:length])
		if err != nil || value != 2560 {
			t.Fatal("binary bytes became localized/rounded swap", length, value, err)
		}
	}
	if _, err := decodeIndexDarwinSwap(raw[:24]); err == nil {
		t.Fatal("truncated kernel structure accepted")
	}
	binary.NativeEndian.PutUint64(raw[16:24], 8<<30)
	if _, err := decodeIndexDarwinSwap(raw); err == nil {
		t.Fatal("impossible used bytes accepted")
	}
}

func TestAIIndexLiveAppend(t *testing.T) {
	a := &aiIndexControl{running: true, selected: []string{"a"}, done: make(chan struct{})}
	sources := map[string]aiIndexSource{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}}
	for _, ids := range [][]string{{"a", "b"}, {"a", "b"}, {"b", "a", "c"}} {
		if err := a.appendSelection(ids, sources); err != nil {
			t.Fatal(err)
		}
		a.selected = ids
	}
	if len(a.queue) != 2 || a.queue[0].ID != "b" || a.queue[1].ID != "c" {
		t.Fatal(a.queue)
	}
	if a.appendSelection([]string{"b"}, sources) == nil {
		t.Fatal("removed active source")
	}
	a.paused = true
	a.finishLocked(a.done)
	if a.running || len(a.queue) > 0 || len(a.selected) != 3 || a.stage != "paused" {
		t.Fatal("pause lost selection")
	}
}
