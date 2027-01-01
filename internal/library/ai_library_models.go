package library

import (
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// Read a bounded GGUF metadata header, never model-provided code. The built-in
// runtime only exposes single-file text architectures it is documented to load.
func ggufTextModel(f *os.File) bool {
	if _, e := f.Seek(0, 0); e != nil {
		return false
	}
	r := io.LimitReader(f, 32<<20)
	var magic [4]byte
	if _, e := io.ReadFull(r, magic[:]); e != nil || string(magic[:]) != "GGUF" {
		return false
	}
	var version uint32
	var tensors, kv uint64
	if binary.Read(r, binary.LittleEndian, &version) != nil || (version != 2 && version != 3) || binary.Read(r, binary.LittleEndian, &tensors) != nil || tensors == 0 || binary.Read(r, binary.LittleEndian, &kv) != nil || kv > 200000 {
		return false
	}
	str := func() (string, error) {
		var n uint64
		if e := binary.Read(r, binary.LittleEndian, &n); e != nil || n > 16<<20 {
			return "", fs.ErrInvalid
		}
		b := make([]byte, n)
		_, e := io.ReadFull(r, b)
		return string(b), e
	}
	var skip func(uint32, int) error
	skip = func(t uint32, depth int) error {
		if depth > 2 {
			return fs.ErrInvalid
		}
		size := map[uint32]int64{0: 1, 1: 1, 2: 2, 3: 2, 4: 4, 5: 4, 6: 4, 7: 1, 10: 8, 11: 8, 12: 8}
		if n, ok := size[t]; ok {
			_, e := io.CopyN(io.Discard, r, n)
			return e
		}
		if t == 8 {
			_, e := str()
			return e
		}
		if t == 9 {
			var ty uint32
			var n uint64
			if binary.Read(r, binary.LittleEndian, &ty) != nil || binary.Read(r, binary.LittleEndian, &n) != nil || n > 1000000 {
				return fs.ErrInvalid
			}
			for i := uint64(0); i < n; i++ {
				if e := skip(ty, depth+1); e != nil {
					return e
				}
			}
			return nil
		}
		return fs.ErrInvalid
	}
	arch, tokenizer, template := "", "", ""
	split := uint16(1)
	for i := uint64(0); i < kv; i++ {
		key, e := str()
		if e != nil {
			return false
		}
		var t uint32
		if binary.Read(r, binary.LittleEndian, &t) != nil {
			return false
		}
		if t == 8 && (key == "general.architecture" || key == "tokenizer.ggml.model" || key == "tokenizer.chat_template") {
			v, e := str()
			if e != nil {
				return false
			}
			switch key {
			case "general.architecture":
				arch = v
			case "tokenizer.ggml.model":
				tokenizer = v
			case "tokenizer.chat_template":
				template = v
			}
			continue
		}
		if key == "split.count" && t == 2 {
			if binary.Read(r, binary.LittleEndian, &split) != nil {
				return false
			}
			continue
		}
		if e := skip(t, 0); e != nil {
			return false
		}
	}
	return split <= 1 && tokenizer != "" && template != "" && slices.Contains([]string{"llama", "qwen2", "qwen3", "qwen3moe", "qwen35", "qwen35moe", "gemma", "gemma2", "gemma3", "phi3", "mistral", "mistral3"}, arch)
}
func (l *Library) libraryModels() map[string]Package {
	result := map[string]Package{}
	all, _ := initialPackages()
	all = append(all, l.aiCandidates()...)
	byID := map[string]Package{}
	for _, p := range all {
		byID[p.ID] = p
	}
	for _, r := range l.aiRegistry().Entries {
		if r.Type != "llm" {
			continue
		}
		for _, v := range r.Variants {
			if v.Status != "complete" || v.Format != "GGUF" {
				continue
			}
			set, ok := l.aiSet(r, v)
			if !ok {
				continue
			}
			var main Package
			count := 0
			for _, id := range strings.Split(set.Requires, ",") {
				p := byID[id]
				if strings.HasSuffix(strings.ToLower(p.AIFileName), ".gguf") || (p.Purpose == "ai" && strings.HasSuffix(strings.ToLower(strings.Split(p.URL, "?")[0]), ".gguf")) {
					main = p
					count++
				}
			}
			// Builtin weights already have their stable selectable identity.
			if modelID(main.ID) {
				continue
			}
			if count != 1 || main.AILocalHash || l.statusCheck(main) != nil {
				continue
			}
			if l.safe(main.Path(), false) != nil {
				continue
			}
			f, e := l.root.Open(main.Path())
			if e != nil {
				continue
			}
			info, statErr := f.Stat()
			valid := false
			if statErr == nil {
				key := "ai-model-header:" + main.Path()
				if previous, ok := l.checks.Load(key); ok {
					check := previous.(fileCheck)
					if info.Size() == check.info.Size() && info.ModTime().Equal(check.info.ModTime()) && os.SameFile(info, check.info) {
						valid = check.err == nil
					} else {
						valid = ggufTextModel(f)
					}
				} else {
					valid = ggufTextModel(f)
				}
				var headerErr error
				if !valid {
					headerErr = fs.ErrInvalid
				}
				l.checks.Store(key, fileCheck{info: info, err: headerErr})
			}
			f.Close()
			if !valid {
				continue
			}
			main.NL = r.Name + " · " + v.Title
			main.EN = main.NL
			result["ai-library-model-"+main.Digest] = main
		}
	}
	return result
}
func (l *Library) runtimePackages() map[string]Package {
	p := aiPackages()
	for id, m := range l.libraryModels() {
		p[id] = m
	}
	return p
}
func libraryModelID(id string) bool {
	return strings.HasPrefix(id, "ai-library-model-") && len(id) == len("ai-library-model-")+64
}
