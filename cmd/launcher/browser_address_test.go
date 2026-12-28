package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestBrowserAddressNotice(t *testing.T) {
	for _, language := range []string{"nl", "en", "de"} {
		var out bytes.Buffer
		browserAddressNotice(&out, "127.0.0.1:38765", language)
		text := out.String()
		if !strings.Contains(text, "http://127.0.0.1:38765/") || strings.Contains(text, "#") || strings.Contains(text, "session") {
			t.Fatal("notice missing clean address or exposing session data")
		}
		if language == "nl" && !strings.Contains(text, "dezelfde browser") {
			t.Fatal("missing Dutch guidance")
		}
		if language != "nl" && !strings.Contains(text, "same browser") {
			t.Fatal("missing English guidance")
		}
	}
}
