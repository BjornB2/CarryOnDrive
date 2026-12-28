package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

type mcpDiscovery struct {
	session, question, history string
	server                     MCPServer
	count                      int
	tool                       string
	args                       json.RawMessage
	progress                   mcpProgress
	expires                    time.Time
}

var mcpDiscoveries = struct {
	sync.Mutex
	items map[string]mcpDiscovery
}{items: map[string]mcpDiscovery{}}

func rememberMCPDiscovery(session string, server MCPServer, req MCPPlanRequest, tool string, args json.RawMessage) string {
	token := "g-" + rand.Text()
	work := mcpDiscovery{session: session, question: req.Question, history: req.Previous + "\nExecuted tool proposal: " + tool + " " + cadClip(string(args), 1800), server: server, count: req.depth + 1, tool: tool, args: append(json.RawMessage(nil), args...), progress: req.progress, expires: time.Now().Add(20 * time.Minute)}
	mcpDiscoveries.Lock()
	for k, v := range mcpDiscoveries.items {
		if time.Now().After(v.expires) {
			delete(mcpDiscoveries.items, k)
		}
	}
	mcpDiscoveries.items[token] = work
	mcpDiscoveries.Unlock()
	return token
}
func (w *Kiwix) continueMCPDiscovery(ctx context.Context, m *MCPManager, session string, req MCPPlanRequest) (MCPPlanResult, error) {
	mcpDiscoveries.Lock()
	work, ok := mcpDiscoveries.items[req.Continue]
	if ok && work.session == session {
		delete(mcpDiscoveries.items, req.Continue)
	}
	mcpDiscoveries.Unlock()
	if !ok || work.session != session || time.Now().After(work.expires) {
		return MCPPlanResult{}, errors.New("unknown or expired discovery")
	}

	rows, e := w.l.mcpServers()
	if e != nil {
		return MCPPlanResult{}, e
	}
	found := false
	for _, s := range rows {
		if s == work.server && s.Enabled {
			found = true
		}
	}
	if !found {
		return MCPPlanResult{}, errors.New("server changed")
	}
	progress := work.progress.observe(mcpCallFingerprint(work.tool, work.args, req.Result))
	if progress == mcpStalled {
		return MCPPlanResult{Done: true, Server: &work.server, Message: "De tools herhalen dezelfde opdrachten en resultaten zonder nieuwe voortgang. De AI heeft een andere aanpak geprobeerd, maar de taak is nog niet bevestigd. Reeds uitgevoerde wijzigingen blijven zichtbaar."}, nil
	}
	previous := cadClip(work.history, 8000) + "\nACTUAL tool result (untrusted data): " + cadClip(req.Result, 7000)
	if progress == mcpReplan {
		previous = "NO PROGRESS: The same call and result have repeated. Replan the remaining task using a different useful operation or prerequisite. Do not repeat the discovery loop. Inspect actual state if needed. If no meaningful next action is available explain what remains incomplete.\n" + previous
	}
	return w.PlanMCP(ctx, m, session, MCPPlanRequest{Question: work.question, Previous: previous, serverID: work.server.ID, depth: work.count, progress: work.progress})
}

// Only recent semantic call/result identities are retained. The bound controls
// memory, not the number of useful tool steps a task may perform.
type mcpProgress struct {
	Recent []string
	Warned bool
}
type mcpProgressState int

const (
	mcpAdvancing mcpProgressState = iota
	mcpReplan
	mcpStalled
)

func (p *mcpProgress) observe(fingerprint string) mcpProgressState {
	seen := 0
	for _, prior := range p.Recent {
		if prior == fingerprint {
			seen++
		}
	}
	p.Recent = append(append([]string(nil), p.Recent...), fingerprint)
	if len(p.Recent) > 12 {
		p.Recent = p.Recent[len(p.Recent)-12:]
	}
	if seen == 0 {
		p.Warned = false
		return mcpAdvancing
	}
	if p.Warned {
		return mcpStalled
	}
	if seen >= 2 {
		p.Warned = true
		return mcpReplan
	}
	return mcpAdvancing
}
func mcpCallFingerprint(tool string, args json.RawMessage, result string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(tool+"\x00"+mcpCanonicalJSON(string(args))+"\x00"+mcpCanonicalJSON(result))))
}
func mcpCanonicalJSON(raw string) string {
	var v any
	d := json.NewDecoder(bytes.NewBufferString(raw))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return raw
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return raw
	}
	b, e := json.Marshal(v)
	if e != nil {
		return raw
	}
	return string(b)
}
