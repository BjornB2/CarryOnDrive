package reader

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSkinCompatibility(t *testing.T) {
	for _, test := range []struct {
		name, html, css string
		want            bool
	}{
		{"compatible", "kiwixtoolbar kiwixsearchbox kiwix_centered content_iframe skin/taskbar.css skin/viewer.js", "#kiwixtoolbar #kiwixsearchbox {color:purple}", true},
		{"changed markup", "new interface", "#kiwixtoolbar #kiwixsearchbox", false},
		{"changed stylesheet", "kiwixtoolbar kiwixsearchbox kiwix_centered content_iframe skin/taskbar.css", "body{}", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			mux := http.NewServeMux()
			for path, body := range map[string]string{"/viewer": test.html, "/skin/taskbar.css": test.css, "/skin/viewer.js": "// content_iframe"} {
				mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
			}
			s := httptest.NewServer(mux)
			defer s.Close()
			files := styles(s.URL)
			if (len(files) > 0) != test.want {
				t.Fatal("unexpected override")
			}
			if test.want && (!strings.HasPrefix(files["taskbar.css"], test.css) || !strings.Contains(files["taskbar.css"], marker) || !strings.HasPrefix(files["viewer.js"], "// content_iframe\n;")) {
				t.Fatal("upstream resources not preserved")
			}
		})
	}
}
