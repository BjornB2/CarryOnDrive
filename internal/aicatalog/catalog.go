// Package aicatalog resolves public, revision-pinned AI distribution sets.
// It never executes repository code, accepts a caller URL, or authenticates.
package aicatalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Limit = 16 << 20

var ErrSource = errors.New("Catalogusbron niet beschikbaar; bewaarde resultaten blijven behouden.")
var RepoRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,95}/[A-Za-z0-9][A-Za-z0-9._-]{0,95}$`)
var DigestRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var RevisionRE = regexp.MustCompile(`^[a-f0-9]{40,64}$`)
var splitRE = regexp.MustCompile(`(?i)^(.*)-(\d{5})-of-(\d{5})\.gguf$`)
var quantRE = regexp.MustCompile(`(?i)(?:^|[. _-])(IQ[1-4]_[A-Z0-9_]+|Q[2-8]_[A-Z0-9_]+|F32|F16|BF16|INT8)(?:[. -]|$)`)
var paramRE = regexp.MustCompile(`(?i)(?:^|[-_ /])(\d+(?:\.\d+)?)[bB](?:[-_ /]|$)`)

type File struct {
	Name, URL, SHA256, Role string
	Size                    int64
}
type Variant struct {
	Builtin                                                        bool `json:",omitempty"`
	ID, Title, Platform, Compute, Format, Quantization, Parameters string
	Status, Warning, Integrity, Revision                           string
	Engines                                                        []string
	Files                                                          []File
	Size                                                           int64
	// Local references are supplied by the library, never the source adapter.
	PackageID string
	Present   bool
}
type Entry struct {
	VariantsChecked                                                                  bool   `json:",omitempty"`
	CheckedAt                                                                        string `json:",omitempty"`
	ID, Source, Name, Author, Type, License, Published, Modified, Description, Scope string
	Languages                                                                        []string
	Downloads, Likes                                                                 int64
	Trending                                                                         *float64
	Variants                                                                         []Variant
	Card                                                                             string
}
type Page struct {
	Entries       []Entry
	At            time.Time
	Next, Warning string
	Cached        bool
}
type Query struct{ Source, Search, Sort, Cursor string }
type Client struct {
	HTTP   *http.Client
	Cached func(Entry) (Entry, bool)
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || !AllowedURL(r.URL.String()) {
			return fs.ErrPermission
		}
		return nil
	}}}
}
func Hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func AllowedURL(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	switch u.Hostname() {
	case "huggingface.co", "api.github.com", "github.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com", "pypi.org", "files.pythonhosted.org", "cas-bridge.xethub.hf.co", "download.visualstudio.microsoft.com":
		return true
	}
	return strings.HasSuffix(u.Hostname(), ".cdn.hf.co")
}
func (c *Client) get(ctx context.Context, address string, out any) (http.Header, error) {
	if !AllowedURL(address) {
		return nil, fs.ErrPermission
	}
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "CarryOnDrive-AI-Catalogue/1")
	req.Header.Set("Accept", "application/json")
	res, e := c.HTTP.Do(req)
	if e != nil {
		return nil, ErrSource
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrSource, res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, Limit+1))
	if e != nil || len(b) > Limit {
		return nil, ErrSource
	}
	if p, ok := out.(*string); ok {
		*p = strings.ToValidUTF8(string(b), "�")
		return res.Header, nil
	}
	if json.Unmarshal(b, out) != nil {
		return nil, ErrSource
	}
	return res.Header, nil
}
func (c *Client) Text(ctx context.Context, address string) (string, error) {
	var s string
	_, e := c.get(ctx, address, &s)
	return s, e
}

type hfModel struct {
	ID, SHA, Author         string
	PipelineTag             string `json:"pipeline_tag"`
	Gated                   any
	Private                 bool
	Downloads, Likes        int64
	TrendingScore           *float64
	CreatedAt, LastModified string
	Tags                    []string
	CardData                struct {
		License  any
		Language any
	}
	Siblings []struct {
		Filename string `json:"rfilename"`
		Size     int64
		LFS      *struct {
			SHA256 string
			Size   int64
		}
	}
	GGUF struct {
		Architecture string
		Total        int64
	}
}

func stringsOf(x any) []string {
	switch v := x.(type) {
	case string:
		return []string{v}
	case []any:
		var a []string
		for _, s := range v {
			if t, ok := s.(string); ok {
				a = append(a, t)
			}
		}
		return a
	}
	return nil
}
func (m hfModel) public() bool {
	return !m.Private && (m.Gated == nil || m.Gated == false || m.Gated == "false")
}
func (m hfModel) entry() Entry {
	t := "llm"
	if m.PipelineTag == "automatic-speech-recognition" {
		t = "asr"
	}
	if m.PipelineTag == "text-to-speech" {
		t = "tts"
	}
	a := m.Author
	if a == "" {
		a, _, _ = strings.Cut(m.ID, "/")
	}
	lic := strings.Join(stringsOf(m.CardData.License), ", ")
	langs := stringsOf(m.CardData.Language)
	for _, tag := range m.Tags {
		if lic == "" && strings.HasPrefix(tag, "license:") {
			lic = strings.TrimPrefix(tag, "license:")
		}
		if strings.HasPrefix(tag, "language:") {
			langs = append(langs, strings.TrimPrefix(tag, "language:"))
		}
	}
	return Entry{ID: m.ID, Source: "huggingface", Name: m.ID, Author: a, Type: t, License: lic, Languages: langs, Downloads: m.Downloads, Likes: m.Likes, Trending: m.TrendingScore, Published: m.CreatedAt, Modified: m.LastModified}
}
func (c *Client) Search(ctx context.Context, q Query) (Page, error) {
	p := Page{At: time.Now().UTC(), Entries: []Entry{}}
	if q.Source == "engines" {
		return c.Engines(ctx)
	}
	if q.Source == "sherpa" {
		return c.Sherpa(ctx, q.Search)
	}
	if q.Source == "piper" {
		return c.Piper(ctx, q.Search)
	}
	if q.Source == "whisper" {
		e, err := c.Inspect(ctx, "huggingface", "ggerganov/whisper.cpp")
		p.Entries = []Entry{e}
		return p, err
	}
	if q.Source != "huggingface" && q.Source != "" {
		return p, fs.ErrInvalid
	}
	sorts := map[string]string{"trending": "trendingScore", "downloads": "downloads", "likes": "likes", "published": "createdAt", "modified": "lastModified"}
	s := sorts[q.Sort]
	if s == "" {
		s = "downloads"
	}
	address := "https://huggingface.co/api/models?" + url.Values{"search": {q.Search}, "sort": {s}, "direction": {"-1"}, "limit": {"30"}, "full": {"true"}, "cardData": {"true"}, "filter": {"gguf"}}.Encode()
	if q.Cursor != "" {
		u, e := url.Parse(q.Cursor)
		if e != nil || u.Scheme != "https" || u.Host != "huggingface.co" || u.Path != "/api/models" || u.User != nil {
			return p, fs.ErrInvalid
		}
		query := u.Query()
		query.Set("filter", "gguf")
		u.RawQuery = query.Encode()
		address = u.String()
	}
	var list []hfModel
	h, e := c.get(ctx, address, &list)
	if e != nil {
		return p, e
	}
	for _, m := range list {
		if !m.public() {
			continue
		}
		switch m.PipelineTag {
		case "text-to-image", "image-to-image", "image-to-video", "text-to-video", "audio-to-audio", "text-to-audio":
			continue
		}
		p.Entries = append(p.Entries, m.entry())
	}
	for _, link := range strings.Split(h.Get("Link"), ",") {
		if strings.Contains(link, `rel="next"`) {
			a := strings.Index(link, "<")
			b := strings.Index(link, ">")
			if a >= 0 && b > a {
				p.Next = link[a+1 : b]
			}
		}
	}
	// Resolve actual files before presenting the default complete-only catalogue.
	// The general Hub list contains tags, not an offline dependency manifest.
	rows := p.Entries
	resolved := make([]Entry, len(rows))
	jobs := make(chan int, len(rows))
	for i := range rows {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range 3 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					continue
				}
				if c.Cached != nil {
					if cached, ok := c.Cached(rows[i]); ok && cached.ID == rows[i].ID && cached.Source == "huggingface" && cached.Scope == rows[i].Scope && rows[i].Modified != "" && cached.Modified == rows[i].Modified && (cached.VariantsChecked || len(cached.Variants) > 0) && ValidEntry(cached) {
						cached.Downloads = rows[i].Downloads
						cached.Likes = rows[i].Likes
						cached.Trending = rows[i].Trending
						cached.VariantsChecked = true
						resolved[i] = cached
						continue
					}
				}
				r, err := c.inspectHF(ctx, "huggingface", rows[i].ID, "")
				if err == nil {
					resolved[i] = r
				}
			}
		}()
	}
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	p.Entries = []Entry{}
	for _, r := range resolved {
		if r.VariantsChecked {
			p.Entries = append(p.Entries, r)
		} else {
			p.Warning = "Niet alle modelrepositories konden worden gecontroleerd; ongecontroleerde resultaten zijn overgeslagen. / Some model repositories could not be verified; unchecked results were omitted."
		}
	}
	return p, nil
}
func hfAddress(repo, revision, name string) string {
	return "https://huggingface.co/" + repo + "/resolve/" + revision + "/" + strings.Join(mapEscaped(strings.Split(name, "/")), "/")
}
func mapEscaped(a []string) []string {
	for i := range a {
		a[i] = url.PathEscape(a[i])
	}
	return a
}
func (c *Client) Inspect(ctx context.Context, source, id string) (Entry, error) {
	if source == "piper" {
		return c.inspectPiper(ctx, id)
	}
	return c.inspectHF(ctx, source, id, "")
}
func (c *Client) inspectHF(ctx context.Context, source, id, scope string) (Entry, error) {
	if source == "sherpa" {
		p, e := c.Sherpa(ctx, id)
		if e == nil {
			for _, r := range p.Entries {
				if r.ID == id {
					return r, nil
				}
			}
		}
		return Entry{}, ErrSource
	}
	if source == "piper" {
		source = "huggingface"
	}
	if source != "huggingface" || !RepoRE.MatchString(id) {
		return Entry{}, fs.ErrInvalid
	}
	var m hfModel
	_, err := c.get(ctx, "https://huggingface.co/api/models/"+id+"?blobs=true", &m)
	if err != nil {
		return Entry{}, err
	}
	if m.ID != id || !m.public() || !RevisionRE.MatchString(m.SHA) {
		return Entry{}, fs.ErrPermission
	}
	r := m.entry()
	r.VariantsChecked = true
	if strings.Contains(m.PipelineTag, "to-image") || strings.Contains(m.PipelineTag, "to-video") {
		return Entry{}, fs.ErrPermission
	}
	files := map[string]File{}
	for _, s := range m.Siblings {
		if scope != "" && !strings.HasPrefix(s.Filename, scope) && s.Filename != "README.md" && !strings.HasPrefix(strings.ToLower(s.Filename), "license") {
			continue
		}
		if !fs.ValidPath(s.Filename) || strings.ContainsAny(s.Filename, "\\\x00") {
			continue
		}
		f := File{Name: s.Filename, Size: s.Size, URL: hfAddress(id, m.SHA, s.Filename)}
		if s.LFS != nil {
			f.Size = s.LFS.Size
			f.SHA256 = s.LFS.SHA256
		}
		if !DigestRE.MatchString(f.SHA256) {
			f.SHA256 = ""
		}
		files[f.Name] = f
	}
	// Small Git objects have a Git object ID, not a content SHA-256. Fetch only
	// safe metadata and compute its content digest; model weights use the LFS hash.
	for name, f := range files {
		base := strings.ToLower(path.Base(name))
		if (base == "readme.md" || base == "model_card" || strings.HasPrefix(base, "license") || scope != "" && strings.HasSuffix(base, ".onnx.json")) && f.Size >= 0 && f.Size < 256<<10 {
			text, e := c.Text(ctx, f.URL)
			if e == nil && len(text) <= 256<<10 {
				f.Size = int64(len(text))
				f.SHA256 = Hash(text)
				f.Role = "metadata"
				files[name] = f
				if base == "readme.md" && r.Card == "" {
					r.Card = text
				}
				if base == "model_card" {
					r.Card = text
					r.License = ""
					for _, line := range strings.Split(text, "\n") {
						if a, b, ok := strings.Cut(strings.TrimSpace(line), "License:"); ok && strings.Trim(a, " *-#") == "" {
							r.License = strings.TrimSpace(b)
							break
						}
					}
				}
			}
		}
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	groups := map[string][]File{}
	counts := map[string]int{}
	seenSplit := map[string]map[int]bool{}
	for _, name := range names {
		lower := strings.ToLower(name)
		f := files[name]
		if strings.HasSuffix(lower, ".gguf") && !strings.Contains(lower, "mmproj") && !strings.Contains(lower, "projector") {
			k := name
			if s := splitRE.FindStringSubmatch(name); s != nil {
				k = s[1] + ".gguf"
				n, _ := strconv.Atoi(s[3])
				part, _ := strconv.Atoi(s[2])
				counts[k] = n
				if seenSplit[k] == nil {
					seenSplit[k] = map[int]bool{}
				}
				seenSplit[k][part] = true
			}
			groups[k] = append(groups[k], f)
		} else if id == "ggerganov/whisper.cpp" && strings.HasPrefix(path.Base(lower), "ggml-") && strings.HasSuffix(lower, ".bin") && !strings.Contains(lower, "test") {
			groups[name] = []File{f}
			r.Type = "asr"
		} else if strings.HasSuffix(lower, ".onnx") && strings.Contains(strings.ToLower(id), "piper") {
			cfg, ok := files[name+".json"]
			groups[name] = []File{f}
			if ok {
				groups[name] = append(groups[name], cfg)
			}
			r.Type = "tts"
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fs := groups[k]
		format := "GGUF"
		compat := []string{"llama.cpp", "KoboldCpp"}
		status, warning := "complete", ""
		if counts[k] > 0 {
			if counts[k] != len(fs) {
				status = "incomplete"
				warning = "Niet alle genummerde GGUF-delen aanwezig."
			}
			for i := 1; i <= counts[k]; i++ {
				if !seenSplit[k][i] {
					status = "incomplete"
					warning = "GGUF-deel ontbreekt."
				}
			}
		}
		if strings.HasSuffix(k, ".bin") {
			format = "GGML"
			compat = []string{"whisper.cpp"}
		}
		if strings.HasSuffix(k, ".onnx") {
			format = "ONNX"
			compat = []string{"Piper"}
			if len(fs) < 2 {
				status = "incomplete"
				warning = "ONNX-configuratie ontbreekt."
			}
		}
		if format == "GGUF" {
			if !KnownTextArchitecture(m.GGUF.Architecture) && status != "incomplete" {
				status = "uncertain"
				warning = "GGUF-architectuur niet als ondersteund vastgesteld; enginecompatibiliteit onzeker."
			}
			if strings.Contains(strings.ToLower(id), "vision") || strings.Contains(strings.ToLower(id), "vl-") || strings.Contains(strings.ToLower(id), "-vl") {
				status = "uncertain"
				warning = "Projector/tokenizervereisten voor dit multimodale model zijn niet vastgesteld."
			}
		}
		v := Variant{ID: Hash(id + "\x00" + k), Title: k, Format: format, Engines: compat, Status: status, Warning: warning, Revision: m.SHA, Files: fs, Integrity: "source-sha256"}
		if q := quantRE.FindStringSubmatch(k); len(q) > 1 {
			v.Quantization = strings.ToUpper(q[1])
		}
		if q := paramRE.FindStringSubmatch(id + "/" + k); len(q) > 1 {
			v.Parameters = q[1] + "B"
		}
		// Retain every required component and metadata alongside a revision-pinned set.
		included := map[string]bool{}
		for _, f := range v.Files {
			included[f.Name] = true
		}
		for _, name := range names {
			f := files[name]
			if included[name] {
				continue
			}
			if (f.Role == "metadata" || path.Base(name) == "MODEL_CARD") && !(strings.HasSuffix(name, ".onnx.json") && name != k+".json") {
				v.Files = append(v.Files, f)
			}
		}
		for _, f := range v.Files {
			if f.Size <= 0 {
				v.Status = "uncertain"
				v.Warning = "Bestandsgrootte onbekend."
			}
			v.Size += f.Size
			if !DigestRE.MatchString(f.SHA256) {
				v.Integrity = "local-sha256"
			}
		}
		if r.License == "" && v.Status != "incomplete" {
			v.Status = "uncertain"
			v.Warning = "Licentie niet vastgesteld."
		}
		if r.Card == "" && v.Status == "complete" {
			v.Status = "uncertain"
			v.Warning = "Modelkaart ontbreekt."
		}
		r.Variants = append(r.Variants, v)
	}
	if len(r.Variants) == 0 {
		r.Description = "Geen ondersteunde modelbestanden gevonden voor deze engines (GGUF, whisper.cpp GGML of Piper ONNX). Een algemene Hugging Face-repository is niet automatisch een offline installatiepakket. / No supported model files found for these engines (GGUF, whisper.cpp GGML or Piper ONNX). A general Hugging Face repository is not automatically an offline installation set."
	}
	return r, nil
}

// Reviewed text architectures for the supplied engine families; this is a
// capability rule, never a hand-maintained model inventory.
func KnownTextArchitecture(arch string) bool {
	switch arch {
	case "llama", "qwen2", "qwen3", "qwen3moe", "qwen35", "qwen35moe", "gemma", "gemma2", "gemma3", "phi3", "mistral", "mistral3":
		return true
	}
	return false
}
