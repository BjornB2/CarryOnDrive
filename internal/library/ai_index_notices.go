package library

import (
	"encoding/json"
	"io/fs"
)

type AIIndexNoticeDismissRequest struct {
	Dismissed bool
	Notice    string
}

// Persist only explicit dismissals; failure leaves the visible state unchanged.
func (w *Kiwix) DismissAIIndexNotice(q AIIndexNoticeDismissRequest) error {
	if !q.Dismissed || (q.Notice != "" && q.Notice != "upgrade" && q.Notice != "explanation") {
		return fs.ErrInvalid
	}
	if e := w.l.writer(); e != nil {
		return e
	}
	c := &w.l.indexControl
	c.Lock()
	defer c.Unlock()
	c.load(w.l)
	if c.stateErr != nil {
		return c.stateErr
	}
	if c.closed {
		return fs.ErrClosed
	}
	next := c.diskState()
	if q.Notice == "explanation" {
		next.ExplanationDismissed = true
	} else {
		next.E5NoticeDismissed = true
	}
	raw, e := json.Marshal(next)
	if e != nil {
		return e
	}
	if len(raw) > 2<<20 {
		return fs.ErrInvalid
	}
	if e = w.l.save(aiIndexStatePath, raw); e != nil {
		return e
	}
	c.upgradeNoticeDismissed = next.E5NoticeDismissed
	c.explanationDismissed = next.ExplanationDismissed
	return nil
}
