package reader

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Hit.Path is relative to the selected archive, never a browser navigation URL.
type Hit struct{ Title, Path, Snippet string }
type Results struct {
	Next             int
	Hits             []Hit
	Fulltext, Titles bool
}
type rss struct {
	Total string `xml:"channel>totalResults"`
	Start int    `xml:"channel>startIndex"`
	Items []struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Description struct {
			Text string `xml:",innerxml"`
		} `xml:"description"`
	} `xml:"channel>item"`
}

var emphasis = regexp.MustCompile(`</?b>`)

func plain(s string) string {
	var text strings.Builder
	dec := xml.NewDecoder(strings.NewReader("<text>" + s + "</text>"))
	for {
		tok, e := dec.Token()
		if e != nil {
			break
		}
		if b, ok := tok.(xml.CharData); ok {
			text.Write(b)
		}
	}
	return strings.Join(strings.Fields(emphasis.ReplaceAllString(text.String(), "")), " ")
}
func parseFeed(r io.Reader, prefix string) ([]Hit, error) {
	var data rss
	if err := xml.NewDecoder(r).Decode(&data); err != nil {
		return nil, err
	}
	return data.hits(prefix), nil
}
func (data rss) hits(prefix string) []Hit {
	hits := []Hit{}
	for _, v := range data.Items {
		if !strings.HasPrefix(v.Link, prefix) {
			continue
		}
		path, e := url.PathUnescape(strings.TrimPrefix(v.Link, prefix))
		if e == nil && path != "" && v.Title != "" {
			hits = append(hits, Hit{v.Title, path, plain(v.Description.Text)})
		}
	}
	return hits
}
func (s *Server) Search(ctx context.Context, q string) (Results, error) {
	return s.SearchPage(ctx, q, 0)
}
func (s *Server) SearchPage(ctx context.Context, q string, start int) (Results, error) {
	base, book, ok := strings.Cut(s.URL, "/viewer#")
	if !ok {
		return Results{}, errors.New("reader URL")
	}
	u, _ := url.Parse(base)
	client := http.Client{Timeout: 45 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fetch := func(path string, read func(io.Reader) error) bool {
		req, err := http.NewRequestWithContext(ctx, "GET", base+path, nil)
		if err != nil {
			return false
		}
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode == 200 && read(io.LimitReader(res.Body, 2<<20)) == nil
	}
	out := Results{Hits: []Hit{}}
	var titles []struct{ Value, Path, Kind string }
	out.Titles = start == 0 && fetch("/suggest?content="+book+"&term="+url.QueryEscape(q), func(r io.Reader) error { return json.NewDecoder(r).Decode(&titles) })
	var hits []Hit
	out.Fulltext = fetch("/search?format=xml&pageLength=25&start="+strconv.Itoa(start)+"&pattern="+url.QueryEscape(q), func(r io.Reader) error {
		var feed rss
		if e := xml.NewDecoder(r).Decode(&feed); e != nil {
			return e
		}
		if feed.Start != start {
			return errors.New("unexpected search offset")
		}
		hits = feed.hits(u.EscapedPath() + "/content/" + book + "/")
		total, _ := strconv.Atoi(strings.ReplaceAll(feed.Total, ",", ""))
		if next := start + len(feed.Items); len(feed.Items) > 0 && next < total {
			out.Next = next
		}
		return nil
	})
	if !out.Fulltext && !out.Titles {
		return Results{}, errors.New("search unavailable")
	}
	seen := map[string]int{}
	add := func(h Hit) {
		if i, ok := seen[h.Path]; ok {
			if h.Snippet != "" {
				out.Hits[i].Snippet = h.Snippet
			}
			return
		}
		seen[h.Path] = len(out.Hits)
		out.Hits = append(out.Hits, h)
	}
	if out.Titles {
		for _, v := range titles {
			if v.Kind == "path" && v.Path != "" && strings.EqualFold(v.Value, q) {
				add(Hit{v.Value, v.Path, ""})
			}
		}
	}
	if out.Fulltext {
		for _, h := range hits {
			add(h)
		}
	}
	if out.Titles {
		for _, v := range titles {
			if v.Kind == "path" && v.Path != "" && v.Value != "" {
				add(Hit{v.Value, v.Path, ""})
			}
		}
	}
	return out, nil
}
