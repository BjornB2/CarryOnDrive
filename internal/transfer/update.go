package transfer

import "time"

// Policy is scoped to one module. A zero interval disables network checks.
type Policy struct {
	Keep               string
	Days               int
	Automatic          bool
	Modes              [4]string
	ReserveGB, LimitGB int64
	Metered            bool
}

func (p Policy) Valid() bool {
	switch p.Keep {
	case "", "0", "1", "2":
	default:
		return false
	}
	if p.ReserveGB < 0 || p.LimitGB < 0 || p.ReserveGB > 1000000 || p.LimitGB > 1000000 {
		return false
	}
	for _, m := range p.Modes {
		switch m {
		case "", "manual", "notify", "auto":
		default:
			return false
		}
	}
	switch p.Days {
	case 0:
		return !p.Automatic
	case 1, 7, 30, 90:
		return true
	}
	return false
}
func (p Policy) Due(last, now time.Time) bool {
	return p.Valid() && p.Days > 0 && (last.IsZero() || !now.Before(last.Add(time.Duration(p.Days)*24*time.Hour)))
}

type Space struct{ Remaining, Work, Shortage int64 }

func Plan(size, received, free, work int64) Space {
	left := max(0, size-received)
	return Space{left, work, max(0, left-(free-work))}
}

// Newer matches the newest installed member of each series with its successor.
// Source adapters choose a stable key and compare their own version format.
func Newer[T any](installed, catalog []T, key func(T) string, newer func(T, T) bool) [][2]T {
	current := map[string]T{}
	latest := map[string]T{}
	for _, v := range installed {
		k := key(v)
		if k == "" {
			continue
		}
		if old, ok := current[k]; !ok || newer(v, old) {
			current[k] = v
		}
	}
	for _, v := range catalog {
		k := key(v)
		if old, ok := current[k]; ok && newer(v, old) {
			if next, exists := latest[k]; !exists || newer(v, next) {
				latest[k] = v
			}
		}
	}
	var result [][2]T
	for k, next := range latest {
		result = append(result, [2]T{current[k], next})
	}
	return result
}
