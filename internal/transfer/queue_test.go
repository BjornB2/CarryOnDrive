package transfer

import (
	"testing"
	"time"
)

func TestMeterResume(t *testing.T) {
	var meter Meter
	now := time.Now()
	meter.Sample(now, 800000000, 1000000000)
	speed, eta := meter.Sample(now.Add(time.Second), 810000000, 1000000000)
	if speed != 10000000 || eta != 19 {
		t.Fatal(speed, eta)
	}
}
