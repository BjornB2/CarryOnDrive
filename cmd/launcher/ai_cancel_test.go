package main

import (
	"carryondrive/internal/library"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestAICancelRouteSessionAndOrigin(t *testing.T) {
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
		if got := request(check.method, "/api/ai-cancel", check.key, check.origin); got.Code != http.StatusForbidden {
			t.Fatal("unauthorized stop accepted", got.Code)
		}
	}
	result := request("POST", "/api/ai-cancel", token, "http://"+host)
	var stopped bool
	if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &stopped) != nil || !stopped {
		t.Fatal(result.Code, result.Body.String())
	}
}
func TestAICancelResponseContract(t *testing.T) {
	for _, check := range []struct {
		err    error
		status int
	}{{nil, http.StatusOK}, {library.ErrAICancelTimeout, http.StatusConflict}, {context.Canceled, http.StatusConflict}} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		r := httptest.NewRequest("POST", "http://localhost/api/ai-cancel", nil).WithContext(ctx)
		out := httptest.NewRecorder()
		called := false
		cancelAIRequest(out, r, func(received context.Context) error {
			called = true
			if received != ctx {
				t.Fatal("request context not forwarded")
			}
			return check.err
		})
		if !called || out.Code != check.status {
			t.Fatal(out.Code, out.Body.String())
		}
		if check.err == nil && out.Body.String() != "true\n" {
			t.Fatal("unexpected success payload", out.Body.String())
		}
	}
}
