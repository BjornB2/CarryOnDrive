package library

import (
	"context"
	"sync/atomic"
)

type prefetch struct {
	id       string
	stop     context.CancelFunc
	done     chan struct{}
	received atomic.Int64
}

// Called with w.mu locked. The worker must never take that lock: cancelling
// a waiting item joins the worker before deleting its partial file.
func (w *Kiwix) beginNext(ctx context.Context, current string) *prefetch {
	if w.closing || ctx.Err() != nil || w.ahead != nil || len(w.state.Queue) < 2 || w.state.Queue[0].ID != current {
		return nil
	}
	next := w.state.Queue[1]
	if !w.allowed(provider(next)) || w.network.ctx == nil {
		return nil
	}
	p, ok := w.l.document(next.ID)
	if !ok || !p.resumable() || p.URL == "" || p.Kind == "map" || w.l.received(p) >= p.Size {
		return nil
	}
	if head, ok := w.l.document(current); ok && head.Digest == p.Digest {
		return nil
	}
	child, stop := context.WithCancel(ctx)
	unlink := context.AfterFunc(w.network.ctx, stop)
	a := &prefetch{id: next.ID, stop: stop, done: make(chan struct{})}
	w.ahead = a
	go func() {
		defer close(a.done)
		defer stop()
		defer unlink()
		// On interruption the normal queue path resumes from the staged length.
		_ = w.l.transferPackage(child, p, a.received.Store, nil, true)
	}()
	return a
}
