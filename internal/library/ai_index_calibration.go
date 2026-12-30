package library

import (
	"crypto/sha256"
	"fmt"
	"math"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Calibration rates are isolated by embedding backend and host.
// Only the opaque digest is persisted, never hostname or interface addresses.
type aiIndexHostCalibration struct {
	Formats       map[string]aiIndexLearnedRate
	Backend       string
	LegacyBackend string `json:",omitempty"`
}
type aiIndexLearnedRate struct {
	Rate, ArticleRate float64
	Samples           int64
	Seconds           float64
	Evidence          map[string]aiIndexRateEvidence
}
type aiIndexRateEvidence struct{ Seconds, Chunks, Articles float64 }

func (e aiIndexRateEvidence) ready() bool {
	return e.valid() && e.Seconds >= 120 && e.Chunks >= 128 && e.Articles >= 32
}

// A rough ETA needs a small real sample, not the much stricter confidence
// threshold. Keep those separate so a fast run does not say measuring for minutes.
func (e aiIndexRateEvidence) valid() bool {
	return e.Seconds > 0 && !math.IsNaN(e.Seconds) && !math.IsInf(e.Seconds, 0) && e.Chunks >= 0 && !math.IsNaN(e.Chunks) && !math.IsInf(e.Chunks, 0) && e.Articles >= 0 && !math.IsNaN(e.Articles) && !math.IsInf(e.Articles, 0)
}
func (e aiIndexRateEvidence) provisionalReady() bool {
	return e.valid() && e.Seconds >= 5 && e.Chunks >= 16 && e.Articles >= 4
}

// Older versions saved a measured rolling rate without per-source evidence.
// Retain it as a rough baseline; it can never certify a calibrated forecast.
func (r aiIndexLearnedRate) legacyChunkRateReady() bool {
	return len(r.Evidence) == 0 && r.Samples >= 2 && r.Seconds >= 5 && validIndexRate(r.Seconds) && validIndexRate(r.Rate)
}
func (r aiIndexLearnedRate) legacyForecastBasis() (aiIndexRateEvidence, bool) {
	if !r.legacyChunkRateReady() || !validIndexRate(r.ArticleRate) {
		return aiIndexRateEvidence{}, false
	}
	return aiIndexRateEvidence{Seconds: r.Seconds, Chunks: r.Rate * r.Seconds, Articles: r.ArticleRate * r.Seconds}, true
}
func (r aiIndexLearnedRate) estimateBasis(id string) (aiIndexRateEvidence, bool) {
	if e := r.Evidence[id]; e.ready() {
		return e, true
	}
	var all aiIndexRateEvidence
	sources := 0
	for _, e := range r.Evidence {
		if e.valid() && e.Seconds >= 60 && e.Chunks >= 32 && e.Articles >= 16 {
			sources++
		}
		if e.valid() {
			all.Seconds += e.Seconds
			all.Chunks += e.Chunks
			all.Articles += e.Articles
		}
	}
	return all, sources >= 3 && all.Seconds >= 300 && all.Chunks >= 256 && all.Articles >= 128
}

// A single adequately measured source can support a provisional forecast for
// another source of this format. It does not establish a calibrated library
// rate: article density and extraction cost can differ greatly between sources.
// A small measured sample supports this rough forecast; the stricter confidence
// threshold remains independent and still controls the Calibrated flag.
func (r aiIndexLearnedRate) forecastBasis(id string) (basis aiIndexRateEvidence, calibrated, measured bool) {
	basis, calibrated = r.estimateBasis(id)
	if calibrated {
		measured = validIndexRate(basis.Chunks/basis.Seconds) && validIndexRate(basis.Articles/basis.Seconds)
		return basis, measured, measured
	}
	if e := r.Evidence[id]; e.provisionalReady() {
		return e, false, validIndexRate(e.Chunks/e.Seconds) && validIndexRate(e.Articles/e.Seconds)
	}
	basis = aiIndexRateEvidence{}
	for _, e := range r.Evidence {
		if e.valid() && e.Seconds >= 2 && e.Chunks >= 8 && e.Articles >= 1 {
			basis.Seconds += e.Seconds
			basis.Chunks += e.Chunks
			basis.Articles += e.Articles
		}
	}
	measured = basis.provisionalReady() && validIndexRate(basis.Chunks/basis.Seconds) && validIndexRate(basis.Articles/basis.Seconds)
	if !measured {
		basis, measured = r.legacyForecastBasis()
	}
	return basis, false, measured
}

// Format measurements are preferred. Before this format has its own baseline,
// use only the shared chunk-processing speed from adequate measurements on the
// current host/backend. Article/page/chapter throughput is not interchangeable:
// derive that component from the target format's existing relative work prior.
// This supplies a rough forecast, never a calibrated one.
type aiIndexForecastRates struct {
	Chunks, Articles float64
	Calibrated       bool
	Basis            string
}

func (c *aiIndexControl) forecastIndexRates(format, id string) aiIndexForecastRates {
	return c.forecastIndexRatesForModel(format, id, "")
}
func (c *aiIndexControl) forecastIndexRatesForModel(format, id, model string) aiIndexForecastRates {
	backend := c.indexCalibrationBackendForModel(model)
	basis, calibrated, measured := c.learnedIndexRateForModel(format, model).forecastBasis(id)
	if measured {
		return aiIndexForecastRates{basis.Chunks / basis.Seconds, basis.Articles / basis.Seconds, calibrated, "format"}
	}
	var shared aiIndexRateEvidence
	for key, rate := range c.calibration[c.calibrationHost].Formats {
		base := strings.SplitN(key, "@", 2)[0]
		if key != indexCalibrationFormatForBackend(base, backend) {
			continue
		}
		evidence, _, ok := rate.forecastBasis("")
		if !ok {
			continue
		}
		shared.Seconds += evidence.Seconds
		shared.Chunks += evidence.Chunks
	}
	chunkRate := shared.Chunks / shared.Seconds
	priorChunks, priorArticles := fallbackIndexRates(format)
	articleRate := chunkRate * priorArticles / priorChunks
	if !validIndexRate(chunkRate) || !validIndexRate(articleRate) {
		return aiIndexForecastRates{}
	}
	return aiIndexForecastRates{chunkRate, articleRate, false, "host-prior"}
}

type aiIndexActiveTiming struct {
	ID, Format             string
	LastAt, LastLearn      time.Time
	StartElapsed           float64
	StartRead, StartChunks int64
}

func indexHostDigest(driveID, host, hardware, platform string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("carryon-index-calibration-v1\x00"+driveID+"\x00"+host+"\x00"+hardware+"\x00"+platform)))
}
func currentIndexHostKey(driveID string) string {
	host, _ := os.Hostname()
	interfaces, _ := net.Interfaces()
	sort.Slice(interfaces, func(i, j int) bool { return interfaces[i].Name < interfaces[j].Name })
	hardware := ""
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback == 0 && len(iface.HardwareAddr) >= 6 {
			hardware = iface.HardwareAddr.String()
			break
		}
	}
	return indexHostDigest(driveID, host, hardware, runtime.GOOS+"/"+runtime.GOARCH)
}
func (c *aiIndexControl) initIndexCalibration(l *Library) {
	if c.calibrationHost == "" {
		c.calibrationHost = currentIndexHostKey(l.state.ID)
	}
	if c.calibration == nil {
		c.calibration = map[string]aiIndexHostCalibration{}
	}
}
func validIndexRate(x float64) bool { return x > 0 && x <= 1e7 && !math.IsNaN(x) && !math.IsInf(x, 0) }
func (c *aiIndexControl) loadIndexCalibration(saved map[string]aiIndexHostCalibration) {
	if len(saved) > 32 {
		return
	}
	for host, entry := range saved {
		if len(host) != 64 || len(entry.Formats) > 16 {
			continue
		}
		valid := map[string]aiIndexLearnedRate{}
		for format, rate := range entry.Formats {
			if (rate.Rate == 0 || validIndexRate(rate.Rate)) && (rate.ArticleRate == 0 || validIndexRate(rate.ArticleRate)) && rate.Samples >= 0 && len(rate.Evidence) <= 2048 {
				for id, e := range rate.Evidence {
					if len(id) > 512 || !validIndexRate(e.Seconds) || e.Chunks < 0 || e.Articles < 0 || math.IsNaN(e.Chunks) || math.IsNaN(e.Articles) || math.IsInf(e.Chunks, 0) || math.IsInf(e.Articles, 0) {
						delete(rate.Evidence, id)
					}
				}
				valid[format] = rate
			}
		}
		backend := entry.Backend
		if backend != "llama-cpu" && backend != "e5-small" {
			backend = "ollama"
		}
		legacy := entry.LegacyBackend
		if legacy != "ollama" && legacy != "llama-cpu" {
			legacy = ""
		}
		c.calibration[host] = aiIndexHostCalibration{Formats: valid, Backend: backend, LegacyBackend: legacy}
	}
}
func normalizedIndexFormat(format string) string {
	format = strings.ToUpper(format)
	if format == "" {
		return "ZIM"
	}
	return format
}

// Caller holds the index-control lock. Identify the actual backend explicitly.
func (c *aiIndexControl) setIndexCalibrationBackend(backend string, now time.Time) {
	if backend != "ollama" && backend != "llama-cpu" && backend != "e5-small" {
		return
	}
	entry := c.calibration[c.calibrationHost]
	previous := entry.Backend
	if previous == "" {
		previous = "ollama"
	}
	if previous == backend {
		return
	}
	if a := c.activeTiming; a != nil {
		c.stopIndexTiming(now)
		r := c.activeRecords()[a.ID]
		c.activeTiming = &aiIndexActiveTiming{ID: a.ID, Format: a.Format, LastAt: now, LastLearn: now, StartElapsed: r.ElapsedSeconds, StartRead: r.Indexed, StartChunks: r.Chunks}
	}
	if c.calibration == nil {
		c.calibration = map[string]aiIndexHostCalibration{}
	}
	if backend != "e5-small" {
		entry.LegacyBackend = backend
	} else if previous != "e5-small" {
		entry.LegacyBackend = previous
	}
	entry.Backend = backend
	c.calibration[c.calibrationHost] = entry
	c.forecast = indexForecast{}
}
func (c *aiIndexControl) indexCalibrationFormat(format string) string {
	return indexCalibrationFormatForBackend(format, c.calibration[c.calibrationHost].Backend)
}
func indexCalibrationFormatForBackend(format, backend string) string {
	key := normalizedIndexFormat(format)
	if backend == "llama-cpu" {
		key += "@llama-cpu-v1"
	}
	if backend == "e5-small" {
		key += "@e5-small-v1"
	}
	return key
}
func (c *aiIndexControl) indexCalibrationBackendForModel(model string) string {
	entry := c.calibration[c.calibrationHost]
	if model == aiE5IndexModel {
		return "e5-small"
	}
	if model == aiIndexModel && entry.Backend == "e5-small" {
		if entry.LegacyBackend == "llama-cpu" {
			return "llama-cpu"
		}
		return "ollama"
	}
	return entry.Backend
}
func (c *aiIndexControl) learnedIndexRateForModel(format, model string) aiIndexLearnedRate {
	key := indexCalibrationFormatForBackend(format, c.indexCalibrationBackendForModel(model))
	return c.calibration[c.calibrationHost].Formats[key]
}
func (c *aiIndexControl) learnedIndexRate(format string) aiIndexLearnedRate {
	return c.calibration[c.calibrationHost].Formats[c.indexCalibrationFormat(format)]
}
func (c *aiIndexControl) learnIndexRate(format string, chunks, articles, seconds, interval float64) {
	if seconds <= 0 || seconds > 86400 || interval <= 0 {
		return
	}
	c.learnIndexRateForSource(format, "", chunks, articles, seconds, interval)
}
func (c *aiIndexControl) learnIndexRateForSource(format, sourceID string, chunks, articles, seconds, interval float64) {
	if seconds <= 0 || seconds > 86400 || interval <= 0 {
		return
	}
	format = c.indexCalibrationFormat(format)
	entry := c.calibration[c.calibrationHost]
	if entry.Formats == nil {
		entry.Formats = map[string]aiIndexLearnedRate{}
	}
	rate := entry.Formats[format]
	if sourceID != "" {
		if rate.Evidence == nil {
			rate.Evidence = map[string]aiIndexRateEvidence{}
		}
		if _, ok := rate.Evidence[sourceID]; ok || len(rate.Evidence) < 2048 {
			e := rate.Evidence[sourceID]
			e.Seconds += seconds
			e.Chunks += math.Max(0, chunks)
			e.Articles += math.Max(0, articles)
			rate.Evidence[sourceID] = e
		}
	}
	// Average disjoint intervals, weighted by duration. During warm-up
	// this is the measured average; older history is capped at 20 seconds.
	prior := math.Min(20, math.Max(0, rate.Seconds))
	alpha := seconds / (seconds + prior)
	rate.Seconds = math.Min(20, prior+seconds)
	smooth := func(old, current float64) float64 {
		if current < 0 || math.IsNaN(current) || math.IsInf(current, 0) {
			return old
		}
		if old <= 0 {
			return current
		}
		return old*(1-alpha) + current*alpha
	}
	if chunks >= 0 {
		rate.Rate = smooth(rate.Rate, chunks/seconds)
	}
	if articles >= 0 {
		rate.ArticleRate = smooth(rate.ArticleRate, articles/seconds)
	}
	rate.Samples++
	entry.Formats[format] = rate
	if c.calibration == nil {
		c.calibration = map[string]aiIndexHostCalibration{}
	}
	if _, exists := c.calibration[c.calibrationHost]; !exists && len(c.calibration) >= 32 {
		for key := range c.calibration {
			if key != c.calibrationHost {
				delete(c.calibration, key)
				break
			}
		}
	}
	c.calibration[c.calibrationHost] = entry
}
func (c *aiIndexControl) observeIndexProgress(source aiIndexSource, r aiIndexRecord, msg aiIndexWorkerMessage, now time.Time) aiIndexRecord {
	if c.paused {
		return r
	}
	if r.RateHost != c.calibrationHost {
		r.ArticleRate = 0
		r.RateHost = c.calibrationHost
	}
	a := c.activeTiming
	if a != nil && a.ID != source.ID {
		c.stopIndexTiming(now)
		a = nil
	}
	if a == nil {
		// The worker first reports its persisted checkpoint. A partial checkpoint
		// without recorded timing has an unknown historical elapsed time forever.
		if r.ElapsedSeconds == 0 && !r.ElapsedKnown && r.Indexed == 0 && r.Chunks == 0 && r.Cursor == 0 && msg.Read == 0 && msg.Chunks == 0 && msg.Cursor == 0 {
			r.ElapsedKnown = true
		}
		c.activeTiming = &aiIndexActiveTiming{ID: source.ID, Format: source.Format, LastAt: now, LastLearn: now, StartElapsed: r.ElapsedSeconds, StartRead: msg.Read, StartChunks: msg.Chunks}
		a = c.activeTiming
	} else {
		dt := now.Sub(a.LastAt).Seconds()
		if dt >= 0 && dt < 86400 {
			r.ElapsedSeconds += dt
		}
		a.LastAt = now
	}
	if msg.Error == "" && msg.Read >= a.StartRead && msg.Chunks >= a.StartChunks {
		seconds := r.ElapsedSeconds - a.StartElapsed
		interval := now.Sub(a.LastLearn).Seconds()
		// Include the last, shorter batch once there is a stable baseline.
		tail := msg.Complete && seconds > 0 && c.learnedIndexRate(source.Format).Seconds >= 2
		if (seconds >= 2 && interval >= 2) || tail {
			reads, chunks := float64(msg.Read-a.StartRead), float64(msg.Chunks-a.StartChunks)
			c.learnIndexRateForSource(source.Format, source.ID, chunks, reads, seconds, interval)
			if reads > 0 {
				current := reads / seconds
				if r.ArticleRate <= 0 {
					r.ArticleRate = current
				} else {
					alpha := seconds / (seconds + math.Min(20, a.StartElapsed))
					r.ArticleRate = r.ArticleRate*(1-alpha) + current*alpha
				}
			}
			a.LastLearn = now
			a.StartElapsed = r.ElapsedSeconds
			a.StartRead, a.StartChunks = msg.Read, msg.Chunks
		}
	}
	if msg.Complete || msg.Error != "" {
		c.activeTiming = nil
	}
	return r
}
func (c *aiIndexControl) stopIndexTiming(now time.Time) {
	if a := c.activeTiming; a != nil {
		r := c.activeRecords()[a.ID]
		dt := now.Sub(a.LastAt).Seconds()
		if dt >= 0 && dt < 86400 {
			r.ElapsedSeconds += dt
		}
		c.activeRecords()[a.ID] = r
		c.activeTiming = nil
	}
}
func fallbackIndexRates(format string) (chunks, articles float64) {
	switch normalizedIndexFormat(format) {
	case "PDF":
		return 18, 2
	case "TXT":
		return 38, 200
	case "EPUB":
		return 24, 20
	default:
		return 26, 20
	}
}
func initialIndexWork(source aiIndexSource, record aiIndexRecord, estimate aiIndexEstimate) float64 {
	if estimate.EstimatedChunks > 0 && !math.IsInf(estimate.EstimatedChunks, 0) && !math.IsNaN(estimate.EstimatedChunks) {
		return estimate.EstimatedChunks
	}
	total := float64(source.Total)
	if record.Total > 0 {
		total = float64(record.Total)
	}
	if total > 0 {
		return total * 2
	}
	divisor := 3000.0
	if normalizedIndexFormat(source.Format) == "PDF" {
		divisor = 128 * 1024
	}
	if normalizedIndexFormat(source.Format) == "ZIM" {
		divisor = 16384
	}
	return math.Max(1, float64(source.Size)/divisor)
}

// WorkChunks is total chunk-equivalent pipeline weight: vector work plus a
// scan-time floor expressed at the effective chunk rate. It is not a vector
// count and never treats topic-only seed content as completed full-source work.
func (c *aiIndexControl) applyIndexEstimate(row *AIIndexSourceStatus, source aiIndexSource, r aiIndexRecord, estimate aiIndexEstimate, now time.Time) {
	if r.Fingerprint != source.Fingerprint {
		r = aiIndexRecord{}
	}
	elapsed := r.ElapsedSeconds
	if a := c.activeTiming; a != nil && a.ID == source.ID {
		elapsed += math.Max(0, now.Sub(a.LastAt).Seconds())
	}
	if r.ElapsedKnown {
		row.ElapsedSeconds = elapsed
	}
	learned := c.learnedIndexRateForModel(source.Format, row.Model)
	if validIndexRate(learned.Rate) {
		row.Rate = learned.Rate
	} else {
		row.Rate = 0
	}
	rates := c.forecastIndexRatesForModel(source.Format, source.ID, row.Model)
	measured := rates.Basis != ""
	row.Calibrated = rates.Calibrated
	chunkRate, articleRate := fallbackIndexRates(source.Format)
	if validIndexRate(learned.Rate) {
		chunkRate = learned.Rate
	}
	if validIndexRate(r.ArticleRate) && r.RateHost == c.calibrationHost {
		articleRate = r.ArticleRate
	} else if validIndexRate(learned.ArticleRate) {
		articleRate = learned.ArticleRate
	}
	if measured {
		chunkRate = rates.Chunks
		articleRate = rates.Articles
	} else if r.RateHost == c.calibrationHost && r.Indexed >= 32 && r.Chunks >= 128 {
		// Old states may have a measured chunk speed but no article-rate evidence.
		// A substantial existing checkpoint supplies this source's real chunk/article
		// density. Use it for a rough ETA without inventing historical elapsed time.
		evidence := learned.Evidence[source.ID]
		live := evidence.valid() && evidence.Seconds >= 5 && evidence.Chunks >= 16
		if learned.legacyChunkRateReady() || live {
			if live {
				chunkRate = evidence.Chunks / evidence.Seconds
			}
			articleRate = chunkRate * float64(r.Indexed) / float64(r.Chunks)
			measured = validIndexRate(chunkRate) && validIndexRate(articleRate)
		}
	}
	totalArticles := float64(source.Total)
	if r.Total > 0 {
		totalArticles = float64(r.Total)
	}
	doneArticles, doneChunks := float64(r.Indexed), float64(r.Chunks)
	work := initialIndexWork(source, r, estimate)
	if totalArticles > 0 && doneArticles > 0 {
		priorDensity := work / totalArticles
		density := doneChunks / doneArticles
		if doneArticles < 128 {
			density = (16*priorDensity + doneChunks) / (16 + doneArticles)
		}
		work = math.Max(doneChunks, density*totalArticles)
	}
	work = math.Max(work, doneChunks)
	scanWork := 0.0
	if totalArticles > 0 && articleRate > 0 {
		scanWork = totalArticles / articleRate * chunkRate
	}
	row.WorkChunks = math.Max(work, scanWork)
	if row.Scope == "topic" {
		row.ElapsedSeconds = 0
		doneArticles = 0
		doneChunks = 0
	}
	if row.State == "complete" {
		row.WorkChunks = math.Max(doneChunks, row.WorkChunks)
		row.EstimateSeconds = 0
		row.EstimateLowSeconds = 0
		row.EstimateHighSeconds = 0
		return
	}
	if !measured {
		row.EstimateSeconds = 0
		row.EstimateLowSeconds = 0
		row.EstimateHighSeconds = 0
		return
	}
	remainingChunks := math.Max(0, work-doneChunks)
	remainingArticles := math.Max(0, totalArticles-doneArticles)
	remaining := math.Max(remainingChunks/chunkRate, remainingArticles/articleRate)
	// A paused final checkpoint may have Indexed==Total before Complete arrives.
	// It is still unfinished and must never display a false zero-second ETA.
	remaining = math.Max(1, remaining)
	row.WorkChunks = math.Max(row.WorkChunks, doneChunks+chunkRate)
	row.EstimateSeconds = remaining
	if row.Calibrated {
		row.EstimateLowSeconds = math.Max(1, remaining*.6)
		row.EstimateHighSeconds = math.Max(1, remaining*1.7)
	} else {
		row.EstimateLowSeconds = math.Max(1, remaining*.25)
		row.EstimateHighSeconds = math.Max(1, remaining*4)
	}
}
