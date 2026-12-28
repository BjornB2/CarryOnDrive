package library

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func fakeCancelableAI(t *testing.T, l *Library) (context.Context, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var once sync.Once
	finish := func() {
		l.ai.mu.Lock()
		if l.ai.done == done {
			l.ai.stop = nil
		}
		l.ai.mu.Unlock()
		once.Do(func() { close(done) })
	}
	l.ai.mu.Lock()
	l.ai.stop = func() { l.ai.mu.Lock(); l.ai.mu.Unlock(); cancel() }
	l.ai.done = done
	l.ai.mu.Unlock()
	t.Cleanup(func() {
		cancel()
		finish()
		l.ai.mu.Lock()
		if l.ai.done == done {
			l.ai.done = nil
		}
		l.ai.mu.Unlock()
	})
	return ctx, finish
}
func TestCancelAIReleasesForegroundForIndex(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	ctx, finish := fakeCancelableAI(t, l)
	if _, _, _, e := w.reserveIndexWorker("index"); e == nil {
		t.Fatal("active uncancelled answer was not busy")
	}
	go func() { <-ctx.Done(); finish() }()
	if e := w.CancelAI(t.Context()); e != nil {
		t.Fatal(e)
	}
	_, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal("foreground slot not released", e)
	}
	cancel()
	w.finishIndexWorker(done)
}
func TestCancelAIStopsQueryButNotBackgroundIndex(t *testing.T) {
	_, w, _ := indexTestFixture(t)
	ctx, _, done, e := w.reserveIndexWorker("query")
	if e != nil {
		t.Fatal(e)
	}
	go func() { <-ctx.Done(); w.finishIndexWorker(done) }()
	if e = w.CancelAI(t.Context()); e != nil {
		t.Fatal(e)
	}
	ctx, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal(e)
	}
	defer func() { cancel(); w.finishIndexWorker(done) }()
	if e = w.CancelAI(t.Context()); e != nil {
		t.Fatal(e)
	}
	if ctx.Err() != nil {
		t.Fatal("chat stop cancelled a real background index")
	}
	w.l.indexControl.Lock()
	running, operation := w.l.indexControl.running, w.l.indexControl.operation
	w.l.indexControl.Unlock()
	if !running || operation != "index" {
		t.Fatal("background index state changed")
	}
}
func TestCancelAITimeoutDoesNotReleaseLiveSlot(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	ctx, finish := fakeCancelableAI(t, l)
	start := time.Now()
	if e := w.cancelAI(t.Context(), 20*time.Millisecond); !errors.Is(e, ErrAICancelTimeout) {
		t.Fatal(e)
	}
	if time.Since(start) > time.Second || ctx.Err() == nil {
		t.Fatal("cancellation was not bounded/requested")
	}
	if _, _, _, e := w.reserveIndexWorker("index"); e == nil {
		t.Fatal("still-running answer slot was forcibly released")
	}
	finish()
	_, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal(e)
	}
	cancel()
	w.finishIndexWorker(done)
}
func TestCancelAIUsesCallerContext(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	_, finish := fakeCancelableAI(t, l)
	defer finish()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if e := w.CancelAI(ctx); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestCancelAIDoesNotCancelNewerAnswer(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	oldDone := make(chan struct{})
	newDone := make(chan struct{})
	newCtx, newStop := context.WithCancel(t.Context())
	l.ai.mu.Lock()
	l.ai.done = oldDone
	l.ai.stop = func() { l.ai.mu.Lock(); close(oldDone); l.ai.stop = newStop; l.ai.done = newDone; l.ai.mu.Unlock() }
	l.ai.mu.Unlock()
	t.Cleanup(func() {
		newStop()
		l.ai.mu.Lock()
		l.ai.stop = nil
		l.ai.done = nil
		l.ai.mu.Unlock()
		close(newDone)
	})
	if e := w.CancelAI(t.Context()); e != nil {
		t.Fatal(e)
	}
	if newCtx.Err() != nil {
		t.Fatal("old stop request cancelled the new question")
	}
	l.ai.mu.Lock()
	currentDone := l.ai.done
	l.ai.mu.Unlock()
	if currentDone != newDone {
		t.Fatal("new worker reservation overwritten")
	}
}
func TestCancelAILockWaitBoundedAndIdle(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	if e := w.CancelAI(t.Context()); e != nil {
		t.Fatal(e)
	}
	l.ai.mu.Lock()
	start := time.Now()
	e := w.cancelAI(t.Context(), 20*time.Millisecond)
	l.ai.mu.Unlock()
	if !errors.Is(e, ErrAICancelTimeout) || time.Since(start) > time.Second {
		t.Fatal("blocked state lock ignored stop deadline", e)
	}
}

func TestCancelAIQuerySnapshotDoesNotCancelNewQuery(t *testing.T) {
	_, w, _ := indexTestFixture(t)
	oldCtx, oldStop := context.WithCancel(t.Context())
	defer oldStop()
	newer, newStop := context.WithCancel(t.Context())
	defer newStop()
	oldDone, newDone := make(chan struct{}), make(chan struct{})
	c := &w.l.indexControl
	c.Lock()
	c.running = true
	c.operation = "query"
	c.done = oldDone
	c.cancel = func() {
		oldStop()
		c.Lock()
		c.finishLocked(oldDone)
		c.running = true
		c.operation = "query"
		c.done = newDone
		c.cancel = newStop
		c.Unlock()
	}
	c.Unlock()
	t.Cleanup(func() { newStop(); w.finishIndexWorker(newDone) })
	if e := w.CancelAI(t.Context()); e != nil {
		t.Fatal(e)
	}
	if oldCtx.Err() == nil || newer.Err() != nil {
		t.Fatal("wrong query generation cancelled")
	}
	c.Lock()
	same := c.done == newDone && c.running
	c.Unlock()
	if !same {
		t.Fatal("new query slot overwritten")
	}
}

func TestMetadataCancellationWithLiveRequest(t *testing.T) {
	// The separate cancel endpoint leaves the classifier request open.
	if !errors.Is(metadataCancellation(t.Context(), context.Canceled), context.Canceled) {
		t.Fatal("canceled classifier would fall back to another generation")
	}
	if metadataCancellation(t.Context(), errors.New("runtime unavailable")) != nil {
		t.Fatal("provider failure must retain medical precautions")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(metadataCancellation(ctx, nil), context.Canceled) {
		t.Fatal("request cancellation lost")
	}
}
