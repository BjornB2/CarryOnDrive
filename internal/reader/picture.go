package reader

import (
	"context"
	"encoding/base64"
	"golang.org/x/net/html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Picture struct{ Image, Alt string }

// Never follow an article to another archive or to the public internet.
func (s *Server) Pictures(ctx context.Context, article string) []Picture {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	root, fetch := s.articleFetcher(ctx, article)
	if root == nil {
		return nil
	}
	page := root.ResolveReference(&url.URL{Path: article})
	data := fetch(page, 5<<20)
	if len(data) == 0 {
		return nil
	}
	z := html.NewTokenizer(strings.NewReader(string(data)))
	var out []Picture
	for attempts := 0; attempts < 10 && len(out) < 3; {
		k := z.Next()
		if k == html.ErrorToken {
			break
		}
		if k != html.StartTagToken && k != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data != "img" {
			continue
		}
		attrs := map[string]string{}
		for _, a := range t.Attr {
			attrs[a.Key] = a.Val
		}
		width, _ := strconv.Atoi(attrs["width"])
		if width > 0 && width < 100 {
			continue
		}
		src := attrs["src"]
		if src == "" {
			src = attrs["data-src"]
		}
		if src == "" {
			continue
		}
		u, e := page.Parse(src)
		if e != nil {
			continue
		}
		attempts++
		b := fetch(u, 2<<20)
		mime := http.DetectContentType(b)
		switch mime {
		case "image/jpeg", "image/png", "image/webp", "image/gif":
			out = append(out, Picture{"data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), attrs["alt"]})
		}
	}
	return out
}

func (s *Server) articleFetcher(ctx context.Context, article string) (*url.URL, func(*url.URL, int64) []byte) {
	base, book, ok := strings.Cut(s.URL, "/viewer#")
	if !ok || article == "" {
		return nil, nil
	}
	root, err := url.Parse(base + "/content/" + book + "/")
	if err != nil {
		return nil, nil
	}

	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fetch := func(u *url.URL, max int64) []byte {
		if u == nil || u.Host != root.Host || u.Scheme != root.Scheme || u.User != nil || !strings.HasPrefix(u.Path, root.Path) || strings.Contains(u.Path, "/../") {
			return nil
		}
		req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if e != nil {
			return nil
		}
		res, e := client.Do(req)
		if e != nil {
			return nil
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, max+1))
		if e != nil || int64(len(b)) > max {
			return nil
		}
		return b
	}
	return root, fetch
}

func (s *Server) ArticleText(ctx context.Context, article string) string {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	root, fetch := s.articleFetcher(ctx, article)
	if root == nil || len(article) > 2048 {
		return ""
	}
	data := fetch(root.ResolveReference(&url.URL{Path: article}), 5<<20)
	if len(data) == 0 {
		return ""
	}
	doc, e := html.Parse(strings.NewReader(string(data)))
	if e != nil {
		return ""
	}
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if text.Len() > 128000 {
			return
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "h1", "h2", "h3", "h4", "h5", "h6":
				text.WriteString("\n" + strings.Repeat("#", int(n.Data[1]-'0')) + " ")
				defer text.WriteByte('\n')
			case "li":
				text.WriteByte('\n')
				defer text.WriteByte('\n')
			case "script", "style", "footer", "header", "nav", "noscript", "form", "svg":
				return
			}
		}
		if n.Type == html.TextNode {
			v := strings.Join(strings.Fields(n.Data), " ")
			if v != "" {
				text.WriteString(v)
				text.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return text.String()
}
