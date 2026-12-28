package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"io/fs"
	"strings"
)

// Read only the main document in memory. Never unpack files or resolve relationships.
func wordText(data []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	for _, f := range z.File {
		if f.Name != "word/document.xml" {
			continue
		}
		const limit = 20 << 20
		if f.UncompressedSize64 > limit {
			return "", fs.ErrInvalid
		}
		r, err := f.Open()
		if err != nil {
			return "", err
		}
		defer r.Close()
		dec := xml.NewDecoder(io.LimitReader(r, limit+1))
		var text strings.Builder
		for {
			tok, err := dec.Token()
			if err == io.EOF && text.Len() > 0 {
				return text.String(), nil
			}
			if err != nil {
				return "", err
			}
			switch v := tok.(type) {
			case xml.StartElement:
				if v.Name.Local == "t" {
					var s string
					if err = dec.DecodeElement(&s, &v); err != nil {
						return "", err
					}
					text.WriteString(s)
				}
			case xml.EndElement:
				if v.Name.Local == "p" {
					text.WriteByte('\n')
				}
			}
		}
	}
	return "", fs.ErrInvalid
}
