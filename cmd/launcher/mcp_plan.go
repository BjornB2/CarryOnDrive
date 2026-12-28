package main

import (
	"carryondrive/internal/library"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

func serveMCPPlan(w http.ResponseWriter, r *http.Request, wiki *library.Kiwix, m *library.MCPManager, token string) {
	var req library.MCPPlanRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || len(req.Question) > 24000 || req.Question == "" || len(req.Previous) > 18000 {
		w.WriteHeader(400)
		return
	}
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	if wiki.PauseAIIndex(r.Context()) != nil {
		w.WriteHeader(503)
		return
	}
	result, e := wiki.PlanMCP(r.Context(), m, token, req)
	if e != nil {
		http.Error(w, "MCP planning failed", 422)
		return
	}
	json.NewEncoder(w).Encode(result)
}
