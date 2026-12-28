package library

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"strings"
)

const journeyFile = "Personal/map-routes.json"
const JourneyLimit = 6 << 20

type Journey struct {
	Name   string
	Kind   string
	Points [][]float64
}
type Journeys struct {
	Revision string
	Items    []Journey
}

func (j Journeys) valid() bool {
	if len(j.Items) > 2000 {
		return false
	}
	total := 0
	for _, item := range j.Items {
		n := len(item.Points)
		total += n
		if total > 100000 || strings.TrimSpace(item.Name) == "" || len(item.Name) > 512 {
			return false
		}
		switch item.Kind {
		case "point":
			if n != 1 {
				return false
			}
		case "track", "route":
			if n < 2 {
				return false
			}
		default:
			return false
		}
		for _, pt := range item.Points {
			if len(pt) != 2 || math.IsNaN(pt[0]) || math.IsNaN(pt[1]) || math.Abs(pt[0]) > 180 || math.Abs(pt[1]) > 90 {
				return false
			}
		}
	}
	return true
}

// Serialized by the local server. A stale browser cannot replace another tab's edits.
func (l *Library) Journeys(next *Journeys) (Journeys, error) {
	var j Journeys
	err := l.safe(journeyFile, false)
	if err == nil {
		_, err = l.root.Lstat(journeyFile)
	}
	if err == nil {
		f, e := l.root.Open(journeyFile)
		if e != nil {
			return j, e
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() > JourneyLimit {
			return j, fs.ErrInvalid
		}
		data, e := io.ReadAll(io.LimitReader(f, JourneyLimit+1))
		if e != nil || len(data) > JourneyLimit || json.Unmarshal(data, &j) != nil || j.Revision == "" || !j.valid() {
			return Journeys{}, fs.ErrInvalid
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return j, err
	}
	if next == nil {
		return j, nil
	}
	if j.Revision != next.Revision || !next.valid() {
		return j, fs.ErrInvalid
	}
	next.Revision = rand.Text()
	data, e := json.Marshal(next)
	if e != nil || len(data) > JourneyLimit {
		return j, fs.ErrInvalid
	}
	return *next, l.save(journeyFile, data)
}
