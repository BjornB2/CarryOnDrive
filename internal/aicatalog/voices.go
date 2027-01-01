package aicatalog

import (
	"context"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

type voice struct {
	Name, Quality string
	Language      struct {
		Code, Family string
		English      string `json:"name_english"`
	}
	Files map[string]struct {
		Size int64 `json:"size_bytes"`
	}
}

func (c *Client) voiceIndex(ctx context.Context) (map[string]voice, error) {
	var index map[string]voice
	_, e := c.get(ctx, "https://huggingface.co/rhasspy/piper-voices/resolve/main/voices.json", &index)
	return index, e
}
func (c *Client) Piper(ctx context.Context, search string) (Page, error) {
	p := Page{At: time.Now().UTC(), Entries: []Entry{}}
	index, e := c.voiceIndex(ctx)
	if e != nil {
		return p, e
	}
	keys := make([]string, 0, len(index))
	for k, v := range index {
		if search == "" || strings.Contains(strings.ToLower(k+" "+v.Language.English), strings.ToLower(search)) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := index[k]
		p.Entries = append(p.Entries, Entry{ID: k, Source: "piper", Name: v.Name + " · " + v.Language.English + " · " + v.Quality, Author: "Rhasspy", Type: "tts", Languages: []string{v.Language.Family, v.Language.Code}})
	}
	return p, nil
}
func (c *Client) inspectPiper(ctx context.Context, id string) (Entry, error) {
	index, e := c.voiceIndex(ctx)
	if e != nil {
		return Entry{}, e
	}
	v, ok := index[id]
	if !ok {
		return Entry{}, fs.ErrInvalid
	}
	scope := ""
	for name := range v.Files {
		if strings.HasSuffix(name, ".onnx") {
			scope = path.Dir(name) + "/"
			break
		}
	}
	if scope == "" {
		return Entry{}, fs.ErrInvalid
	}
	r, e := c.inspectHF(ctx, "huggingface", "rhasspy/piper-voices", scope)
	if e != nil {
		return r, e
	}
	r.Scope = id
	r.Name = v.Name + " · " + v.Language.English + " · " + v.Quality
	r.Languages = []string{v.Language.Family, v.Language.Code}
	r.Type = "tts"
	// Keep the repository ID as file authority and a stable voice-scoped identity.
	for i := range r.Variants {
		r.Variants[i].ID = Hash("piper\x00" + id)
		if v.Language.Family == "zh" || v.Language.Family == "ja" || v.Language.Family == "th" {
			r.Variants[i].Status = "incomplete"
			r.Variants[i].Warning = "Deze taal vereist extra fonemisatiepakketten/modeldata die nog niet volledig zijn vastgesteld."
		}
	}
	return r, nil
}
