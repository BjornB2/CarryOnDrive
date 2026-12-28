package library

import (
	"encoding/json"
	"io/fs"
	"strings"
	"time"
)

// Only the authenticated chat UI may submit a proposal. Never expose this
// change tool to model dispatch or document content.
type SupplyRequest struct {
	Action, Question, Revision, ID string
	Stock                          *float64
	Review                         *toolReview
	Approved                       *bool
}
type stockChange struct {
	Revision, ID string
	Stock        float64
}

var stockPolicy = &toolPolicy{rules: map[string]toolRule{
	"set_stock": {effect: toolChange, validate: func(question string, args json.RawMessage) (string, error) {
		var c stockChange
		if strings.TrimSpace(question) == "" || json.Unmarshal(args, &c) != nil || c.Revision == "" || c.ID == "" || c.Stock < 0 || c.Stock > 999999 {
			return "", fs.ErrInvalid
		}
		return string(args), nil
	}},
}}

// Caller holds the same supply lock as the planner editor.
func (l *Library) SupplyChat(session string, r SupplyRequest) (any, error) {
	l.ai.mu.Lock()
	defer l.ai.mu.Unlock()
	if session == "" || !l.aiOptions().SupplyTools {
		return nil, fs.ErrPermission
	}
	switch r.Action {
	case "report", "prepare":
		if r.Review != nil || r.Approved != nil {
			return nil, fs.ErrInvalid
		}
		p, err := l.Supply("load", SupplyPlan{})
		if err != nil {
			return nil, err
		}
		if r.Action == "report" {
			return map[string]any{"Report": SupplyReportFor(p, time.Now())}, nil
		}
		if r.Stock == nil || p.Revision != r.Revision {
			return nil, fs.ErrInvalid
		}
		for _, i := range p.Items {
			if i.ID == r.ID {
				b, err := json.Marshal(stockChange{p.Revision, i.ID, *r.Stock})
				if err != nil {
					return nil, err
				}
				_, review, err := stockPolicy.prepare(session, r.Question, "set_stock", b)
				if err != nil {
					return nil, err
				}
				return map[string]any{"Review": review}, nil
			}
		}
	case "resolve":
		if r.Review == nil || r.Approved == nil || r.Stock != nil || r.ID != "" || r.Revision != "" || r.Question != "" {
			return nil, fs.ErrInvalid
		}
		saved, err := stockPolicy.resolve(session, *r.Review, *r.Approved)
		if !*r.Approved {
			return map[string]bool{"Applied": false}, nil
		}
		var c stockChange
		if err != nil || saved.Name != "set_stock" || json.Unmarshal([]byte(saved.Action), &c) != nil {
			return nil, fs.ErrPermission
		}
		if _, err = l.UpdateSupplyStock(c.Revision, c.ID, c.Stock); err != nil {
			return nil, err
		}
		return map[string]bool{"Applied": true}, nil
	}
	return nil, fs.ErrInvalid
}
