package library

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Continuations remain bound to a session/server and never grant execution rights.
type mcpWork struct {
	mu          sync.Mutex
	session     string
	server      MCPServer
	input, docs string
	steps       []mcpCommandStep
	registry    map[string]json.RawMessage
	at          int
	issued      bool
	history     []json.RawMessage
	pending     json.RawMessage
	expires     time.Time
	failures    int
	repairs     int
	replans     int
}

var mcpWorks = struct {
	sync.Mutex
	items map[string]*mcpWork
}{items: map[string]*mcpWork{}}

func (w *Kiwix) startMCPSteps(ctx context.Context, session string, s MCPServer, input, docs, design string, steps []mcpCommandStep, registry map[string]json.RawMessage) (MCPPlanResult, error) {
	if len(steps) == 0 || len(steps) > 24 {
		return MCPPlanResult{}, errors.New("empty or excessive plan")
	}
	token := rand.Text()
	work := &mcpWork{session: session, server: s, input: input, docs: docs, steps: steps, registry: registry, expires: time.Now().Add(30 * time.Minute)}
	mcpWorks.Lock()
	for k, v := range mcpWorks.items {
		if time.Now().After(v.expires) {
			delete(mcpWorks.items, k)
		}
	}
	mcpWorks.items[token] = work
	mcpWorks.Unlock()
	return w.continueMCPSteps(ctx, session, MCPPlanRequest{Continue: token})
}
func (w *Kiwix) continueMCPSteps(ctx context.Context, session string, req MCPPlanRequest) (out MCPPlanResult, err error) {
	mcpWorks.Lock()
	work := mcpWorks.items[req.Continue]
	mcpWorks.Unlock()
	if work == nil || work.session != session {
		return out, errors.New("unknown continuation")
	}
	work.mu.Lock()
	defer work.mu.Unlock()
	if time.Now().After(work.expires) {
		return out, errors.New("expired continuation")
	}
	rows, e := w.l.mcpServers()
	if e != nil {
		return out, e
	}
	found := false
	for _, s := range rows {
		if s == work.server && s.Enabled {
			found = true
		}
	}
	if !found {
		return out, errors.New("server changed")
	}
	out.Server = &work.server
	out.Continue = req.Continue
	design, e := cadRead(ctx, work.server.URL, "inspect_design", json.RawMessage(`{"measure":true}`))
	if e != nil {
		return out, e
	}
	out.Design = design
	if work.issued {
		var status struct {
			OK         bool
			Error      any
			RolledBack bool `json:"rolled_back"`
		}
		if json.Unmarshal([]byte(req.Result), &status) != nil || !status.OK {
			work.failures++
			failedTask := ""
			if work.at < len(work.steps) {
				failedTask = work.steps[work.at].ID
			}
			if work.replans < 2 && (work.failures >= 2 || !mcpErrorNamesField(work.registry[failedTask], mcpErrorText(req.Result))) {
				_ = w.replanMCPRemaining(ctx, work, design, mcpErrorText(req.Result))
			}
			if work.failures >= 3 {
				out.Done = true
				out.Message = "SolidCraft kon deze stap niet uitvoeren. Eerdere stappen blijven zichtbaar. " + cadClip(req.Result, 700)
				return out, nil
			}
		} else {
			work.history = append(work.history, work.pending)
			work.at++
			work.failures = 0
		}
		work.issued = false
	}
	if work.at >= len(work.steps) {
		var audit struct {
			Complete        bool
			Summary, Repair string
		}
		history, _ := json.Marshal(work.history)
		schema := json.RawMessage(`{"type":"object","properties":{"complete":{"type":"boolean"},"summary":{"type":"string"},"repair":{"type":"string"}},"required":["complete","summary","repair"],"additionalProperties":false}`)
		err := w.mcpStructured(ctx, `Compare the user's requested features and dimensions against the actual measured SolidCraft design and commands that really executed. Check all requested finishing details, dimensions, and connectedness. A tool success alone is not proof. Report complete only if the evidence supports every requested feature. Explain in the user's language which checks passed and which remain unverified. If a geometric defect is evident describe only the required correction in repair; otherwise repair is empty. Never invent measurements or claim an unverified feature.`, work.input+"\nActual measured design:\n"+cadClip(design, 11000)+"\nExecuted commands:\n"+cadClip(string(history), 8500), schema, &audit)
		if err != nil {
			out.Done = true
			out.Message = "De stappen zijn uitgevoerd. De eindcontrole kon het resultaat niet bevestigen. Controleer het ontwerp. " + cadClip(design, 3500)
			return out, nil
		}
		if !audit.Complete && audit.Repair != "" && work.repairs < 2 {
			var fixes []mcpCommandStep
			_, err = w.mcpCommandDocs(ctx, work.input+"\nExisting design must be preserved. Only plan corrective operations for: "+audit.Repair+"\nMeasured design: "+cadClip(design, 5000), work.registry, &fixes)
			if err == nil && len(fixes) > 0 && len(work.steps)+len(fixes) <= 24 {
				work.steps = append(work.steps, fixes...)
				work.repairs++
			} else {
				out.Done = true
				out.Message = "Het ontwerp is nog niet volledig bevestigd. " + audit.Summary
				return out, nil
			}
		} else {
			out.Done = true
			if audit.Complete {
				out.Message = audit.Summary
			} else {
				out.Message = "Het ontwerp is nog niet volledig bevestigd. " + audit.Summary
			}
			mcpWorks.Lock()
			delete(mcpWorks.items, req.Continue)
			mcpWorks.Unlock()
			return out, nil
		}
	}
	for preparation := 0; preparation < 3; preparation++ {
		step := work.steps[work.at]
		history, _ := json.Marshal(work.history)
		stepDocs := work.docs
		if installed, e := cadSkills(ctx, step.ID+" "+step.Task); e == nil && installed != "" {
			stepDocs = installed
		}
		input := work.input + "\nMeasured actual design: " + cadClip(design, 4000) + "\nCompleted commands: " + cadClip(string(history), 5000) + "\nInstalled skill reference for this operation:\n" + stepDocs
		if work.failures > 0 {
			input = "ACTUAL TOOL FAILURE: " + mcpErrorText(req.Result) + "\nRejected parameters: " + cadClip(string(work.pending), 3500) + "\nCorrect that specific failure and preserve valid intent.\n" + input
		}
		registry := work.registry
		if work.failures > 0 {
			registry = map[string]json.RawMessage{}
			for k, v := range work.registry {
				registry[k] = v
			}
			registry[step.ID] = mcpRetrySchema(registry[step.ID], mcpErrorText(req.Result))
		}
		args, e := w.planSteps(ctx, []mcpCommandStep{step}, registry, input)
		if e != nil {
			if preparation < 2 && work.replans < 2 && w.replanMCPRemaining(ctx, work, design, e.Error()) == nil {
				continue
			}
			out.Done = true
			out.Message = fmt.Sprintf("Stap %d kon niet worden voorbereid. Eerdere stappen blijven zichtbaar. %s", work.at+1, cadClip(e.Error(), 500))
			return out, nil
		}
		if e = mcpValidateCommands(work.registry, args); e != nil {
			return out, e
		}
		work.pending = args
		work.issued = true
		out.Name = "batch"
		out.Arguments = args
		out.Stage = fmt.Sprintf("%d / %d · %s", work.at+1, len(work.steps), step.Task)
		return out, nil

	}
	return out, errors.New("preparation limit reached")
}

func mcpItemSchema(raw json.RawMessage) json.RawMessage {
	var item map[string]any
	json.Unmarshal(raw, &item)
	defs := item["$defs"]
	delete(item, "$defs")
	delete(item, "$schema")
	root := map[string]any{"type": "object", "properties": map[string]any{"items": map[string]any{"type": "array", "minItems": 1, "maxItems": 24, "items": item}}, "required": []string{"items"}, "additionalProperties": false}
	if defs != nil {
		root["$defs"] = defs
	}
	b, _ := json.Marshal(root)
	return b
}
func mcpSchemaNotes(raw json.RawMessage) string {
	var def struct {
		Description string
		Required    []string
		Properties  map[string]json.RawMessage
	}
	json.Unmarshal(raw, &def)
	v := map[string]any{"description": cadClip(def.Description, 450), "required": def.Required}
	fields := map[string]any{}
	for k, p := range def.Properties {
		var x map[string]any
		json.Unmarshal(p, &x)
		if d, ok := x["description"].(string); ok {
			x["description"] = cadClip(d, 210)
		}
		delete(x, "default")
		fields[k] = x
	}
	v["fields"] = fields
	b, _ := json.Marshal(v)
	return string(b)
}

func mcpErrorText(raw string) string {
	var v map[string]any
	if json.Unmarshal([]byte(raw), &v) == nil {
		if e, ok := v["error"].(string); ok {
			return mcpErrorText(e)
		}
		if failed, ok := v["failed"].(map[string]any); ok {
			if e, ok := failed["error"].(string); ok {
				return cadClip(e, 2000)
			}
		}
	}
	return cadClip(raw, 2000)
}

// Tool errors can strengthen presence/type requirements; they never invent fields.
func mcpRetrySchema(raw json.RawMessage, message string) json.RawMessage {
	lower := strings.ToLower(message)
	if !strings.Contains(lower, "must be") && !strings.Contains(lower, "required") && !strings.Contains(lower, "missing") {
		return raw
	}
	var schema map[string]any
	if json.Unmarshal(raw, &schema) != nil {
		return raw
	}
	props, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]any)
	mentions := regexp.MustCompile("[`\"]([a-zA-Z_][a-zA-Z0-9_]*)[`\"]").FindAllStringSubmatch(message, -1)
	for _, m := range mentions {
		p, ok := props[m[1]].(map[string]any)
		if !ok {
			continue
		}
		present := false
		for _, r := range required {
			if r == m[1] {
				present = true
			}
		}
		if !present {
			required = append(required, m[1])
		}
		if strings.Contains(message, "must be") {
			if a, ok := p["anyOf"].([]any); ok {
				var keep []any
				for _, x := range a {
					if o, ok := x.(map[string]any); !ok || o["type"] != "null" {
						keep = append(keep, x)
					}
				}
				p["anyOf"] = keep
			}
			if a, ok := p["type"].([]any); ok {
				var keep []any
				for _, x := range a {
					if x != "null" {
						keep = append(keep, x)
					}
				}
				p["type"] = keep
			}
		}
	}
	schema["required"] = required
	b, e := json.Marshal(schema)
	if e != nil {
		return raw
	}
	return b
}

func mcpErrorNamesField(raw json.RawMessage, message string) bool {
	var schema struct{ Properties map[string]json.RawMessage }
	json.Unmarshal(raw, &schema)
	for _, m := range regexp.MustCompile("[`\"]([a-zA-Z_][a-zA-Z0-9_]*)[`\"]").FindAllStringSubmatch(message, -1) {
		if _, ok := schema.Properties[m[1]]; ok {
			return true
		}
	}
	return false
}
func (w *Kiwix) replanMCPRemaining(ctx context.Context, work *mcpWork, design, problem string) error {
	if work.replans >= 2 {
		return errors.New("replan limit reached")
	}
	work.replans++
	remaining, _ := json.Marshal(work.steps[work.at:])
	completed, _ := json.Marshal(work.history)
	input := "The current approach failed: " + cadClip(problem, 2000) + "\nFailed proposal: " + cadClip(string(work.pending), 2500) + "\nActual existing design: " + cadClip(design, 5000) + "\nAlready completed commands: " + cadClip(string(completed), 3500) + "\nStill requested work: " + cadClip(string(remaining), 5000) + "\nOriginal request: " + work.input
	input += "\nReplan ONLY the unmet work. Preserve existing geometry and completed features. You may insert missing prerequisites or choose another available operation. Do not retry an approach that needs geometry that does not exist. Use the actual installed command registry and actual measured design. Do not recreate completed features."
	var replacement []mcpCommandStep
	registry := map[string]json.RawMessage{}
	for k, v := range work.registry {
		registry[k] = v
	}
	if _, e := w.mcpCommandDocs(ctx, input, registry, &replacement); e != nil {
		return e
	}
	if e := mcpReplaceRemaining(work, replacement); e != nil {
		return e
	}
	work.registry = registry
	work.failures = 0
	work.pending = nil
	return nil
}
func mcpReplaceRemaining(work *mcpWork, replacement []mcpCommandStep) error {
	if work.at < 0 || work.at > len(work.steps) || len(replacement) == 0 || work.at+len(replacement) > 24 {
		return errors.New("invalid replacement plan")
	}
	next := append([]mcpCommandStep{}, work.steps[:work.at]...)
	next = append(next, replacement...)
	work.steps = next
	return nil
}
