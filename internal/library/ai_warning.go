package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
)

const aiWarningSetting = "aiHardwareWarningDismissedHosts"

// A portable preference, scoped to a computer rather than a browser origin.
// Hostnames never leave this function or appear in saved preferences.
func aiWarningHostKey(drive, host, platform string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("carryon-ai-warning-v1\x00"+drive+"\x00"+host+"\x00"+platform)))
}
func (l *Library) aiWarningHost() string {
	host, _ := os.Hostname()
	return aiWarningHostKey(l.state.ID, host, runtime.GOOS+"/"+runtime.GOARCH)
}
func (l *Library) AIHardwareWarningDismissed() bool {
	return l.aiHardwareWarningDismissedFor(l.aiWarningHost())
}
func (l *Library) aiHardwareWarningDismissedFor(key string) bool {
	l.settingsMu.Lock()
	defer l.settingsMu.Unlock()
	m, err := l.preferences()
	if err != nil {
		return false
	}
	var hosts []string
	return json.Unmarshal(m[aiWarningSetting], &hosts) == nil && slices.Contains(hosts, key)
}
func (l *Library) DismissAIHardwareWarning() error {
	return l.dismissAIHardwareWarningFor(l.aiWarningHost())
}
func (l *Library) dismissAIHardwareWarningFor(key string) error {
	if len(key) != 64 {
		return fs.ErrInvalid
	}
	if _, err := hex.DecodeString(key); err != nil {
		return fs.ErrInvalid
	}
	l.settingsMu.Lock()
	defer l.settingsMu.Unlock()
	m, err := l.preferences()
	if err != nil {
		return err
	}
	var hosts []string
	_ = json.Unmarshal(m[aiWarningSetting], &hosts)
	if slices.Contains(hosts, key) {
		return nil
	}
	if len(hosts) >= 32 {
		hosts = hosts[len(hosts)-31:]
	}
	hosts = append(hosts, key)
	m[aiWarningSetting], _ = json.Marshal(hosts)
	raw, err := json.Marshal(m)
	if err != nil || len(raw) > 65536 {
		return fs.ErrInvalid
	}
	return l.save(settingsPath, raw)
}
