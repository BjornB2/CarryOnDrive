package library

import (
	"bytes"
	"encoding/json"
	"testing"
)

func darwinLegacyMigrationInfo(options AIOptions, override bool) AIInfo {
	return AIInfo{Supported: true, System: "darwin / amd64", Memory: 32e9, Available: 24e9,
		AIOptions: options, HostModelOverride: override,
		Files: []AIFile{{Name: "ai-llama-mac-x64", Ready: true}, {Name: "ai-qwen-35-9b", Ready: true, Size: 6e9}}}
}

func TestAIModelDarwinLegacyPermissionSaveKeepsFallback(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	legacy := []byte(`{"Model":"ai-qwen-35-9b-mlx","Personal":true}`)
	if err := l.save(aiConfig, legacy); err != nil {
		t.Fatal(err)
	}
	key := l.aiWarningHost()
	options, override := l.aiOptionsForHost(key, "darwin")
	if got := darwinLegacyMigrationInfo(options, override).selectModel(); got != "ai-qwen-35-9b" {
		t.Fatal("legacy fixture has no fallback", got)
	}
	options.DisableSystemFacts = true
	// The UI forwards an explicit unchanged-model intent to the settings API.
	if err := l.setAIForHost(options, key, "darwin", false); err != nil {
		t.Fatal(err)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	options, override = l.aiOptionsForHost(key, "darwin")
	if got := darwinLegacyMigrationInfo(options, override).selectModel(); got != "ai-qwen-35-9b" {
		t.Fatal("unrelated permission save removed legacy Mac fallback", got)
	}
	if !options.DisableSystemFacts || !options.Personal {
		t.Fatal("permission save lost options")
	}
	if raw, err := l.read(aiConfig); err != nil || !bytes.Equal(raw, legacy) {
		t.Fatal("portable configuration changed", err)
	}
}

func TestAIModelDarwinLegacyMarkerKeepsIntentAcrossSaves(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	legacy := AIOptions{Model: "ai-qwen-35-9b-mlx", Personal: true}
	raw, _ := json.Marshal(legacy)
	if err := l.save(aiConfig, raw); err != nil {
		t.Fatal(err)
	}
	key := l.aiWarningHost()
	for n := 0; n < 2; n++ {
		current, explicit := l.aiOptionsForHost(key, "darwin")
		if explicit {
			t.Fatal("inherited legacy choice became explicit")
		}
		current.DisableReaderTools = true
		if err := l.setAIForHost(current, key, "darwin", false); err != nil {
			t.Fatal(err)
		}
		saved, err := l.read(aiModelHostPath(key))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(saved, []byte(`"LegacyModelFallback":true`)) || bytes.Contains(saved, []byte("ModelEdited")) {
			t.Fatal("missing legacy marker or persisted request intent")
		}
	}
	// An already explicit host choice without the marker must never be guessed
	// to be inherited merely because it equals the portable model value.
	if err := l.save(aiModelHostPath(key), raw); err != nil {
		t.Fatal(err)
	}
	if err := l.setAIForHost(legacy, key, "darwin", false); err != nil {
		t.Fatal(err)
	}
	got, explicit := l.aiOptionsForHost(key, "darwin")
	if !explicit || got != legacy || darwinLegacyMigrationInfo(got, explicit).selectModel() != "" {
		t.Fatal("explicit incompatible host choice was reinterpreted")
	}
}

func TestAIModelDarwinExplicitChoicesClearLegacyMarker(t *testing.T) {
	for _, choice := range []AIOptions{{Model: "ai-qwen-35-4b"}, {Model: "ai-qwen-35-9b-mlx"}, {Automatic: true}, {}} {
		l := open(t, fixture(t))
		legacy := AIOptions{Model: "ai-qwen-35-9b-mlx", Personal: true}
		raw, _ := json.Marshal(legacy)
		if err := l.save(aiConfig, raw); err != nil {
			t.Fatal(err)
		}
		key := l.aiWarningHost()
		if err := l.setAIForHost(legacy, key, "darwin", false); err != nil {
			t.Fatal(err)
		}
		if err := l.setAIForHost(choice, key, "darwin", true); err != nil {
			t.Fatal(err)
		}
		got, explicit := l.aiOptionsForHost(key, "darwin")
		saved, err := l.read(aiModelHostPath(key))
		if err != nil {
			t.Fatal(err)
		}
		if !explicit || got != choice || bytes.Contains(saved, []byte("LegacyModelFallback")) {
			t.Fatal("explicit model, auto or Off did not clear legacy fallback")
		}
		l.Close()
	}
}

func TestAIModelLegacyMarkerIgnoredOutsideDarwin(t *testing.T) {
	for _, system := range []string{"windows", "linux"} {
		l := open(t, fixture(t))
		key := l.aiWarningHost()
		choice := AIOptions{Model: "ai-qwen-35-4b", Personal: true, Vulkan: true}
		ordinary, _ := json.Marshal(choice)
		for _, marker := range []string{`true`, `"ignored on non-Mac hosts"`} {
			raw := append(append([]byte{}, ordinary[:len(ordinary)-1]...), []byte(`,"LegacyModelFallback":`+marker+`}`)...)
			if err := l.save(aiModelHostPath(key), raw); err != nil {
				t.Fatal(err)
			}
			got, explicit := l.aiOptionsForHost(key, system)
			if !explicit || got != choice {
				t.Fatal(system, "interpreted Mac-only marker")
			}
			if err := l.setAIForHost(choice, key, system, false); err != nil {
				t.Fatal(err)
			}
			saved, err := l.read(aiModelHostPath(key))
			if err != nil || !bytes.Equal(saved, ordinary) {
				t.Fatal(system, "host save bytes changed", err)
			}
		}
		l.Close()
	}
}

func TestAIModelSettingsIntentNotPersistedAndLegacyAPIRemainsExplicit(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	legacy := AIOptions{Model: "ai-qwen-35-9b-mlx", Personal: true}
	raw, _ := json.Marshal(legacy)
	if err := l.save(aiConfig, raw); err != nil {
		t.Fatal(err)
	}
	// The old JSON body has no ModelEdited field; it remains an explicit save.
	var request AISettingsRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	if err := l.SetAISettings(request); err != nil {
		t.Fatal(err)
	}
	saved, err := l.read(aiModelHostPath(l.aiWarningHost()))
	if err != nil || !bytes.Equal(saved, raw) {
		t.Fatal("legacy API save bytes changed", err)
	}
	if err := l.SetAI(legacy); err != nil {
		t.Fatal(err)
	}
	saved, err = l.read(aiModelHostPath(l.aiWarningHost()))
	if err != nil || !bytes.Equal(saved, raw) {
		t.Fatal("direct SetAI ceased to be explicit", err)
	}
}
