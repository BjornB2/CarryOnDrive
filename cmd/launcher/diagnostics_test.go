package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type diagnosticSink struct{ entries []string }

func (s *diagnosticSink) LogDiagnostic(event, detail string) {
	s.entries = append(s.entries, event+" "+detail)
}
func TestHTTPDiagnosticsExcludeSensitiveRequestData(t *testing.T) {
	sink := &diagnosticSink{}
	h := diagnosticHandler(sink, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "private response", 500) }))
	req := httptest.NewRequest("POST", "http://localhost/api/ai-index/search?secret=private-query", strings.NewReader("private-body"))
	req.Header.Set("X-Session", "private-session")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	got := fmt.Sprint(sink.entries)
	if res.Code != 500 || !strings.Contains(got, "category=index status=500") || strings.Contains(got, "private") {
		t.Fatal(res.Code, got)
	}
	wrapper := &diagnosticResponse{ResponseWriter: res}
	if wrapper.Unwrap() != res {
		t.Fatal("response controller broken")
	}
}
