package library

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCADSkillRanking(t *testing.T) {
	text := strings.Repeat("ø", 480)
	guide := cadGuide{name: "editing", body: "# Test\n\n" + strings.Repeat("- foo.commands "+text+"\n", 15) + "| alpha.beta | test |\n" + "\x60\x60\x60\nalpha.beta({value: 7})\n\x60\x60\x60\n- unrelated"}
	s := cadRankGuides([]cadGuide{guide}, "alpha.beta")
	if !strings.Contains(s, "alpha.beta") || strings.Contains(s, "unrelated") || !strings.Contains(s, "```\nalpha.beta({value: 7})\n```") {
		t.Fatal(s)
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > cadExcerptLimit {
		t.Fatal("budget")
	}
}
func TestCADInstalledSkills(t *testing.T) {
	if _, err := os.Stat(solidSkillCLI); os.IsNotExist(err) {
		t.Skip("SolidCraft is not installed")
	}
	s, err := cadSkills(t.Context(), "sketch.create sketch.line solid.extrude inspect.measure")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"[checking]", "[editing]", "[modeling]", "sketch.line", "solid.extrude", "sketch.create"} {
		if !strings.Contains(s, part) {
			t.Errorf("missing %s: %s", part, s)
		}
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > cadExcerptLimit {
		t.Fatal("budget")
	}
}

func TestCADSkillSearchMatchesCommandComponentsAndKeepsWholeExamples(t *testing.T) {
	code := "```typescript\nconst part = solid.revolve({axis: \"Z\", angle: 270});\ncheck(part.ok, \"verify generated shape\");\n```"
	guide := cadGuide{name: "modeling", body: "# Modeling\n## Overview\nPlan the work, use the existing tools, then inspect the result.\n## Operation reference\n" + code + "\n## Unrelated\n```typescript\nconst other = sketch.line({point: [1,2]});\n```"}
	got := cadRankGuides([]cadGuide{guide}, "revolve a selected closed profile")
	if !strings.Contains(got, code) {
		t.Fatalf("complete example missing: %s", got)
	}
	if !strings.Contains(got, "Plan the work") {
		t.Fatal("core workflow missing")
	}
	if strings.Contains(got, "sketch.line") {
		t.Fatal("irrelevant example included")
	}
	if strings.Count(got, "```")%2 != 0 {
		t.Fatal("partial code fence")
	}
	if !cadTokens("document.cmd.solid.revolve()")["solid.revolve"] {
		t.Fatal("qualified command ID not searchable")
	}
}
func TestCADSkillDoesNotTruncateFencedSyntax(t *testing.T) {
	guide := cadGuide{name: "modeling", body: "# Modeling\n## Overview\nBuild and inspect.\n## Reference\n```json\n" + strings.Repeat("sample.command ", cadExcerptLimit) + "\n```"}
	got := cadRankGuides([]cadGuide{guide}, "sample.command")
	if strings.Contains(got, "sample.command") || strings.Contains(got, "```") {
		t.Fatal("oversized example was partially included")
	}
	if !strings.Contains(got, "Build and inspect.") {
		t.Fatal("core workflow disappeared")
	}
}
