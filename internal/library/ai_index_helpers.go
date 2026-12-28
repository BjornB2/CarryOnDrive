package library

import "context"

// Cancelled foreground work must not hold an index reservation while waiting
// for a retrieval helper's mutex. A killed helper remains owned until reaped.
func (w *Kiwix) stopIndexHelpers(ctx context.Context) error {
	s := &w.l.semantic
	if e := cancelAILock(ctx, &s.Mutex); e != nil {
		return e
	}
	e := func() error {
		defer s.Unlock()
		if s.cmd != nil {
			_ = s.cmd.Process.Kill()
			select {
			case <-s.ready:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		s.stop()
		return ctx.Err()
	}()
	if e != nil {
		return e
	}
	r := &w.l.rank
	if e = cancelAILock(ctx, &r.mu); e != nil {
		return e
	}
	defer r.mu.Unlock()
	if r.cmd != nil {
		_ = r.cmd.Process.Kill()
		select {
		case <-r.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	r.stopLocked()
	return ctx.Err()
}
