package main

import (
	"carryondrive/internal/library"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAILibraryRouteAuthorization(t *testing.T) {
	dir := t.TempDir()
	_ = os.Mkdir(dir+"/Launchers", 0700)
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	w := library.NewKiwix(l)
	defer w.Close()
	const host = "127.0.0.1:12345"
	handler := routes(l, w, host, "secret", func() {}, func() {})
	request := func(method, key, origin, endpoint, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+endpoint, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Session", key)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, r)
		return rr
	}
	res := request("POST", "secret", "http://"+host, "/api/session", "")
	var token string
	if json.Unmarshal(res.Body.Bytes(), &token) != nil {
		t.Fatal(res.Body.String())
	}
	for _, c := range []struct{ method, key, origin string }{{"GET", token, "http://" + host}, {"POST", "wrong", "http://" + host}, {"POST", token, "https://outside.invalid"}} {
		res = request(c.method, c.key, c.origin, "/api/ai-library", `{"Action":"installed"}`)
		if res.Code != 403 {
			t.Fatal("unauthorized", res.Code)
		}
	}
	res = request("POST", token, "http://"+host, "/api/ai-library", `{"Action":"installed"}`)
	if res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	res = request("POST", token, "http://"+host, "/api/ai-library", `{"Action":"enqueue","IDs":["https://evil.example/engine.exe"]}`)
	if res.Code == 200 {
		t.Fatal("free URL accepted")
	}
	res = request("POST", token, "http://"+host, "/api/ai-library", `{"Action":"installed","URL":"https://evil.example"}`)
	if res.Code != 400 {
		t.Fatal("unknown field accepted")
	}
}
func TestAILibraryBrowser(t *testing.T) {
	if os.Getenv("COD_AI_LIBRARY_BROWSER") != "1" {
		t.Skip("explicit browser test")
	}
	runAIUIFixture(t, "../../tests/ai-library.mjs")
}
func TestDownloadQueueBrowser(t *testing.T) {
	if os.Getenv("COD_AI_LIBRARY_BROWSER") != "1" {
		t.Skip("explicit browser test")
	}
	runAIUIFixture(t, "../../tests/download-queue.mjs")
}
func TestAISearchBrowser(t *testing.T) {
	if os.Getenv("COD_AI_LIBRARY_BROWSER") != "1" {
		t.Skip("explicit browser test")
	}
	runAIUIFixture(t, "../../tests/ai-search.mjs")
}
func runAIUIFixture(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	_ = os.Mkdir(dir+"/Launchers", 0700)
	l, e := library.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if e = l.SavePreferences(library.Preferences{Language: "nl", Connection: "auto", Preferred: []string{"nld", "eng"}, Countries: []string{"NL"}}); e != nil {
		t.Fatal(e)
	}
	w := library.NewKiwix(l)
	defer w.Close()
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	host, key := ln.Addr().String(), rand.Text()
	srv := http.Server{Handler: routes(l, w, host, key, func() {}, func() {})}
	defer srv.Close()
	go srv.Serve(ln)
	cmd := exec.CommandContext(t.Context(), "node", script, "http://"+host+"/#"+key)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}
