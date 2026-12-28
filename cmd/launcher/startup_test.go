package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStartupHandoff(t *testing.T) {
	s := &startupPage{host: "127.0.0.1:1234", stage: "Bibliotheek openen…"}
	request := func(method, path, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/", s.host); w.Code != 200 || !strings.Contains(w.Body.String(), "CarryOnDrive wordt gestart") {
		t.Fatal(w)
	}
	if w := request("POST", "/api/session", s.host); w.Code != 405 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/api/startup", "other.invalid"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	s.update("Zoekfunctie voorbereiden…")
	var status struct {
		Ready        bool
		Stage, Error string
	}
	json.Unmarshal(request("GET", "/api/startup", s.host).Body.Bytes(), &status)
	if status.Ready || status.Stage != "Zoekfunctie voorbereiden…" {
		t.Fatal(status)
	}
	calls := 0
	s.install(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.Write([]byte("application")) }))
	json.Unmarshal(request("GET", "/api/startup", s.host).Body.Bytes(), &status)
	if !status.Ready || calls != 0 {
		t.Fatal(status, calls)
	}
	if w := request("POST", "/api/session", s.host); w.Body.String() != "application" || calls != 1 {
		t.Fatal(w, calls)
	}
}
func TestStartupFailure(t *testing.T) {
	s := &startupPage{host: "localhost"}
	s.fail(errors.New("Schijf niet beschikbaar"))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/startup", nil))
	if !strings.Contains(w.Body.String(), "Schijf niet beschikbaar") {
		t.Fatal(w.Body.String())
	}
}
