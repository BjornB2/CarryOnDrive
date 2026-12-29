package library

import (
	"carryondrive/internal/catalog"
	"carryondrive/internal/uilocale"
	"encoding/json"
	"io/fs"
)

const settingsPath = "Config/settings.json"

func (l *Library) preferences() (map[string]json.RawMessage, error) {
	if e := l.safe(settingsPath, false); e != nil {
		return nil, e
	}
	raw, e := l.read(settingsPath)
	if e != nil {
		return nil, e
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, fs.ErrInvalid
	}
	return m, nil
}

type Preferences struct {
	DisableAppUpdateChecks bool
	Connection             string
	Language               string
	Preferred              []string
	Countries              []string
}

func (p Preferences) valid() bool {
	if p.Connection != "" && p.Connection != "auto" && p.Connection != "offline" {
		return false
	}
	if !uilocale.Valid(p.Language) || p.Preferred == nil {
		return false
	}
	seen := map[string]bool{}
	known := catalog.Countries()
	for _, code := range p.Countries {
		if known[code] == "" || seen[code] {
			return false
		}
		seen[code] = true
	}
	clear(seen)
	for _, v := range p.Preferred {
		if len(v) < 2 || len(v) > 32 || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
func (l *Library) LanguageSettings() (Preferences, bool) {
	p := Preferences{Language: "nl", Preferred: []string{}, Countries: []string{}}
	configured := false
	m, e := l.preferences()
	if e == nil {
		_ = json.Unmarshal(m["disableAppUpdateChecks"], &p.DisableAppUpdateChecks)
		var mode string
		if json.Unmarshal(m["connection"], &mode) == nil && (mode == "auto" || mode == "offline") {
			p.Connection = mode
		}
		var language string
		if json.Unmarshal(m["interfaceLanguage"], &language) == nil && uilocale.Valid(language) {
			p.Language = language
			configured = true
		}
		var values []string
		if json.Unmarshal(m["preferredLanguages"], &values) == nil && (Preferences{Language: p.Language, Preferred: values}).valid() {
			p.Preferred = values
			configured = true
		}
	}
	var countries []string
	if json.Unmarshal(m["countries"], &countries) == nil && countries != nil {
		candidate := p
		candidate.Countries = countries
		if candidate.valid() {
			p = candidate
		}
	}
	return p, configured
}
func (l *Library) Preferences() Preferences { p, _ := l.LanguageSettings(); return p }
func (l *Library) SavePreferences(p Preferences) error {
	if !p.valid() {
		return fs.ErrInvalid
	}
	l.settingsMu.Lock()
	defer l.settingsMu.Unlock()
	m, e := l.preferences()
	if e != nil {
		return e
	}
	m["disableAppUpdateChecks"], _ = json.Marshal(p.DisableAppUpdateChecks)
	m["connection"], _ = json.Marshal(p.Connection)
	m["interfaceLanguage"], _ = json.Marshal(p.Language)
	m["preferredLanguages"], _ = json.Marshal(p.Preferred)
	if p.Countries != nil {
		m["countries"], _ = json.Marshal(p.Countries)
	}
	raw, e := json.Marshal(m)
	if e != nil || len(raw) > 65536 {
		return fs.ErrInvalid
	}
	return l.save(settingsPath, raw)
}
