package aicatalog

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fixtureClient(body string) *Client {
	return &Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		text := body
		if strings.Contains(r.URL.Path, "/resolve/") {
			text = "# Model card\nLicense: Apache-2.0"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text)), Header: make(http.Header)}, nil
	})}}
}
func TestMultipartCompleteness(t *testing.T) {
	for _, parts := range [][]int{{1, 2}, {1}, {2}, {1, 3}} {
		m := map[string]any{"id": "author/text-GGUF", "sha": strings.Repeat("a", 40), "gguf": map[string]any{"architecture": "llama"}, "cardData": map[string]any{"license": "apache-2.0"}, "siblings": []any{map[string]any{"rfilename": "README.md", "size": 32}}}
		siblings := m["siblings"].([]any)
		for _, i := range parts {
			name := "model-Q4_K_M-00001-of-00002.gguf"
			if i == 2 {
				name = "model-Q4_K_M-00002-of-00002.gguf"
			}
			if i == 3 {
				name = "model-Q4_K_M-00003-of-00002.gguf"
			}
			siblings = append(siblings, map[string]any{"rfilename": name, "lfs": map[string]any{"sha256": strings.Repeat("b", 64), "size": 100}})
		}
		m["siblings"] = siblings
		raw, _ := json.Marshal(m)
		r, e := fixtureClient(string(raw)).Inspect(context.Background(), "huggingface", "author/text-GGUF")
		if e != nil {
			t.Fatal(e)
		}
		if len(r.Variants) != 1 {
			t.Fatal(r)
		}
		want := "incomplete"
		if len(parts) == 2 && parts[1] == 2 {
			want = "complete"
		}
		if r.Variants[0].Status != want {
			t.Fatalf("parts %v: %s", parts, r.Variants[0].Status)
		}
	}
}
func TestGatedAndUntrustedURLs(t *testing.T) {
	for _, gated := range []string{`"auto"`, `true`, `"manual"`} {
		r := `{"id":"a/b","sha":"` + strings.Repeat("a", 40) + `","gated":` + gated + `}`
		if _, e := fixtureClient(r).Inspect(context.Background(), "huggingface", "a/b"); e == nil {
			t.Fatal("gated repository accepted")
		}
	}
	for _, u := range []string{"http://huggingface.co/a", "https://huggingface.co.evil.example/a", "https://user@github.com/a", "https://127.0.0.1/a", "https://huggingface.co:443/a"} {
		if AllowedURL(u) {
			t.Fatal(u)
		}
	}
	if _, e := fixtureClient(`[]`).Search(context.Background(), Query{Cursor: "https://github.com/api/models"}); e == nil {
		t.Fatal("foreign cursor")
	}
}
func TestExecutableAuthority(t *testing.T) {
	r := Entry{Source: "engines", ID: "unknown/executable", Variants: []Variant{{ID: Hash("id"), Files: []File{{Name: "evil.exe", URL: "https://github.com/unknown/executable/releases/download/1/evil.exe", SHA256: Hash("payload"), Size: 4}}}}}
	if ValidEntry(r) {
		t.Fatal("unapproved engine accepted")
	}
	r.Source = "huggingface"
	r.ID = "author/model"
	r.Variants[0].Revision = strings.Repeat("a", 40)
	r.Variants[0].Files[0].URL = hfAddress(r.ID, r.Variants[0].Revision, "evil.exe")
	if ValidEntry(r) {
		t.Fatal("executable from model repository accepted")
	}
}
func TestEnginePlatformInventory(t *testing.T) {
	for name, want := range map[string]string{"koboldcpp.exe": "Windows x64", "llama-b1-bin-win-cpu-arm64.zip": "Windows ARM64", "sherpa-onnx-v1-osx-x64-static.tar.bz2": "macOS Intel", "llama-b1-bin-android-arm64.tar.gz": "",
		"sherpa-onnx-v2-linux-arm-gnueabihf-static.tar.bz2": "",
		"sherpa-onnx-v2-win-x86-static-MT-Release.tar.bz2":  "", "llama-b1-bin-ubuntu-arm64.tar.gz": "Linux ARM64"} {
		if got := platform(name); got != want {
			t.Fatalf("%s: %s", name, got)
		}
	}
	d := dependencies()
	if len(d.Piper) != 5 {
		t.Fatal("Piper platform closure missing")
	}
	for _, v := range d.Piper {
		if v.Platform == "Windows ARM64" {
			t.Fatal("native Piper assumption")
		}
		if len(v.Files) < 5 {
			t.Fatal("missing closure")
		}
		for _, f := range v.Files {
			if !ValidFile(f) || !DigestRE.MatchString(f.SHA256) {
				t.Fatal(f.Name)
			}
		}
	}
}

func TestDurableDownloadPolicy(t *testing.T) {
	for _, u := range []string{"https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg.zip", "https://huggingface.co/a/b/resolve/main/model.gguf", "https://github.com/a/b/releases/download/nightly/engine.zip"} {
		if DurableDownload(u) {
			t.Fatal("ephemeral URL accepted", u)
		}
	}
	for _, u := range []string{"https://github.com/ggml-org/llama.cpp/releases/download/b13880/llama.zip", "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper.zip", "https://github.com/ggml-org/whisper.cpp/releases/download/v1.8.2/whisper-bin-x64.zip", "https://github.com/eugeneware/ffmpeg-static/releases/download/b6.1.1/ffmpeg-linux-x64", "https://huggingface.co/a/b/resolve/" + strings.Repeat("a", 40) + "/model.gguf"} {
		if !DurableDownload(u) {
			t.Fatal("versioned URL rejected", u)
		}
	}
}

func TestLatestCompleteReleaseIsChosenPerPlatform(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		var body any = []release{}
		if strings.HasSuffix(req.URL.Path, "/ggml-org/whisper.cpp/releases") {
			body = []release{{Tag: "v2.0.0", Published: "2027-01-01T00:00:00Z", Assets: []asset{{Name: "whisper-bin-ubuntu-x64.tar.gz", Size: 100, Digest: "sha256:" + Hash("linux"), URL: "https://github.com/ggml-org/whisper.cpp/releases/download/v2.0.0/whisper-bin-ubuntu-x64.tar.gz"}}}, {Tag: "v1.0.0", Published: "2026-01-01T00:00:00Z", Assets: []asset{{Name: "whisper-bin-x64.zip", Size: 100, Digest: "sha256:" + Hash("windows"), URL: "https://github.com/ggml-org/whisper.cpp/releases/download/v1.0.0/whisper-bin-x64.zip"}}}}
		}
		if strings.Contains(req.URL.Path, "/releases/tags/") {
			body = release{}
		}
		if strings.HasSuffix(req.URL.Path, "/k2-fsa/sherpa-onnx/releases") {
			body = []release{{Tag: "v1.0.0", Assets: []asset{{Name: "sherpa-onnx-v1.0.0-win-arm64-static-MT-Release.tar.bz2", Size: 100, Digest: "sha256:" + Hash("arm64"), URL: "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.0.0/arm64.tar.bz2"}, {Name: "sherpa-onnx-v1.0.0-linux-arm-gnueabihf-static.tar.bz2", Size: 100, Digest: "sha256:" + Hash("arm32"), URL: "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.0.0/arm32.tar.bz2"}}}}
		}
		raw, _ := json.Marshal(body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Header: make(http.Header)}, nil
	})}}
	p, e := c.Engines(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	win, linux, arm := false, false, false
	for _, r := range p.Entries {
		for _, v := range r.Variants {
			if r.Name == "whisper.cpp" {
				win = win || v.Platform == "Windows x64" && v.Revision == "v1.0.0"
				linux = linux || v.Platform == "Linux x64" && v.Revision == "v2.0.0"
			}
			if r.Name == "Sherpa-ONNX" {
				if v.Platform == "Linux x64" {
					t.Fatal("32-bit ARM mislabeled as x64")
				}
				arm = arm || v.Platform == "Windows ARM64"
			}
		}
	}
	if !win || !linux || !arm {
		t.Fatalf("missing per-platform fallback: Windows %v Linux %v ARM64 %v", win, linux, arm)
	}
}

func TestHFSearchRestrictsSupportedFormatIncludingPagination(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("filter") != "gguf" {
			t.Fatalf("unusable generic model search: %s", r.URL.RawQuery)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]")), Header: make(http.Header)}, nil
	})}}
	for _, cursor := range []string{"", "https://huggingface.co/api/models?cursor=next&sort=downloads"} {
		if _, err := c.Search(t.Context(), Query{Source: "huggingface", Cursor: cursor}); err != nil {
			t.Fatal(err)
		}
	}
}
func TestHFInspectionReportsUnsupportedWeights(t *testing.T) {
	raw := `{"id":"author/raw","sha":"` + strings.Repeat("a", 40) + `","siblings":[{"rfilename":"model.safetensors","size":100}]}`
	r, err := fixtureClient(raw).Inspect(t.Context(), "huggingface", "author/raw")
	if err != nil {
		t.Fatal(err)
	}
	if !r.VariantsChecked || len(r.Variants) != 0 || !strings.Contains(r.Description, "Geen ondersteunde modelbestanden") {
		t.Fatalf("missing inspected empty state: %+v", r)
	}
}

func TestHFSearchResolvesFilesBeforeReturning(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		var text string
		switch r.URL.Path {
		case "/api/models":
			text = `[{"id":"author/ready"},{"id":"author/raw"}]`
		case "/api/models/author/ready":
			text = `{"id":"author/ready","sha":"` + strings.Repeat("a", 40) + `","gguf":{"architecture":"llama"},"cardData":{"license":"mit"},"siblings":[{"rfilename":"README.md","size":12},{"rfilename":"model.gguf","lfs":{"size":100,"sha256":"` + strings.Repeat("b", 64) + `"}}]}`
		case "/api/models/author/raw":
			text = `{"id":"author/raw","sha":"` + strings.Repeat("a", 40) + `","siblings":[{"rfilename":"model.safetensors","size":100}]}`
		case "/author/ready/resolve/" + strings.Repeat("a", 40) + "/README.md":
			text = "# Model card"
		default:
			t.Errorf("unexpected request (weights must not be fetched): %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text)), Header: make(http.Header)}, nil
	})}}
	p, err := c.Search(t.Context(), Query{Source: "huggingface"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Entries) != 2 || !p.Entries[0].VariantsChecked || len(p.Entries[0].Variants) != 1 || p.Entries[0].Variants[0].Status != "complete" || !p.Entries[1].VariantsChecked || len(p.Entries[1].Variants) != 0 {
		t.Fatalf("unchecked search result: %+v", p)
	}
}

func TestNumberedLlamaNightlyIsSelectable(t *testing.T) {
	raw := `[{"tag_name":"b13865","prerelease":true,"assets":[{"name":"llama-b13865-bin-win-cpu-x64.zip","size":100,"digest":"sha256:` + strings.Repeat("a", 64) + `","browser_download_url":"https://github.com/ggml-org/llama.cpp/releases/download/b13865/llama-b13865-bin-win-cpu-x64.zip"}]}]`
	p, err := fixtureClient(raw).Engines(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r := p.Entries[0]
	if r.Name != "llama.cpp" || len(r.Variants) != 1 || r.Variants[0].Status != "complete" || r.Variants[0].Revision != "b13865" {
		t.Fatalf("fixed release nightly not offered: %+v", r)
	}
	if !strings.Contains(r.Variants[0].Title, "prerelease") {
		t.Fatal("nightly status hidden")
	}
}

func TestUnchangedSearchMetadataUsesVerifiedCache(t *testing.T) {
	for _, modified := range []string{"same", "changed"} {
		t.Run(modified, func(t *testing.T) {
			details := 0
			c := &Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				body := `[{"id":"author/cache","lastModified":"` + modified + `","downloads":900,"likes":8}]`
				if r.URL.Path != "/api/models" {
					details++
					body = `{"id":"author/cache","sha":"` + strings.Repeat("a", 40) + `","lastModified":"changed","siblings":[]}`
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})}, Cached: func(row Entry) (Entry, bool) {
				return Entry{ID: "author/cache", Source: "huggingface", Modified: "same", VariantsChecked: true, Downloads: 1, Likes: 1}, true
			}}
			p, err := c.Search(t.Context(), Query{Source: "huggingface"})
			if err != nil {
				t.Fatal(err)
			}
			if modified == "same" {
				if details != 0 || p.Entries[0].Downloads != 900 || p.Entries[0].Likes != 8 {
					t.Fatal("cache was not reused with fresh ranking metrics")
				}
			} else if details != 1 {
				t.Fatal("changed repository incorrectly trusted cached metadata")
			}
		})
	}
}
