package library

import (
	"carryondrive/internal/reader"
	"carryondrive/internal/uilocale"
	"context"
	"encoding/json"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ReaderRequest struct{ Kind, Query, ID, Path, Language string }

const readerHitLimit = 6

func validReaderPath(format, path string) bool {
	switch format {
	case "ZIM", "":
		return reader.ValidArticlePath(path)
	case "PDF", "TXT", "EPUB":
		n, e := strconv.Atoi(path)
		return e == nil && n > 0 && n <= 500001 && strconv.Itoa(n) == path
	}
	return false
}

// Only accept IDs from the same constrained inventory as the AI index.
// A catalog result is a book link, never evidence for an answer.
func (w *Kiwix) ReaderLookup(ctx context.Context, q ReaderRequest) ([]AIIndexHit, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if len(q.Query) > 1024 || len(q.ID) > 512 || len(q.Path) > 2048 || !utf8.ValidString(q.Query+q.ID+q.Path) || strings.IndexFunc(q.Query+q.ID+q.Path, unicode.IsControl) >= 0 || !uilocale.Valid(q.Language) {
		return nil, fs.ErrInvalid
	}
	q.Query = strings.TrimSpace(q.Query)
	switch q.Kind {
	case "catalog", "search":
		if q.Path != "" || q.Kind == "search" && q.Query == "" {
			return nil, fs.ErrInvalid
		}
	case "read":
		if q.ID == "" {
			return nil, fs.ErrInvalid
		}
	default:
		return nil, fs.ErrInvalid
	}
	sources := w.indexSources()
	empty := []AIIndexHit{}
	if q.ID != "" {
		s, ok := sources[q.ID]
		if !ok {
			return nil, fs.ErrPermission
		}
		if q.Path != "" && !validReaderPath(s.Format, q.Path) {
			return nil, fs.ErrInvalid
		}
		if q.Kind != "catalog" {
			hits, err := w.readerSource(ctx, s, q)
			if err != nil {
				return nil, err
			}
			if strings.HasPrefix(s.ID, "loose:") && !w.l.aiOptions().Personal {
				return nil, fs.ErrPermission
			}
			return append(empty, hits...), ctx.Err()
		}
	}
	type candidate struct {
		s     aiIndexSource
		score int
	}
	var ordered []candidate
	for _, s := range sources {
		if q.ID != "" && s.ID != q.ID {
			continue
		}
		score := readerMatch(s.Title, q.Query)
		if q.Kind == "catalog" && q.Query != "" && score == 0 {
			continue
		}
		if q.Kind == "search" {
			if preferred := map[string]string{"nl": "nld", "en": "eng"}[q.Language]; preferred != "" && strings.Contains(s.Language, preferred) {
				score++
			}
		}
		ordered = append(ordered, candidate{s, score})
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if q.Kind == "search" && a.s.Total != b.s.Total {
			return a.s.Total > b.s.Total
		}
		if a.s.Title != b.s.Title {
			return a.s.Title < b.s.Title
		}
		return a.s.ID < b.s.ID
	})
	out := empty
	// This is a bounded native fallback, not an exhaustive USB scan.
	scan, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	for i, c := range ordered {
		if scan.Err() != nil {
			break
		}
		if q.Kind == "catalog" {
			out = append(out, AIIndexHit{ID: c.s.ID, Title: boundedIndexText(c.s.Title, 600), Score: float64(c.score)})
			if len(out) == readerHitLimit {
				break
			}
			continue
		}
		if i >= 12 {
			break
		}
		hits, e := w.readerSource(scan, c.s, q)
		if e == nil {
			out = append(out, hits...)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !w.l.aiOptions().Personal {
		kept := out[:0]
		for _, h := range out {
			if !strings.HasPrefix(h.ID, "loose:") {
				kept = append(kept, h)
			}
		}
		out = kept
	}
	return readerBest(out), nil
}

func readerBest(hits []AIIndexHit) []AIIndexHit {
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	return hits[:min(len(hits), readerHitLimit)]
}

func readerMatch(title, query string) int {
	if query == "" {
		return 0
	}
	title, query = strings.ToLower(title), strings.ToLower(query)
	if title == query {
		return 100
	}
	if strings.HasPrefix(title, query) {
		return 85
	}
	if strings.Contains(title, query) {
		return 70
	}
	terms := strings.Fields(query)
	for _, term := range terms {
		if !strings.Contains(title, term) {
			return 0
		}
	}
	return 50
}

func (w *Kiwix) readerSource(ctx context.Context, s aiIndexSource, q ReaderRequest) ([]AIIndexHit, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if s.Format == "ZIM" {
		if q.Path == "" && q.Query == "" {
			return nil, fs.ErrInvalid
		}
		var hits []AIIndexHit
		e := w.withReader(ctx, s.ID, func(server *reader.Server) error {
			if q.Path != "" {
				text := server.ArticleText(ctx, q.Path)
				if strings.TrimSpace(text) == "" {
					return fs.ErrNotExist
				}
				title := strings.ReplaceAll(q.Path, "_", " ")
				for _, line := range strings.Split(text, "\n") {
					if strings.HasPrefix(line, "# ") {
						title = strings.TrimSpace(line[2:])
						break
					}
				}
				hits = append(hits, AIIndexHit{ID: s.ID, Path: q.Path, Title: boundedIndexText(s.Title+" · "+title, 600), Text: readerArticleExcerpt(text, q.Query), Score: 100})
				return nil
			}
			results, e := server.Search(ctx, q.Query)
			if e != nil {
				return e
			}
			for _, h := range results.Hits {
				if !validReaderPath("ZIM", h.Path) {
					continue
				}
				score := max(1, readerMatch(h.Title, q.Query))
				hits = append(hits, AIIndexHit{ID: s.ID, Path: h.Path, Title: boundedIndexText(s.Title+" · "+h.Title, 600), Text: boundedIndexText(h.Snippet, 2200), Score: float64(score)})
			}
			hits = readerBest(hits)
			for i := range hits {
				if i >= 2 || ctx.Err() != nil {
					break
				}
				if hits[i].Text == "" || q.Kind == "read" {
					body := server.ArticleText(ctx, hits[i].Path)
					if body != "" {
						hits[i].Text = readerExcerpt(body, q.Query)
					}
				}
			}
			return nil
		})
		return hits, e
	}
	var pages []string
	if s.Format == "PDF" {
		raw, e := w.l.PDFPages(s.ID, nil)
		if e != nil {
			return nil, e
		}
		if json.Unmarshal(raw, &pages) != nil || len(pages) > 10000 {
			return nil, fs.ErrInvalid
		}
	} else {
		f, format, e := w.l.SearchFile(s.ID)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		pages, e = DocumentText(f, format)
		if e != nil {
			return nil, e
		}
	}
	return readerPages(ctx, s, pages, q)
}

func readerPages(ctx context.Context, s aiIndexSource, pages []string, q ReaderRequest) ([]AIIndexHit, error) {
	label := map[string]string{"TXT": "line", "PDF": "page", "EPUB": "paragraph"}[s.Format]
	if q.Language == "nl" {
		label = map[string]string{"TXT": "regel", "PDF": "pagina", "EPUB": "alinea"}[s.Format]
	}
	start, end := 0, len(pages)
	if q.Path != "" {
		n, e := strconv.Atoi(q.Path)
		if e != nil || n < 1 || n > len(pages) {
			return nil, fs.ErrInvalid
		}
		start, end = n-1, n
	}
	var hits []AIIndexHit
	for i := start; i < end; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := strings.TrimSpace(pages[i])
		if line == "" {
			continue
		}
		score := readerMatch(line, q.Query)
		if q.Path == "" && q.Query != "" && score == 0 {
			continue
		}
		pos := strconv.Itoa(i + 1)
		hits = append(hits, AIIndexHit{ID: s.ID, Title: boundedIndexText(s.Title+" · "+label+" "+pos, 600), Path: pos, Text: readerExcerpt(line, q.Query), Score: float64(score)})
		if len(hits) >= readerHitLimit {
			hits = readerBest(hits)
			if q.Query == "" || hits[len(hits)-1].Score == 100 {
				break
			}
		}
	}
	return readerBest(hits), nil
}

// Keep the original text verbatim, including around non-ASCII matches.
func readerExcerpt(text, query string) string {
	text = strings.TrimSpace(text)
	if len(text) <= 2200 || query == "" {
		return boundedIndexText(text, 2200)
	}
	lower := strings.ToLower(text)
	start := strings.Index(lower, strings.ToLower(query))
	if start < 0 {
		for _, term := range strings.Fields(strings.ToLower(query)) {
			if start = strings.Index(lower, term); start >= 0 {
				break
			}
		}
	}
	if start <= 0 {
		return boundedIndexText(text, 2200)
	}
	offset := 0
	for n := utf8.RuneCountInString(lower[:start]); n > 0; n-- {
		_, size := utf8.DecodeRuneInString(text[offset:])
		offset += size
	}
	// Preserve the complete introduction when the match already fits there.
	if offset+len(query) <= 2100 {
		return boundedIndexText(text, 2200)
	}
	offset = max(0, offset-750)
	for offset > 0 && !utf8.RuneStart(text[offset]) {
		offset--
	}
	if i := strings.IndexAny(text[offset:offset+400], ".!?\n"); i >= 0 {
		offset += i + 1
	}
	return boundedIndexText(strings.TrimSpace(text[offset:]), 2200)
}

// Keep the introduction and short verbatim excerpts from later sections.
// Prefer a matching heading over a passing mention in the introduction.
func readerArticleExcerpt(text, query string) string {
	text = strings.TrimSpace(text)
	if len(text) <= 2200 {
		return text
	}
	sections := strings.Split(text, "\n## ")
	if len(sections) < 2 {
		return readerExcerpt(text, query)
	}
	if query != "" {
		for _, section := range sections[1:] {
			heading, _, _ := strings.Cut(section, "\n")
			if readerMatch(heading, query) > 0 {
				return boundedIndexText(section, 2200)
			}
		}
		return readerExcerpt(text, query)
	}
	result := boundedIndexText(sections[0], 1100)
	for _, section := range sections[1:] {
		if len(result) > 1950 {
			break
		}
		section = strings.TrimSpace(section)
		if section == "" {
			continue
		}
		result += "\n[…]\n" + boundedIndexText(section, min(440, 2190-len(result)))
	}
	return result
}
