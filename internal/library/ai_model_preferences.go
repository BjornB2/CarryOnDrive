package library

import (
	"encoding/json"
	"errors"
	"io/fs"
)

// ModelEdited is decoded at the API boundary, never included in AIOptions or
// persisted. A missing value retains the previous explicit-save semantics.
type AISettingsRequest struct {
	AIOptions
	ModelEdited *bool
}

type aiModelHostEnvelope struct {
	AIOptions
	LegacyModelFallback bool `json:",omitempty"`
}

// Reuse the existing opaque computer identity, in a separate namespace from
// warning acknowledgments. Never store a hostname or key preferences by RAM,
// selected model, browser port or currently available resources.
func aiModelHostPath(key string) string {
	return "Config/ai-model-hosts/" + key + ".json"
}

// A legacy manual model/backend has no reliable originating-host information.
// Keep it intact for returning Macs; new non-Mac hosts start with automatic
// installed-model selection and CPU. Explicit portable Off always wins until
// the user makes a choice on this host. RAM says nothing about GPU support.
func aiModelHostDefaults(portable AIOptions, system string) AIOptions {
	if system != "darwin" {
		if portable.Automatic || portable.Model != "" {
			portable.Automatic = true
			portable.Model = ""
		}
		portable.Vulkan = false
	}
	return portable
}

// The bool reports an explicit host model choice, not merely file existence.
// An inherited Darwin snapshot retains its legacy platform fallback.
func (l *Library) aiOptionsForHost(key, system string) (AIOptions, bool) {
	portable := l.portableAIOptions()
	b, err := l.read(aiModelHostPath(key))
	if errors.Is(err, fs.ErrNotExist) {
		return aiModelHostDefaults(portable, system), false
	}
	var local AIOptions
	if err != nil || json.Unmarshal(b, &local) != nil ||
		(local.Model != "" && (local.Automatic || !modelID(local.Model))) ||
		!validSystemPrompt(local.SystemPrompt) ||
		(local.Calculator != "" && local.Calculator != "ask" && local.Calculator != "off") {
		// Do not turn AI or tool permissions on after a damaged/unreadable
		// override: it may have held an explicit Off or denied consent.
		return AIOptions{}, true
	}
	// The entire submitted options snapshot is stored atomically with the
	// model/backend, so unrelated saves never rewrite portable ai.json or
	// another host's choices, and failure needs no multi-file rollback.
	if system == "darwin" {
		var metadata struct{ LegacyModelFallback bool }
		if json.Unmarshal(b, &metadata) != nil {
			return AIOptions{}, true
		}
		if metadata.LegacyModelFallback {
			if local.Automatic || local.Model == "" {
				return AIOptions{}, true
			}
			return local, false
		}
	}
	return local, true
}
