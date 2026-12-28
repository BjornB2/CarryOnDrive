package library

import "testing"

func TestAppleModelBudget(t *testing.T) {
	const ram = 24 << 30
	const pages = 10 << 30
	r := indexResources{FreePercent: 64, WiredGiB: 4, Pressure: 1}
	s := AIInfo{Ollama: true, Supported: true, Memory: ram, Files: []AIFile{{Name: usbOllamaModelID, Ready: true, Size: 8903014758}, {Name: "ai-qwen-35-4b-mlx", Ready: true, Size: 3973305013}}}
	s.Automatic = true
	s.Available = appleModelBudget(ram, pages, r)
	if s.selectModel() != usbOllamaModelID {
		t.Fatal(s.selectModel())
	}
	s.Available = appleModelBudget(ram, 8<<30, r)
	if s.selectModel() != "ai-qwen-35-4b-mlx" {
		t.Fatal("overcommit")
	}
	r.Pressure = 2
	s.Available = appleModelBudget(ram, pages, r)
	if s.Available != pages || s.selectModel() != "ai-qwen-35-4b-mlx" {
		t.Fatal(s.selectModel())
	}
	r.Pressure = 1
	if appleModelBudget(ram, 3<<30, r) != 3<<30 {
		t.Fatal("low memory")
	}
}
