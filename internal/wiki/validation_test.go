package wiki

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMetalink(t *testing.T) {
	b := Book{Category: "wikipedia", ID: "test", Size: 2048, File: "wikipedia_nl_test.zim"}
	meta := `<metalink><file name="wikipedia_nl_test.zim"><size>1025</size><hash type="sha-256">` + strings.Repeat("a", 64) + `</hash><url>https://ftp.fau.de/kiwix/zim/wikipedia/wikipedia_nl_test.zim</url></file></metalink>`
	d, src, e := b.parseMeta([]byte(meta))
	if e != nil || len(src) != 1 || d.Size != 1025 {
		t.Fatal(d, src, e)
	}
	for key, replacement := range map[string]string{"1025": "1024", "sha-256": "sha-1", "ftp.fau.de": "example.org", "https": "http", "test.zim": "other.zim"} {
		if _, _, e = b.parseMeta([]byte(strings.Replace(meta, key, replacement, 1))); e == nil {
			t.Fatal("accepted", replacement)
		}
	}
}
func TestResumeAndChecksum(t *testing.T) {
	const content = "abc123456"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=3-" {
			t.Error("wrong resume position")
		}
		if r.URL.Path == "/correct" {
			w.Header().Set("Content-Range", "bytes 3-8/9")
			w.WriteHeader(206)
			fmt.Fprint(w, content[3:])
			return
		}
		fmt.Fprint(w, content)
	}))
	defer server.Close()
	f, e := os.CreateTemp(t.TempDir(), "partial")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, e = f.WriteString(content[:3]); e != nil {
		t.Fatal(e)
	}
	d := Document{Book: Book{Size: 9}, Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(content)))}
	download := func(url string) error {
		return d.Download(context.Background(), f, []string{server.URL + url}, func(int64) {})
	}
	if download("/wrong") == nil {
		t.Fatal("full response appended to partial")
	}
	if e = download("/correct"); e != nil {
		t.Fatal(e)
	}
	if e = d.Check(f); e != nil {
		t.Fatal(e)
	}
	if _, e = f.WriteAt([]byte("X"), 1); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(d.Check(f), BadDigest) {
		t.Fatal("accepted damaged file")
	}
}

func TestSourceMetadata(t *testing.T) {
	data := `<feed><totalResults>1</totalResults><entry><id>one</id><name>topic</name><author><name>Creator</name></author><publisher><name>Publisher</name></publisher><rights>Test permission</rights><issued>2026-03-01</issued><summary>Test summary</summary><articleCount>12</articleCount><mediaCount>15</mediaCount><tags>_ftindex:yes</tags><link type="application/x-zim" length="1024" href="https://lb.download.kiwix.org/zim/wikipedia/topic.zim.meta4"/></entry></feed>`
	b, e := Parse([]byte(data))
	if e != nil || len(b) != 1 || b[0].Name != "topic" || b[0].Author != "Creator" || b[0].Publisher != "Publisher" || b[0].Rights != "Test permission" || b[0].Media != 15 || b[0].Articles != 12 {
		t.Fatal(b, e)
	}
}
