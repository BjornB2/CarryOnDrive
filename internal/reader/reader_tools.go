package reader

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// ValidArticlePath accepts archive-relative article names only. Reuse the
// reader's link boundary even for links supplied by a prior search/index.
func ValidArticlePath(article string) bool {
	if !utf8.ValidString(article) || strings.TrimSpace(article) != article || strings.ContainsAny(article, "?#") {
		return false
	}
	root := &url.URL{Path: "/book/"}
	for probe := article; ; {
		if strings.ContainsAny(probe, "?#") || strings.Contains(strings.SplitN(probe, "/", 2)[0], ":") {
			return false
		}
		decoded, e := url.PathUnescape(probe)
		if e != nil {
			return false
		}
		if decoded == probe {
			break
		}
		if strings.Contains(decoded, "%") {
			return false
		}
		probe = decoded
	}
	_, ok := archiveArticlePath(root, &url.URL{Path: root.Path + article})
	return ok
}
