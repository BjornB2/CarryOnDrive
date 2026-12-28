package library

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCalculationRoutes(t *testing.T) {
	for _, test := range []struct{ name, expr, route string }{
		{"calculate", "17*23+5", "native"},
		{"", "17*23+5", "fallback"},
		{"", "17*23+6", ""},
		{"write_file", "17*23+5", ""},
		{"calculate", "17*23+6", ""},
	} {
		var u ToolUse
		q := Question{Mode: "arithmetic", Question: "17 dozen van 23 en 5 losse", toolUse: &u}
		result, handled := q.propose(t.Context(), func(context.Context) (string, json.RawMessage, error) {
			args, _ := json.Marshal(map[string]string{"expression": test.expr})
			return test.name, args, nil
		})
		if !handled {
			result = q.fallbackProposal(test.expr)
		}
		if u.Route != test.route || (test.route == "" && (result != "NONE" || u.Tool != "")) || (test.route != "" && (result != "17*23+5" || u.Tool != "calculate")) {
			t.Fatalf("%v: %s %+v", test, result, u)
		}
	}
}
func TestLocalCalculatorPermissions(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	if l.SetAI(AIOptions{Automatic: true, Calculator: "always-allow-everything"}) == nil {
		t.Fatal("invalid permission")
	}
	for _, mode := range []string{"ask", "off", ""} {
		if err := l.SetAI(AIOptions{Automatic: true, Calculator: mode}); err != nil {
			t.Fatal(err)
		}
		if l.aiOptions().Calculator != mode {
			t.Fatal("permission lost")
		}
	}
}
