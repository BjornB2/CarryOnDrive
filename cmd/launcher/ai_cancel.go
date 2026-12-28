package main

import (
	"context"
	"encoding/json"
	"net/http"
)

func cancelAIRequest(w http.ResponseWriter, r *http.Request, cancel func(context.Context) error) {
	if err := cancel(r.Context()); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	json.NewEncoder(w).Encode(true)
}
