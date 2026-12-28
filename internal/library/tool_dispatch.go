package library

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// ToolUse is response metadata only. The client cannot set the selected route.
type ToolUse struct {
	Tool       string `json:"tool,omitempty"`
	Route      string `json:"route,omitempty"`
	Permission string `json:"permission,omitempty"`
}

func (w *Kiwix) AskWithTools(ctx context.Context, q Question, emit func(string) error, use *ToolUse) (string, error) {
	q.toolUse = use
	return w.AskStream(ctx, q, emit)
}

func (q Question) checkedProposal(name string, args json.RawMessage, route string) string {
	expr, err := validateCalculation(q.Question, name, args)
	if err != nil {
		return "NONE"
	}
	if q.toolUse != nil {
		q.toolUse.Tool = name
		q.toolUse.Route = route
	}
	return expr
}

// No tool receives previous messages, retrieved documents, or image content.
// The expression is the sole argument passed to the existing exact calculator.
func (q Question) propose(ctx context.Context, call func(context.Context) (string, json.RawMessage, error)) (string, bool) {
	if q.Mode != "arithmetic" && !q.systemTools && !q.readerTools {
		return "", false
	}
	turn, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	name, args, err := call(turn)
	if ctx.Err() != nil {
		return "", false
	}
	if q.readerTools {
		if err != nil || name != "search_library" {
			return "NONE", true
		}
		term, review, e := localTools.prepare("", q.Question, name, args)
		if e != nil || review != nil {
			return "NONE", true
		}
		return term, true
	}
	if q.systemTools {
		if err != nil || !allowedFact(name, args) {
			return "NONE", true
		}
		return name, true
	}
	if err != nil || name == "" {
		return "", false
	}
	return q.checkedProposal(name, args, "native"), true
}
func (q Question) fallbackProposal(text string) string {
	args, _ := json.Marshal(map[string]string{"expression": strings.TrimSpace(text)})
	return q.checkedProposal("calculate", args, "fallback")
}
