package library

import (
	"carryondrive/internal/uilocale"
	"context"
	"encoding/json"
	"io/fs"
	"sort"
	"strings"
	"unicode"
)

type proposalGroup uint8

const (
	calculatorGroup proposalGroup = iota
	factsGroup
	libraryGroup
)

func (q Question) group() proposalGroup {
	if q.readerTools {
		return libraryGroup
	}
	if q.systemTools {
		return factsGroup
	}
	return calculatorGroup
}
func librarySearchSpec() []nativeTool {
	return []nativeTool{{"function", nativeToolSpec{
		Name: "search_library", Description: "Search the offline library for an article or topic. Supply only short search terms, preserving exact article titles.",
		Parameters: map[string]any{"type": "object", "required": []string{"query"}, "properties": map[string]any{"query": map[string]string{"type": "string"}}, "additionalProperties": false},
	}}}
}
func readerArguments(_ string, args json.RawMessage) (string, error) {
	var fields map[string]string
	if !nativeUniqueJSON(args) || json.Unmarshal(args, &fields) != nil || len(fields) != 1 {
		return "", fs.ErrInvalid
	}
	term := strings.TrimSpace(fields["query"])
	if term == "" || len(term) > 512 || strings.ContainsAny(term, "/\\") || strings.IndexFunc(term, unicode.IsControl) >= 0 {
		return "", fs.ErrInvalid
	}
	return term, nil
}
func (w *Kiwix) ReaderAction(ctx context.Context, r ReaderRequest) ([]AIIndexHit, string, error) {
	if w.l.aiOptions().DisableReaderTools {
		return nil, "", fs.ErrPermission
	}
	if !uilocale.Valid(r.Language) || len(r.Query) > 512 || strings.IndexFunc(r.Query+r.ID+r.Path, unicode.IsControl) >= 0 || len(r.Path) > 2048 || len(r.ID) > 512 {
		return nil, "", fs.ErrInvalid
	}
	r.Query = strings.TrimSpace(r.Query)
	route := "direct"
	switch r.Kind {
	case "auto":
		if r.Query == "" || r.Path != "" || r.ID != "" {
			return nil, "", fs.ErrInvalid
		}
		if err := w.PauseAIIndex(ctx); err != nil {
			return nil, "", err
		}
		q := Question{Mode: "chat", Language: r.Language, Question: r.Query, readerTools: true}
		term, err := w.askStream(ctx, q, nil)
		if err != nil {
			return nil, "", err
		}
		if term == "NONE" || term == "" {
			return []AIIndexHit{}, "none", nil
		}
		r.Kind = "search"
		r.Query = term
		route = "native"
	case "search", "catalog":
		if r.Path != "" || r.Query == "" {
			return nil, "", fs.ErrInvalid
		}
	case "read":
		if r.ID == "" {
			return nil, "", fs.ErrInvalid
		}
	default:
		return nil, "", fs.ErrInvalid
	}
	if w.l.aiOptions().DisableReaderTools {
		return nil, "", fs.ErrPermission
	}
	if r.Kind == "read" && r.Query != "" && r.Language != "en" {
		source, ok := w.indexSources()[r.ID]
		if !ok || r.Path != "" && !validReaderPath(source.Format, r.Path) {
			return nil, "", fs.ErrInvalid
		}
		if strings.HasPrefix(strings.ToLower(source.Language), "en") {
			if e := w.PauseAIIndex(ctx); e != nil {
				return nil, "", e
			}
			terms, e := w.SearchTerms(ctx, SearchTermsRequest{Question: r.Query, Language: r.Language, TargetLanguage: "en"})
			if e == nil && len(terms.Terms) > 0 {
				r.Query = strings.Join(terms.Terms, " ")
			}
		}
	}
	var hits []AIIndexHit
	if r.Kind == "search" {
		hits = w.readerIndexed(ctx, r)
		if len(hits) == 0 && ctx.Err() == nil && r.Language != aiIndexQueryLanguage && route == "direct" {
			terms, err := w.SearchTerms(ctx, SearchTermsRequest{Question: r.Query, Language: r.Language, TargetLanguage: aiIndexQueryLanguage})
			if err == nil && len(terms.Terms) > 0 {
				translated := r
				translated.Query = strings.Join(terms.Terms, " ")
				if !strings.EqualFold(translated.Query, r.Query) {
					hits = w.readerIndexed(ctx, translated)
				}
			}
		}
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if len(hits) == 0 {
		var err error
		hits, err = w.ReaderLookup(ctx, r)
		if err != nil {
			return nil, "", err
		}
	}
	settings := w.l.aiOptions()
	if settings.DisableReaderTools {
		return nil, "", fs.ErrPermission
	}
	if !settings.Personal {
		for _, h := range hits {
			if strings.HasPrefix(h.ID, "loose:") {
				return nil, "", fs.ErrPermission
			}
		}
	}
	if hits == nil {
		hits = []AIIndexHit{}
	}
	return hits, route, nil
}

func (w *Kiwix) readerIndexed(ctx context.Context, r ReaderRequest) []AIIndexHit {
	var hits []AIIndexHit
	req := AIIndexSearchRequest{Query: r.Query, Language: r.Language}
	if r.ID != "" {
		req.IDs = []string{r.ID}
	}
	if result, err := w.SearchAIIndex(ctx, req); err == nil && len(result.Hits) > 0 {
		sources := w.indexSources()
		seen := map[[2]string]bool{}
		for _, h := range result.Hits {
			key := [2]string{h.ID, h.Path}
			s, ok := sources[h.ID]
			if !ok || seen[key] || !validReaderPath(s.Format, h.Path) || strings.TrimSpace(h.Text) == "" || r.ID != "" && r.ID != h.ID {
				continue
			}
			if readerMatch(h.Title+" "+h.Text, r.Query) == 0 {
				continue
			}
			seen[key] = true
			hits = append(hits, h)
		}
	}
	// Keep index order within each title match class.
	score := func(h AIIndexHit) int {
		_, title, ok := strings.Cut(h.Title, " · ")
		if !ok {
			title = h.Title
		}
		return readerMatch(title, r.Query)
	}
	sort.SliceStable(hits, func(i, j int) bool { return score(hits[i]) > score(hits[j]) })
	return hits
}
