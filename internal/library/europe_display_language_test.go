package library

import (
	"carryondrive/internal/uilocale"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestEuropeanSystemDisplayLanguages(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	for code := range uilocale.Names {
		for _, kind := range []string{"clock", "storage", "system"} {
			text, route, err := w.ReadSystem(t.Context(), SystemRequest{Kind: kind, Language: code})
			if err != nil || route != "direct" || text == "" {
				t.Fatalf("%s %s: %q %q %v", code, kind, text, route, err)
			}
			if code != "nl" && kind == "clock" && !strings.HasPrefix(text, "According to the local clock,") {
				t.Fatalf("non-Dutch display fallback changed: %s %q", code, text)
			}
		}
	}
	for _, code := range []string{"", "zz", "fr-FR", "EN", "../nl"} {
		if _, _, err := w.ReadSystem(t.Context(), SystemRequest{Kind: "clock", Language: code}); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("unknown display language accepted by ReadSystem: %q %v", code, err)
		}
		if _, err := l.SystemFacts("clock", code); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("unknown display language accepted by SystemFacts: %q %v", code, err)
		}
	}
	if err := l.SetAI(AIOptions{Automatic: true, DisableSystemFacts: true}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ReadSystem(t.Context(), SystemRequest{Kind: "clock", Language: "fr"}); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("French display bypassed disabled system facts: %v", err)
	}
}

func TestEuropeanReaderDisplayLanguages(t *testing.T) {
	l, w, _ := indexTestFixture(t)
	if err := l.save(looseDir+"/Notebook.txt", []byte("Local fixture text")); err != nil {
		t.Fatal(err)
	}
	if err := l.SetAI(AIOptions{Automatic: true, Personal: true}); err != nil {
		t.Fatal(err)
	}
	id := l.looseFiles()[0].ID
	for code := range uilocale.Names {
		hits, err := w.ReaderLookup(t.Context(), ReaderRequest{Kind: "catalog", Query: "Notebook", Language: code})
		if err != nil || len(hits) != 1 || hits[0].ID != id || hits[0].Text != "" {
			t.Fatalf("%s catalog: %+v %v", code, hits, err)
		}
		hits, route, err := w.ReaderAction(t.Context(), ReaderRequest{Kind: "read", ID: id, Path: "1", Language: code})
		if err != nil || route != "direct" || len(hits) != 1 || hits[0].ID != id || hits[0].Text != "Local fixture text" {
			t.Fatalf("%s read: %+v %q %v", code, hits, route, err)
		}
		if code != "nl" && hits[0].Title != "Notebook · line 1" {
			t.Fatalf("non-Dutch display fallback changed: %s %q", code, hits[0].Title)
		}
	}
	for _, code := range []string{"", "zz", "fr-FR", "EN", "../nl"} {
		request := ReaderRequest{Kind: "catalog", Query: "Notebook", Language: code}
		if _, err := w.ReaderLookup(t.Context(), request); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("unknown display language accepted by ReaderLookup: %q %v", code, err)
		}
		if _, _, err := w.ReaderAction(t.Context(), request); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("unknown display language accepted by ReaderAction: %q %v", code, err)
		}
	}
	if err := l.SetAI(AIOptions{Automatic: true, Personal: false}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ReaderAction(t.Context(), ReaderRequest{Kind: "read", ID: id, Path: "1", Language: "fr"}); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("French display bypassed personal-file permission: %v", err)
	}
	if err := l.SetAI(AIOptions{Automatic: true, DisableReaderTools: true}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ReaderAction(t.Context(), ReaderRequest{Kind: "catalog", Query: "Notebook", Language: "fr"}); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("French display bypassed disabled reader tools: %v", err)
	}
}
