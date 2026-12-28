package library

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrAICancelTimeout = errors.New("AI wordt nog gestopt")

// CancelAI stops only the foreground work observed by this request, not a
// background index or a later question. Worker owners release their own slots.
func (w *Kiwix) CancelAI(ctx context.Context) error { return w.cancelAI(ctx, 5*time.Second) }
func cancelAILock(ctx context.Context, mu *sync.Mutex) error {
	for !mu.TryLock() {
		timer := time.NewTimer(5 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}
func (w *Kiwix) cancelAI(ctx context.Context, limit time.Duration) error {
	bounded, end := context.WithTimeout(ctx, limit)
	defer end()
	c := &w.l.ai
	if e := cancelAILock(bounded, &c.mu); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrAICancelTimeout
	}
	stop, done := c.stop, c.done
	c.mu.Unlock()
	index := &w.l.indexControl
	// Never hold the AI and index locks together: index reservation uses both.
	if e := cancelAILock(bounded, &index.Mutex); e != nil {
		if stop != nil {
			stop()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrAICancelTimeout
	}
	var stopQuery context.CancelFunc
	var queryDone chan struct{}
	if index.running && index.operation == "query" {
		stopQuery, queryDone = index.cancel, index.done
	}
	index.Unlock()
	if stop == nil && stopQuery == nil {
		return nil
	}
	w.l.LogDiagnostic("ai.cancel_requested", "")
	if stop != nil {
		stop()
	}
	if stopQuery != nil {
		stopQuery()
	}
	waits := []chan struct{}{}
	if stop != nil {
		waits = append(waits, done)
	}
	if stopQuery != nil {
		waits = append(waits, queryDone)
	}
	for _, finished := range waits {
		select {
		case <-finished:
			continue
		default:
		}
		select {
		case <-finished:
		case <-bounded.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrAICancelTimeout
		}
	}
	return nil
}
