package library

import (
	"context"
	"io/fs"
	"strings"
	"unicode/utf8"
)

// Geometry only. This model never receives tool handles, file paths or permission to run commands.
const cadPlanSystem = `You are a CAD feature extractor. Read the user request in any language. Return one valid JSON object, no prose.
For rectangular panels sharing an origin, use these keys:
faces: array of unique plane names. One entry per physical panel. XY is the base, XZ the upright back, YZ the side. Infer the number of perpendicular panels from the requested shape. A flat sheet has one plane. A right-angle profile has two perpendicular planes. A three-sided corner has three.
width, depth: the two outside dimensions of each face in mm.
thickness: material gauge in mm.
count: integer number of through holes PER PANEL, zero if absent.
pattern: "horizontal", "vertical", "diagonal" or "none".
diameter: hole size in mm. pitch: distance between adjacent hole centres in mm. Use 0 for each unspecified value, never guess.
Only output these eight keys. Do not compute coordinates. Preserve all specified dimensions. If revising an existing specification, copy unchanged fields. For unsupported geometry or missing panel dimensions return {}.`

func cadQuestion(question string) Question {
	return Question{Mode: "chat", Question: question, internalPrompt: metadataPrompt(cadPlanSystem, question), cadPlan: true}
}

// CADPlan returns an untrusted proposal for validation by the caller. A malformed
// reply is retained for diagnostics; never pass it to the executor.
func (w *Kiwix) CADPlan(ctx context.Context, question string) (string, error) {
	if strings.TrimSpace(question) == "" || !utf8.ValidString(question) || utf8.RuneCountInString(question) > 6000 {
		return "", fs.ErrInvalid
	}
	reply, err := w.askStream(ctx, cadQuestion(question), nil)
	reply = strings.TrimSpace(reply)
	if strings.HasPrefix(reply, "\x60\x60\x60") && strings.HasSuffix(reply, "\x60\x60\x60") {
		if _, body, ok := strings.Cut(reply, "\n"); ok {
			reply = strings.TrimSpace(strings.TrimSuffix(body, "\x60\x60\x60"))
		}
	}
	return reply, err
}
