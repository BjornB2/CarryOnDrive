package library

import (
	"io/fs"
	"math"
	"time"
)

// SupplyReport is a snapshot of the saved planner. Stock includes expired
// quantities, but Missing only credits usable stock.
type SupplyReport struct {
	Country                      string
	Revision                     string
	Adults, Children, Pets, Days int
	Items                        []SupplyLine
}

type SupplyLine struct {
	SupplyItem
	Target, Missing   float64
	Expired, Expiring bool
}

// SupplyReportFor mirrors web/supply.tsx and web/tracker.ts using local
// calendar days. Never persist computed recommendations as base goals.
func SupplyReportFor(p SupplyPlan, now time.Time) SupplyReport {
	r := SupplyReport{Country: p.Country, Revision: p.Revision, Adults: p.Adults, Children: p.Children, Pets: p.Pets, Days: p.Days, Items: make([]SupplyLine, 0, len(p.Items))}
	today, soon := now.Format(time.DateOnly), now.AddDate(0, 0, 30).Format(time.DateOnly)
	people := p.Adults + p.Children
	for _, i := range p.Items {
		target := float64(i.Goal)
		switch i.ID {
		case "water":
			switch p.Country {
			case "NO":
				target = math.Ceil(float64(20*people*p.Days) / 7)
			case "DE":
				target = float64(2 * people * p.Days)
			default:
				target = float64(3 * people * p.Days)
			}
		case "food":
			target *= float64(people * p.Days)
		case "warm", "brush":
			target *= float64(people)
		case "pet":
			if p.Pets == 0 {
				continue
			}
			target *= float64(p.Pets * p.Days)
		}
		expired := i.Date != "" && i.Date < today
		usable := i.Stock
		if expired {
			usable = 0
		}
		r.Items = append(r.Items, SupplyLine{SupplyItem: i, Target: target, Missing: math.Max(0, math.Round((target-usable)*100)/100), Expired: expired, Expiring: i.Date >= today && i.Date <= soon})
	}
	return r
}

// UpdateSupplyStock changes only one existing quantity. Caller holds the
// same session lock as Supply and confirms the absolute value and revision.
func (l *Library) UpdateSupplyStock(revision, id string, stock float64) (SupplyPlan, error) {
	if revision == "" || id == "" || math.IsNaN(stock) || stock < 0 || stock > 999999 || math.Abs(stock*100-math.Round(stock*100)) >= 1e-7 {
		return SupplyPlan{}, fs.ErrInvalid
	}
	p, err := l.Supply("load", SupplyPlan{})
	if err != nil {
		return SupplyPlan{}, err
	}
	if p.Revision != revision {
		return SupplyPlan{}, fs.ErrExist
	}
	for j, i := range p.Items {
		if i.ID != id || (id == "pet" && p.Pets == 0) {
			continue
		}
		p.Items[j].Stock = math.Round(stock*100) / 100
		return l.Supply("save", p)
	}
	return SupplyPlan{}, fs.ErrNotExist
}
