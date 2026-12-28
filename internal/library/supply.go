package library

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"strings"
	"time"
)

// Personal data is never a catalogue item, search result or guest resource.
const supplyFile = "Personal/emergency-supplies.json"

type SupplyItem struct {
	ID    string
	Name  string
	Goal  int
	Stock float64
	Date  string
}
type SupplyPlan struct {
	Country                      string `json:",omitempty"`
	Revision                     string
	Adults, Children, Pets, Days int
	Items                        []SupplyItem
}

func (p SupplyPlan) valid() bool {
	switch p.Country {
	case "", "NL", "BE", "DE", "NO":
	default:
		return false
	}
	if p.Adults < 0 || p.Children < 0 || p.Pets < 0 || p.Adults > 99 || p.Children > 99 || p.Pets > 99 || p.Adults+p.Children < 1 || p.Days < 1 || p.Days > 365 || len(p.Items) == 0 || len(p.Items) > 90 {
		return false
	}
	seen := map[string]bool{}
	for _, i := range p.Items {
		if seen[i.ID] || len(i.ID) > 40 || i.ID == "" || len(i.Name) > 240 || strings.ContainsAny(i.Name, "\r\n") || i.Goal < 0 || i.Goal > 999999 || i.Stock < 0 || i.Stock > 999999 {
			return false
		}
		seen[i.ID] = true
		if i.Date != "" {
			if _, e := time.Parse("2006-01-02", i.Date); e != nil {
				return false
			}
		}
	}
	return true
}

// Supply is serialized by the session handler. Never overwrite an unseen revision.
func (l *Library) Supply(action string, next SupplyPlan) (SupplyPlan, error) {
	var current SupplyPlan
	if e := l.writer(); e != nil {
		return current, e
	}
	e := l.safe(supplyFile, false)
	if e == nil {
		var b []byte
		b, e = l.read(supplyFile)
		if e == nil && (json.Unmarshal(b, &current) != nil || current.Revision == "" || !current.valid()) {
			return SupplyPlan{}, fs.ErrInvalid
		}
	}
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return SupplyPlan{}, e
	}
	if action == "load" {
		return current, nil
	}
	if current.Revision != next.Revision {
		return SupplyPlan{}, fs.ErrExist
	}
	if action == "delete" && current.Revision != "" {
		return SupplyPlan{}, l.root.Remove(supplyFile)
	}
	if action != "save" || !next.valid() {
		return SupplyPlan{}, fs.ErrInvalid
	}
	// Keep older plans editable, but require whole units on new writes.
	for _, i := range next.Items {
		if i.ID != "water" && i.ID != "food" && i.ID != "pet" && math.Trunc(i.Stock) != i.Stock {
			return SupplyPlan{}, fs.ErrInvalid
		}
	}
	next.Revision = rand.Text()
	data, e := json.Marshal(next)
	if e != nil || len(data) > 65536 {
		return SupplyPlan{}, fs.ErrInvalid
	}
	return next, l.save(supplyFile, data)
}
