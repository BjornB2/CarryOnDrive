package library

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Read the guides of the installed SolidCraft version. The model never supplies
// filenames, executable paths, command arguments or shell text.
const solidSkillCLI = "/Applications/SolidCraft.app/Contents/MacOS/solidcraft-cli"
const cadExcerptLimit = 5000

type cadGuide struct{ name, file, body string }

func cadSkills(ctx context.Context, query string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	guides := []cadGuide{
		{name: "modeling"},
		{name: "editing"},
		{name: "checking"},
		{name: "modeling", file: "reference.md"},
		{name: "checking", file: "reference/check-loop.md"},
	}
	for i, g := range guides {
		args := []string{"skill", "solidcraft-" + g.name}
		if g.file != "" {
			args = append(args, g.file)
		}
		data, err := solidOutput(ctx, args...)
		if err != nil {
			return "", fmt.Errorf("SolidCraft skill %s: %w", g.name, err)
		}
		if len(data) == 0 || len(data) > 1<<20 {
			return "", fmt.Errorf("unexpected SolidCraft skill size: %s", g.name)
		}
		guides[i].body = string(data)
	}
	return cadRankGuides(guides, query), nil
}

var cadWord = regexp.MustCompile(`[\p{L}][\p{L}\p{N}_]*(?:\.[\p{L}\p{N}_]+)*`)

// Command names are searchable both as complete IDs and by their components.
// This also recognizes the same API behind prefixes in installed code examples.
func cadTokens(text string) map[string]bool {
	out := map[string]bool{}
	for _, word := range cadWord.FindAllString(strings.ToLower(text), -1) {
		pieces := strings.Split(word, ".")
		for i := range pieces {
			suffix := strings.Join(pieces[i:], ".")
			if len(suffix) >= 3 {
				out[suffix] = true
			}
			if len(pieces[i]) >= 3 {
				out[pieces[i]] = true
			}
		}
	}
	return out
}
func cadRankGuides(guides []cadGuide, query string) string {
	terms := cadTokens(query)
	// Grammar words do not identify a modeling operation.
	for _, word := range []string{"the", "and", "with", "from", "into", "this", "that", "then", "for", "only", "using", "create", "make", "add", "must", "should", "what", "will", "use"} {
		delete(terms, word)
	}
	type excerpt struct {
		name, text   string
		score, index int
		code         bool
	}
	var pool []excerpt
	add := func(g cadGuide, section, text string, code bool, index int) {
		if strings.TrimSpace(text) == "" {
			return
		}
		low := strings.ToLower(text)
		words := cadTokens(section + " " + text)
		score := 0
		for word := range terms {
			if words[word] {
				score += 7
				if strings.Contains(word, ".") {
					score += 80
				}
			}
		}
		// Retain the installed skill's basic workflow even across language boundaries.
		if g.file == "" && strings.Contains(strings.ToLower(section), "overview") {
			score += 65
		}
		if g.file == "" && strings.Contains(strings.ToLower(section), "before the first call") {
			score += 35
		}
		if g.file == "" && (strings.Contains(low, "build, check, fix") || strings.Contains(low, "stages:") || strings.Contains(low, "failures:") || strings.Contains(low, "each stage:")) {
			score += 75
		}
		if g.file == "reference.md" && (strings.HasPrefix(strings.TrimSpace(low), "- lengths are") || strings.Contains(strings.ToLower(section), "sketch planes") && strings.HasPrefix(strings.TrimSpace(text), "|")) {
			score += 70
		}
		if g.name == "checking" && strings.Contains(low, "run the checks") {
			score += 70
		}
		if g.name == "editing" && strings.Contains(low, "inspect_design") {
			score += 50
		}
		// A matched fenced example is useful only as a whole; never truncate syntax.
		if code {
			if score == 0 {
				return
			}
			score += 25
		}
		if score > 0 {
			pool = append(pool, excerpt{g.name, text, score, index, code})
		}
	}
	index := 0
	for _, g := range guides {
		section := ""
		fence := ""
		var block []string
		for _, line := range strings.Split(g.body, "\n") {
			trim := strings.TrimSpace(line)
			if fence != "" {
				block = append(block, line)
				if strings.HasPrefix(trim, fence) {
					add(g, section, strings.Join(block, "\n"), true, index)
					index++
					fence = ""
					block = nil
				}
				continue
			}
			if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
				fence = trim[:3]
				block = []string{line}
				continue
			}
			if strings.HasPrefix(trim, "#") {
				section = trim
				continue
			}
			if section == "" || trim == "" || strings.HasPrefix(trim, "|--") {
				continue
			}
			add(g, section, line, false, index)
			index++
		}
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].score > pool[j].score })
	var out strings.Builder
	seen := map[string]bool{}
	remaining := cadExcerptLimit
	for _, p := range pool {
		if seen[p.text] {
			continue
		}
		row := "[" + p.name + "] " + p.text + "\n"
		n := len([]rune(row))
		if n > remaining {
			continue
		}
		seen[p.text] = true
		out.WriteString(row)
		remaining -= n
	}
	return out.String()
}
