package library

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func calibrationTestControl(host string) *aiIndexControl {
	return &aiIndexControl{calibrationHost: host, calibration: map[string]aiIndexHostCalibration{}, records: map[string]aiIndexRecord{}}
}
func observeCalibrationTest(c *aiIndexControl, s aiIndexSource, m aiIndexWorkerMessage, now time.Time) aiIndexRecord {
	r := c.records[s.ID]
	if r.Fingerprint != s.Fingerprint {
		r = aiIndexRecord{Fingerprint: s.Fingerprint}
	}
	r = c.observeIndexProgress(s, r, m, now)
	r.Indexed = m.Read
	r.Chunks = m.Chunks
	r.Cursor = m.Cursor
	r.Total = m.Total
	r.Complete = m.Complete
	c.records[s.ID] = r
	return r
}
func TestAIIndexCalibrationHostIsolationAndOpaquePersistence(t *testing.T) {
	a := indexHostDigest("drive-one", "private-host-A", "private-adapter-A", "darwin/arm64")
	b := indexHostDigest("drive-one", "private-host-B", "private-adapter-B", "darwin/arm64")
	if len(a) != 64 || a == b || a == indexHostDigest("drive-two", "private-host-A", "private-adapter-A", "darwin/arm64") {
		t.Fatal("host calibration key not isolated")
	}
	c := calibrationTestControl(a)
	c.learnIndexRate("ZIM", 400, 100, 10, 10)
	first := c.learnedIndexRate("ZIM")
	if first.Rate <= 0 || first.ArticleRate <= 0 {
		t.Fatal("valid measured rate missing", first)
	}
	c.calibrationHost = b
	if rate := c.learnedIndexRate("ZIM"); rate.Rate != 0 || rate.ArticleRate != 0 {
		t.Fatal("other machine inherited rate", rate)
	}
	raw, err := json.Marshal(c.calibration)
	if err != nil || strings.Contains(string(raw), "private-host") || strings.Contains(string(raw), "private-adapter") {
		t.Fatal("raw identifiers persisted", err)
	}
	restored := calibrationTestControl(b)
	restored.loadIndexCalibration(c.calibration)
	if restored.learnedIndexRate("ZIM").Rate != 0 {
		t.Fatal("load mixed host rates")
	}
	restored.calibrationHost = a
	if restored.learnedIndexRate("ZIM").Rate != first.Rate {
		t.Fatal("own host calibration not preserved")
	}
}
func TestAIIndexCalibrationElapsedPauseResume(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	s := aiIndexSource{ID: "source", Fingerprint: "edition", Format: "ZIM", Total: 1000}
	zero := time.Unix(1000, 0)
	first := observeCalibrationTest(c, s, aiIndexWorkerMessage{}, zero)
	if !first.ElapsedKnown {
		t.Fatal("fresh zero checkpoint not recognized")
	}
	r := observeCalibrationTest(c, s, aiIndexWorkerMessage{Read: 100, Chunks: 20, Cursor: 100}, zero.Add(10*time.Second))
	if r.ElapsedSeconds != 10 || !r.ElapsedKnown {
		t.Fatal("active time not measured", r)
	}
	c.stopIndexTiming(zero.Add(12 * time.Second))
	c.paused = true
	before := c.records[s.ID].ElapsedSeconds
	r = observeCalibrationTest(c, s, aiIndexWorkerMessage{Read: 100, Chunks: 20, Cursor: 100}, zero.Add(60*time.Second))
	if r.ElapsedSeconds != before {
		t.Fatal("pause time counted")
	}
	c.paused = false
	observeCalibrationTest(c, s, aiIndexWorkerMessage{Read: 100, Chunks: 20, Cursor: 100}, zero.Add(120*time.Second))
	r = observeCalibrationTest(c, s, aiIndexWorkerMessage{Read: 200, Chunks: 40, Cursor: 200}, zero.Add(130*time.Second))
	if r.ElapsedSeconds != 22 || !r.ElapsedKnown {
		t.Fatal("resume lost cumulative active time or included pause", r.ElapsedSeconds)
	}
	c.stopIndexTiming(zero.Add(131 * time.Second))
	if c.records[s.ID].ElapsedSeconds != 23 {
		t.Fatal("final active tail lost")
	}
}
func TestAIIndexCalibrationExistingPartialElapsedUnknown(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	s := aiIndexSource{ID: "source", Fingerprint: "edition", Format: "ZIM", Total: 1000}
	zero := time.Unix(1000, 0)
	c.records[s.ID] = aiIndexRecord{Fingerprint: s.Fingerprint, Indexed: 500, Chunks: 11, Cursor: 800}
	observeCalibrationTest(c, s, aiIndexWorkerMessage{Read: 500, Chunks: 11, Cursor: 800}, zero)
	r := observeCalibrationTest(c, s, aiIndexWorkerMessage{Read: 600, Chunks: 12, Cursor: 900}, zero.Add(10*time.Second))
	row := AIIndexSourceStatus{State: "paused", Scope: "full"}
	c.applyIndexEstimate(&row, s, r, aiIndexEstimate{}, zero.Add(10*time.Second))
	if r.ElapsedKnown || row.ElapsedSeconds != 0 || r.ElapsedSeconds != 10 {
		t.Fatal("historical partial time fabricated", r, row)
	}
	// A previous scan may have visited only non-HTML dirents, with Read still0.
	c = calibrationTestControl(strings.Repeat("a", 64))
	r = observeCalibrationTest(c, s, aiIndexWorkerMessage{Cursor: 800}, zero)
	if r.ElapsedKnown {
		t.Fatal("nonzero cursor checkpoint treated as a fresh source")
	}
}
func TestAIIndexCalibrationSparseSourcesKeepScanWork(t *testing.T) {
	host := strings.Repeat("a", 64)
	c := calibrationTestControl(host)
	c.calibration[host] = aiIndexHostCalibration{Formats: map[string]aiIndexLearnedRate{"ZIM": {Rate: 38, ArticleRate: 100, Samples: 20, Evidence: map[string]aiIndexRateEvidence{"source": {Seconds: 1000, Chunks: 38000, Articles: 100000}}}}}
	s := aiIndexSource{ID: "source", Fingerprint: "edition", Format: "ZIM", Total: 1000000}
	r := aiIndexRecord{Fingerprint: s.Fingerprint, Indexed: 14698, Chunks: 11, Total: s.Total, ArticleRate: 100, RateHost: host}
	row := AIIndexSourceStatus{State: "paused", Scope: "full"}
	c.applyIndexEstimate(&row, s, r, aiIndexEstimate{EstimatedChunks: 3000000}, time.Unix(1000, 0))
	minScan := float64(s.Total-r.Indexed) / 100
	if row.EstimateSeconds < minScan || row.EstimateSeconds > minScan*1.1 || row.WorkChunks < 1000000.0/100*38 || row.WorkChunks >= 3000000 {
		t.Fatal("sparse source ignored scanning or retained disproven density", row)
	}
	if row.Rate != 38 || !row.Calibrated {
		t.Fatal("measured machine rate not exposed", row)
	}
	// Per-source article speed measured on another host must not dominate.
	r.RateHost = "other-host"
	r.ArticleRate = 100000
	c.applyIndexEstimate(&row, s, r, aiIndexEstimate{EstimatedChunks: 3000000}, time.Unix(1000, 0))
	if row.EstimateSeconds < minScan {
		t.Fatal("foreign host article rate leaked into ETA", row)
	}
}
func TestAIIndexCalibrationTopicAndFinalCheckpoint(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	s := aiIndexSource{ID: "source", Fingerprint: "edition", Format: "ZIM", Total: 1000}
	now := time.Unix(1000, 0)
	full := AIIndexSourceStatus{State: "pending", Scope: "full"}
	topic := AIIndexSourceStatus{State: "partial", Scope: "topic", Indexed: 300, Chunks: 1333}
	c.applyIndexEstimate(&full, s, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: 2000}, now)
	c.applyIndexEstimate(&topic, s, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: 2000}, now)
	if topic.WorkChunks != full.WorkChunks || topic.EstimateSeconds != full.EstimateSeconds || topic.ElapsedSeconds != 0 {
		t.Fatal("topic seed subtracted full-source work", full, topic)
	}
	r := aiIndexRecord{Fingerprint: s.Fingerprint, Indexed: 1000, Total: 1000, Chunks: 2000}
	row := AIIndexSourceStatus{State: "paused", Scope: "full"}
	c.applyIndexEstimate(&row, s, r, aiIndexEstimate{EstimatedChunks: 2000}, now)
	if row.EstimateSeconds != 0 || row.Calibrated || row.WorkChunks < 2000 {
		t.Fatal("unfinished checkpoint without measurements gained an ETA", row)
	}
	row.State = "complete"
	c.applyIndexEstimate(&row, s, r, aiIndexEstimate{EstimatedChunks: 2000}, now)
	if row.EstimateSeconds != 0 {
		t.Fatal("completed source retains remaining ETA")
	}
}
func TestAIIndexCalibrationFormatFallbackAndCapacity(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	s := aiIndexSource{Format: "PDF", Size: 454 << 20}
	work := initialIndexWork(s, aiIndexRecord{}, aiIndexEstimate{})
	if work > 5000 || work < 1000 {
		t.Fatal("image-heavy PDF estimate treated bytes as raw text", work)
	}
	s.Total = 1347
	if initialIndexWork(s, aiIndexRecord{}, aiIndexEstimate{}) != 2694 {
		t.Fatal("known page count ignored")
	}
	for i := 0; i < 32; i++ {
		key := indexHostDigest("drive", string(rune('a'+i)), "hardware", "platform")
		c.calibration[key] = aiIndexHostCalibration{Formats: map[string]aiIndexLearnedRate{}}
		if i == 0 {
			c.calibrationHost = key
		}
	}
	keys := map[string]bool{}
	for k := range c.calibration {
		keys[k] = true
	}
	c.learnIndexRate("PDF", 20, 10, 10, 10)
	if len(c.calibration) != 32 {
		t.Fatal("existing profile update changed host count")
	}
	for key := range keys {
		if _, ok := c.calibration[key]; !ok {
			t.Fatal("existing host update evicted another profile")
		}
	}
	row := AIIndexSourceStatus{State: "pending", Scope: "full"}
	c.calibrationHost = "unknown-host"
	c.applyIndexEstimate(&row, s, aiIndexRecord{}, aiIndexEstimate{}, time.Unix(1000, 0))
	if row.Rate != 0 || row.Calibrated || row.EstimateSeconds != 0 || math.IsNaN(row.WorkChunks) {
		t.Fatal("fallback pretended to be calibrated", row)
	}
}

func TestAIIndexETAConfidenceNeedsWorkDurationAndSpread(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	now := time.Unix(1000, 0)
	estimate := func(id string) AIIndexSourceStatus {
		row := AIIndexSourceStatus{State: "paused", Scope: "full"}
		c.applyIndexEstimate(&row, aiIndexSource{ID: id, Format: "ZIM", Total: 1000000}, aiIndexRecord{}, aiIndexEstimate{}, now)
		return row
	}
	for i := 0; i < 5; i++ {
		c.learnIndexRateForSource("ZIM", "difficult", 4, 1, 17, 17)
	}
	row := estimate("difficult")
	if row.Rate <= 0 || row.Calibrated || row.EstimateSeconds != 0 {
		t.Fatal("five sparse reports falsely established ETA", row)
	}
	c.learnIndexRateForSource("ZIM", "difficult", 128, 32, 120, 120)
	row = estimate("difficult")
	if !row.Calibrated || row.EstimateSeconds <= 0 {
		t.Fatal("sufficient source measurement rejected", row)
	}
	if row = estimate("unseen"); row.Calibrated || row.EstimateSeconds <= 0 || row.EstimateLowSeconds >= row.EstimateSeconds || row.EstimateHighSeconds <= row.EstimateSeconds*2 {
		t.Fatal("one measured source must give only a broad provisional ETA", row)
	}
	for _, id := range []string{"second", "third"} {
		c.learnIndexRateForSource("ZIM", id, 128, 64, 120, 120)
	}
	if row = estimate("unseen"); !row.Calibrated || row.EstimateSeconds <= 86400 {
		t.Fatal("spread baseline rejected or slow ETA capped", row)
	}
	c.calibrationHost = strings.Repeat("b", 64)
	if row = estimate("unseen"); row.Calibrated || row.Rate != 0 {
		t.Fatal("other host inherited measurement", row)
	}
}
func TestAIIndexETAZeroReadIntervalsRemainInBasis(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	c.learnIndexRateForSource("ZIM", "long", 8, 0, 60, 60)
	c.learnIndexRateForSource("ZIM", "long", 8, 1, 60, 60)
	r := c.learnedIndexRate("ZIM")
	e := r.Evidence["long"]
	if e.Seconds != 120 || e.Articles != 1 || e.Chunks != 16 {
		t.Fatal("lost time inside article", e)
	}
	if _, ready := r.estimateBasis("long"); ready {
		t.Fatal("single article gained confidence")
	}
	legacy := aiIndexLearnedRate{Rate: 30, ArticleRate: 20, Samples: 10000, Seconds: 20}
	if _, ready := legacy.estimateBasis("long"); ready {
		t.Fatal("legacy counters falsely certified")
	}
}

func TestAIIndexETABackendIsolationPreservesPrimaryAndRoundTrip(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	now := time.Unix(1000, 0)
	c.learnIndexRateForSource("ZIM", "source", 128, 32, 120, 120)
	primary := c.learnedIndexRate("ZIM")
	c.forecast.tick(now, true)
	c.setIndexCalibrationBackend("llama-cpu", now)
	if c.learnedIndexRate("ZIM").Rate != 0 {
		t.Fatal("fallback inherited primary tempo")
	}
	c.learnIndexRateForSource("ZIM", "source", 128, 32, 1200, 1200)
	if c.learnedIndexRate("ZIM").Rate >= primary.Rate {
		t.Fatal("fallback measurements not separate")
	}
	raw, err := json.Marshal(c.calibration)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]aiIndexHostCalibration
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	restored := calibrationTestControl(c.calibrationHost)
	restored.loadIndexCalibration(saved)
	if restored.learnedIndexRate("ZIM").Rate != c.learnedIndexRate("ZIM").Rate {
		t.Fatal("fallback profile lost on reload")
	}
	restored.setIndexCalibrationBackend("ollama", now)
	if restored.learnedIndexRate("ZIM").Rate != primary.Rate {
		t.Fatal("primary/Mac history overwritten")
	}
}

func TestAIIndexETAProvisionalRequiresMeasuredFormatAndBackend(t *testing.T) {
	c := calibrationTestControl(strings.Repeat("a", 64))
	now := time.Unix(1000, 0)
	estimate := func(format string) AIIndexSourceStatus {
		row := AIIndexSourceStatus{State: "pending", Scope: "full"}
		c.applyIndexEstimate(&row, aiIndexSource{ID: "unseen", Format: format, Total: 1000}, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: 26000}, now)
		return row
	}
	c.learnIndexRateForSource("ZIM", "measured", 3120, 2400, 120, 120)
	row := estimate("ZIM")
	if row.Calibrated || row.EstimateSeconds != 1000 || row.EstimateLowSeconds != 250 || row.EstimateHighSeconds != 4000 {
		t.Fatal("measured same-format work did not yield a broad provisional ETA", row)
	}
	if row := estimate("PDF"); row.EstimateSeconds != 1000 || row.Calibrated {
		t.Fatal("other format did not receive a rough chunk-throughput forecast", row)
	}
	c.setIndexCalibrationBackend("llama-cpu", now)
	if row := estimate("ZIM"); row.EstimateSeconds != 0 || row.Calibrated {
		t.Fatal("another embedding backend inherited a provisional ETA", row)
	}
	c.learnIndexRateForSource("ZIM", "measured", 1200, 600, 120, 120)
	if row := estimate("ZIM"); row.Calibrated || row.EstimateSeconds != 2600 {
		t.Fatal("new backend's own measurement was not used", row)
	}
	c.calibrationHost = strings.Repeat("b", 64)
	if row := estimate("ZIM"); row.EstimateSeconds != 0 || row.Calibrated {
		t.Fatal("another host inherited a provisional ETA", row)
	}
}

func TestAIIndexETANonfiniteEvidenceDoesNotBecomeForecast(t *testing.T) {
	for _, evidence := range []aiIndexRateEvidence{
		{Seconds: 120, Chunks: math.Inf(1), Articles: 2400},
		{Seconds: math.Inf(1), Chunks: 3120, Articles: 2400},
		{Seconds: 120, Chunks: 3120, Articles: math.Inf(1)},
		{Seconds: 120, Chunks: math.NaN(), Articles: 2400},
	} {
		c := calibrationTestControl("host")
		c.calibration["host"] = aiIndexHostCalibration{Formats: map[string]aiIndexLearnedRate{"ZIM": {Evidence: map[string]aiIndexRateEvidence{"source": evidence}}}}
		for _, id := range []string{"source", "unseen"} {
			row := AIIndexSourceStatus{State: "pending"}
			c.applyIndexEstimate(&row, aiIndexSource{ID: id, Format: "ZIM", Total: 1000}, aiIndexRecord{}, aiIndexEstimate{}, time.Unix(1000, 0))
			if row.Calibrated || row.EstimateSeconds != 0 || math.IsNaN(row.WorkChunks) || math.IsInf(row.WorkChunks, 0) {
				t.Fatal("nonfinite evidence escaped forecast validation", evidence, id, row)
			}
		}
	}
}

func TestAIIndexETACrossFormatUsesChunkThroughputAndTargetPrior(t *testing.T) {
	c := calibrationTestControl("host")
	c.learnIndexRateForSource("ZIM", "measured", 3120, 120000, 120, 120)
	estimate := func(format string, total int64) AIIndexSourceStatus {
		row := AIIndexSourceStatus{State: "pending", Scope: "full"}
		c.applyIndexEstimate(&row, aiIndexSource{ID: "unseen", Format: format, Total: total}, aiIndexRecord{}, aiIndexEstimate{}, time.Unix(1000, 0))
		return row
	}
	// The measured ZIM has1000 articles/s, but PDF page throughput must use
	// the PDF prior(2pages/18chunks), scaled by measured26chunks/s.
	if row := estimate("PDF", 5200); row.Calibrated || row.EstimateSeconds != 1800 {
		t.Fatal("ZIM article throughput leaked into a PDF forecast", row)
	}
	for _, format := range []string{"EPUB", "TXT"} {
		if row := estimate(format, 2600); row.Calibrated || row.EstimateSeconds != 200 {
			t.Fatal("measured machine throughput did not supply a rough format forecast", format, row)
		}
	}
	// This format's own measurement replaces the shared machine prior.
	c.learnIndexRateForSource("PDF", "pdf-measured", 1200, 1200, 120, 120)
	if row := estimate("PDF", 5200); row.Calibrated || row.EstimateSeconds != 1040 {
		t.Fatal("same-format evidence did not take priority over host prior", row)
	}
	c.setIndexCalibrationBackend("llama-cpu", time.Unix(1000, 0))
	if row := estimate("PDF", 5200); row.Calibrated || row.EstimateSeconds != 0 {
		t.Fatal("new backend reused the previous backend's cross-format speed", row)
	}
	c.learnIndexRateForSource("ZIM", "cpu-measured", 1200, 600, 120, 120)
	if row := estimate("PDF", 5200); row.Calibrated || row.EstimateSeconds != 4680 {
		t.Fatal("CPU backend did not use only its own measured chunk speed", row)
	}
	c.calibrationHost = "other"
	if row := estimate("PDF", 5200); row.Calibrated || row.EstimateSeconds != 0 {
		t.Fatal("new host reused a cross-format speed", row)
	}
}

func TestAIIndexETACrossFormatRejectsSparseWarmupAndKeepsLongEstimate(t *testing.T) {
	c := calibrationTestControl("host")
	for i := 0; i < 5; i++ {
		c.learnIndexRateForSource("ZIM", "sparse", 4, 1, 17, 17)
	}
	row := AIIndexSourceStatus{State: "pending"}
	s := aiIndexSource{ID: "unseen", Format: "PDF", Total: 1000000}
	c.applyIndexEstimate(&row, s, aiIndexRecord{}, aiIndexEstimate{}, time.Unix(1000, 0))
	if row.Calibrated || row.EstimateSeconds != 0 {
		t.Fatal("early sparse progress created a cross-format ETA", row)
	}
	c.learnIndexRateForSource("ZIM", "slow", 128, 32, 800, 800)
	c.applyIndexEstimate(&row, s, aiIndexRecord{}, aiIndexEstimate{}, time.Unix(1000, 0))
	if row.Calibrated || row.EstimateSeconds <= 365*86400 || row.EstimateLowSeconds <= 0 || !validIndexRate(row.EstimateSeconds/86400) {
		t.Fatal("adequately measured slow forecast was capped or invalid", row)
	}
}
