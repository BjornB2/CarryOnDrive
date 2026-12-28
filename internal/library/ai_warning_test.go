package library

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAIHardwareWarningPersistsAcrossRestartAndPreferenceChanges(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	host := aiWarningHostKey(l.state.ID, "private-host-a", "linux/amd64")
	other := aiWarningHostKey(l.state.ID, "private-host-b", "linux/amd64")
	if l.aiHardwareWarningDismissedFor(host) {
		t.Fatal("fresh computer dismissed")
	}
	m, err := l.preferences()
	if err != nil {
		t.Fatal(err)
	}
	m["unrelatedPreference"] = json.RawMessage(`{"keep":true}`)
	raw, _ := json.Marshal(m)
	if err = l.save(settingsPath, raw); err != nil {
		t.Fatal(err)
	}
	if err = l.dismissAIHardwareWarningFor(host); err != nil {
		t.Fatal(err)
	}
	if !l.aiHardwareWarningDismissedFor(host) || l.aiHardwareWarningDismissedFor(other) {
		t.Fatal("computer scope lost")
	}
	if err = l.SavePreferences(Preferences{Language: "en", Preferred: []string{"en"}, Countries: []string{"BE"}}); err != nil {
		t.Fatal(err)
	}
	m, err = l.preferences()
	if err != nil || string(m["unrelatedPreference"]) != `{"keep":true}` {
		t.Fatal("unrelated preference changed", err)
	}
	raw, _ = l.read(settingsPath)
	if strings.Contains(string(raw), "private-host") {
		t.Fatal("raw hostname persisted")
	}
	l.Close()
	again := open(t, dir)
	defer again.Close()
	if !again.aiHardwareWarningDismissedFor(host) || again.aiHardwareWarningDismissedFor(other) {
		t.Fatal("dismissal did not survive launcher restart")
	}
	if got := again.Preferences(); got.Language != "en" || len(got.Countries) != 1 || got.Countries[0] != "BE" {
		t.Fatal(got)
	}
}
func TestAIHardwareWarningDismissalIsIdempotentAndBounded(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	host := l.aiWarningHost()
	if err := l.DismissAIHardwareWarning(); err != nil {
		t.Fatal(err)
	}
	if err := l.DismissAIHardwareWarning(); err != nil {
		t.Fatal(err)
	}
	if !l.AIHardwareWarningDismissed() {
		t.Fatal("current host not dismissed")
	}
	m, _ := l.preferences()
	var hosts []string
	_ = json.Unmarshal(m[aiWarningSetting], &hosts)
	if len(hosts) != 1 || hosts[0] != host {
		t.Fatal(hosts)
	}
	if err := l.dismissAIHardwareWarningFor("untrusted host text"); err == nil {
		t.Fatal("invalid key accepted")
	}
}
