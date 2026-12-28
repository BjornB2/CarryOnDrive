package library

import (
	"archive/zip"
	"bytes"
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"
	"unicode/utf8"
)

const looseDir = "Library/Documents"
const maxLibraryPDF = 512 << 20
const maxDoc = 256 << 20
const maxText = 32 << 20

type looseIndex map[string]wiki.Book

func looseID(name string, st fs.FileInfo) string {
	return fmt.Sprintf("loose:%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", name, st.Size(), st.ModTime().UnixNano()))))
}

// Only explicit additions here. Never scan Personal, software or subdirectories.
func (l *Library) looseFiles() []wiki.Book {
	var books []wiki.Book
	index := looseIndex{}
	defer func() { l.loose.Store(&index) }()
	if l.safe(looseDir+"/probe", false) != nil {
		return nil
	}
	entries, err := fs.ReadDir(l.root.FS(), looseDir)
	if err != nil {
		return nil
	}
	complete := true
	for _, entry := range entries {
		name := entry.Name()
		ext := strings.ToUpper(strings.TrimPrefix(path.Ext(name), "."))
		if strings.HasPrefix(name, ".") || strings.Contains(name, "\\") || (ext != "PDF" && ext != "TXT" && ext != "EPUB") {
			continue
		}
		st, e := entry.Info()
		if e != nil {
			complete = false
			continue
		}
		if !st.Mode().IsRegular() {
			continue
		}
		id := looseID(name, st)
		books = append(books, wiki.Book{ID: id, File: name, Name: name, Title: strings.TrimSuffix(name, path.Ext(name)), Size: st.Size(), Format: ext, Category: "documents"})
		l.enrich(&books[len(books)-1])
		index[id] = books[len(books)-1]
	}
	if complete {
		previous := l.loose.Load()
		if previous == nil {
			l.prunePDFCache(index)
		} else {
			for id, b := range *previous {
				if b.Format == "PDF" && index[id].ID == "" {
					l.prunePDFCache(index)
					break
				}
			}
		}
	}
	return books
}

const looseCachePrefix = "loose-pdf-v2-"

// A manually removed PDF should not leave its extracted text on the drive.
// Only clean generated entries after a successful source directory scan.
func (l *Library) prunePDFCache(active looseIndex) {
	const dir = "Indexes/Documents"
	if l.writer() != nil || l.safe(dir+"/probe", false) != nil {
		return
	}
	files, e := fs.ReadDir(l.root.FS(), dir)
	if e != nil {
		return
	}
	for _, f := range files {
		name := f.Name()
		id, ok := strings.CutPrefix(name, looseCachePrefix)
		if !ok {
			continue
		}
		id, ok = strings.CutSuffix(id, ".json")
		if !ok || len(id) != 64 || active["loose:"+id].ID != "" {
			continue
		}
		if _, e := hex.DecodeString(id); e != nil {
			continue
		}
		target := dir + "/" + name
		if l.safe(target, false) == nil && l.writer() == nil {
			_ = l.root.Remove(target)
		}
	}
}

func (l *Library) SearchFile(id string) (*os.File, string, error) {
	if strings.HasPrefix(id, "loose:") {
		if idx := l.loose.Load(); idx != nil {
			b, ok := (*idx)[id]
			if !ok {
				return nil, "", fs.ErrNotExist
			}
			name := looseDir + "/" + b.File
			if b.Size > maxDoc || l.safe(name, false) != nil {
				return nil, "", fs.ErrInvalid
			}
			f, e := l.root.Open(name)
			if e != nil {
				return nil, "", e
			}
			st, e := f.Stat()
			if e != nil || !st.Mode().IsRegular() || !transfer.SingleLink(f) || looseID(b.File, st) != id {
				f.Close()
				return nil, "", fs.ErrInvalid
			}
			return f, b.Format, nil
		}
	} else if p, ok := l.document(id); ok && !p.resumable() && (p.Size <= maxDoc || (p.Kind == "pdf" && p.Size <= maxLibraryPDF)) {
		f, e := l.verified(p)
		return f, strings.ToUpper(strings.TrimPrefix(path.Ext(p.Path()), ".")), e
	}
	return nil, "", fs.ErrNotExist
}

// Only use derived page text after validating the source.
func (p Package) pdfIndex() string { return "Indexes/Documents/pdf-v1-" + p.Digest + ".json" }

// Bind extracted text to this edition. Only rebuild a stale entry on demand.
type pageCache struct {
	Pages json.RawMessage
	Check string
}

func cacheCheck(id string, data []byte) string {
	h := sha256.New()
	io.WriteString(h, id)
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
func (l *Library) PDFPages(id string, data []byte) ([]byte, error) {
	var name string
	if strings.HasPrefix(id, "loose:") {
		f, format, e := l.SearchFile(id)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		if format != "PDF" {
			return nil, fs.ErrInvalid
		}
		// The loose ID already binds name, length and modification time. Reading
		// the entire PDF to look up its page text would defeat the cache.
		name = "Indexes/Documents/" + looseCachePrefix + strings.TrimPrefix(id, "loose:") + ".json"
	} else {
		p, ok := l.document(id)
		if !ok || p.Kind != "pdf" || l.statusCheck(p) != nil {
			return nil, fs.ErrInvalid
		}
		name = p.pdfIndex()
	}
	if data == nil {
		if l.safe(name, false) != nil {
			return nil, fs.ErrNotExist
		}
		f, e := l.root.Open(name)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		data, e = io.ReadAll(io.LimitReader(f, maxText+257))
		var cache pageCache
		if e != nil || len(data) > maxText+256 || json.Unmarshal(data, &cache) != nil || len(cache.Pages) > maxText || cache.Check != cacheCheck(id, cache.Pages) {
			return nil, fs.ErrInvalid
		}
		return cache.Pages, nil
	}
	var pages []string
	if len(data) > maxText || json.Unmarshal(data, &pages) != nil || len(pages) == 0 || len(pages) > 10000 || l.Status().Free < int64(len(data))+workspace {
		return nil, fs.ErrInvalid
	}
	compact := new(bytes.Buffer)
	if e := json.Compact(compact, data); e != nil {
		return nil, e
	}
	raw := compact.Bytes()
	stored := append([]byte(`{"Check":"`+cacheCheck(id, raw)+`","Pages":`), raw...)
	return nil, l.save(name, append(stored, '}'))
}

func DocumentText(f *os.File, format string) ([]string, error) {
	if format == "TXT" {
		b, e := io.ReadAll(io.LimitReader(f, maxText+1))
		if e != nil || len(b) > maxText || !utf8.Valid(b) || strings.Count(string(b), "\n") > 500000 {
			return nil, fs.ErrInvalid
		}
		return strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n"), nil
	}
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	z, e := zip.NewReader(f, st.Size())
	if e != nil {
		return nil, e
	}
	budget := int64(maxText)
	read := func(name string) ([]byte, error) {
		if !fs.ValidPath(name) {
			return nil, fs.ErrInvalid
		}
		r, e := z.Open(name)
		if e != nil {
			return nil, e
		}
		defer r.Close()
		b, e := io.ReadAll(io.LimitReader(r, budget+1))
		budget -= int64(len(b))
		if budget < 0 {
			return nil, fs.ErrInvalid
		}
		return b, e
	}
	var c struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	b, e := read("META-INF/container.xml")
	if e != nil || xml.Unmarshal(b, &c) != nil || len(c.Roots) == 0 {
		return nil, fs.ErrInvalid
	}
	opf := c.Roots[0].Path
	var book struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			Ref string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	b, e = read(opf)
	if e != nil || xml.Unmarshal(b, &book) != nil || len(book.Spine) > 10000 {
		return nil, fs.ErrInvalid
	}
	items := map[string]string{}
	for _, item := range book.Items {
		items[item.ID] = item.Href
	}
	var paragraphs []string
	for _, ref := range book.Spine {
		u, e := url.Parse(items[ref.Ref])
		if e != nil || u.IsAbs() || u.Host != "" || u.Path == "" {
			return nil, fs.ErrInvalid
		}
		b, e = read(path.Join(path.Dir(opf), u.Path))
		if e != nil {
			return nil, e
		}
		d := xml.NewDecoder(strings.NewReader(string(b)))
		d.Strict = false
		d.Entity = xml.HTMLEntity
		var text strings.Builder
		flush := func() {
			if block := strings.Join(strings.Fields(text.String()), " "); block != "" {
				paragraphs = append(paragraphs, block)
			}
			text.Reset()
		}
		for {
			if len(paragraphs) > 500000 {
				return nil, fs.ErrInvalid
			}
			token, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, e
			}
			switch el := token.(type) {
			case xml.StartElement:
				switch strings.ToLower(el.Name.Local) {
				case "head", "script", "style":
					if e = d.Skip(); e != nil {
						return nil, e
					}
				case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "li", "tr":
					flush()
				case "br", "td", "th":
					text.WriteString(" ")
				}
			case xml.CharData:
				text.Write(el)
			}
		}
		flush()
	}
	return paragraphs, nil
}
