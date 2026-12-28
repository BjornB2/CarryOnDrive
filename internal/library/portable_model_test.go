package library

import "testing"

func TestPortableModelSwitch(t *testing.T) {
	if engineID(false) == "" {
		t.Skip()
	}
	s := AIInfo{Supported: true, System: "linux / amd64", AIOptions: AIOptions{Model: "ai-qwen-35-4b-mlx"}, Memory: 16e9, Available: 12e9, Files: []AIFile{{Name: platformEngine("linux / amd64", false), Ready: true}, {Name: "ai-qwen-35-4b", Ready: true, Size: 3e9}, {Name: "ai-qwen-35-9b", Ready: true, Size: 6e9}}}
	if s.selectModel() != "ai-qwen-35-4b" || s.Model != "ai-qwen-35-4b-mlx" {
		t.Fatal("preference lost")
	}
	s.Model = ""
	if s.selectModel() != "" {
		t.Fatal("Off ignored")
	}
	s.Model = "ai-qwen-35-4b"
	s.Files[1].Ready = false
	if s.selectModel() != "" {
		t.Fatal("missing manual model silently replaced")
	}
}

func TestPortableModelFitsCurrentHost(t *testing.T) {
	for _, host := range []string{"linux / amd64", "linux / arm64", "windows / amd64", "darwin / amd64"} {
		for _, tc := range []struct {
			name      string
			available int64
			want      string
		}{
			{"smaller 4B", 6e9, "ai-qwen-35-4b"},
			{"smaller 2B", 4e9, "ai-qwen-35-2b"},
			{"no memory", 1e9, ""},
		} {
			t.Run(host+"/"+tc.name, func(t *testing.T) {
				s := AIInfo{Supported: true, System: host, Memory: 8e9, Available: tc.available, AIOptions: AIOptions{Model: "ai-qwen-35-9b-mlx"}, Files: []AIFile{
					{Name: platformEngine(host, false), Ready: true},
					{Name: "ai-qwen-35-9b", Ready: true, Size: 6e9},
					{Name: "ai-qwen-35-4b", Ready: true, Size: 3e9},
					{Name: "ai-qwen-35-2b", Ready: true, Size: 1.3e9},
				}}
				if got := s.selectModel(); got != tc.want {
					t.Fatalf("got %q want %q", got, tc.want)
				}
				if s.Model != "ai-qwen-35-9b-mlx" || s.Automatic {
					t.Fatal("travelling preference changed")
				}
				s.Files[0].Ready = false
				if got := s.selectModel(); got != "" {
					t.Fatal("selected without local runtime", got)
				}
			})
		}
	}
}

func TestPortablePreferenceKeepsEquivalentAndOff(t *testing.T) {
	s := AIInfo{Supported: true, System: "linux / amd64", Memory: 32e9, Available: 24e9, AIOptions: AIOptions{Model: "ai-qwen-35-2b-mlx"}, Files: []AIFile{
		{Name: "ai-llama-ubuntu-x64", Ready: true},
		{Name: "ai-qwen-35-9b", Ready: true, Size: 6e9},
		{Name: "ai-qwen-35-2b", Ready: true, Size: 1.3e9},
	}}
	if got := s.selectModel(); got != "ai-qwen-35-2b" {
		t.Fatal("equivalent preference ignored", got)
	}
	s.Model = ""
	if got := s.selectModel(); got != "" {
		t.Fatal("Off ignored", got)
	}
	s.Model = "ai-qwen-35-9b"
	s.Available = 4e9
	if got := s.selectModel(); got != "" {
		t.Fatal("explicit compatible model silently replaced", got)
	}
	s.Available = 24e9
	s.Files[1].Ready = false
	if got := s.selectModel(); got != "" {
		t.Fatal("missing compatible model silently replaced", got)
	}
	s.Automatic = true
	s.Files = append(s.Files, AIFile{Name: mlxEngine, Ready: true}, AIFile{Name: "ai-qwen-35-9b-mlx", Ready: true, Size: 6e9})
	if got := s.selectModel(); got != "ai-qwen-35-2b" {
		t.Fatal("MLX chosen on Linux", got)
	}
}
