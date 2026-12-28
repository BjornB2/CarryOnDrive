package main

import (
	"bytes"
	"carryondrive/internal/library"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMedicalRoutesRetainPrecautionsWithoutModel(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/Launchers", 0700); err != nil {
		t.Fatal(err)
	}
	l, err := library.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	wiki := library.NewKiwix(l)
	defer wiki.Close()
	host := "127.0.0.1:12345"
	handler := routes(l, wiki, host, "secret", func() {}, func() {})
	post := func(path, token string, body any, stream bool) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "http://"+host+path, bytes.NewReader(data))
		req.Header.Set("Origin", "http://"+host)
		req.Header.Set("X-Session", token)
		if stream {
			req.Header.Set("Accept", "application/x-ndjson")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	session := post("/api/session", "secret", struct{}{}, false)
	var token string
	if session.Code != 200 || json.Unmarshal(session.Body.Bytes(), &token) != nil {
		t.Fatal(session.Code, session.Body.String())
	}
	for _, endpoint := range []string{"/api/answer-policy", "/api/passage-relevance", "/api/search-terms"} {
		denied := post(endpoint, "wrong", map[string]string{"Question": "q"}, false)
		if denied.Code != http.StatusForbidden {
			t.Fatal("metadata auth bypass", endpoint, denied.Code)
		}
	}
	search := post("/api/search-terms", token, library.SearchTermsRequest{Question: "What should I do about an infected wound?", Language: "nl"}, false)
	if search.Code != 200 || search.Body.String() != "{\"Terms\":[]}\n" {
		t.Fatal("search metadata leaked free text", search.Code, search.Body.String())
	}
	for _, target := range []string{"nl", "en"} {
		targeted := post("/api/search-terms", token, library.SearchTermsRequest{Question: "Find the subject", Language: "nl", TargetLanguage: target}, false)
		if targeted.Code != 200 || targeted.Body.String() != "{\"Terms\":[]}\n" {
			t.Fatal("targeted search metadata leaked free text", targeted.Code, targeted.Body.String())
		}
	}
	invalidTarget := post("/api/search-terms", token, library.SearchTermsRequest{Question: "Find the subject", Language: "nl", TargetLanguage: "invalid language tag"}, false)
	if invalidTarget.Code != http.StatusBadRequest {
		t.Fatal("invalid search target accepted", invalidTarget.Code)
	}
	policy := post("/api/answer-policy", token, map[string]string{"Question": "What should I do about an infected wound?"}, false)
	if policy.Code != 200 || (!strings.Contains(policy.Body.String(), `"Medical":true`) || !strings.Contains(policy.Body.String(), `"DocumentsOnly":false`)) {
		t.Fatal(policy.Code, policy.Body.String())
	}
	stream := post("/api/ask", token, library.Question{Mode: "auto", Question: "What should I do about an infected wound?"}, true)
	if stream.Code == http.StatusConflict || strings.Contains(stream.Body.String(), "medical-documents-only") {
		t.Fatal("medical answer still blocked", stream.Code, stream.Body.String())
	}
	if !strings.Contains(stream.Header().Get("Content-Type"), "ndjson") || !(strings.Contains(stream.Body.String(), `"error":"failed"`) || strings.Contains(stream.Body.String(), `"error":"memory"`)) {
		t.Fatal("missing-model inference error was not streamed", stream.Code, stream.Body.String())
	}
}
