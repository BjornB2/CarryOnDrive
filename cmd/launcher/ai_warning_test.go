package main

import (
	"carryondrive/internal/library"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestAIHardwareWarningRoutePersistenceAndAuthorization(t *testing.T) {
	dir := t.TempDir()
	if e := os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	wiki := library.NewKiwix(l)
	defer wiki.Close()
	const host = "127.0.0.1:12345"
	handler := routes(l, wiki, host, "secret", func() {}, func() {})
	request := func(method, path, key, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Session", key)
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, r)
		return out
	}
	init := request("POST", "/api/session", "secret", "http://"+host)
	var token string
	if init.Code != 200 || json.Unmarshal(init.Body.Bytes(), &token) != nil {
		t.Fatal(init.Code)
	}
	for _, check := range []struct{ method, key, origin string }{{"GET", token, "http://" + host}, {"POST", "wrong", "http://" + host}, {"POST", token, "https://outside.invalid"}, {"POST", "", "http://" + host}} {
		if got := request(check.method, "/api/ai/hardware-warning", check.key, check.origin); got.Code != http.StatusForbidden {
			t.Fatal("unauthorized dismissal accepted", got.Code)
		}
	}
	result := request("POST", "/api/ai/hardware-warning", token, "http://"+host)
	var stopped bool
	if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &stopped) != nil || !stopped {
		t.Fatal(result.Code, result.Body.String())
	}
	if !l.AIHardwareWarningDismissed() {
		t.Fatal("dismissal not persisted")
	}
}
