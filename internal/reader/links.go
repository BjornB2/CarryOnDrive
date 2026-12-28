package reader

import (
	"context"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
)

// ArticleLink is an existing anchor in an article, not inferred related content.
// Path is decoded and relative to the same archive, like Hit.Path.
type ArticleLink struct{ Title, Path string }

const articleLinkLimit = 64

// ArticleLinks reads one existing local article. It never follows its links;
// callers may choose a bounded set of targets for a later ordinary text read.
func (s *Server) ArticleLinks(ctx context.Context, article string) []ArticleLink {
	out := []ArticleLink{}
	if len(article) > 2048 || article == "" || strings.HasPrefix(article, "/") || strings.ContainsAny(article, "?#\\") {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	root, fetch := s.articleFetcher(ctx, article)
	if root == nil {
		return out
	}
	page := root.ResolveReference(&url.URL{Path: article})
	if _, ok := archiveArticlePath(root, page); !ok {
		return out
	}
	data := fetch(page, 5<<20)
	if len(data) == 0 {
		return out
	}
	doc, err := html.Parse(strings.NewReader(string(data)))
	if err != nil {
		return out
	}
	return articleLinks(doc, root, page)
}

// archiveArticlePath applies the existing fetcher's archive boundary after URL
// resolution as well as after decoding. Ambiguous encoded separators and dot
// segments are rejected before any target can be passed back to the reader.
func archiveArticlePath(root, target *url.URL) (string, bool) {
	if root == nil || target == nil || target.Scheme != root.Scheme || target.Host != root.Host || target.User != nil || target.Opaque != "" || target.RawQuery != "" {
		return "", false
	}
	encoded := strings.ToLower(target.RawPath)
	if strings.Contains(encoded, "%2f") || strings.Contains(encoded, "%5c") {
		return "", false
	}
	probe := target.Path
	for depth := 0; depth < 4; depth++ {
		if strings.ContainsRune(probe, '\\') || strings.IndexFunc(probe, unicode.IsControl) >= 0 || !strings.HasPrefix(probe, root.Path) || path.Clean(probe) != strings.TrimSuffix(probe, "/") {
			return "", false
		}
		relative := strings.TrimPrefix(probe, root.Path)
		if relative == "" || len(relative) > 2048 || articleAssetPath(relative) {
			return "", false
		}
		lower := strings.ToLower(probe)
		if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
			return "", false
		}
		decoded, err := url.PathUnescape(probe)
		if err != nil {
			return "", false
		}
		if decoded == probe {
			return strings.TrimPrefix(target.Path, root.Path), true
		}
		probe = decoded
	}
	return "", false
}

func articleAssetPath(article string) bool {
	first, _, _ := strings.Cut(article, "/")
	switch first {
	case "-", "_", "I", "J", "M": // ZIM resource namespaces, not articles.
		return true
	}
	name := article
	if first == "A" || first == "C" {
		_, name, _ = strings.Cut(article, "/")
	}
	namespace, _, namespaced := strings.Cut(name, ":")
	if namespaced {
		switch strings.ToLower(namespace) {
		case "file", "image", "media", "bestand", "afbeelding", "category", "categorie", "template", "sjabloon", "special", "speciaal", "help", "wikipedia", "portal", "portaal", "talk", "overleg", "user", "gebruiker":
			return true
		}
	}
	switch strings.ToLower(path.Ext(article)) {
	case ".css", ".js", ".json", ".xml", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico", ".pdf", ".ogg", ".mp3", ".mp4", ".webm", ".wav", ".woff", ".woff2", ".ttf", ".otf":
		return true
	}
	return false
}

func ignoredLinkTree(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "head", "script", "style", "nav", "header", "footer", "aside", "form", "noscript", "svg", "template":
		return true
	}
	for _, a := range n.Attr {
		switch a.Key {
		case "hidden":
			return true
		case "role":
			switch strings.ToLower(a.Val) {
			case "navigation", "banner", "contentinfo", "complementary":
				return true
			}
		case "class":
			for _, class := range strings.Fields(strings.ToLower(a.Val)) {
				switch class {
				case "navigation", "navbox", "navbar", "sidebar", "footer", "header", "mw-navigation", "mw-editsection", "toc":
					return true
				}
			}
		case "style":
			style := strings.ReplaceAll(strings.ToLower(a.Val), " ", "")
			if strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
				return true
			}
		}
	}
	return false
}

func articleContentRoot(doc *html.Node) *html.Node {
	// Prefer the actual MediaWiki article body when present, then semantic HTML.
	var parserBody, main, article, body *html.Node
	visits := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		visits++
		if visits > 50000 || ignoredLinkTree(n) {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "class" && parserBody == nil {
					for _, class := range strings.Fields(a.Val) {
						if class == "mw-parser-output" {
							parserBody = n
						}
					}
				}
			}
			switch n.Data {
			case "main":
				if main == nil {
					main = n
				}
			case "article":
				if article == nil {
					article = n
				}
			case "body":
				if body == nil {
					body = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	for _, candidate := range []*html.Node{parserBody, main, article, body} {
		if candidate != nil {
			return candidate
		}
	}
	return doc
}

func articleLinks(doc *html.Node, root, page *url.URL) []ArticleLink {
	out := []ArticleLink{}
	seen := map[string]bool{}
	visits := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		visits++
		if visits > 50000 || len(out) >= articleLinkLimit || ignoredLinkTree(n) {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			var href, fallback string
			for _, a := range n.Attr {
				if a.Key == "href" {
					href = strings.TrimSpace(a.Val)
				}
				if a.Key == "title" {
					fallback = a.Val
				}
			}
			if href != "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "//") {
				target, err := page.Parse(href)
				if err == nil {
					if relative, ok := archiveArticlePath(root, target); ok && strings.TrimSuffix(target.Path, "/") != strings.TrimSuffix(page.Path, "/") && !seen[relative] {
						title := articleAnchorTitle(n, fallback)
						if title != "" {
							seen[relative] = true
							out = append(out, ArticleLink{Title: title, Path: relative})
						}
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(articleContentRoot(doc))
	return out
}

func articleAnchorTitle(anchor *html.Node, fallback string) string {
	var text strings.Builder
	visits := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		visits++
		if visits > 512 || text.Len() > 1024 || ignoredLinkTree(n) {
			return
		}
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(anchor)
	title := strings.Join(strings.Fields(text.String()), " ")
	if title == "" {
		title = strings.Join(strings.Fields(fallback), " ")
	}
	runes := []rune(title)
	if len(runes) > 180 {
		title = string(runes[:180])
	}
	return title
}
