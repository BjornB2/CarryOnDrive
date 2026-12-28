package library

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"time"
)

// Auxiliary search requests use the same local embedding model as the AI index.
func (l *Library) ollamaScores(ctx context.Context, query string, texts []string) ([]float64, error) {
	if l.root == nil {
		return nil, fs.ErrNotExist
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	l.semantic.Lock()
	defer l.semantic.Unlock()
	if l.semantic.closed {
		return nil, fs.ErrClosed
	}
	w := &Kiwix{l: l}
	_, _, _, models, ok := w.indexRuntime()
	if !ok {
		return nil, fs.ErrNotExist
	}
	server, e := startBundledOllama(ctx, filepath.Join(l.state.Path, "Apps/AI/indexer-darwin-arm64/ollama/ollama"), models, "nomic-embed-text:v1.5")
	if e != nil {
		return nil, e
	}
	defer server.close()
	input := []string{"search_query: " + query}
	for _, t := range texts {
		input = append(input, "search_document: "+t)
	}
	data, e := json.Marshal(map[string]any{"model": "nomic-embed-text:v1.5", "input": input, "keep_alive": 0})
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", server.endpoint+"/api/embed", bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := server.client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	var out struct{ Embeddings [][]float64 }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out) != nil || len(out.Embeddings) != len(input) {
		return nil, fs.ErrInvalid
	}
	scores := make([]float64, len(texts))
	for i, v := range out.Embeddings[1:] {
		if len(v) != len(out.Embeddings[0]) {
			return nil, fs.ErrInvalid
		}
		var dot, a, b float64
		for j, x := range v {
			y := out.Embeddings[0][j]
			dot += x * y
			a += x * x
			b += y * y
		}
		if a*b == 0 {
			return nil, fs.ErrInvalid
		}
		scores[i] = dot / math.Sqrt(a*b)
	}
	return scores, nil
}
func (l *Library) ollamaRank(ctx context.Context, q RerankRequest) (RerankResult, error) {
	scores, e := l.ollamaScores(ctx, q.Query, q.Texts)
	if e != nil {
		return RerankResult{}, e
	}
	ids := make([]int, len(scores))
	for i := range ids {
		ids[i] = i
	}
	sort.SliceStable(ids, func(i, j int) bool { return scores[ids[i]] > scores[ids[j]] })
	return RerankResult{Indices: ids[:q.TopN]}, nil
}
