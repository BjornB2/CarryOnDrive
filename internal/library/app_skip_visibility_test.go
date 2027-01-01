package library

import "testing"

// Use distant fixture versions so publishing the next patch does not change expectations.
func TestSkippedAppUpdateKeepsManualAccessWithoutNotificationBadge(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	w.mu.Lock()
	w.state.AppUpdate = w.appNotice("99.0.8")
	w.mu.Unlock()
	before := w.LibraryState().Notifications
	if before < 1 {
		t.Fatal("offered app update not counted")
	}
	if err := w.SkipAppUpdate("99.0.8"); err != nil {
		t.Fatal(err)
	}
	manual := w.Snapshot().AppUpdate
	if manual == nil || !manual.Skipped || manual.Latest != "99.0.8" || manual.URL != appReleasePage+"99.0.8" {
		t.Fatal("manual update access lost", manual)
	}
	if after := w.LibraryState().Notifications; after != before-1 {
		t.Fatal("skipped app update still counted", before, after)
	}
	w.mu.Lock()
	w.state.AppUpdate = w.appNotice("99.0.9")
	w.mu.Unlock()
	if next := w.Snapshot().AppUpdate; next == nil || next.Skipped {
		t.Fatal("later version suppressed", next)
	}
	if after := w.LibraryState().Notifications; after != before {
		t.Fatal("later version not counted", before, after)
	}
}
