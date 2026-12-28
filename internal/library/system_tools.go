package library

import (
	"carryondrive/internal/uilocale"
	"context"
	"encoding/json"
	"io/fs"
	"strings"
)

// No paths, model-selected commands, network targets or identifiers.
func systemTools() []nativeTool {
	var out []nativeTool
	for _, item := range []struct{ name, desc string }{
		{"clock", "Read the computer's current local date, time and time zone."},
		{"storage", "Read free, used and total disk space on the CarryOn USB drive."},
		{"system", "Read operating system, CPU architecture and total installed RAM of this computer."},
	} {
		out = append(out, nativeTool{"function", nativeToolSpec{Name: item.name, Description: item.desc, Parameters: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}}})
	}
	return out
}
func factRule(kind string) toolRule {
	return toolRule{effect: toolReadFact, validate: func(_ string, args json.RawMessage) (string, error) {
		var fields map[string]json.RawMessage
		if json.Unmarshal(args, &fields) != nil || fields == nil || len(fields) != 0 {
			return "", fs.ErrInvalid
		}
		return kind, nil
	}}
}
func allowedFact(kind string, args json.RawMessage) bool {
	rule, ok := localTools.rules[kind]
	if !ok || rule.effect != toolReadFact {
		return false
	}
	action, review, e := localTools.prepare("", "", kind, args)
	return e == nil && review == nil && action == kind
}

type SystemRequest struct{ Kind, Language, Question string }

func (w *Kiwix) ReadSystem(ctx context.Context, r SystemRequest) (string, string, error) {
	if !uilocale.Valid(r.Language) {
		return "", "", fs.ErrInvalid
	}
	kind, route := r.Kind, "direct"
	if w.l.aiOptions().DisableSystemFacts {
		return "", "", fs.ErrPermission
	}
	if kind == "auto" {
		if strings.TrimSpace(r.Question) == "" || len(r.Question) > 512 {
			return "", "", fs.ErrInvalid
		}
		if err := w.PauseAIIndex(ctx); err != nil {
			return "", "", err
		}
		q := Question{Mode: "chat", Language: r.Language, Question: r.Question, systemTools: true}
		var err error
		kind, err = w.askStream(ctx, q, nil)
		if err != nil {
			return "", "", err
		}
		if kind == "NONE" {
			return "", "none", nil
		}
		route = "native"
	} else if r.Question != "" {
		return "", "", fs.ErrInvalid
	}
	if !allowedFact(kind, json.RawMessage("{}")) {
		return "", "", fs.ErrPermission
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if w.l.aiOptions().DisableSystemFacts {
		return "", "", fs.ErrPermission
	}
	text, err := w.l.SystemFacts(kind, r.Language)
	return text, route, err
}
