package main

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"
)

// serve exposes a read-only loopback transport for the same stock vec0 query.
// This benchmark transport must remain behind the launcher's existing authentication in product.
func serve(path, address string) error {
	host, _, e := net.SplitHostPort(address)
	if e != nil {
		return e
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("listen address must be explicit loopback")
	}
	db, e := openDB(path, true)
	if e != nil {
		return e
	}
	defer db.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /query", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "browser origin forbidden", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		defer r.Body.Close()
		var req struct {
			Embedding []float32 `json:"embedding"`
			K         int       `json:"k"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if e := dec.Decode(&req); e != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if req.K == 0 {
			req.K = 8
		}
		t := time.Now()
		hits, e := query(db, req.Embedding, req.K)
		if e != nil {
			http.Error(w, "invalid vector or database query", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"passages": hits, "query_ms": float64(time.Since(t).Microseconds()) / 1000})
	})
	s := http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	return s.ListenAndServe()
}
