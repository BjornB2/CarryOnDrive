package library

import (
	"carryondrive/internal/reader"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func prerequisiteFixture(t *testing.T) (*Library, *Kiwix, *atomic.Bool) {
	t.Helper()
	l := open(t, fixture(t))
	enableTestConnection(t, l)
	w := NewKiwix(l)
	w.network.view.State = "online"
	ready := new(atomic.Bool)
	w.readerPrerequisiteCheck = func() reader.PrerequisiteStatus {
		return reader.PrerequisiteStatus{Required: true, Ready: ready.Load()}
	}
	t.Cleanup(func() { w.Close(); l.Close() })
	return l, w, ready
}
func TestReaderPrerequisiteRequiresExplicitActionAndRechecks(t *testing.T) {
	_, w, ready := prerequisiteFixture(t)
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	w.readerPrerequisiteInstall = func(ctx context.Context) (bool, error) {
		calls.Add(1)
		close(entered)
		select {
		case <-release:
			ready.Store(true)
			return false, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	for range 3 {
		state := w.LibraryState()
		if !state.ReaderPrerequisite.Required || state.ReaderPrerequisite.Ready || calls.Load() != 0 {
			t.Fatal(state.ReaderPrerequisite, calls.Load())
		}
	}
	if e := w.StartReaderPrerequisite(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	if e := w.StartReaderPrerequisite(); e == nil {
		t.Fatal("duplicate started")
	}
	if !w.LibraryState().ReaderPrerequisite.Running {
		t.Fatal("missing running status")
	}
	close(release)
	w.wg.Wait()
	state := w.LibraryState()
	if !state.ReaderPrerequisite.Ready || state.ReaderPrerequisite.Running || state.ReaderPrerequisite.Error != "" || calls.Load() != 1 {
		t.Fatal(state.ReaderPrerequisite, calls.Load())
	}
	if e := w.StartReaderPrerequisite(); e != nil || calls.Load() != 1 {
		t.Fatal("ready installation ran again", e)
	}
}
func TestReaderPrerequisiteOfflineAndReadonlyGates(t *testing.T) {
	for _, kind := range []string{"offline", "readonly", "unsupported", "closing"} {
		t.Run(kind, func(t *testing.T) {
			l, w, _ := prerequisiteFixture(t)
			w.readerPrerequisiteInstall = func(context.Context) (bool, error) { t.Fatal("unexpected installation"); return false, nil }
			switch kind {
			case "offline":
				p := l.Preferences()
				p.Connection = "offline"
				if e := w.SaveSettings(p); e != nil {
					t.Fatal(e)
				}
			case "readonly":
				w.state.Writable = false
			case "unsupported":
				w.readerPrerequisiteCheck = func() reader.PrerequisiteStatus { return reader.PrerequisiteStatus{Ready: true} }
			case "closing":
				w.closing = true
			}
			if e := w.StartReaderPrerequisite(); e == nil {
				t.Fatal("gate bypassed")
			}
		})
	}
}
func TestReaderPrerequisiteCancelAndErrors(t *testing.T) {
	for _, kind := range []string{"offline", "close", "denied", "signature", "unknown", "restart"} {
		t.Run(kind, func(t *testing.T) {
			l, w, ready := prerequisiteFixture(t)
			entered := make(chan struct{})
			w.readerPrerequisiteInstall = func(ctx context.Context) (bool, error) {
				close(entered)
				switch kind {
				case "denied":
					return false, reader.ErrPrerequisiteCancelled
				case "signature":
					return false, reader.ErrPrerequisiteSignature
				case "unknown":
					return false, errors.New("private path and stderr")
				case "restart":
					ready.Store(true)
					return true, nil
				default:
					<-ctx.Done()
					return false, ctx.Err()
				}
			}
			if e := w.StartReaderPrerequisite(); e != nil {
				t.Fatal(e)
			}
			<-entered
			if kind == "offline" {
				p := l.Preferences()
				p.Connection = "offline"
				if e := w.SaveSettings(p); e != nil {
					t.Fatal(e)
				}
			} else if kind == "close" {
				w.Close()
			}
			w.wg.Wait()
			state := w.LibraryState().ReaderPrerequisite
			if state.Running {
				t.Fatal("job still running")
			}
			if kind == "restart" {
				if !state.Ready || !state.RestartRequired || state.Error != "" {
					t.Fatal(state)
				}
			} else {
				if state.Error == "" || state.Error == "private path and stderr" {
					t.Fatal(state)
				}
			}
		})
	}
}

func TestReaderPrerequisiteDetachedInstallerRemainsBusy(t *testing.T) {
	_, w, _ := prerequisiteFixture(t)
	var active atomic.Bool
	w.readerPrerequisiteCheck = func() reader.PrerequisiteStatus {
		return reader.PrerequisiteStatus{Required: true, Running: active.Load()}
	}
	w.readerPrerequisiteInstall = func(context.Context) (bool, error) {
		active.Store(true)
		return false, reader.ErrPrerequisiteContinuing
	}
	if e := w.StartReaderPrerequisite(); e != nil {
		t.Fatal(e)
	}
	w.wg.Wait()
	if s := w.LibraryState().ReaderPrerequisite; !s.Running || s.Error != "continuing" {
		t.Fatal(s)
	}
	if e := w.StartReaderPrerequisite(); e == nil {
		t.Fatal("second installer started while detached installer active")
	}
	active.Store(false)
	if s := w.LibraryState().ReaderPrerequisite; s.Running {
		t.Fatal("completed detached installation remained busy")
	}
}

func TestReaderPrerequisitePreparedOfflineInstallAndClose(t *testing.T) {
	for _, closing := range []bool{false, true} {
		t.Run(map[bool]string{false: "offline-install", true: "close-cancels"}[closing], func(t *testing.T) {
			l, w, ready := prerequisiteFixture(t)
			w.readerPrerequisiteCheck = func() reader.PrerequisiteStatus {
				return reader.PrerequisiteStatus{Required: true, Ready: ready.Load(), OfflineReady: true}
			}
			p := l.Preferences()
			p.Connection = "offline"
			if err := w.SaveSettings(p); err != nil {
				t.Fatal(err)
			}
			entered := make(chan struct{})
			w.readerPrerequisiteInstall = func(ctx context.Context) (bool, error) {
				close(entered)
				if err := ctx.Err(); err != nil {
					t.Fatal("offline local context already cancelled")
				}
				if closing {
					<-ctx.Done()
					return false, ctx.Err()
				}
				ready.Store(true)
				return false, nil
			}
			if err := w.StartReaderPrerequisite(); err != nil {
				t.Fatal(err)
			}
			<-entered
			if closing {
				w.Close()
			} else {
				w.wg.Wait()
				if !w.LibraryState().ReaderPrerequisite.Ready {
					t.Fatal("offline install did not finish")
				}
			}
		})
	}
}
