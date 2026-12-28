package library

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestPinnedOllamaCatalog(t *testing.T) {
	for size, want := range map[string]int64{"2b": 3117475695, "4b": 3973305013, "9b": 8903014758} {
		id := "ai-qwen-35-" + size + "-mlx"
		if pinnedModels[id].size != want {
			t.Errorf("%s bytes %d", id, pinnedModels[id].size)
		}
		p := ollamaPackage(Package{ID: id, Requires: "legacy"})
		if p.Requires != aiRuntimePackageID("darwin-arm64") || p.Size != want || p.Path() != ollamaManifestPath(id) {
			t.Fatal(p)
		}
		if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" && ollamaModelTag(id) != "qwen3.5:"+size+"-mlx" {
			t.Fatal("host execution tag changed")
		}
	}
}

type blobTransport func(*http.Request) (*http.Response, error)

func (f blobTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestOllamaResumeAndRejectCorruption(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/Launchers", 0700); err != nil {
		t.Fatal(err)
	}
	l, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	b := ollamaBlob{Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("abcd"))), Size: 4}
	if e = l.save(b.path()+".partial", []byte("ab")); e != nil {
		t.Fatal(e)
	}
	c := &http.Client{Transport: blobTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Range") != "bytes=2-" {
			t.Fatal("missing range")
		}
		return &http.Response{StatusCode: 206, ContentLength: 2, Header: http.Header{"Content-Range": {"bytes 2-3/4"}}, Body: io.NopCloser(strings.NewReader("cd")), Request: r}, nil
	})}
	if e = l.fetchOllamaBlob(context.Background(), c, b, nil); e != nil {
		t.Fatal(e)
	}
	if e = l.checkBlob(t.Context(), b); e != nil {
		t.Fatal(e)
	}
	if e = l.root.WriteFile(b.path(), []byte("oops"), os.FileMode(0600)); e != nil {
		t.Fatal(e)
	}
	if l.checkBlob(t.Context(), b) == nil {
		t.Fatal("accepted corrupt layer")
	}
}
