package library

import (
	"carryondrive/internal/reader"
	"context"
	"errors"
	"time"
)

func (w *Kiwix) checkReaderPrerequisite() reader.PrerequisiteStatus {
	if w.readerPrerequisiteCheck != nil {
		return w.readerPrerequisiteCheck()
	}
	return reader.CheckPrerequisite()
}
func (w *Kiwix) readerPrerequisiteStatus() reader.PrerequisiteStatus {
	current := w.checkReaderPrerequisite()
	saved := w.state.ReaderPrerequisite
	current.Running = current.Running || w.readerPrerequisiteBusy
	current.RestartRequired = saved.RestartRequired
	current.Error = saved.Error
	if current.Ready && !current.Running {
		current.Error = ""
	}
	return current
}

// StartReaderPrerequisite is only called by an authenticated, explicit user
// action. Merely opening a library or detecting a missing runtime never installs.
func (w *Kiwix) StartReaderPrerequisite() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closing || !w.state.Writable || w.l.writer() != nil {
		return errors.New("Installatie niet beschikbaar op een alleen-lezen schijf.")
	}
	current := w.readerPrerequisiteStatus()
	if !current.Required {
		return reader.ErrPrerequisiteUnsupported
	}
	if current.Ready {
		return nil
	}
	if current.Running {
		return reader.ErrPrerequisiteBusy
	}
	if !w.allowed("Microsoft") {
		return errOffline
	}
	ctx, cancel := context.WithTimeout(w.network.ctx, 15*time.Minute)
	current.Running = true
	w.readerPrerequisiteBusy = true
	current.Error = ""
	current.RestartRequired = false
	w.state.ReaderPrerequisite = current
	install := w.readerPrerequisiteInstall
	if install == nil {
		install = reader.InstallPrerequisite
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()
		restart, err := install(ctx)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.readerPrerequisiteBusy = false
		next := w.checkReaderPrerequisite()
		next.RestartRequired = restart
		if err != nil {
			next.Error = readerPrerequisiteError(err)
		} else if !next.Ready {
			next.Error = "install"
		}
		w.state.ReaderPrerequisite = next
	}()
	return nil
}
func readerPrerequisiteError(err error) string {
	switch {
	case errors.Is(err, reader.ErrPrerequisiteCancelled), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "cancelled"
	case errors.Is(err, reader.ErrPrerequisiteDownload):
		return "download"
	case errors.Is(err, reader.ErrPrerequisiteSignature):
		return "signature"
	case errors.Is(err, reader.ErrPrerequisiteContinuing), errors.Is(err, reader.ErrPrerequisiteBusy):
		return "continuing"
	case errors.Is(err, reader.ErrPrerequisiteUnsupported):
		return "unsupported"
	default:
		return "install"
	}
}
