package library

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestAIModelHostDefaults(t *testing.T) {
	for _, system := range []string{"windows", "linux", "darwin"} {
		for _, portable := range []AIOptions{
			{Model: "ai-qwen-35-08b", Vulkan: true, Personal: true, DisableReaderTools: true},
			{Model: "ai-qwen-35-9b-mlx", Personal: true, SystemPrompt: "Keep it brief."},
			{Automatic: true, Vulkan: true, SupplyTools: true},
			{Vulkan: true, DisableSystemFacts: true}, // Explicit portable Off.
		} {
			before := portable
			got := aiModelHostDefaults(portable, system)
			want := portable
			if system != "darwin" {
				want.Vulkan = false
				if want.Automatic || want.Model != "" {
					want.Automatic, want.Model = true, ""
				}
			}
			if got != want || portable != before {
				t.Fatalf("%s: defaults or portable preservation failed", system)
			}
		}
	}
}

func TestAIModelHostNewWindowsSelectsFromCurrentRAM(t *testing.T) {
	portable := AIOptions{Model: "ai-qwen-35-08b", Vulkan: true}
	s := AIInfo{Supported: true, System: "windows / amd64", Memory: 64e9, Available: 48e9,
		AIOptions: aiModelHostDefaults(portable, "windows"), Files: []AIFile{
			{Name: "ai-llama-win-cpu-x64", Ready: true},
			{Name: "ai-qwen-35-08b", Ready: true, Size: 533e6},
			{Name: "ai-qwen-35-9b", Ready: true, Size: 6e9},
		}}
	if got := s.selectModel(); got != "ai-qwen-35-9b" || s.Vulkan {
		t.Fatal("portable 0.8B/backend reused on new Windows host", got)
	}
	s.Available = 4e9
	if got := s.selectModel(); got != "ai-qwen-35-08b" {
		t.Fatal("automatic did not adapt to actual available RAM", got)
	}
	s.AIOptions = aiModelHostDefaults(AIOptions{}, "windows")
	if got := s.selectModel(); got != "" {
		t.Fatal("portable Off was lost", got)
	}
}

func TestAIModelHostPersistenceAndPortableBytes(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	legacy := []byte("{\n  \"Model\": \"ai-qwen-35-08b\", \"Vulkan\": true, \"Personal\": true, \"FutureSetting\": 7\n}\n")
	if err := l.save(aiConfig, legacy); err != nil {
		t.Fatal(err)
	}
	settings, err := l.read(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	host := l.aiWarningHost()
	other := aiWarningHostKey(l.state.ID, "synthetic-other", "windows/amd64")
	mac := aiWarningHostKey(l.state.ID, "synthetic-mac", "darwin/arm64")
	if host == other || aiModelHostPath(host) == settingsPath || aiModelHostPath(host) == aiConfig {
		t.Fatal("identity/namespace collision")
	}
	for _, choice := range []AIOptions{
		{Model: "ai-qwen-35-4b", Vulkan: true, Personal: true, DisableSystemFacts: true},
		{Automatic: true, Personal: true},
		{}, // This host's explicit Off must survive restart too.
	} {
		if err := l.SetAI(choice); err != nil {
			t.Fatal(err)
		}
		l.Close()
		l = open(t, dir)
		if got := l.aiOptions(); got != choice {
			t.Fatal("host selection did not survive restart")
		}
		if got, exists := l.aiOptionsForHost(other, "windows"); exists || !got.Automatic || got.Model != "" || got.Vulkan || !got.Personal {
			t.Fatal("new host inherited another host's manual/model/backend/Off override")
		}
		if got, exists := l.aiOptionsForHost(mac, "darwin"); exists || got.Model != "ai-qwen-35-08b" || !got.Vulkan || !got.Personal {
			t.Fatal("returning Mac legacy settings changed")
		}
		if b, err := l.read(aiConfig); err != nil || !bytes.Equal(b, legacy) {
			t.Fatal("original portable bytes changed", err)
		}
		if b, err := l.read(settingsPath); err != nil || !bytes.Equal(b, settings) {
			t.Fatal("original Config/settings.json changed", err)
		}
	}
	l.Close()
}

func TestAIModelHostOffAndManualAreIsolated(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	if err := l.save(aiConfig, []byte(`{"Automatic":false,"Model":"","Personal":false}`)); err != nil {
		t.Fatal(err)
	}
	a := aiWarningHostKey(l.state.ID, "synthetic-a", "windows/amd64")
	b := aiWarningHostKey(l.state.ID, "synthetic-b", "windows/amd64")
	for _, key := range []string{a, b} {
		if got, exists := l.aiOptionsForHost(key, "windows"); exists || got.Automatic || got.Model != "" || got.Personal {
			t.Fatal("new host ignored portable Off/consent")
		}
	}
	raw, _ := json.Marshal(AIOptions{Model: "ai-qwen-35-4b", Vulkan: true})
	if err := l.save(aiModelHostPath(a), raw); err != nil {
		t.Fatal(err)
	}
	if got, exists := l.aiOptionsForHost(a, "windows"); !exists || got.Model != "ai-qwen-35-4b" || !got.Vulkan {
		t.Fatal("explicit host enable/backend lost")
	}
	if got, _ := l.aiOptionsForHost(b, "windows"); got.Model != "" || got.Automatic || got.Vulkan {
		t.Fatal("host enable escaped to another host")
	}
}

func TestAIModelHostManualUnavailableDoesNotFallback(t *testing.T) {
	s := AIInfo{Supported: true, HostModelOverride: true, System: "windows / amd64",
		Memory: 64e9, Available: 48e9, AIOptions: AIOptions{Model: "ai-qwen-35-9b-mlx"},
		Files: []AIFile{{Name: "ai-llama-win-cpu-x64", Ready: true}, {Name: "ai-qwen-35-9b", Ready: true, Size: 6e9}}}
	if got := s.selectModel(); got != "" {
		t.Fatal("explicit incompatible local preference replaced", got)
	}
	s.Model = "ai-qwen-35-4b"
	if got := s.selectModel(); got != "" {
		t.Fatal("explicit missing local preference replaced", got)
	}
	s.Model = "ai-qwen-35-9b"
	if got := s.selectModel(); got != s.Model {
		t.Fatal("explicit compatible model ignored", got)
	}
	s.Vulkan = true // No Vulkan runtime installed, even though RAM is ample.
	if got := s.selectModel(); got != "" {
		t.Fatal("CPU runtime substituted for explicit Vulkan", got)
	}
}

func TestAIModelHostCorruptAndReadOnlyFailClosed(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	if err := l.save(aiConfig, []byte(`{"Automatic":true,"Personal":true}`)); err != nil {
		t.Fatal(err)
	}
	name := aiModelHostPath(l.aiWarningHost())
	for _, raw := range []string{`broken`, `{"Automatic":true,"Model":"ai-qwen-35-4b"}`, `{"Model":"unknown"}`, `{"Calculator":"unrestricted"}`} {
		if err := l.save(name, []byte(raw)); err != nil {
			t.Fatal(err)
		}
		if got, exists := l.aiOptionsForHost(l.aiWarningHost(), "windows"); !exists || got != (AIOptions{}) {
			t.Fatal("damaged override enabled AI/permissions")
		}
	}
	if err := l.SetAI(AIOptions{Model: "ai-qwen-35-4b"}); err != nil {
		t.Fatal(err)
	}
	reader := open(t, dir)
	defer reader.Close()
	if err := reader.SetAI(AIOptions{Automatic: true}); err == nil {
		t.Fatal("read-only save accepted")
	}
	if got := l.aiOptions(); got.Model != "ai-qwen-35-4b" || got.Automatic {
		t.Fatal("failed save changed host model")
	}
}
