package main

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestWordAttachment(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, e := w.Create("word/document.xml")
	if e != nil {
		t.Fatal(e)
	}
	io.WriteString(f, `<w:document xmlns:w="urn:word"><w:p><w:t>Kobalt</w:t><w:t>-42</w:t></w:p></w:document>`)
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	if s, e := wordText(buf.Bytes()); s != "Kobalt-42\n" || e != nil {
		t.Fatal(s, e)
	}
	if _, e := wordText([]byte("invalid")); e == nil {
		t.Fatal("invalid DOCX accepted")
	}
}
