package transfer

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"
)

// Queue entries are provider-defined. Snapshots are never mutated in place.
type Queue[T, F any] struct {
	Pending  []T
	Failures []F
}

func (q Queue[T, F]) Encode() ([]byte, error) {
	if len(q.Failures) == 0 {
		return json.Marshal(q.Pending)
	}
	return json.Marshal(q)
}
func (q *Queue[T, F]) Decode(data []byte) error {
	if err := json.Unmarshal(data, &q.Pending); err == nil {
		return nil
	}
	return json.Unmarshal(data, q)
}
func Move[T any](items []T, index, delta int) ([]T, error) {
	dst := index + delta
	if index < 1 || index >= len(items) || dst < 1 || dst >= len(items) {
		return nil, errors.New("Ongeldige positie in de wachtrij.")
	}
	next := slices.Clone(items)
	next[index], next[dst] = next[dst], next[index]
	return next, nil
}

// Meter samples only transferred bytes, excluding an earlier partial file.
type Meter struct {
	at     time.Time
	offset int64
	speed  float64
}

func (m *Meter) Sample(now time.Time, n, total int64) (int64, int64) {
	if m.at.IsZero() || n < m.offset {
		*m = Meter{at: now, offset: n}
	}
	if elapsed := now.Sub(m.at).Seconds(); elapsed >= 0.5 {
		speed := float64(n-m.offset) / elapsed
		if m.speed == 0 {
			m.speed = speed
		} else {
			m.speed = 0.65*m.speed + 0.35*speed
		}
		m.offset = n
		m.at = now
	}
	if m.speed < 1 || n >= total {
		return 0, 0
	}
	return int64(m.speed), int64(math.Ceil(float64(total-n) / m.speed))
}
