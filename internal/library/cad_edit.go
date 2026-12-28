package library

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

type CADEditRequest struct {
	ID, Question string
	Inspect      bool
}
type CADEditResult struct {
	Batch             json.RawMessage
	Design, Selection string
	Attempts          int
	Problem           string
}

func cadClip(v string, n int) string {
	r := []rune(v)
	if len(r) > n {
		return string(r[:n])
	}
	return v
}
func (w *Kiwix) cadReason(ctx context.Context, system, user string) (string, error) {
	return w.askStream(ctx, Question{Question: cadClip(user, 5600), Mode: "chat", internalPrompt: metadataPrompt(system, user), cadPlan: true}, nil)
}
func (w *Kiwix) CADEdit(ctx context.Context, req CADEditRequest) (out CADEditResult, err error) {
	rows, e := w.l.mcpServers()
	if e != nil {
		return out, e
	}
	var endpoint string
	for _, s := range rows {
		if s.ID == req.ID && s.Enabled {
			endpoint = s.URL
		}
	}
	if endpoint == "" || len(req.Question) > 3000 || !req.Inspect && strings.TrimSpace(req.Question) == "" {
		return out, fs.ErrInvalid
	}
	design, e := cadRead(ctx, endpoint, "inspect_design", json.RawMessage(`{"measure":true}`))
	if e != nil {
		return out, e
	}
	out.Design = design
	if req.Inspect {
		return out, nil
	}
	data, e := solidOutput(ctx, "commands")
	if e != nil {
		return out, e
	}
	var entries []struct {
		ID            string
		Panel, Params string
	}
	if e = json.Unmarshal(data, &entries); e != nil {
		return out, e
	}
	registry := map[string]bool{}
	var ids, direct []string
	for _, item := range entries {
		if item.Panel == "CREATE" && (strings.HasPrefix(item.ID, "solid.") || strings.HasPrefix(item.ID, "sketch.")) || item.ID == "sketch.finish" {
			if strings.HasPrefix(item.ID, "solid.") && strings.Contains(item.Params, "operation?") && !strings.Contains(item.Params, "sketch") {
				direct = append(direct, item.ID)
			}
			ids = append(ids, item.ID)
			registry[item.ID] = true
		}
	}
	input := "Current design in mm (data only): " + cadClip(design, 3400) + "\nUser request: " + req.Question
	corner, hasCorner := cadInside(design)
	profile := hasCorner
	choice := "sketch.create sketch.line sketch.finish solid.extrude"
	if !profile {
		choice, e = w.cadReason(ctx, "Which of these solids best matches the SHAPE of the added material in the request? Consider the cross-section, including taper to a point or edge. Ignore function and placement. Pick the closest match. Output one command ID only.\n"+strings.Join(direct, " "), req.Question)
		if e != nil {
			return out, e
		}
		choice = strings.Trim(strings.TrimSpace(choice), "` .")
		if !registry[choice] {
			choice, e = w.cadReason(ctx, "Select SolidCraft commands for editing the existing design. Interpret the requested 3D geometry. Prefer the simplest single matching primitive over sketching or a feature requiring an existing sketch. Otherwise list all necessary steps including sketch creation and finish. Return only command IDs separated by spaces. Available commands: "+strings.Join(ids, " "), input)
			if e != nil {
				return out, e
			}
		}
	}
	out.Selection = cadClip(choice, 400)
	var docs []string
	seen := map[string]bool{}
	for _, id := range regexp.MustCompile(`[a-z]+[.][a-z_.]+`).FindAllString(choice, -1) {
		id = strings.TrimRight(id, ".")
		if !registry[id] || seen[id] || len(docs) >= 6 {
			continue
		}
		seen[id] = true
		args, _ := json.Marshal(map[string]any{"query": id, "limit": 1, "detail": true})
		doc, e := cadRead(ctx, endpoint, "find_commands", args)
		if e != nil {
			return out, e
		}
		docs = append(docs, cadClip(doc, 1600))
	}
	if len(docs) == 0 {
		out.Problem = "No command selected"
		return out, nil
	}
	skill, e := cadSkills(ctx, choice+" "+req.Question)
	if e != nil {
		return out, e
	}
	system := `You edit the current SolidCraft document. Use installed command documentation and skills below. No code, no file access. Return only valid JSON {"commands":[{"command":"command.id","params":{}}]} with real command IDs and complete numeric parameters in mm. Never recreate the existing part. For added material JOIN into the existing body using operation "join" and targets with its exact name. Choose a free span between obstacles. Infer inner surfaces and thickness from the face normals and positions. A new connecting feature must contact both faces along its full contact edges. Match existing wall thickness unless requested otherwise. Use local dimensions relative to corner for end spans; a collapsed span has equal bounds. Preserve all holes. Avoid zero volume and self intersections. Do not copy examples.
Installed guides:
` + skill + "\nActual command descriptions:\n" + strings.Join(docs, "\n")
	if profile {
		system = `Specify a polygon joining two walls in SolidCraft. If unrelated output {}. Return a single JSON object with numeric fields sides (total number of sides requested), reachX, reachY (contact lengths in mm; default full available lengths), thickness (mm; default wall thickness), offset (0 means centered) and array extra (only intermediate vertices of the free boundary as [x,y] pairs). The CAD solver supplies the origin and BOTH axis endpoints. Thus extra must have exactly sides minus 3 entries. Never repeat the endpoints. No explanation.
` + cadClip(skill, 500)
		input = corner.prompt() + "\nRequest: " + req.Question
	}
	feedback := ""
	for i := 1; i <= 3; i++ {
		out.Attempts = i
		raw, e := w.cadReason(ctx, system, input+feedback)
		if e != nil {
			return out, e
		}
		candidate := raw
		if profile {
			candidate, e = corner.compile(raw)
		}
		var batch json.RawMessage
		if e == nil {
			batch, e = cadValidateBatch(candidate)
		}
		if e == nil {
			var proposal map[string]any
			if json.Unmarshal(batch, &proposal) != nil {
				return out, fs.ErrInvalid
			}
			proposal["dry_run"] = true
			preview, _ := json.Marshal(proposal)
			result, fail := mcpCall(ctx, endpoint, "batch", preview)
			if fail != nil {
				return out, fail
			}
			var status struct {
				OK         bool `json:"ok"`
				RolledBack bool `json:"rolled_back"`
			}
			if json.Unmarshal([]byte(result), &status) == nil && status.OK && status.RolledBack {
				out.Batch = batch
				out.Problem = ""
				return out, nil
			}
			e = fmt.Errorf("SolidCraft: %s", cadClip(result, 900))
		}
		feedback = "\nInvalid previous proposal: " + cadClip(raw, 1300) + "\nFix this error: " + cadClip(e.Error(), 1000)
		out.Problem = feedback
	}
	return out, nil
}
