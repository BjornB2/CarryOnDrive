package library

import (
	"carryondrive/internal/uilocale"
	"testing"
)

func TestEuropeanInterfacePreferences(t *testing.T) {
	dir := fixture(t)
	l := open(t, dir)
	for code := range uilocale.Names {
		p := Preferences{Language: code, Preferred: []string{"eng"}, Countries: []string{"FR", "NL"}}
		if err := l.SavePreferences(p); err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		l.Close()
		l = open(t, dir)
		if got := l.Preferences(); got.Language != code || len(got.Countries) != 2 || len(got.Preferred) != 1 || got.Preferred[0] != "eng" {
			t.Fatalf("%s: %#v", code, got)
		}
	}
	defer l.Close()
	for _, code := range []string{"", "xx", "FR", "fr-FR", "../nl"} {
		if l.SavePreferences(Preferences{Language: code, Preferred: []string{}}) == nil {
			t.Errorf("accepted %q", code)
		}
	}
}
