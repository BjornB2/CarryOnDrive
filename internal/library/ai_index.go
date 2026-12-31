package library

import (
	"bufio"
	"carryondrive/internal/reader"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const aiIndexStatePath = "Indexes/AI/index-service-v1.json"
const aiIndexModel = "nomic-embed-text:v1.5"
const aiIndexDimensions = 768
const aiIndexQueryLanguage = "en"

type AIIndexSettingsRequest struct {
	Mode     string
	Selected []string
}
type AIIndexStartRequest struct{ IDs []string }
type AIIndexSearchRequest struct {
	Query         string
	IDs           []string
	Language      string
	QueryLanguage string
}
type AIIndexHit struct {
	ID, Path, Title, Text string
	Score                 float64
}
type AIIndexSearchResult struct {
	Hits    []AIIndexHit
	Covered []string
}
type AIIndexSourceStatus struct {
	ID, Title, Language, IndexLanguage, State, Scope, Error, Format string
	Selected                                                        bool
	Model                                                           string
	Queryable, LegacyAvailable                                      bool
	Indexed, Total, Chunks                                          int64
	EstimateSeconds, EstimateLowSeconds, EstimateHighSeconds        float64
	WorkChunks, ElapsedSeconds, Rate                                float64
	Calibrated                                                      bool
}
type AIIndexStatus struct {
	UpgradeNoticeDismissed, ExplanationDismissed               bool
	Queue                                                      []AIIndexQueueItem
	HardwareSupported, RuntimeReady, ModelReady, SetupRequired bool
	SetupPackages                                              []AIFile
	UpgradeAvailable, UpgradeReady                             bool
	UpgradeSetupPackages                                       []AIFile
	ReaderPrerequisite                                         reader.PrerequisiteStatus
	Mode, Stage, SourceID, Error, QueryLanguage, Model         string
	Dimensions                                                 int
	Writable, Supported, Running                               bool
	Read, Total, Chunks                                        int64
	Sources                                                    []AIIndexSourceStatus
}
type aiIndexRecord struct {
	Fingerprint, State, Error      string
	Indexed, Total, Chunks, Cursor int64
	Complete                       bool
	Updated                        string
	ElapsedSeconds, ArticleRate    float64
	ElapsedKnown                   bool
	RateHost                       string
}
type aiIndexDiskState struct {
	E5NoticeDismissed, ExplanationDismissed bool     `json:",omitempty"`
	Rebuild                                 []string `json:",omitempty"`
	LastError                               string   `json:",omitempty"`
	Version                                 int
	Mode, Model, QueryLanguage              string
	Dimensions                              int
	Selected                                []string
	Records                                 map[string]aiIndexRecord
	Calibration                             map[string]aiIndexHostCalibration
	LegacyRecords                           map[string]aiIndexRecord `json:",omitempty"`
}
type aiIndexControl struct {
	stateErr                                     error
	upgradeNoticeDismissed, explanationDismissed bool
	plan                                         []string
	rebuild                                      map[string]bool
	activeModel                                  string
	forecast                                     indexForecast
	model                                        string
	legacyRecords                                map[string]aiIndexRecord
	sync.Mutex
	runtimeMu                                   sync.Mutex
	runtimeStamp                                string
	runtimeFiles                                map[string]aiIndexFileStamp
	runtimeValid                                bool
	lastPersist                                 time.Time
	loaded, closed, running, paused             bool
	mode, stage, sourceID, lastError, operation string
	selected                                    []string
	queue                                       []aiIndexSource
	records                                     map[string]aiIndexRecord
	read, total, chunks                         int64
	cmd                                         *exec.Cmd
	cancel                                      context.CancelFunc
	done                                        chan struct{}
	cooldown                                    time.Time
	calibration                                 map[string]aiIndexHostCalibration
	calibrationHost                             string
	activeTiming                                *aiIndexActiveTiming
}
type aiIndexSource struct {
	ID, Title, File, Fingerprint, CacheFile, Format, Language string
	Size, ModTime, Total                                      int64
}
type aiIndexWorkerRequest struct {
	Operation, Root, Query, DBDir, Helper, ModelRoot, SeedManifest, QueryLanguage, Model string
	EmbeddingRunner                                                                      string `json:",omitempty"`
	E5RuntimeRoot, E5ModelRoot                                                           string `json:",omitempty"`
	Dimensions                                                                           int
	Sources                                                                              []aiIndexSource
}
type aiIndexWorkerMessage struct {
	Stage, SourceID, Error      string
	Diagnostic                  string
	Read, Total, Chunks, Cursor int64
	Complete                    bool
	Hits                        []AIIndexHit
	CoveredIDs                  []string
	Performance                 *indexEmbeddingPerformance
	Capabilities                *indexEmbeddingCapabilities
}
type aiIndexTopicSource struct {
	ID, Fingerprint                string
	Indexed, Chunks, Size, ModTime int64
}
type aiIndexTopic struct {
	DB, Model, QueryLanguage, Scope, Title string
	Dimensions                             int
	Sources                                []aiIndexTopicSource
}
type aiIndexTopics struct {
	Version int
	Indexes []aiIndexTopic
}

func (c *aiIndexControl) load(l *Library) {
	if c.loaded {
		return
	}
	c.loaded = true
	c.stateErr = nil
	c.mode = "manual"
	c.records = map[string]aiIndexRecord{}
	c.model = aiE5IndexModel
	c.legacyRecords = map[string]aiIndexRecord{}
	c.rebuild = map[string]bool{}
	c.initIndexCalibration(l)
	if l.root == nil {
		c.stateErr = fs.ErrClosed
		return
	}
	if e := l.safe(aiIndexStatePath, false); e != nil {
		if !errors.Is(e, fs.ErrNotExist) {
			c.stateErr = e
		}
		return
	}
	f, e := l.root.Open(aiIndexStatePath)
	if e != nil {
		if !errors.Is(e, fs.ErrNotExist) {
			c.stateErr = e
		}
		return
	}
	defer f.Close()
	if info, e := f.Stat(); e != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		c.stateErr = fs.ErrInvalid
		c.lastError = "Indexstatus kan niet worden gelezen; bestaande indexbestanden blijven bewaard."
		return
	}
	var v aiIndexDiskState
	decoder := json.NewDecoder(io.LimitReader(f, (2<<20)+1))
	if decoder.Decode(&v) != nil || decoder.Decode(new(any)) != io.EOF || v.Version != 1 || len(v.Selected) > 1024 || len(v.Records) > 4096 || len(v.LegacyRecords) > 4096 || len(v.Rebuild) > 4096 || v.Records == nil || !validIndexProfile(v.Model, v.Dimensions, v.QueryLanguage) {
		c.stateErr = fs.ErrInvalid
		c.lastError = "Indexstatus kan niet worden gelezen; bestaande indexbestanden blijven bewaard."
		return
	}
	// Automatic indexing is disabled by user choice. Never revive a persisted
	// auto setting when opening the launcher.
	c.mode = "manual"
	c.lastError = boundedIndexText(v.LastError, 512)
	c.selected = append([]string{}, v.Selected...)
	c.upgradeNoticeDismissed = v.E5NoticeDismissed
	c.explanationDismissed = v.ExplanationDismissed
	if v.Records != nil && validIndexProfile(v.Model, v.Dimensions, v.QueryLanguage) {
		if v.Model == aiIndexModel {
			c.legacyRecords = v.Records
		} else {
			c.legacyRecords = v.LegacyRecords
			c.records = v.Records
			for _, id := range v.Rebuild {
				c.rebuild[id] = true
			}
		}
		c.loadIndexCalibration(v.Calibration)
		if c.legacyRecords == nil {
			c.legacyRecords = map[string]aiIndexRecord{}
		}
	}
	for _, records := range []map[string]aiIndexRecord{c.records, c.legacyRecords} {
		for id, r := range records {
			if r.State == "running" {
				r.State = "paused"
				records[id] = r
			}
		}
	}
}
func (c *aiIndexControl) persist(l *Library) {
	if c.stateErr != nil || l.root == nil || l.writer() != nil {
		return
	}
	b, e := json.Marshal(c.diskState())
	if e == nil && len(b) <= 2<<20 {
		_ = l.save(aiIndexStatePath, b)
	}
}
func indexFingerprint(id string, size, mtime int64) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(id+"\x00"+strconv.FormatInt(size, 10)+"\x00"+strconv.FormatInt(mtime, 10))))
}
func (w *Kiwix) indexSources() map[string]aiIndexSource {
	state := w.LibraryState()
	books := state.Installed
	if w.l.aiOptions().Personal {
		books = append(books, state.Loose...)
	}
	out := map[string]aiIndexSource{}
	for _, b := range books {
		if b.Broken || b.Alternate || b.Category == "maps" || b.Category == "software" {
			continue
		}
		if b.Format != "" && b.Format != "ZIM" && b.Format != "PDF" && b.Format != "TXT" && b.Format != "EPUB" {
			continue
		}
		name := bookPath(b)
		if strings.HasPrefix(b.ID, "loose:") {
			name = looseDir + "/" + b.File
		} else if b.Format != "" && b.Format != "ZIM" {
			p, ok := w.l.document(b.ID)
			if !ok {
				continue
			}
			name = p.Path()
		}
		if w.l.safe(name, false) != nil {
			continue
		}
		st, e := w.l.root.Lstat(name)
		if e != nil || !st.Mode().IsRegular() || st.Size() != b.Size {
			continue
		}
		format := b.Format
		if format == "" {
			format = "ZIM"
		}
		out[b.ID] = aiIndexSource{ID: b.ID, Title: b.Title, File: filepath.Join(w.l.state.Path, filepath.FromSlash(name)), Fingerprint: indexFingerprint(b.ID, st.Size(), st.ModTime().UnixNano()), Format: format, Language: b.Language, Size: st.Size(), ModTime: st.ModTime().UnixNano(), Total: int64(b.Articles)}
	}
	return out
}
func (w *Kiwix) indexRuntime() (node, worker, helper, models string, ok bool) {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	base := "Apps/AI/indexer-" + runtime.GOOS + "-" + runtime.GOARCH + "/"
	nodeName, helperName := "node/bin/node"+suffix, "sqlite-rag"+suffix
	for _, name := range []string{base + nodeName, base + "worker.mjs", base + helperName} {
		if w.l.safe(name, false) != nil {
			return
		}
		st, e := w.l.root.Lstat(name)
		if e != nil || !st.Mode().IsRegular() {
			return
		}
	}
	node = filepath.Join(w.l.state.Path, filepath.FromSlash(base+nodeName))
	worker = filepath.Join(w.l.state.Path, filepath.FromSlash(base+"worker.mjs"))
	helper = filepath.Join(w.l.state.Path, filepath.FromSlash(base+helperName))
	// Reuse the already installed, verified native Nomic model store; no download.
	if !w.verifyIndexRuntime(base, nodeName, helperName) {
		return "", "", "", "", false
	}
	modelRelative := "Indexes/NOMAD/ollama-models"
	models = filepath.Join(w.l.state.Path, filepath.FromSlash(modelRelative))
	ok = true
	return
}
func validIndexLanguage(v string) bool { return validSearchLanguage(v) }

func selectIndexIDs(ids []string, sources map[string]aiIndexSource) ([]aiIndexSource, error) {
	if len(ids) > 1024 {
		return nil, fs.ErrInvalid
	}
	out := []aiIndexSource{}
	seen := map[string]bool{}
	for _, id := range ids {
		s, ok := sources[id]
		if !ok || seen[id] {
			return nil, fs.ErrInvalid
		}
		seen[id] = true
		out = append(out, s)
	}
	return out, nil
}
func (w *Kiwix) topicIndexes(sources map[string]aiIndexSource) []aiIndexTopic {
	const name = "Indexes/AI/topic-indexes.json"
	if w.l.safe(name, false) != nil {
		return nil
	}
	f, e := w.l.root.Open(name)
	if e != nil {
		return nil
	}
	defer f.Close()
	var v aiIndexTopics
	if json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&v) != nil || v.Version != 1 || len(v.Indexes) > 128 {
		return nil
	}
	out := []aiIndexTopic{}
	for _, topic := range v.Indexes {
		if topic.Scope != "topic" || topic.Model != aiIndexModel || topic.Dimensions != aiIndexDimensions || topic.QueryLanguage != aiIndexQueryLanguage || !strings.HasPrefix(topic.DB, "Indexes/AI/") || !strings.HasSuffix(topic.DB, ".sqlite") || w.l.safe(topic.DB, false) != nil {
			continue
		}
		st, e := w.l.root.Lstat(topic.DB)
		if e != nil || st.Size() < 4096 {
			continue
		}
		valid := []aiIndexTopicSource{}
		for _, s := range topic.Sources {
			actual, ok := sources[s.ID]
			if !ok || s.Size != actual.Size || (s.ModTime != 0 && s.ModTime != actual.ModTime) || (s.Fingerprint != "" && s.Fingerprint != actual.Fingerprint) || s.Indexed < 0 || s.Chunks < 0 {
				continue
			}
			valid = append(valid, s)
		}
		if len(valid) > 0 {
			topic.Sources = valid
			out = append(out, topic)
		}
	}
	return out
}
func (w *Kiwix) AIIndexStatus() AIIndexStatus {
	sources := w.indexSources()
	topics := w.topicIndexes(sources)
	c := &w.l.indexControl
	c.Lock()
	c.load(w.l)
	profile := c.profile()
	_, _, _, _, runtimeReady := w.indexRuntimeForModel(profile.Model)
	legacy := len(c.legacyRecords) > 0 || len(topics) > 0
	c.Unlock()
	modelReady := w.l.indexModelStatus(context.Background(), profile.Model) == nil
	upgradeReady := w.l.e5Status(context.Background()) == nil
	prerequisite := w.indexPrerequisiteStatus()
	prerequisiteReady := prerequisite.Ready && !prerequisite.Running && !prerequisite.RestartRequired
	legacyReady := legacy && w.l.nomicStatus(context.Background()) == nil
	supported := runtimeReady && ((modelReady && prerequisiteReady) || legacyReady)
	upgradeReady = upgradeReady && runtimeReady && prerequisiteReady
	upgradePackages := w.l.aiSetupFiles(e5SetupIDs())
	hardwareSupported := aiIndexManifestPins[runtime.GOOS+"-"+runtime.GOARCH] != ""
	setupPackages := w.l.aiSetupFiles(profile.SetupIDs())
	queue := w.State().Queue
	for i := range setupPackages {
		for _, b := range queue {
			if b.ID == setupPackages[i].ID {
				setupPackages[i].Queued = true
			}
		}
	}
	estimates := w.indexEstimates()
	c.Lock()
	c.load(w.l)
	if c.profile().Model != profile.Model {
		c.Unlock()
		return w.AIIndexStatus()
	}
	result := AIIndexStatus{UpgradeNoticeDismissed: c.upgradeNoticeDismissed, ExplanationDismissed: c.explanationDismissed, HardwareSupported: hardwareSupported, RuntimeReady: runtimeReady, ModelReady: modelReady, SetupRequired: hardwareSupported && !(modelReady && runtimeReady && prerequisiteReady), SetupPackages: setupPackages, Mode: c.mode, Stage: c.stage, SourceID: c.sourceID, Error: c.lastError, QueryLanguage: profile.QueryLanguage, Model: profile.Model, Dimensions: profile.Dimensions, UpgradeAvailable: false, UpgradeReady: upgradeReady, UpgradeSetupPackages: upgradePackages, ReaderPrerequisite: prerequisite, Writable: w.l.writer() == nil, Supported: supported, Running: c.running && c.operation == "index", Read: c.read, Total: c.total, Chunks: c.chunks, Sources: []AIIndexSourceStatus{}}
	if c.stateErr != nil {
		result.Supported = false
		result.SetupRequired = false
		result.UpgradeReady = false
		if result.Error == "" {
			result.Error = "Indexstatus kan niet worden gelezen; bestaande indexbestanden blijven bewaard."
		}
	}
	if c.usesLegacySources(w, sources, topics) {
		result.QueryLanguage = "en"
	}
	selected := map[string]bool{}
	for _, id := range c.selected {
		selected[id] = true
	}
	pending := []string{}
	now := time.Now()
	c.forecast.tick(now, result.Running)
	for id, s := range sources {
		row := AIIndexSourceStatus{ID: id, Format: s.Format, Title: s.Title, Language: s.Language, IndexLanguage: "", Selected: selected[id], State: "pending", Scope: "full", Total: s.Total}
		sourceProfile := c.sourceProfile(s)
		row.Model = sourceProfile.Model
		rec, ok := c.recordsFor(sourceProfile.Model)[id]
		if ok && rec.Fingerprint == s.Fingerprint {
			row.Indexed = rec.Indexed
			row.Chunks = rec.Chunks
			if rec.Total > 0 {
				row.Total = rec.Total
			}
			row.State = rec.State
			row.Error = rec.Error
			if rec.Complete {
				name := fmt.Sprintf("%s/%x.sqlite", sourceProfile.DBDir, sha256.Sum256([]byte(id)))
				info, e := w.l.root.Lstat(name)
				if w.l.safe(name, false) == nil && e == nil && info.Mode().IsRegular() && info.Size() >= 4096 {
					row.State = "complete"
				} else {
					row.State = "pending"
					row.Indexed = 0
					row.Chunks = 0
				}
			}
		} else if ok {
			row.State = "changed"
		}
		if (sourceProfile.Model == aiIndexModel || (!c.rebuild[id] && c.records[id].Fingerprint == "")) && row.State != "complete" && row.Indexed == 0 {
			for _, topic := range topics {
				for _, ts := range topic.Sources {
					if ts.ID == id {
						row.Scope = "topic"
						row.Indexed += ts.Indexed
						row.Chunks += ts.Chunks
					}
				}
			}
			if row.Scope == "topic" {
				row.State = "partial"
			}
		}
		old := c.legacyRecords[id]
		row.LegacyAvailable = old.Fingerprint == s.Fingerprint && (old.Chunks > 0 || old.Indexed > 0) && w.indexDBExists(indexProfile(aiIndexModel), id)
		for _, topic := range topics {
			for _, ts := range topic.Sources {
				if ts.ID == id {
					row.LegacyAvailable = true
				}
			}
		}
		row.Queryable = (row.Indexed > 0 || row.Chunks > 0) || row.LegacyAvailable
		if sourceProfile.Model == aiE5IndexModel && row.State == "complete" {
			row.LegacyAvailable = false
		}
		if row.LegacyAvailable {
			result.UpgradeAvailable = true
		}

		c.displayEstimate(&row, s, rec, estimates[id], now, result.Running)
		result.Sources = append(result.Sources, row)
		if selected[id] && (row.State == "pending" || row.State == "changed" || row.State == "partial" || row.State == "paused") {
			pending = append(pending, id)
		}
	}
	result.Queue = c.queueStatus(result.Sources)
	sort.Slice(result.Sources, func(i, j int) bool { return result.Sources[i].Title < result.Sources[j].Title })
	auto := c.mode == "auto" && !c.running && !c.closed && !c.paused && time.Now().After(c.cooldown) && supported && result.Writable && len(pending) > 0
	c.Unlock()
	if auto {
		go func() { _ = w.startAIIndex(AIIndexStartRequest{IDs: pending}, true) }()
	}
	return result
}

// Caller holds the worker lock. Append only new selections, in request order.
func (c *aiIndexControl) appendSelection(ids []string, sources map[string]aiIndexSource) error {
	known := map[string]bool{}
	for _, id := range c.selected {
		known[id] = true
	}
	next := map[string]bool{}
	for _, id := range ids {
		next[id] = true
	}
	for id := range known {
		if !next[id] {
			return errors.New("Pauzeer eerst om bronnen te verwijderen")
		}
	}
	for _, id := range ids {
		if !known[id] {
			c.queue = append(c.queue, sources[id])
		}
	}
	return nil
}
func (w *Kiwix) SetAIIndexSettings(q AIIndexSettingsRequest) error {
	if q.Mode != "manual" {
		return fs.ErrInvalid
	}
	sources := w.indexSources()
	if _, e := selectIndexIDs(q.Selected, sources); e != nil {
		return e
	}
	if w.l.writer() != nil {
		return fs.ErrPermission
	}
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
	if c.running && c.operation == "index" {
		if c.paused {
			return errors.New("Index pauzeert")
		}
		if err := c.appendSelection(q.Selected, sources); err != nil {
			return err
		}
	}
	c.mode = q.Mode
	c.selected = append([]string{}, q.Selected...)
	c.paused = false
	c.persist(w.l)
	return nil
}
func (w *Kiwix) StartAIIndex(q AIIndexStartRequest) error { return w.startAIIndex(q, false) }
func (w *Kiwix) startAIIndex(q AIIndexStartRequest, automatic bool) error {
	if w.l.writer() != nil {
		return fs.ErrPermission
	}
	sources := w.indexSources()
	c := &w.l.indexControl
	c.Lock()
	c.load(w.l)
	if c.stateErr != nil {
		e := c.stateErr
		c.Unlock()
		return e
	}
	ids := q.IDs
	if len(ids) == 0 {
		ids = append([]string{}, c.selected...)
	}
	c.Unlock()
	selected, e := selectIndexIDs(ids, sources)
	if e != nil {
		return e
	}
	if len(selected) == 0 {
		return fs.ErrInvalid
	}
	c.Lock()
	models := map[string]bool{}
	for _, source := range selected {
		models[c.sourceProfile(source).Model] = true
	}
	c.Unlock()
	for model := range models {
		if _, _, _, _, ok := w.indexRuntimeForModel(model); !ok {
			return errors.New("Indexer-runtime ontbreekt op dit platform")
		}
		if model == aiE5IndexModel && !w.indexPrerequisiteReady() {
			return errors.New("Installeer eerst Microsoft Visual C++")
		}
		if e := w.l.indexModelStatus(context.Background(), model); e != nil {
			return errors.New("Download eerst het embeddingmodel en de bijbehorende runtime")
		}
	}
	operation := "index"
	if automatic {
		operation = "auto-index"
	}
	ctx, cancel, done, e := w.reserveIndexWorker(operation)
	if e != nil {
		return e
	}
	c.Lock()
	c.plan = c.orderedSourceIDs(selected)
	if len(c.plan) > 0 {
		c.sourceID = c.plan[0]
	}
	c.Unlock()
	w.l.LogDiagnostic("index.started", fmt.Sprintf("sources=%d", len(selected)))
	go func() {
		defer cancel()
		for {
			_, err := w.runIndexWorker(ctx, "index", selected, "")
			if err != nil && !errors.Is(err, context.Canceled) {
				w.l.LogDiagnostic("index.error", err.Error())
			} else if err != nil {
				w.l.LogDiagnostic("index.paused", "")
			} else {
				w.l.LogDiagnostic("index.completed", "")
			}
			c.Lock()
			if err != nil && !errors.Is(err, context.Canceled) {
				c.lastError = err.Error()
				c.cooldown = time.Now().Add(time.Minute)
			}
			for _, s := range selected {
				records := c.recordsFor(c.sourceProfile(s).Model)
				r := records[s.ID]
				if !r.Complete && r.State == "running" {
					r.State = "paused"
					records[s.ID] = r
				}
			}
			c.persist(w.l)
			if err != nil || ctx.Err() != nil || c.paused || c.closed || len(c.queue) == 0 {
				c.finishLocked(done)
				c.Unlock()
				return
			}
			selected = c.queue
			c.plan = c.orderedSourceIDs(selected)
			c.queue = nil
			c.cmd = nil
			c.stage = "prepare"
			if len(c.plan) > 0 {
				c.sourceID = c.plan[0]
			}
			c.read, c.total, c.chunks = 0, 0, 0
			c.Unlock()
		}
	}()
	return nil
}
func (w *Kiwix) reserveIndexWorker(operation string) (context.Context, context.CancelFunc, chan struct{}, error) {
	c := &w.l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(w.l)
	if c.stateErr != nil {
		return nil, nil, nil, c.stateErr
	}
	if c.closed {
		return nil, nil, nil, fs.ErrClosed
	}
	if c.running {
		w.l.LogDiagnostic("index.busy", "holder="+c.operation)
		return nil, nil, nil, errors.New("busy")
	}
	if operation == "auto-index" {
		if c.mode != "auto" || c.paused || time.Now().Before(c.cooldown) {
			return nil, nil, nil, errors.New("paused")
		}
		operation = "index"
	}

	ai := &w.l.ai
	ai.mu.Lock()
	if ai.closed || ai.stop != nil {
		ai.mu.Unlock()
		w.l.LogDiagnostic("index.busy", "holder=ai")
		return nil, nil, nil, errors.New("busy")
	}
	ai.releaseLocked()
	ai.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	c.running = true
	if operation == "index" {
		c.paused = false
	}
	c.stage = "prepare"
	c.read, c.total, c.chunks = 0, 0, 0
	c.sourceID = ""
	c.operation = operation
	if operation == "index" {
		c.lastError = ""
	}
	c.done = make(chan struct{})
	c.cancel = cancel
	c.cmd = nil
	return ctx, cancel, c.done, nil
}
func (w *Kiwix) finishIndexWorker(done chan struct{}) {
	c := &w.l.indexControl
	c.Lock()
	defer c.Unlock()
	c.finishLocked(done)
}
func (c *aiIndexControl) finishLocked(done chan struct{}) {
	if c.done != done || !c.running {
		return
	}
	c.stopIndexTiming(time.Now())
	c.running = false
	if c.operation == "index" {
		c.forecast = indexForecast{}
	}
	c.queue = nil
	c.plan = nil
	c.cmd = nil
	c.cancel = nil
	c.operation = ""
	if c.lastError != "" || c.paused {
		c.stage = "paused"
	} else {
		c.stage = "idle"
	}
	c.sourceID = ""
	close(done)
}
func (w *Kiwix) StopAIIndex() {
	c := &w.l.indexControl
	c.Lock()
	c.stopIndexTiming(time.Now())
	c.paused = true
	c.cooldown = time.Now().Add(time.Minute)
	cancel := c.cancel
	c.Unlock()
	if cancel != nil {
		cancel()
	}
}
func (w *Kiwix) PauseAIIndex(ctx context.Context) error {
	c := &w.l.indexControl
	c.Lock()
	// Foreground metadata must not cancel an in-flight semantic query.
	// Explicit chat cancellation is handled by the operation-scoped endpoint.
	if c.running && c.operation == "query" {
		c.Unlock()
		return errors.New("busy")
	}
	c.stopIndexTiming(time.Now())
	c.cooldown = time.Now().Add(30 * time.Second)
	cancel, done := c.cancel, c.done
	running := c.running
	c.Unlock()
	if !running {
		return nil
	}
	if cancel != nil {
		cancel()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(16 * time.Second):
		return errors.New("Indexer wordt nog gestopt")
	}
}
func (c *aiIndexControl) close() {
	c.Lock()
	c.stopIndexTiming(time.Now())
	c.closed = true
	cancel, done, running := c.cancel, c.done, c.running
	c.Unlock()
	if cancel != nil {
		cancel()
	}
	if running {
		select {
		case <-done:
		case <-time.After(18 * time.Second):
			c.Lock()
			cmd := c.cmd
			c.Unlock()
			killIndexProcess(cmd)
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
		}
	}
}
func killIndexProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if runtime.GOOS != "windows" {
		_ = exec.Command("/bin/kill", "-KILL", fmt.Sprint(-cmd.Process.Pid)).Run()
	}
	_ = cmd.Process.Kill()
}

func (w *Kiwix) SearchAIIndex(ctx context.Context, q AIIndexSearchRequest) (AIIndexSearchResult, error) {
	result := AIIndexSearchResult{Hits: []AIIndexHit{}, Covered: []string{}}
	if strings.TrimSpace(q.Query) == "" || len(q.Query) > 6000 || !utf8.ValidString(q.Query) || !validIndexLanguage(q.Language) || !validIndexLanguage(q.QueryLanguage) {
		return result, fs.ErrInvalid
	}
	if w.indexProfile().Model == aiIndexModel && q.QueryLanguage != "" && !strings.EqualFold(q.QueryLanguage, aiIndexQueryLanguage) {
		return result, errors.New("De actieve index vereist Engelse zoektermen")
	}
	sources := w.indexSources()
	ids := q.IDs
	if len(ids) == 0 {
		for id := range sources {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	}
	selected, e := selectIndexIDs(ids, sources)
	if e != nil {
		return result, e
	}
	// Only current partial/full indexes and validated topic coverage contribute.
	indexed := map[string]bool{}
	for _, row := range w.AIIndexStatus().Sources {
		if row.Queryable || row.Indexed > 0 || row.Chunks > 0 {
			indexed[row.ID] = true
		}
	}
	selected = indexedAIQuerySources(selected, indexed)
	if len(selected) == 0 {
		return result, nil
	}
	if e = w.PauseAIIndex(ctx); e != nil {
		return result, e
	}
	workerCtx, cancel, done, e := w.reserveIndexWorker("query")
	if e != nil {
		return result, e
	}
	defer cancel()
	defer w.finishIndexWorker(done)
	timer := time.AfterFunc(90*time.Second, cancel)
	defer timer.Stop()
	stopContext := context.AfterFunc(ctx, cancel)
	defer stopContext()
	result, e = w.queryIndexProfiles(workerCtx, selected, q.Query)
	if e != nil {
		w.l.LogDiagnostic("index.query_error", e.Error())
	}
	return result, e
}
func indexedAIQuerySources(sources []aiIndexSource, indexed map[string]bool) []aiIndexSource {
	out := make([]aiIndexSource, 0, len(sources))
	for _, source := range sources {
		if indexed[source.ID] {
			out = append(out, source)
		}
	}
	return out
}

func (w *Kiwix) prepareIndexSources(ctx context.Context, sources []aiIndexSource, temp string, operation string, profile aiIndexProfile) ([]aiIndexSource, error) {
	if operation == "query" {
		return sources, nil
	}
	out := []aiIndexSource{}
	c := &w.l.indexControl
	for _, s := range sources {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if s.Format != "ZIM" {
			var pages []byte
			var e error
			if s.Format == "PDF" {
				pages, e = w.l.PDFPages(s.ID, nil)
			} else {
				var f *os.File
				var format string
				f, format, e = w.l.SearchFile(s.ID)
				if e == nil {
					var text []string
					text, e = DocumentText(f, format)
					f.Close()
					if e == nil {
						pages, e = json.Marshal(text)
					}
				}
			}
			if e != nil || len(pages) == 0 {
				c.Lock()
				c.recordsFor(profile.Model)[s.ID] = aiIndexRecord{Fingerprint: s.Fingerprint, State: "no-text", Error: "Geen leesbare documenttekst beschikbaar"}
				c.persist(w.l)
				c.Unlock()
				continue
			}
			cache := filepath.Join(temp, fmt.Sprintf("pages-%x.json", sha256.Sum256([]byte(s.ID))))
			if e = os.WriteFile(cache, pages, 0600); e != nil {
				return nil, e
			}
			s.CacheFile = cache
		}
		c.Lock()
		r := c.recordsFor(profile.Model)[s.ID]
		if r.Fingerprint != s.Fingerprint {
			r = aiIndexRecord{Fingerprint: s.Fingerprint}
		}
		r.State = "running"
		r.Error = ""
		r.Complete = false
		c.recordsFor(profile.Model)[s.ID] = r
		c.persist(w.l)
		c.Unlock()
		out = append(out, s)
	}
	return out, nil
}
func (w *Kiwix) runIndexWorker(ctx context.Context, operation string, sources []aiIndexSource, query string) (AIIndexSearchResult, error) {
	if operation == "query" {
		return w.queryIndexProfiles(ctx, sources, query)
	}
	c := &w.l.indexControl
	c.Lock()
	c.load(w.l)
	groups := map[string][]aiIndexSource{}
	for _, source := range sources {
		model := c.sourceProfile(source).Model
		groups[model] = append(groups[model], source)
	}
	c.Unlock()
	result := AIIndexSearchResult{Hits: []AIIndexHit{}, Covered: []string{}}
	for _, model := range []string{aiIndexModel, aiE5IndexModel} {
		if len(groups[model]) == 0 {
			continue
		}
		if _, e := w.runIndexWorkerProfile(ctx, operation, groups[model], query, indexProfile(model)); e != nil {
			return result, e
		}
	}
	return result, nil
}
func (w *Kiwix) runIndexWorkerProfile(ctx context.Context, operation string, sources []aiIndexSource, query string, profile aiIndexProfile) (AIIndexSearchResult, error) {
	result := AIIndexSearchResult{Hits: []AIIndexHit{}, Covered: []string{}}
	node, worker, helper, models, supported := w.indexRuntimeForModel(profile.Model)
	if !supported {
		return result, errors.New("Indexer-runtime ontbreekt")
	}
	// Indexing and querying use one Nomic worker, never alongside retained MLX or
	// the CPU retrieval helpers. The caller has reserved the index operation.
	if e := w.stopIndexHelpers(ctx); e != nil {
		return result, e
	}
	initial, resourceErr := sampleIndexResources(ctx)
	if resourceErr != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, fmt.Errorf("Geheugencontrole niet beschikbaar: %w", resourceErr)
	}
	if indexResourceExceeded(initial, initial.SwapMiB, time.Time{}, time.Now()) {
		return result, errors.New("Te weinig vrij geheugen voor indexeren")
	}

	temp, e := os.MkdirTemp("", "carryon-index-")
	if e != nil {
		return result, e
	}
	defer os.RemoveAll(temp)
	prepared, e := w.prepareIndexSources(ctx, sources, temp, operation, profile)
	if e != nil {
		return result, e
	}
	if len(prepared) == 0 {
		return result, errors.New("Geen bronnen met bruikbare tekst")
	}
	// Provider-generated model aliases are not portable across removable-drive
	// filesystems. Keep verified Nomic bytes, but create native private metadata.
	if profile.Model == aiIndexModel && (runtime.GOOS == "linux" || runtime.GOOS == "windows") {
		models, e = w.prepareCachedIndexModelStore(ctx)
		if e != nil {
			return result, e
		}
		w.l.LogDiagnostic("index.model_store_ready", "scope=private model=nomic")
	}
	dbRelative := profile.DBDir
	if operation == "index" {
		if w.l.writer() != nil {
			return result, fs.ErrPermission
		}
		if e = w.l.safe(dbRelative+"/probe", true); e != nil {
			return result, e
		}
	}
	dbDir := filepath.Join(w.l.state.Path, filepath.FromSlash(dbRelative))
	allowed := map[string]aiIndexSource{}
	for _, s := range prepared {
		allowed[s.ID] = s
	}
	type seedDB struct {
		File, Model string
		SourceIDs   []string
	}
	seed := struct{ Databases []seedDB }{Databases: []seedDB{}}
	for _, topic := range w.topicIndexes(allowed) {
		ids := []string{}
		for _, s := range topic.Sources {
			ids = append(ids, s.ID)
		}
		seed.Databases = append(seed.Databases, seedDB{filepath.Join(w.l.state.Path, filepath.FromSlash(topic.DB)), topic.Model, ids})
	}
	seedFile := filepath.Join(temp, "seed-manifest.json")
	b, _ := json.Marshal(seed)
	if e = os.WriteFile(seedFile, b, 0600); e != nil {
		return result, e
	}
	var embeddingRunner string
	var runnerErr error
	if profile.Model == aiIndexModel {
		embeddingRunner, runnerErr = w.prepareCachedIndexEmbeddingRunner(ctx)
	} else if e = w.l.e5Status(ctx); e != nil {
		return result, e
	}
	if runnerErr != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		// Optional recovery never triggers downloads or blocks a working primary.
		w.l.LogDiagnostic("index.embedding_fallback_unavailable", "")
	}
	request := aiIndexWorkerRequest{Operation: operation, Root: w.l.state.Path, Sources: prepared, Query: query, DBDir: dbDir, Helper: helper, ModelRoot: models, SeedManifest: seedFile, QueryLanguage: profile.QueryLanguage, Model: profile.Model, Dimensions: profile.Dimensions, EmbeddingRunner: embeddingRunner}
	if profile.Model == aiE5IndexModel {
		request.E5RuntimeRoot = filepath.Join(w.l.state.Path, filepath.FromSlash(e5RuntimeDirectory()))
		request.E5ModelRoot = filepath.Join(w.l.state.Path, filepath.FromSlash(e5ModelDirectory))
		request.ModelRoot = request.E5ModelRoot
		request.Helper = filepath.Join(request.E5RuntimeRoot, filepath.Base(helper))
	}
	b, _ = json.Marshal(request)
	requestFile := filepath.Join(temp, "request.json")
	if e = os.WriteFile(requestFile, b, 0600); e != nil {
		return result, e
	}
	preload, e := w.prepareIndexWorkerOverlay(temp, worker)
	if e != nil {
		return result, e
	}
	cmd := exec.Command(node, "--max-old-space-size=512", "--import", indexWorkerPreloadURL(preload), worker, "--request", requestFile)
	cmd.Dir = filepath.Dir(worker)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "OLLAMA_") || strings.HasPrefix(key, "LD_") || strings.HasPrefix(key, "DYLD_") || strings.HasPrefix(key, "ORT_") {
			continue
		}
		switch key {
		case "HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "TEMP", "TMP", "TMPDIR", "NODE_OPTIONS", "NODE_PATH", "NAPI_RS_NATIVE_LIBRARY_PATH", "CARRYON_INDEX_JOB":
			continue
		default:
			cmd.Env = append(cmd.Env, entry)
		}
	}
	// Scope Ollama keys and caches to this operation and retain all shared USB
	// model blobs. Never inherit remote host settings or library overrides.
	cmd.Env = append(cmd.Env, "HOME="+temp, "USERPROFILE="+temp, "LOCALAPPDATA="+temp, "APPDATA="+temp, "XDG_CONFIG_HOME="+temp, "XDG_CACHE_HOME="+temp, "TMPDIR="+temp, "TMP="+temp, "TEMP="+temp, "OLLAMA_NOPRUNE=1", "ORT_DISABLE_TELEMETRY=1", "OMP_NUM_THREADS=2")
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	group := reflect.ValueOf(cmd.SysProcAttr).Elem().FieldByName("Setpgid")
	if group.IsValid() && group.CanSet() {
		group.SetBool(true)
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return result, e
	}
	var logs limitedIndexLog
	cmd.Stderr = &logs
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	w.l.LogDiagnostic("index.worker_start", fmt.Sprintf("runtime=%s operation=%s sources=%d", filepath.Base(filepath.Dir(worker)), operation, len(prepared)))
	interrupt, release, e := startIndexWorker(cmd)
	if e != nil {
		return result, e
	}
	defer release()
	c := &w.l.indexControl
	c.Lock()
	c.cmd = cmd
	if operation == "index" {
		c.stopIndexTiming(time.Now())
		c.activeModel = profile.Model
		if profile.Model == aiE5IndexModel {
			c.setIndexCalibrationBackend("e5-small", time.Now())
		} else {
			c.setIndexCalibrationBackend("ollama", time.Now())
		}
	}
	c.Unlock()
	processDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			interrupt()
			grace := 12 * time.Second
			if operation == "query" {
				grace = 3 * time.Second
			} // Read-only: no index batch to checkpoint.
			select {
			case <-processDone:
			case <-time.After(grace):
				killIndexProcess(cmd)
			}
		case <-processDone:
		}
	}()
	guardDone := make(chan struct{})
	go w.guardIndexResources(ctx, processDone, guardDone, operation)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 8192), 2<<20)
	var protocolError error
	for scanner.Scan() {
		var msg aiIndexWorkerMessage
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			protocolError = errors.New("Ongeldig indexerbericht")
			killIndexProcess(cmd)
			break
		}
		if msg.Diagnostic != "" {
			if operation == "index" && msg.Diagnostic == "embedding-fallback-llama-cpu" {
				c.Lock()
				c.setIndexCalibrationBackend("llama-cpu", time.Now())
				c.Unlock()
			}
			w.logIndexEmbeddingDiagnostic(msg, operation)
			continue // Telemetry must not reset live index progress/stage.
		}
		if msg.Read < 0 || msg.Total < 0 || msg.Chunks < 0 || msg.Cursor < 0 || msg.Read > 1e10 || msg.Total > 1e10 || msg.Chunks > 1e11 {
			protocolError = errors.New("Ongeldige indexvoortgang")
			killIndexProcess(cmd)
			break
		}
		if msg.SourceID != "" {
			s, ok := allowed[msg.SourceID]
			if !ok {
				protocolError = errors.New("Onbekende indexbron")
				killIndexProcess(cmd)
				break
			}
			c.Lock()
			r := c.recordsFor(profile.Model)[s.ID]
			if r.Fingerprint != s.Fingerprint {
				r = aiIndexRecord{Fingerprint: s.Fingerprint}
			}
			if operation == "index" && ctx.Err() == nil {
				r = c.observeIndexProgress(s, r, msg, time.Now())
			}
			r.Indexed = msg.Read
			r.Total = msg.Total
			r.Chunks = msg.Chunks
			r.Cursor = msg.Cursor
			r.State = "running"
			r.Error = boundedIndexText(msg.Error, 512)
			if msg.Error != "" {
				r.State = "error"
			}
			if msg.Complete && msg.Error == "" {
				r.Complete = true
				r.State = "complete"
			}
			r.Updated = time.Now().UTC().Format(time.RFC3339)
			c.recordsFor(profile.Model)[s.ID] = r
			c.sourceID = s.ID
			c.read = msg.Read
			c.total = msg.Total
			c.chunks = msg.Chunks
			c.stage = boundedIndexText(msg.Stage, 64)
			if operation == "index" && (msg.Complete || msg.Error != "" || time.Since(c.lastPersist) >= 2*time.Second) {
				c.persist(w.l)
				c.lastPersist = time.Now()
			}
			c.Unlock()
		}
		if len(msg.Hits) > 0 {
			for _, hit := range msg.Hits {
				if len(result.Hits) >= 6 {
					break
				}
				if _, ok := allowed[hit.ID]; !ok || hit.Path == "" || len(hit.Path) > 4096 || len(hit.Title) > 4096 || len(hit.Text) > 65536 || !utf8.ValidString(hit.Path+hit.Title+hit.Text) || math.IsNaN(hit.Score) || math.IsInf(hit.Score, 0) {
					protocolError = errors.New("Ongeldige indexresultaten")
					break
				}
				hit.Title = boundedIndexText(hit.Title, 600)
				hit.Text = boundedIndexText(hit.Text, 2200)
				result.Hits = append(result.Hits, hit)
			}
		}
		for _, id := range msg.CoveredIDs {
			if _, ok := allowed[id]; ok && !containsIndexID(result.Covered, id) {
				result.Covered = append(result.Covered, id)
			}
		}
		if msg.Error != "" && msg.SourceID == "" {
			protocolError = errors.New(boundedIndexText(msg.Error, 512))
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	close(processDone)
	<-guardDone
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if protocolError != nil {
		return result, protocolError
	}
	if scanErr != nil {
		return result, scanErr
	}
	if waitErr != nil {
		return result, errors.New("Indexwerker gestopt: " + boundedIndexText(logs.String(), 300))
	}
	return result, nil
}
func boundedIndexText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
func containsIndexID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

type limitedIndexLog struct {
	sync.Mutex
	b strings.Builder
}

func (l *limitedIndexLog) Write(p []byte) (int, error) {
	l.Lock()
	defer l.Unlock()
	if l.b.Len() < 4096 {
		l.b.Write(p[:min(len(p), 4096-l.b.Len())])
	}
	return len(p), nil
}
func (l *limitedIndexLog) String() string { l.Lock(); defer l.Unlock(); return l.b.String() }

type indexResources struct {
	FreePercent, WiredGiB, SwapMiB float64
	Pressure                       int
}

var freeIndexRE = regexp.MustCompile(`free percentage:\s*([0-9]+)`)
var wiredIndexRE = regexp.MustCompile(`Pages wired down:\s*([0-9]+)`)
var pageIndexRE = regexp.MustCompile(`page size of ([0-9]+) bytes`)

type indexResourceRead func(context.Context, string, ...string) (string, error)

func runIndexResourceCommand(ctx context.Context, name string, args ...string) (string, error) {
	child, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(child, name, args...).CombinedOutput()
	if child.Err() != nil {
		return string(output), child.Err()
	}
	return string(output), err
}

// A pressure query may exit nonzero while still returning a valid percentage.
// Do not mistake that pressure status for a failed measurement. Cancellation
// always wins, and missing pressure/swap readings are never treated as healthy.
func readIndexResource(ctx context.Context, run indexResourceRead, name string, args ...string) (string, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		output, err := run(ctx, name, args...)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err == nil {
			return output, nil
		}
		if name == "/usr/bin/memory_pressure" && freeIndexRE.MatchString(output) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			return output, nil
		}
		detail := boundedIndexText(strings.Join(strings.Fields(output), " "), 160)
		if detail != "" {
			last = fmt.Errorf("%s: %w (%s)", filepath.Base(name), err, detail)
		} else {
			last = fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		if attempt < 2 {
			timer := time.NewTimer(150 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
	}
	return "", last
}
func parseIndexMemory(pressure, vm, level string) (indexResources, error) {
	free, wired, page := freeIndexRE.FindStringSubmatch(pressure), wiredIndexRE.FindStringSubmatch(vm), pageIndexRE.FindStringSubmatch(vm)
	if len(free) != 2 {
		return indexResources{}, errors.New("memory_pressure: vrij-geheugenpercentage ontbreekt")
	}
	if len(wired) != 2 || len(page) != 2 {
		return indexResources{}, errors.New("vm_stat: wired-geheugen of paginagrootte ontbreekt")
	}
	p, e := strconv.Atoi(strings.TrimSpace(level))
	if e != nil || p < 1 {
		return indexResources{}, errors.New("sysctl pressure_level: ongeldige drukmeting")
	}
	num := func(s string) (float64, error) {
		x, e := strconv.ParseFloat(s, 64)
		if e != nil || math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
			return 0, fs.ErrInvalid
		}
		return x, nil
	}
	f, e := num(free[1])
	if e != nil || f > 100 {
		return indexResources{}, errors.New("memory_pressure: ongeldig percentage")
	}
	w, e := num(wired[1])
	if e != nil {
		return indexResources{}, errors.New("vm_stat: ongeldige wired-meting")
	}
	pagesize, e := num(page[1])
	if e != nil || pagesize <= 0 {
		return indexResources{}, errors.New("vm_stat: ongeldige paginagrootte")
	}
	return indexResources{FreePercent: f, WiredGiB: w * pagesize / (1 << 30), Pressure: p}, nil
}

// Apple's xsw_usage ABI is three uint64 byte counters followed by two uint32
// fields (SDK sys/sysctl.h). syscall.Sysctl preserves binary bytes but strips
// one trailing NUL, so both a 32-byte structure and its 31-byte form are valid.
func decodeIndexDarwinSwap(raw []byte) (float64, error) {
	if len(raw) != 31 && len(raw) != 32 {
		return 0, fmt.Errorf("sysctl vm.swapusage: ongeldige binaire structuurlengte %d", len(raw))
	}
	total := binary.NativeEndian.Uint64(raw[0:8])
	available := binary.NativeEndian.Uint64(raw[8:16])
	used := binary.NativeEndian.Uint64(raw[16:24])
	if used > total || available > total {
		return 0, errors.New("sysctl vm.swapusage: ongeldige binaire bytewaarden")
	}
	return float64(used) / (1024 * 1024), nil
}
func sampleIndexResourcesWithSwap(ctx context.Context, run indexResourceRead, readSwap func(context.Context) (float64, error)) (indexResources, error) {
	read := func(name string, args ...string) (string, error) { return readIndexResource(ctx, run, name, args...) }
	pressure, e := read("/usr/bin/memory_pressure", "-Q")
	if e != nil {
		return indexResources{}, e
	}
	vm, e := read("/usr/bin/vm_stat")
	if e != nil {
		return indexResources{}, e
	}
	level, e := read("/usr/sbin/sysctl", "-n", "kern.memorystatus_vm_pressure_level")
	if e != nil {
		return indexResources{}, e
	}
	result, e := parseIndexMemory(pressure, vm, level)
	if e != nil {
		return result, e
	}
	swap, e := readSwap(ctx)
	if e != nil {
		return result, e
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if swap < 0 || math.IsNaN(swap) || math.IsInf(swap, 0) {
		return result, errors.New("sysctl vm.swapusage: ongeldige bytewaarde")
	}
	result.SwapMiB = swap
	return result, nil
}
func sampleIndexResourcesWith(ctx context.Context, run indexResourceRead) (indexResources, error) {
	return sampleIndexResourcesWithSwap(ctx, run, nativeIndexSwapMiB)
}

func sampleIndexResources(ctx context.Context) (indexResources, error) {
	if ctx.Err() != nil {
		return indexResources{}, ctx.Err()
	}
	if runtime.GOOS != "darwin" {
		total, free := memory()
		if total <= 0 {
			return indexResources{}, errors.New("Geen geheugenmeting")
		}
		return indexResources{FreePercent: 100 * float64(free) / float64(total), Pressure: 1}, nil
	}
	return sampleIndexResourcesWith(ctx, runIndexResourceCommand)
}

func indexResourceExceeded(r indexResources, baseline float64, warningSince, timeNow time.Time) bool {
	return r.FreePercent < 20 || r.WiredGiB > 13 || (r.Pressure != 1 && r.Pressure != 2) || (!warningSince.IsZero() && timeNow.Sub(warningSince) >= 15*time.Second) || r.SwapMiB-baseline > 256
}
func (w *Kiwix) guardIndexResources(ctx context.Context, processDone, done chan struct{}, operation string) {
	defer close(done)
	guardCtx, stopGuard := context.WithCancel(ctx)
	defer stopGuard()
	go func() {
		select {
		case <-processDone:
			stopGuard()
		case <-guardCtx.Done():
		}
	}()
	baseline, e := sampleIndexResources(guardCtx)
	if e != nil {
		if guardCtx.Err() == nil {
			c := &w.l.indexControl
			c.Lock()
			c.lastError = "Indexeren gepauzeerd: geheugencontrole niet beschikbaar: " + e.Error()
			cancel := c.cancel
			c.Unlock()
			if cancel != nil {
				cancel()
			}
		}
		return
	}
	warning := time.Time{}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-processDone:
			return
		case now := <-ticker.C:
			if operation == "index" && w.l.writer() != nil {
				c := &w.l.indexControl
				c.Lock()
				c.lastError = "Indexeren gestopt: schijf niet meer schrijfbaar"
				cancel := c.cancel
				c.Unlock()
				if cancel != nil {
					cancel()
				}
				return
			}
			r, e := sampleIndexResources(guardCtx)
			if e != nil {
				if guardCtx.Err() == nil {
					c := &w.l.indexControl
					c.Lock()
					c.lastError = "Indexeren gepauzeerd: geheugencontrole niet beschikbaar: " + e.Error()
					cancel := c.cancel
					c.Unlock()
					if cancel != nil {
						cancel()
					}
				}
				return
			}
			if r.Pressure == 2 {
				if warning.IsZero() {
					warning = now
				}
			} else {
				warning = time.Time{}
			}
			if indexResourceExceeded(r, baseline.SwapMiB, warning, now) {
				c := &w.l.indexControl
				c.Lock()
				c.lastError = "Indexeren gepauzeerd om het beschikbare geheugen te beschermen"
				c.cooldown = time.Now().Add(time.Minute)
				cancel := c.cancel
				c.Unlock()
				if cancel != nil {
					cancel()
				}
				return
			}
		}
	}
}

type aiIndexEstimate struct {
	ID, Scope, Note                                                           string
	EstimateSeconds, EstimateLowSeconds, EstimateHighSeconds, EstimatedChunks float64
}

func (w *Kiwix) indexEstimates() map[string]aiIndexEstimate {
	out := map[string]aiIndexEstimate{}
	const name = "Indexes/AI/source-estimates.json"
	if w.l.safe(name, false) != nil {
		return out
	}
	f, e := w.l.root.Open(name)
	if e != nil {
		return out
	}
	defer f.Close()
	var v struct {
		Version int
		Sources []aiIndexEstimate
	}
	if json.NewDecoder(io.LimitReader(f, 128<<10)).Decode(&v) != nil || v.Version != 1 || len(v.Sources) > 2048 {
		return out
	}
	for _, x := range v.Sources {
		valid := x.ID != "" && x.EstimateSeconds > 0 && x.EstimateLowSeconds > 0 && x.EstimateHighSeconds >= x.EstimateLowSeconds
		for _, n := range []float64{x.EstimateSeconds, x.EstimateLowSeconds, x.EstimateHighSeconds} {
			if math.IsNaN(n) || math.IsInf(n, 0) || n > 365*24*3600 {
				valid = false
			}
		}
		if valid {
			out[x.ID] = x
		}
	}
	return out
}

type aiIndexFileStamp struct{ Size, ModTime int64 }
type aiIndexRuntimeFile struct {
	Path, SHA256 string
	Size         int64
}

func (w *Kiwix) verifyIndexRuntime(base, nodeName, helperName string) bool {
	c := &w.l.indexControl
	c.runtimeMu.Lock()
	defer c.runtimeMu.Unlock()
	manifest := base + "runtime-manifest.json"
	if w.l.safe(manifest, false) != nil {
		return false
	}
	st, e := w.l.root.Lstat(manifest)
	if e != nil || st.Size() > 2<<20 {
		return false
	}
	stamp := fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano())
	if c.runtimeValid && c.runtimeStamp == stamp {
		for name, old := range c.runtimeFiles {
			if w.l.safe(name, false) != nil {
				return false
			}
			info, e := w.l.root.Lstat(name)
			if e != nil || info.Size() != old.Size || info.ModTime().UnixNano() != old.ModTime {
				c.runtimeValid = false
				break
			}
		}
		if c.runtimeValid {
			return true
		}
	}
	expected := aiIndexManifestPins[runtime.GOOS+"-"+runtime.GOARCH]
	if expected == "" {
		return false
	}
	pinned, e := w.l.root.Open(manifest)
	if e != nil {
		return false
	}
	mh := sha256.New()
	_, e = io.Copy(mh, pinned)
	pinned.Close()
	if e != nil || fmt.Sprintf("%x", mh.Sum(nil)) != expected {
		return false
	}
	f, e := w.l.root.Open(manifest)
	if e != nil {
		return false
	}
	var m struct {
		Version int
		Files   []aiIndexRuntimeFile
	}
	e = json.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&m)
	f.Close()
	if e != nil || m.Version != 1 || len(m.Files) < 3 || len(m.Files) > 4096 {
		return false
	}
	found := map[string]bool{}
	files := map[string]aiIndexFileStamp{}
	for _, item := range m.Files {
		if !fs.ValidPath(item.Path) || strings.Contains(item.Path, "\\") || item.Size < 0 || item.Size > 2<<30 || len(item.SHA256) != 64 || found[item.Path] {
			return false
		}
		if _, e = hex.DecodeString(item.SHA256); e != nil {
			return false
		}
		found[item.Path] = true
		name := base + item.Path
		if w.l.safe(name, false) != nil {
			return false
		}
		file, e := w.l.root.Open(name)
		if e != nil {
			return false
		}
		info, e := file.Stat()
		if e != nil || !info.Mode().IsRegular() || info.Size() != item.Size {
			file.Close()
			return false
		}
		h := sha256.New()
		_, e = io.Copy(h, file)
		file.Close()
		if e != nil || fmt.Sprintf("%x", h.Sum(nil)) != strings.ToLower(item.SHA256) {
			return false
		}
		files[name] = aiIndexFileStamp{info.Size(), info.ModTime().UnixNano()}
	}
	if !found[nodeName] || !found["worker.mjs"] || !found[helperName] {
		return false
	}
	c.runtimeFiles = files
	c.runtimeStamp = stamp
	c.runtimeValid = true
	return true
}
