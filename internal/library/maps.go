package library

import (
	"carryondrive/internal/transfer"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
)

//go:embed mapdata
var mapData embed.FS
var legacyMapPackages = func() []Package {
	b, e := mapData.ReadFile("mapdata/catalog.json")
	if e != nil {
		panic(e)
	}
	var items []Package
	if e = json.Unmarshal(b, &items); e != nil {
		panic(e)
	}
	extra, e := mapData.ReadFile("mapdata/europe.json")
	if e != nil {
		panic(e)
	}
	var europe []Package
	if e = json.Unmarshal(extra, &europe); e != nil {
		panic(e)
	}
	items = append(items, europe...)
	raw, e := mapData.ReadFile("mapdata/extract-catalog.json")
	if e != nil {
		panic(e)
	}
	var extracts []Package
	if e = json.Unmarshal(raw, &extracts); e != nil {
		panic(e)
	}
	return append(items, extracts...)
}()

var mapPackages = func() []Package {
	raw, err := mapData.ReadFile("mapdata/stable-catalog.json")
	if err != nil {
		panic(err)
	}
	var current []Package
	if err = json.Unmarshal(raw, &current); err != nil {
		panic(err)
	}
	for _, p := range legacyMapPackages {
		p.LegacyMap = true
		current = append(current, p)
	}
	return current
}()

func (p Package) resumable() bool { return p.Kind == "map" || p.Kind == "software" }

// Each span describes bytes in the pinned Protomaps build, in the order
// used by go-pmtiles. The local directory precedes the concatenated spans.
// Only wanted bytes reach staging, so its length is the restart position.
type span [2]int64

// directMap identifies pinned collections of complete PMTiles archives.
// These files retain their publisher's SHA-256; no extraction plan is needed.
func (p Package) directMap() bool {
	return p.Kind == "map" && strings.HasSuffix(p.URL, ".pmtiles") &&
		(strings.HasPrefix(p.URL, "https://github.com/p-souto/project-nomad-extra-maps/releases/download/v1/") ||
			strings.HasPrefix(p.URL, "https://github.com/whitespring/project-nomad-maps-europe/releases/download/v1/") ||
			strings.HasPrefix(p.URL, "https://media.githubusercontent.com/media/travelingnomad1/project-nomad-maps/edd046bf741bde5d4cf54662168418e2a9162ca3/pmtiles/europe/"))
}

func (p Package) mapDownload(ctx context.Context, c *http.Client, f *os.File, progress func(int64)) error {
	if p.directMap() {
		return transfer.Download(ctx, c, f, []string{p.URL}, p.Size, progress)
	}
	base := "mapdata/" + strings.TrimPrefix(p.ID, "map-")
	head, e := mapData.ReadFile(base + ".head")
	if e != nil {
		return e
	}
	raw, e := mapData.ReadFile(base + ".json")
	if e != nil {
		return e
	}
	var plan []span
	if e = json.Unmarshal(raw, &plan); e != nil {
		return e
	}
	return p.mapSpans(ctx, c, f, progress, head, plan)
}
func (p Package) mapSpans(ctx context.Context, c *http.Client, f *os.File, progress func(int64), head []byte, plan []span) error {
	off, e := f.Seek(0, io.SeekEnd)
	if e != nil {
		return e
	}
	if off < 0 || off > p.Size {
		return fs.ErrInvalid
	}
	if off < int64(len(head)) {
		if _, e = f.Write(head[off:]); e != nil {
			return e
		}
		off = int64(len(head))
	}
	if progress == nil {
		progress = func(int64) {}
	}
	progress(off)
	skip := off - int64(len(head))
	for len(plan) > 0 && skip >= plan[0][1] {
		skip -= plan[0][1]
		plan = plan[1:]
	}
	if len(plan) > 0 {
		plan[0][0] += skip
		plan[0][1] -= skip
	}
	buf := make([]byte, 128<<10)
	for len(plan) > 0 {
		start := plan[0][0]
		end := start + plan[0][1]
		i := 1
		// Coalesce nearby reads without storing intervening tile data.
		for i < len(plan) && plan[i][0] >= end && plan[i][0]-end < 65536 && end-start < 16<<20 {
			end = plan[i][0] + plan[i][1]
			i++
		}
		req, e := http.NewRequestWithContext(ctx, "GET", p.URL, nil)
		if e != nil {
			return e
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
		res, e := c.Do(req)
		if e != nil {
			return e
		}
		e = func() error {
			defer res.Body.Close()
			if res.StatusCode == 404 || res.StatusCode == 410 {
				return fmt.Errorf("map source is no longer available (HTTP %d); update CarryOnDrive to obtain current map download choices", res.StatusCode)
			}
			prefix := fmt.Sprintf("bytes %d-%d/", start, end-1)
			raw, ok := strings.CutPrefix(res.Header.Get("Content-Range"), prefix)
			total, parseErr := strconv.ParseInt(raw, 10, 64)
			if res.StatusCode != 206 || !ok || parseErr != nil || total < end {
				return fmt.Errorf("Protomaps HTTP %d: unexpected range", res.StatusCode)
			}
			for _, s := range plan[:i] {
				if _, e := io.CopyN(io.Discard, res.Body, s[0]-start); e != nil {
					return e
				}
				for left := s[1]; left > 0; {
					n, e := io.ReadFull(res.Body, buf[:min(int64(len(buf)), left)])
					if e != nil {
						return e
					}
					if _, e = f.Write(buf[:n]); e != nil {
						return e
					}
					left -= int64(n)
					off += int64(n)
					progress(off)
				}
				start = s[0] + s[1]
			}
			return nil
		}()
		if e != nil {
			return e
		}
		plan = plan[i:]
	}
	if off != p.Size {
		return io.ErrUnexpectedEOF
	}
	return nil
}

// MapBytes serves only pinned archives on this drive. Never accept a file path.
func (l *Library) MapBytes(id string, offset, length int64) ([]byte, error) {
	items := l.availableMaps()
	if strings.HasPrefix(id, "document:water-") {
		items = append(append([]Package{}, waterPackages...), oldWater...)
		if d := l.definitions.Load(); d != nil {
			items = append(append([]Package{}, items...), d.Packages...)
		}
	}
	for _, p := range items {
		if p.documentID() != id {
			continue
		}
		if offset < 0 || length <= 0 || length > 8<<20 || offset > p.Size-length {
			return nil, fs.ErrInvalid
		}
		if l.safe(p.Path(), false) != nil || l.statusCheck(p) != nil {
			return nil, fs.ErrNotExist
		}
		f, e := l.root.Open(p.Path())
		if e != nil {
			return nil, e
		}
		defer f.Close()
		b := make([]byte, length)
		_, e = f.ReadAt(b, offset)
		return b, e
	}
	return nil, fs.ErrNotExist
}

func (l *Library) availableMaps() []Package {
	d := l.definitions.Load()
	out := append([]Package{}, mapPackages...)
	if d != nil {
		for _, p := range d.Packages {
			if p.Kind == "map" {
				out = append(out, p)
			}
		}
	}
	for _, r := range l.archivedExtracts(out) {
		out = append(out, r.Package)
	}
	return out
}
