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

func TestArticleLinksRouteUsesSessionAndOrigin(t *testing.T) {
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
	post := func(endpoint, token, body, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+host+endpoint, bytes.NewBufferString(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Session", token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if got := post("/api/wiki/links", "wrong", `{}`, "http://"+host); got.Code != http.StatusForbidden {
		t.Fatal(got.Code)
	}
	if got := post("/api/wiki/links", "secret", `{}`, "https://external.example"); got.Code != http.StatusForbidden {
		t.Fatal(got.Code)
	}
	var token string
	session := post("/api/session", "secret", `{}`, "http://"+host)
	if session.Code != 200 || json.Unmarshal(session.Body.Bytes(), &token) != nil {
		t.Fatal(session.Code, session.Body.String())
	}
	for _, body := range []string{`{"ID":"unknown","Path":"Source"}`, `{"ID":"unknown","Path":""}`, `{"ID":"unknown","Path":"` + strings.Repeat("a", 2049) + `"}`} {
		got := post("/api/wiki/links", token, body, "http://"+host)
		if got.Code != http.StatusUnprocessableEntity {
			t.Fatal("invalid archive/path accepted", got.Code, got.Body.String())
		}
	}
	if got := post("/api/wiki/links", token, `{`, "http://"+host); got.Code != http.StatusBadRequest {
		t.Fatal(got.Code)
	}
}
