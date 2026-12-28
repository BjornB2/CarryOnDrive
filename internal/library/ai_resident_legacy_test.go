package library

import (
	"testing"
	"time"
)

func legacyResidentFixture() AIInfo {
	return AIInfo{Supported: true, System: "darwin / arm64", Memory: 16e9, Available: 12e9,
		AIOptions: AIOptions{Model: "ai-qwen-35-4b"},
		Files:     []AIFile{{Name: mlxEngine, Ready: true}, {Name: "ai-qwen-35-4b-mlx", Ready: true, Size: 3.97e9}}}
}

func TestLegacyMacResidentSurvivesFreeRAMDrop(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, engine := range []string{"mlx", "ollama"} {
		t.Run(engine, func(t *testing.T) {
			s := legacyResidentFixture()
			s.Ollama = engine == "ollama"
			if got := s.selectModel(); got != "ai-qwen-35-4b-mlx" {
				t.Fatal("fixture did not choose legacy MLX equivalent", got)
			}
			s.Available = 4.45e9
			s.Active = s.selectModel()
			if s.Active != "" {
				t.Fatal("fixture did not reproduce allocation pressure", s.Active)
			}
			if engine == "mlx" {
				s.preserveResidentModel(&mlxSession{name: "ai-qwen-35-4b-mlx"}, nil, now)
			} else {
				s.preserveResidentModel(nil, &ollamaSession{modelID: "ai-qwen-35-4b-mlx", loadedUntil: now.Add(time.Minute)}, now)
			}
			if s.Active != "ai-qwen-35-4b-mlx" {
				t.Fatal("resident model disappeared after its own allocation reduced free RAM", s.Active)
			}
			if s.Model != "ai-qwen-35-4b" || s.Automatic {
				t.Fatal("resident display rewrote legacy preference")
			}
		})
	}
}

func TestLegacyMacResidentSelectionGates(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, engine := range []string{"mlx", "ollama"} {
		for _, tc := range []struct {
			name   string
			change func(*AIInfo, *ollamaSession)
		}{
			{"unsupported", func(s *AIInfo, _ *ollamaSession) { s.Supported = false }},
			{"Off", func(s *AIInfo, _ *ollamaSession) { s.Model = "" }},
			{"explicit incompatible host", func(s *AIInfo, _ *ollamaSession) { s.HostModelOverride = true }},
			{"different explicit model", func(s *AIInfo, _ *ollamaSession) { s.Model = "ai-qwen-35-9b-mlx"; s.HostModelOverride = true }},
			{"missing loaded model", func(s *AIInfo, _ *ollamaSession) { s.Files[1].Ready = false }},
			{"non-Mac legacy", func(s *AIInfo, _ *ollamaSession) { s.System = "linux / amd64" }},
			{"compatible manual model", func(s *AIInfo, _ *ollamaSession) { s.Files = append(s.Files, AIFile{Name: s.Model, Ready: false}) }},
			{"missing selected engine", func(s *AIInfo, _ *ollamaSession) {
				if engine == "ollama" {
					s.Ollama = false
				} else {
					s.Files[0].Ready = false
				}
			}},
		} {
			t.Run(engine+"/"+tc.name, func(t *testing.T) {
				s := legacyResidentFixture()
				s.Available = 4.45e9
				s.Active = "unchanged"
				s.Ollama = engine == "ollama"
				loaded := &ollamaSession{modelID: "ai-qwen-35-4b-mlx", loadedUntil: now.Add(time.Minute)}
				tc.change(&s, loaded)
				if engine == "mlx" {
					s.preserveResidentModel(&mlxSession{name: loaded.modelID}, nil, now)
				} else {
					s.preserveResidentModel(nil, loaded, now)
				}
				if s.Active != "unchanged" {
					t.Fatal("ineligible resident overrode selection", s.Active)
				}
			})
		}
	}
	for _, until := range []time.Time{now.Add(-time.Second), now} {
		s := legacyResidentFixture()
		s.Ollama = true
		s.Active = "unchanged"
		s.preserveResidentModel(nil, &ollamaSession{modelID: "ai-qwen-35-4b-mlx", loadedUntil: until}, now)
		if s.Active != "unchanged" {
			t.Fatal("expired Ollama residency overrode selection")
		}
	}
}

func TestMacResidentKeepsAllowedAutomaticAndExplicitModels(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, choice := range []AIOptions{{Automatic: true}, {Model: "ai-qwen-35-4b-mlx"}} {
		for _, engine := range []string{"mlx", "ollama"} {
			s := legacyResidentFixture()
			s.AIOptions = choice
			s.HostModelOverride = true
			s.Available = 1
			s.Ollama = engine == "ollama"
			if engine == "mlx" {
				s.preserveResidentModel(&mlxSession{name: "ai-qwen-35-4b-mlx"}, nil, now)
			} else {
				s.preserveResidentModel(nil, &ollamaSession{modelID: "ai-qwen-35-4b-mlx", loadedUntil: now.Add(time.Minute)}, now)
			}
			if s.Active != "ai-qwen-35-4b-mlx" {
				t.Fatal("eligible resident was charged again for its own allocation", engine)
			}
		}
	}
}

func TestLegacyMacResidentKeepsLoadedFallbackInsteadOfColdSmallerModel(t *testing.T) {
	s := legacyResidentFixture()
	s.Ollama = true
	s.Available = 4.45e9
	s.Files = append(s.Files, AIFile{Name: mlxModel, Ready: true, Size: 1e9})
	if got := s.selectModel(); got != mlxModel {
		t.Fatal("cold-choice fixture did not pick smaller model", got)
	}
	s.Active = s.selectModel()
	now := time.Unix(1000, 0)
	s.preserveResidentModel(nil, &ollamaSession{modelID: "ai-qwen-35-4b-mlx", loadedUntil: now.Add(time.Minute)}, now)
	if s.Active != "ai-qwen-35-4b-mlx" {
		t.Fatal("self-allocation demoted an already loaded legacy fallback", s.Active)
	}
}
