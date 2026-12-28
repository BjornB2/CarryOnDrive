package library

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type cadData = map[string]any

func cadFields(in cadData, keys ...string) cadData {
	out := cadData{}
	for _, k := range keys {
		if v, ok := in[k]; ok && v != nil {
			out[k] = v
		}
	}
	return out
}
func cadRound(v any) any {
	switch x := v.(type) {
	case float64:
		return math.Round(x*1e5) / 1e5
	case []cadData:
		for _, row := range x {
			cadRound(row)
		}
	case []any:
		for i, a := range x {
			x[i] = cadRound(a)
		}
	case cadData:
		for k, a := range x {
			x[k] = cadRound(a)
		}
	}
	return v
}
func cadRead(ctx context.Context, url string, name string, args json.RawMessage) (string, error) {
	var params cadData
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	if len(args) > 4096 || json.Unmarshal(args, &params) != nil || params == nil || params["document"] != nil {
		return "", fs.ErrInvalid
	}
	switch name {
	case "find_commands", "body_topology", "measure":
		return mcpCall(ctx, url, name, args)
	case "inspect_design":
	default:
		return "", fs.ErrPermission
	}
	str, e := mcpCall(ctx, url, name, json.RawMessage(`{"measure":true}`))
	if e != nil {
		return "", e
	}
	var d cadData
	if json.Unmarshal([]byte(str), &d) != nil || d == nil {
		return "", fs.ErrInvalid
	}
	out := cadFields(d, "name", "revision", "active_sketch")
	bodies, _ := d["bodies"].([]any)
	out["body_count"] = len(bodies)
	compact := []cadData{}
	for i, body := range bodies {
		if i >= 6 {
			break
		}
		b, _ := body.(cadData)
		c := cadFields(b, "name", "bbox", "volume_mm3", "closed", "faces")
		if i < 2 {
			query, _ := json.Marshal(cadData{"body": b["name"]})
			raw, e := mcpCall(ctx, url, "body_topology", query)
			var topo struct{ Faces []cadData }
			if e == nil && json.Unmarshal([]byte(raw), &topo) == nil {
				planes := []cadData{}
				for _, f := range topo.Faces {
					if f["plane_normal"] != nil && len(planes) < 16 {
						planes = append(planes, cadFields(f, "area", "centroid", "plane_normal"))
					}
				}
				c["planes"] = planes
			}
		}
		compact = append(compact, c)
	}
	out["bodies"] = compact
	raw, e := mcpCall(ctx, url, "call_command", json.RawMessage(`{"id":"inspect.holes","params":{}}`))
	var drill struct{ Holes []cadData }
	if e == nil && json.Unmarshal([]byte(raw), &drill) == nil {
		out["hole_count"] = len(drill.Holes)
		rows := []cadData{}
		for i, h := range drill.Holes {
			if i >= 12 {
				break
			}
			rows = append(rows, cadFields(h, "axis", "center", "diameter", "depth", "through"))
		}
		out["holes"] = rows
	}
	result, e := json.Marshal(cadRound(out))
	return string(result), e
}

// SolidCraft exports ECMAScript Unicode escapes in regex patterns.
// Go's RE2 recognises the same code points as hexadecimal braces.
var cadUnicode = regexp.MustCompile(`\\u([A-Fa-f0-9]{4})`)

func cadRegexes(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			if str, ok := sub.(string); k == "pattern" && ok {
				x[k] = cadUnicode.ReplaceAllString(str, `\x{${1}}`)
			} else {
				cadRegexes(sub)
			}
		}
	case []any:
		for _, sub := range x {
			cadRegexes(sub)
		}
	}
}

func cadValidateBatch(raw string) (json.RawMessage, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 32768 {
		return nil, fs.ErrInvalid
	}
	if strings.HasPrefix(raw, "```") {
		_, raw, _ = strings.Cut(raw, "\n")
		raw = strings.TrimSuffix(raw, "```")
	}
	var batch struct {
		Commands []struct {
			Command string  `json:"command"`
			Params  cadData `json:"params"`
		} `json:"commands"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid([]byte(raw)) || dec.Decode(&batch) != nil || len(batch.Commands) < 1 || len(batch.Commands) > 32 {
		return nil, fs.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	data, e := solidOutput(ctx, "commands", "--schemas")
	if e != nil {
		return nil, e
	}
	var registry []struct {
		ID, Panel string
		Input     json.RawMessage
	}
	if e = json.Unmarshal(data, &registry); e != nil {
		return nil, e
	}
	schemas := map[string]json.RawMessage{}
	for _, item := range registry {
		domain, _, _ := strings.Cut(item.ID, ".")
		if (domain == "solid" || domain == "sketch" || domain == "construct" || domain == "surface") && item.Panel == "CREATE" || item.ID == "sketch.finish" || item.ID == "sketch.chain" || item.ID == "sketch.solve" {
			schemas[item.ID] = item.Input
		}
	}
	for _, cmd := range batch.Commands {
		schema, ok := schemas[cmd.Command]
		if !ok || cmd.Params == nil {
			return nil, fmt.Errorf("unauthorized CAD command %q", cmd.Command)
		}
		if val, ok := cmd.Params["operation"]; ok {
			switch val {
			case "new", "join", "new_body", "newbody", "union", "add":
			default:
				return nil, fmt.Errorf("%s: only additive operations are allowed", cmd.Command)
			}
		}
		var def any
		if json.Unmarshal(schema, &def) != nil {
			return nil, fs.ErrInvalid
		}
		cadRegexes(def)
		compiler := jsonschema.NewCompiler()
		const uri = "urn:carryon:solidcraft:input"
		if e := compiler.AddResource(uri, def); e != nil {
			return nil, e
		}
		validator, e := compiler.Compile(uri)
		if e != nil {
			return nil, e
		}
		if e := validator.Validate(cmd.Params); e != nil {
			return nil, fmt.Errorf("%s: %w", cmd.Command, e)
		}
	}
	return json.Marshal(cadData{"commands": batch.Commands, "rollback": true})
}
