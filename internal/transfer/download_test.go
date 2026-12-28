package transfer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func staging(t *testing.T) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "*.part")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestMirrorResumesTruncatedResponse(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/first" {
			w.Header().Set("Content-Length", "6")
			fmt.Fprint(w, "abc")
			return
		}
		if got := r.Header.Get("Range"); got != "bytes=3-" {
			t.Errorf("Range %q", got)
		}
		w.Header().Set("Content-Range", "bytes 3-5/6")
		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, "def")
	}))
	defer server.Close()
	f := staging(t)
	var last int64
	if err := Download(t.Context(), server.Client(), f, []string{server.URL + "/first", server.URL + "/second"}, 6, func(n int64) {
		if n < last {
			t.Errorf("progress regressed from %d to %d", last, n)
		}
		last = n
	}); err != nil {
		t.Fatal(err)
	}
	if last != 6 {
		t.Fatalf("progress %d", last)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("abcdef")))
	if err := Check(f, 6, digest, nil); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(Check(f, 7, digest, nil), BadDigest) {
		t.Fatal("incorrect size accepted")
	}
	if !errors.Is(Check(f, 6, "wrong", nil), BadDigest) {
		t.Fatal("incorrect checksum accepted")
	}
}

func TestInvalidResponsesPreservePartialFile(t *testing.T) {
	for _, tc := range []struct {
		name               string
		status             int
		contentRange, body string
	}{
		{"ignored", 200, "", "abcdef"},
		{"misaligned", 206, "bytes 2-4/6", "cde"},
		{"short", 206, "bytes 3-5/6", "de"},
		{"unavailable", 503, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Range", tc.contentRange)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			f := staging(t)
			if _, err := f.WriteString("abc"); err != nil {
				t.Fatal(err)
			}
			if err := Download(t.Context(), server.Client(), f, []string{server.URL}, 6, nil); err == nil {
				t.Fatal("invalid response accepted")
			}
			if got, err := os.ReadFile(f.Name()); err != nil || string(got) != "abc" {
				t.Fatalf("partial %q: %v", got, err)
			}
		})
	}
}
