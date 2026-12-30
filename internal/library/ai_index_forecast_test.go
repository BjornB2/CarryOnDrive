package library

import (
	"testing"
	"time"
)

func TestAIIndexForecastCadence(t *testing.T) {
	c := aiIndexControl{sourceID: "a", calibrationHost: "host", calibration: map[string]aiIndexHostCalibration{"host": {Formats: map[string]aiIndexLearnedRate{"ZIM": {Rate: 26, ArticleRate: 20, Evidence: map[string]aiIndexRateEvidence{"x": {Seconds: 120, Chunks: 3120, Articles: 2400}, "y": {Seconds: 120, Chunks: 3120, Articles: 2400}, "z": {Seconds: 120, Chunks: 3120, Articles: 2400}}}}}}}
	t0 := time.Unix(100, 0)
	read := func(sec int, id string, work float64) float64 {
		now := t0.Add(time.Duration(sec) * time.Second)
		c.forecast.tick(now, true)
		row := AIIndexSourceStatus{}
		c.displayEstimate(&row, aiIndexSource{ID: id, Format: "ZIM"}, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: work * 26}, now, true)
		return row.EstimateSeconds
	}
	for _, x := range []struct {
		sec        int
		id         string
		work, want float64
	}{
		{0, "a", 900, 900}, {2, "a", 500, 898}, {10, "a", 800, 800}, {60, "a", 1000, 1000}, {60, "b", 700, 700}, {100, "a", 500, 960}, {100, "b", 400, 700}, {659, "a", 50, 401}, {660, "a", 200, 200}, {661, "a", 400, 199},
	} {
		if n := read(x.sec, x.id, x.work); n != x.want {
			t.Fatalf("%+v: %v", x, n)
		}
	}
	c.forecast.tick(t0.Add(700*time.Second), false)
	if read(1000, "a", 50) != 50 {
		t.Fatal("resume")
	}
}

func TestAIIndexForecastUnknownRemainsUnknown(t *testing.T) {
	c := calibrationTestControl("host")
	c.sourceID = "a"
	t0 := time.Unix(1000, 0)
	for _, sec := range []int{0, 2, 20, 61, 100} {
		now := t0.Add(time.Duration(sec) * time.Second)
		c.forecast.tick(now, true)
		row := AIIndexSourceStatus{}
		c.displayEstimate(&row, aiIndexSource{ID: "a", Format: "ZIM"}, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: 1000}, now, true)
		if row.EstimateSeconds != 0 || row.Calibrated {
			t.Fatal("cached unknown became fake countdown", sec, row)
		}
	}
}

func TestAIIndexProvisionalForecastCadenceAndConfidenceTransition(t *testing.T) {
	c := calibrationTestControl("host")
	c.sourceID = "active"
	c.learnIndexRateForSource("ZIM", "first", 3120, 2400, 120, 120)
	t0 := time.Unix(1000, 0)
	read := func(sec int, work float64) AIIndexSourceStatus {
		now := t0.Add(time.Duration(sec) * time.Second)
		c.forecast.tick(now, true)
		row := AIIndexSourceStatus{}
		c.displayEstimate(&row, aiIndexSource{ID: "active", Format: "ZIM", Fingerprint: "edition"}, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: work * 26}, now, true)
		return row
	}
	if row := read(0, 900); row.Calibrated || row.EstimateSeconds != 900 {
		t.Fatal("expected provisional forecast", row)
	}
	if row := read(2, 300); row.Calibrated || row.EstimateSeconds != 898 {
		t.Fatal("provisional forecast changed with polling work instead of cadence", row)
	}
	if row := read(10, 800); row.Calibrated || row.EstimateSeconds != 800 {
		t.Fatal("provisional forecast did not refresh on cadence", row)
	}
	for _, id := range []string{"second", "third"} {
		c.learnIndexRateForSource("ZIM", id, 3120, 2400, 120, 120)
	}
	if row := read(11, 700); !row.Calibrated || row.EstimateSeconds != 700 {
		t.Fatal("new confident evidence did not replace provisional forecast", row)
	}
	// Host changes must not reuse a positive forecast even if the new host
	// happens to have the same confidence flag and source fingerprint.
	c.calibrationHost = "other"
	for _, id := range []string{"first", "second", "third"} {
		c.learnIndexRateForSource("ZIM", id, 1560, 1200, 120, 120)
	}
	if row := read(12, 700); !row.Calibrated || row.EstimateSeconds != 1400 {
		t.Fatal("another host reused the cached forecast", row)
	}
}

func TestAIIndexCrossFormatForecastRefreshesWhenFormatMeasured(t *testing.T) {
	c := calibrationTestControl("host")
	c.sourceID = "active"
	c.learnIndexRateForSource("ZIM", "first", 3120, 120000, 120, 120)
	t0 := time.Unix(1000, 0)
	read := func(sec int) AIIndexSourceStatus {
		now := t0.Add(time.Duration(sec) * time.Second)
		c.forecast.tick(now, true)
		row := AIIndexSourceStatus{}
		c.displayEstimate(&row, aiIndexSource{ID: "active", Format: "PDF", Total: 5200, Fingerprint: "edition"}, aiIndexRecord{}, aiIndexEstimate{}, now, true)
		return row
	}
	if row := read(0); row.Calibrated || row.EstimateSeconds != 1800 {
		t.Fatal("expected shared-host provisional estimate", row)
	}
	if row := read(1); row.Calibrated || row.EstimateSeconds != 1799 {
		t.Fatal("shared-host forecast ignored normal cadence", row)
	}
	c.learnIndexRateForSource("PDF", "other", 1200, 1200, 120, 120)
	if row := read(2); row.Calibrated || row.EstimateSeconds != 1040 {
		t.Fatal("same-format measurement did not replace host prior immediately", row)
	}
	c.learnIndexRateForSource("PDF", "active", 1200, 1200, 120, 120)
	if row := read(3); !row.Calibrated || row.EstimateSeconds != 1040 {
		t.Fatal("own-source measurement did not establish calibrated forecast", row)
	}
}

func TestAIIndexProvisionalForecastRefreshesAfterWarmupWithoutCountdownForWaitingSources(t *testing.T) {
	c := calibrationTestControl("host")
	c.sourceID = "different-active-source"
	c.learnIndexRateForSource("ZIM", "sample", 160, 80, 10, 10)
	t0 := time.Unix(1000, 0)
	read := func(sec int) AIIndexSourceStatus {
		now := t0.Add(time.Duration(sec) * time.Second)
		c.forecast.tick(now, true)
		row := AIIndexSourceStatus{State: "pending"}
		c.displayEstimate(&row, aiIndexSource{ID: "waiting", Format: "ZIM", Fingerprint: "edition"}, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: 1600}, now, true)
		return row
	}
	if row := read(0); row.EstimateSeconds != 100 || row.Calibrated {
		t.Fatal(row)
	}
	if row := read(61); row.EstimateSeconds != 100 {
		t.Fatal(row)
	}
	c.learnIndexRateForSource("ZIM", "sample", 320, 160, 10, 10)
	if row := read(65); row.EstimateSeconds != 100 {
		t.Fatal("waiting source falsely counted down or rough cadence lost", row)
	}
	if row := read(71); row.EstimateSeconds < 66 || row.EstimateSeconds > 67 {
		t.Fatal("provisional forecast waited ten minutes instead of ten seconds", row)
	}
}

func TestAIIndexForecastCacheInvalidatesAcrossEmbeddingModels(t *testing.T) {
	c := calibrationTestControl("host")
	now := time.Unix(1000, 0)
	c.learnIndexRateForSource("ZIM", "sample", 160, 80, 10, 10)
	c.setIndexCalibrationBackend("e5-small", now)
	c.learnIndexRateForSource("ZIM", "sample", 320, 160, 10, 10)
	c.forecast.tick(now, true)
	source := aiIndexSource{ID: "source", Format: "ZIM", Fingerprint: "edition"}
	for _, item := range []struct {
		model string
		want  float64
	}{{aiE5IndexModel, 50}, {aiIndexModel, 100}, {aiE5IndexModel, 50}} {
		row := AIIndexSourceStatus{Model: item.model, State: "pending"}
		c.displayEstimate(&row, source, aiIndexRecord{}, aiIndexEstimate{EstimatedChunks: 1600}, now, true)
		if row.EstimateSeconds != item.want {
			t.Fatal("model reused other model's cached speed", item, row)
		}
	}
}
