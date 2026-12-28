// Package wiki consumes the official Kiwix OPDS feed and its Metalink records.
package wiki

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

const Feed = "https://opds.library.kiwix.org/catalog/v2/entries?count=10000"
const base = "https://lb.download.kiwix.org/zim/"

var client = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: 30 * time.Second, DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var categoryName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
var fileName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,180}\.zim$`)
var checksum = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Book struct {
	SourceCodeURL     string `xml:"-" json:",omitempty"`
	UnpackedSize      int64  `xml:"-" json:",omitempty"`
	DownloadAvailable *bool  `xml:"-" json:",omitempty"`
	LegacyMap         bool   `xml:"-" json:",omitempty"`
	ManualOnly        bool   `xml:"-" json:",omitempty"`
	Alternate         bool   `xml:"-" json:",omitempty"`
	StreetIndex       string `xml:"-" json:",omitempty"`
	IndexedTiles      int    `xml:"-" json:",omitempty"`
	Platform          string `xml:"-" json:",omitempty"`
	Purpose           string `xml:"-" json:",omitempty"`
	AppleDeveloperID  bool   `xml:"-" json:",omitempty"`
	SoftwareSeries    string `xml:"-" json:",omitempty"`
	Preferred         bool   `xml:"-" json:",omitempty"`
	Format            string `xml:"-" json:",omitempty"`
	Country           string `xml:"-" json:",omitempty"`
	SourceURL         string `xml:"-" json:",omitempty"`
	Broken            bool   `xml:"-" json:",omitempty"`
	Requires          string `xml:"-" json:",omitempty"`
	Profiles          string `xml:"-" json:",omitempty"`
	Author            string `xml:"author>name"`
	Publisher         string `xml:"publisher>name"`
	Issued            string `xml:"issued"`
	Rights            string `xml:"rights"`
	License           string `xml:"license"`
	Media             int    `xml:"mediaCount"`
	ID                string `xml:"id"`
	Name              string `xml:"name"`
	Title             string `xml:"title"`
	Language          string `xml:"language"`
	Flavour           string `xml:"flavour"`
	Date              string `xml:"updated"`
	Description       string `xml:"summary"`
	Tags              string `xml:"tags"`
	Category          string `xml:"category"`
	Articles          int    `xml:"articleCount"`
	File              string `xml:"-"`
	Size              int64  `xml:"-"`
}
type entry struct {
	Book
	Links []struct {
		Type string `xml:"type,attr"`
		URL  string `xml:"href,attr"`
		Size int64  `xml:"length,attr"`
	} `xml:"link"`
}

func Parse(data []byte) ([]Book, error) {
	var feed struct {
		Count   int     `xml:"totalResults"`
		Entries []entry `xml:"entry"`
	}
	if e := xml.Unmarshal(data, &feed); e != nil {
		return nil, e
	}
	if feed.Count == 0 || feed.Count != len(feed.Entries) {
		return nil, errors.New("onvolledige Kiwix-catalogus")
	}
	var books []Book
	seen := map[string]bool{}
	for _, v := range feed.Entries {
		if v.ID == "" || seen[v.ID] {
			return nil, errors.New("ongeldige Kiwix-vermelding")
		}
		seen[v.ID] = true
		for _, link := range v.Links {
			if link.Type != "application/x-zim" || link.Size <= 0 {
				continue
			}
			file := strings.TrimSuffix(path.Base(link.URL), ".meta4")
			category := path.Base(path.Dir(link.URL))
			if !categoryName.MatchString(category) || !fileName.MatchString(file) || (link.URL != base+category+"/"+file+".meta4" && link.URL != base+category+"/"+file) {
				continue
			}
			b := v.Book
			b.Category = category
			b.File = file
			b.Size = link.Size
			books = append(books, b)
			break
		}
	}
	if len(books) != feed.Count {
		return nil, fmt.Errorf("slechts %d van %d ZIM-bestanden zijn controleerbaar", len(books), feed.Count)
	}
	return books, nil
}
func metadata(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Kiwix %s", res.Status)
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("te grote catalogus")
	}
	return data, e
}
func Fetch(ctx context.Context) ([]byte, error) { return metadata(ctx, Feed, 12<<20) }

type Document struct {
	Book
	Digest string
}

func (b Book) Valid() bool {
	return categoryName.MatchString(b.Category) && b.ID != "" && fileName.MatchString(b.File) && b.Size > 0
}
func (d Document) Valid() bool { return d.Book.Valid() && checksum.MatchString(d.Digest) }
func (b Book) Verify(ctx context.Context) (Document, []string, error) {
	if !b.Valid() {
		return Document{}, nil, errors.New("ongeldige titel")
	}
	raw, e := metadata(ctx, base+b.Category+"/"+b.File+".meta4", 16<<20)
	if e != nil {
		return Document{}, nil, e
	}
	return b.parseMeta(raw)
}
func (b Book) parseMeta(raw []byte) (Document, []string, error) {
	var m struct {
		Files []struct {
			Name   string `xml:"name,attr"`
			Size   int64  `xml:"size"`
			Hashes []struct {
				Method string `xml:"type,attr"`
				Hash   string `xml:",chardata"`
			} `xml:"hash"`
			URLs []string `xml:"url"`
		} `xml:"file"`
	}
	invalid := errors.New("Kiwix-bestandsnaam, omvang, SHA-256 of downloadbron ongeldig")
	if xml.Unmarshal(raw, &m) != nil || len(m.Files) != 1 {
		return Document{}, nil, invalid
	}
	f := m.Files[0]
	if b.File != f.Name || f.Size <= 0 || (b.Size != f.Size && b.Size != (f.Size+1023)/1024*1024) {
		return Document{}, nil, invalid
	}
	b.Size = f.Size
	doc := Document{Book: b}
	for _, h := range f.Hashes {
		if h.Method == "sha-256" {
			doc.Digest = h.Hash
		}
	}
	var sources []string
	for _, prefix := range []string{"https://ftp.fau.de/kiwix/", "https://ftp.nluug.nl/pub/kiwix/", "https://mirrors.dotsrc.org/kiwix/", "https://mirror.download.kiwix.org/", "https://dumps.wikimedia.org/kiwix/", "https://mirror.accum.se/mirror/kiwix.org/"} {
		for _, u := range f.URLs {
			if u == prefix+"zim/"+b.Category+"/"+b.File {
				sources = append(sources, u)
			}
		}
	}
	if !doc.Valid() || len(sources) == 0 {
		return Document{}, nil, invalid
	}
	return doc, sources, nil
}
