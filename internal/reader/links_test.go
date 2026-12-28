package reader

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/net/html"
)

func TestArticleLinkResolution(t *testing.T) {
	root, _ := url.Parse("http://127.0.0.1:1234/private/content/book/")
	page, _ := root.Parse("section/Source")
	for _, tc := range []struct{ href, want string }{
		{"../Target", "Target"},
		{"Target#part", "section/Target"},
		{"./Een%20artikel", "section/Een artikel"},
		{"/private/content/book/Other", "Other"},
		{"../../other/Target", ""},
		{"/private/content/other/Target", ""},
		{"/private/api/search", ""},
		{"https://example.org/article", ""},
		{"http://user@127.0.0.1:1234/private/content/book/Target", ""},
		{"javascript:alert(1)", ""},
		{"data:text/html,test", ""},
		{"Target?edit=1", ""},
		{"..", ""},
		{"%2e%2e", ""},
		{"%2e%2e/Target", ""},
		{"%252e%252e/Target", ""},
		{"%25252e%25252e/Target", ""},
		{"folder%2fTarget", ""},
		{"folder%252fTarget", ""},
		{"folder%5cTarget", ""},
		{"folder%255cTarget", ""},
		{"Target%00", ""},
		{"../I/picture", ""},
		{"../-/style.css", ""},
		{"../_/navigation", ""},
		{"../A/Bestand:Picture", ""},
		{"../A/Category:Topic", ""},
		{"../A/Target", "A/Target"},
		{"../diagram.svg", ""},
	} {
		t.Run(tc.href, func(t *testing.T) {
			target, err := page.Parse(tc.href)
			if err != nil {
				if tc.want != "" {
					t.Fatal(err)
				}
				return
			}
			got, ok := archiveArticlePath(root, target)
			if tc.want == "" {
				if ok {
					t.Fatalf("unsafe link accepted: %s -> %s", tc.href, got)
				}
			} else if !ok || got != tc.want {
				t.Fatalf("%s -> %q, %v; want %q", tc.href, got, ok, tc.want)
			}
		})
	}
}

func TestArticleLinksOnlyContentAndBounded(t *testing.T) {
	root, _ := url.Parse("http://127.0.0.1:1234/private/content/book/")
	page, _ := root.Parse("Source")
	raw := `<html><head><a href="Head">head</a></head><body>
<header><a href="Header">header</a></header>
<a href="Outside">outside article body</a>
<main><div class="mw-parser-output">
<nav><a href="Nav">navigation</a></nav>
<div role="navigation"><a href="Role">role</a></div>
<div class="navbox"><a href="Navbox">navbox</a></div>
<aside><a href="Aside">aside</a></aside>
<div hidden><a href="Hidden">hidden</a></div>
<div style="display: none"><a href="Style">style</a></div>
<script>"<a href='Script'>script</a>"</script>
<a href="#part">fragment</a><a href="Source#part">self</a>
<a href="//127.0.0.1:1234/private/content/book/Protocol">protocolrelative</a>
<a href="Target#one">Tar<b>get</b> &amp; text</a>
<a href="./Target#two">duplicate</a>
<a href="Title" title="Fallback title"><img src="image.png"></a>
<a href="Empty"></a>
<a href="https://example.org/External">external</a>
<a href="/private/search">server api</a>
<a href="I/picture">asset namespace</a>
<a href="photo.jpg">asset extension</a>
</div></main><footer><a href="Footer">footer</a></footer></body></html>`
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	got := articleLinks(doc, root, page)
	if len(got) != 2 || got[0] != (ArticleLink{Title: "Target & text", Path: "Target"}) || got[1] != (ArticleLink{Title: "Fallback title", Path: "Title"}) {
		t.Fatal(got)
	}
	var many strings.Builder
	many.WriteString("<main>")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&many, `<a href="Page%d">%s</a>`, i, strings.Repeat("é", 200))
	}
	many.WriteString("</main>")
	doc, err = html.Parse(strings.NewReader(many.String()))
	if err != nil {
		t.Fatal(err)
	}
	got = articleLinks(doc, root, page)
	if len(got) != 64 {
		t.Fatal("link count not bounded", len(got))
	}
	for _, link := range got {
		if len([]rune(link.Title)) != 180 {
			t.Fatal("title not bounded", len([]rune(link.Title)))
		}
	}
}

func TestArticleLinksFetchesOnlyOriginalLocalPage(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/private/content/book/Source" {
			t.Errorf("unexpected fetch: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<main><a href="Target">Target</a><a href="https://example.org/External">external</a><a href="../other/Bad">crossarchive</a></main>`)
	}))
	defer server.Close()
	s := &Server{URL: server.URL + "/private/viewer#book"}
	got := s.ArticleLinks(t.Context(), "Source")
	if len(got) != 1 || got[0] != (ArticleLink{Title: "Target", Path: "Target"}) || requests.Load() != 1 {
		t.Fatal(got, requests.Load())
	}
	for _, bad := range []string{"", "/Source", "../Source", "Source#part", "Source?edit=1", "Source\\bad", "%2e%2e/Source", strings.Repeat("a", 2049)} {
		if got := s.ArticleLinks(t.Context(), bad); len(got) != 0 {
			t.Fatal("unsafe article path accepted", bad, got)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("unsafe paths caused fetches", requests.Load())
	}
}

func TestArticleLinksDoesNotFollowRedirectOrOversize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/content/book/Redirect":
			http.Redirect(w, r, "https://example.org/", http.StatusFound)
		case "/content/book/Large":
			fmt.Fprint(w, strings.Repeat("x", 5<<20)+`<a href="Target">target</a>`)
		default:
			t.Errorf("unexpected fetch: %s", r.URL)
		}
	}))
	defer server.Close()
	s := &Server{URL: server.URL + "/viewer#book"}
	for _, article := range []string{"Redirect", "Large"} {
		if got := s.ArticleLinks(t.Context(), article); len(got) != 0 {
			t.Fatal(article, got)
		}
	}
}
