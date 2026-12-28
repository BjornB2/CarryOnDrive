package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"strings"
)

func editionChoice(b wiki.Book) string {
	var group string
	switch b.Format {
	case "":
		if series(b) == "" {
			return ""
		}
		group = "zim:" + series(b)
	case "PDF", "PMTILES", "GZ":
		group = b.Format + ":" + b.Name
	default:
		return ""
	}
	return fmt.Sprintf("Config/versions/%x.txt", sha256.Sum256([]byte(group)))
}
func (l *Library) chooseEditions(books []wiki.Book) {
	groups := map[string][]int{}
	for i, b := range books {
		if k := editionChoice(b); k != "" {
			groups[k] = append(groups[k], i)
		}
	}
	for k, indices := range groups {
		if len(indices) < 2 {
			continue
		}
		chosen, _ := l.read(k)
		best := indices[0]
		for _, i := range indices {
			b := books[i]
			if b.ID == string(chosen) {
				best = i
				break
			}
			if b.Format == "" && newer(b, books[best]) || b.Format != "" && versionAfter(b.Date, books[best].Date) {
				best = i
			}
		}
		for _, i := range indices {
			books[i].Preferred = i == best
			books[i].Alternate = i != best
		}
	}
}
func (w *Kiwix) RestoreEdition(ctx context.Context, id string) error {
	l := w.l
	if !l.packageMu.TryLock() {
		return fs.ErrExist
	}
	defer l.packageMu.Unlock()
	var b wiki.Book
	if strings.HasPrefix(id, "document:") {
		p, ok := l.document(id)
		if !ok || p.Kind != "pdf" && p.Kind != "map" && p.Kind != "water" {
			return fs.ErrInvalid
		}
		f, e := l.verified(p)
		if e != nil {
			return e
		}
		f.Close()
		b = (PackageState{Package: p}).entry(l.Preferences().Language)
	} else {
		w.mu.Lock()
		d, ok := w.docs[id]
		w.mu.Unlock()
		if !ok || !d.Valid() || l.safe(bookPath(d.Book), false) != nil {
			return fs.ErrInvalid
		}
		f, e := l.root.Open(bookPath(d.Book))
		if e != nil {
			return e
		}
		defer f.Close()
		if e = transfer.CheckContext(ctx, f, d.Size, d.Digest, nil); e != nil {
			return e
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.docs[id].Digest != d.Digest {
			return fs.ErrInvalid
		}
		b = d.Book
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	k := editionChoice(b)
	if k == "" {
		return fs.ErrInvalid
	}
	return l.save(k, []byte(id))
}
