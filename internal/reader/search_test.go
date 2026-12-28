package reader

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchFeed(t *testing.T) {
	raw := `<rss><channel><item><title>A &amp; B</title><link>/demo/content/book/Een%20artikel</link><description>De <b>inhoud</b> &amp; meer</description></item><item><title>Invalid</title><link>https://example.org/</link></item><item><title>Other</title><link>/demo/content/other/article</link></item></channel></rss>`
	hits, e := parseFeed(strings.NewReader(raw), "/demo/content/book/")
	if e != nil || len(hits) != 1 || hits[0] != (Hit{"A & B", "Een artikel", "De inhoud & meer"}) {
		t.Fatal(hits, e)
	}
}

// Optional end-to-end check against a real, local library without changing it.
func TestLocalSearch(t *testing.T) {
	root := os.Getenv("COD_SEARCH_ROOT")
	if root == "" {
		t.Skip("no search fixture")
	}
	files, err := filepath.Glob(filepath.Join(root, "Library", "*", "*.zim"))
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			s, e := Start(root, file)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			q := "Amsterdam"
			for part, term := range map[string]string{"indian-cinema": "film", "gutenberg": "Nederland", "ifixit": "batterij"} {
				if strings.Contains(file, part) {
					q = term
				}
			}
			r, e := s.Search(t.Context(), q)
			if e != nil {
				t.Fatal(e)
			}
			body := 0
			for _, h := range r.Hits {
				if !strings.Contains(strings.ToLower(h.Title), strings.ToLower(q)) && strings.Contains(strings.ToLower(h.Snippet), strings.ToLower(q)) {
					body++
				}
			}
			t.Log(q, "hits", len(r.Hits), "body-only snippets", body, "full text", r.Fulltext)
			if strings.Contains(file, "maps_en_netherlands") && (!r.Titles || len(r.Hits) == 0) {
				t.Error("expected map title")
			}
			if strings.Contains(file, "wikipedia_nl_top") && body == 0 {
				t.Error("expected full text")
			}
		})
	}
}

func TestPageOffsets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("pageLength") != "25" {
			t.Error("unexpected request")
			return
		}
		start := r.URL.Query().Get("start")
		fmt.Fprintf(w, `<rss xmlns:opensearch="urn:opensearch"><channel><opensearch:totalResults>1,001</opensearch:totalResults><opensearch:startIndex>%s</opensearch:startIndex><item><title>A</title><link>/content/book/item%s</link></item></channel></rss>`, start, start)
	}))
	defer server.Close()
	s := Server{URL: server.URL + "/viewer#book"}
	for start, next := range map[int]int{25: 26, 1000: 0} {
		page, err := s.SearchPage(t.Context(), "water", start)
		if err != nil || page.Next != next || len(page.Hits) != 1 {
			t.Fatal(page, err)
		}
	}
}
