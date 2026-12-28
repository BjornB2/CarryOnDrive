package library

import (
	"encoding/json"
	"os"
	"testing"
)

func TestCADBatchRegistry(t *testing.T) {
	if _, e := os.Stat(solidSkillCLI); e != nil {
		t.Skip("requires SolidCraft")
	}
	for _, raw := range []string{
		`{"commands":[{"command":"solid.box","params":{"width":11,"length":10,"height":3,"operation":"join","targets":["A"]}}]}`,
		`{"commands":[{"command":"sketch.create","params":{"plane":"XY"}},{"command":"sketch.line","params":{"points":[[2,1],[9,4],[12,3],[2,1]]}},{"command":"sketch.finish","params":{}},{"command":"solid.extrude","params":{"distance":6}}]}`,
	} {
		b, e := cadValidateBatch(raw)
		if e != nil {
			t.Fatal(e)
		}
		var v struct {
			Rollback bool
			Commands []any
		}
		if json.Unmarshal(b, &v) != nil || !v.Rollback || len(v.Commands) == 0 {
			t.Fatal(string(b))
		}
	}
	for _, raw := range []string{
		`{"commands":[{"command":"file.save","params":{}}]}`,
		`{"commands":[{"command":"solid.remove","params":{}}]}`,
		`{"commands":[{"command":"run_script","params":{"source":""}}]}`,
		`{"commands":[{"command":"solid.box","params":{"height":5}}]}`,
		`{"commands":[{"command":"solid.box","params":{"width":11,"length":10,"height":3,"operation":"cut"}}]}`,
		`{"commands":[{"command":"sketch.create","params":{"file":"a"}}]}`,
		`{"commands":[{"command":"sketch.create","params":{}}],"rollback":false}`,
	} {
		if _, e := cadValidateBatch(raw); e == nil {
			t.Fatal(raw)
		}
	}
}
func TestCADReadsAreRestricted(t *testing.T) {
	for _, name := range []string{"batch", "run_script", "call_command", "assistant_send"} {
		if _, e := cadRead(t.Context(), "", name, nil); e == nil {
			t.Fatal(name)
		}
	}
}

func TestCADRoundNestedFaces(t *testing.T) {
	face := cadData{"plane_normal": []any{1e-14, float64(1), float64(0)}}
	cadRound(cadData{"bodies": []cadData{{"planes": []cadData{face}}}})
	if face["plane_normal"].([]any)[0] != float64(0) {
		t.Fatal(face)
	}
}
