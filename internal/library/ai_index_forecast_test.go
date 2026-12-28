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
