package library

import "time"

// Keep measuring throughput while a run is active, but publish forecasts
// independently of the progress polling interval.
type indexForecast struct {
	start, last time.Time
	steady      bool
	rows        map[string]indexForecastRow
}
type indexForecastRow struct {
	fingerprint, profile         string
	at                           time.Time
	remaining, low, high, weight float64
	calibrated                   bool
}

func (f *indexForecast) tick(now time.Time, running bool) {
	if !running {
		*f = indexForecast{}
		return
	}
	if f.start.IsZero() {
		f.start = now
	}
	warm := now.Sub(f.start) < time.Minute
	if f.last.IsZero() || (warm && now.Sub(f.last) >= 10*time.Second) || (!warm && !f.steady) || now.Sub(f.last) >= 10*time.Minute {
		f.last = now
		f.steady = !warm
		f.rows = make(map[string]indexForecastRow)
	}
}
func (c *aiIndexControl) displayEstimate(row *AIIndexSourceStatus, s aiIndexSource, r aiIndexRecord, e aiIndexEstimate, now time.Time, running bool) {
	f := &c.forecast
	cached, ok := f.rows[s.ID]
	rates := c.forecastIndexRates(s.Format, s.ID)
	reliable, measured := rates.Calibrated, rates.Basis != ""
	profile := c.calibrationHost + "\x00" + c.indexCalibrationFormat(s.Format) + "\x00" + rates.Basis
	if !running || row.State == "complete" || !ok || cached.fingerprint != s.Fingerprint || cached.profile != profile || !measured || cached.remaining <= 0 || cached.calibrated != reliable {
		c.applyIndexEstimate(row, s, r, e, now)
		if running && row.State != "complete" {
			f.rows[s.ID] = indexForecastRow{fingerprint: s.Fingerprint, profile: profile, at: now, remaining: row.EstimateSeconds, low: row.EstimateLowSeconds, high: row.EstimateHighSeconds, weight: row.WorkChunks, calibrated: row.Calibrated}
		}
		return
	}
	if c.sourceID != s.ID {
		cached.at = now
		f.rows[s.ID] = cached
	}
	elapsed := now.Sub(cached.at).Seconds()
	row.EstimateSeconds = max(1, cached.remaining-elapsed)
	row.EstimateLowSeconds = max(1, cached.low-elapsed)
	row.EstimateHighSeconds = max(1, cached.high-elapsed)
	row.WorkChunks = cached.weight
	speed := c.learnedIndexRate(s.Format)
	row.Rate = speed.Rate
	row.Calibrated = cached.calibrated
}
