package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

type diagnosticResponse struct {
	http.ResponseWriter
	status int
}

func (w *diagnosticResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *diagnosticResponse) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *diagnosticResponse) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}
func diagnosticHandler(l interface{ LogDiagnostic(string, string) }, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		begin := time.Now()
		rw := &diagnosticResponse{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		if rw.status >= 400 {
			// Record categories, never URLs, query strings, headers or body contents.
			category := "application"
			if strings.HasPrefix(r.URL.Path, "/api/ai-index/") {
				category = "index"
			} else if r.URL.Path == "/api/ai" {
				category = "ai"
			}
			l.LogDiagnostic("http.error", fmt.Sprintf("category=%s status=%d elapsed_ms=%d", category, rw.status, time.Since(begin).Milliseconds()))
		}
	})
}
