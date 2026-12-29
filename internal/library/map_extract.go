package library

import (
	"bytes"
	"carryondrive/internal/transfer"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const extractSource = "https://build.protomaps.com/20261222.pmtiles"
const extractETag = `"3759c5661649c0bdda7c12d267f607df-524"`
const extractSourceSize int64 = 140521408980
const extractTileStart int64 = 16384
const extractTileEnd int64 = 140166545322
const extractPlanLimit = 32 << 20

func (x *ExtractPlan) sourceBounds() (int64, int64, bool) {
	if x.SourceURL == extractSource && x.SourceETag == extractETag && x.SourceSize == extractSourceSize {
		return extractTileStart, extractTileEnd, true
	}
	if x.SourceURL == "https://build.protomaps.com/20260811.pmtiles" && x.SourceETag == `"e4343a15fa4bf60f81112ba7784a3f73-512"` && x.SourceSize == 137295889397 && x.SourceHeaderSHA256 == "0ad3d5e1b680c0101399e9ada02355c859039149265ea3d500f93ac45baeed00" {
		return 16384, 136944963595, true
	}
	return 0, 0, false
}

type ExtractPlan struct {
	Schema                int
	SourceURL, SourceETag string
	SourceSize            int64
	SourceHeaderSHA256    string
	MaxZoom               int
	Head                  []byte
	Ranges                []span
	OutputSize            int64
	Country               string
	Bounds                [4]float64
}
type extractReceipt struct {
	Schema                                                    int
	Package                                                   Package
	ExtractID, ObservedSHA256, SourceETag, SourceHeaderSHA256 string
	OutputSize                                                int64
}
type extractCheckpoint struct {
	ExtractID string
	Offset    int64
	SHA256    string
}

var extractPlans sync.Map

func validSHA(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && strings.ToLower(s) == s
}
func digestBytes(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (p Package) identity() string {
	if p.ExtractID != "" {
		return "extract-" + p.ExtractID
	}
	return p.Digest
}
func (p Package) extractPlan() (*ExtractPlan, error) {
	if p.ExtractID == "" || p.Digest != "" || p.Kind != "map" || !validSHA(p.ExtractID) {
		return nil, fs.ErrInvalid
	}
	var plan *ExtractPlan
	if v, ok := extractPlans.Load(p.ExtractID); ok {
		plan = v.(*ExtractPlan)
	} else {
		raw, e := mapData.ReadFile("mapdata/extracts/" + p.ExtractID + ".json.gz")
		if e != nil {
			return nil, e
		}
		z, e := gzip.NewReader(bytes.NewReader(raw))
		if e != nil {
			return nil, e
		}
		data, e := io.ReadAll(io.LimitReader(z, extractPlanLimit+1))
		ce := z.Close()
		if e != nil {
			return nil, e
		}
		if ce != nil {
			return nil, ce
		}
		plan, e = decodeExtractPlan(data, p.ExtractID)
		if e != nil {
			return nil, e
		}
		extractPlans.Store(p.ExtractID, plan)
	}
	if p.Size != plan.OutputSize || p.Country != plan.Country || p.URL != plan.SourceURL || map[string]int{"compact": 12, "standard": 14, "full": 15, "world": 6}[p.Purpose] != plan.MaxZoom {
		return nil, fs.ErrInvalid
	}
	return plan, nil
}
func (x *ExtractPlan) validate() error {
	tileStart, tileEnd, sourceOK := x.sourceBounds()
	if x.Schema != 1 || !sourceOK || !validSHA(x.SourceHeaderSHA256) || x.Country == "" || (x.MaxZoom != 12 && x.MaxZoom != 14 && x.MaxZoom != 15 && !(x.MaxZoom == 6 && x.Country == "WLD")) || len(x.Head) < 127 || len(x.Head) > 16<<20 || len(x.Ranges) == 0 || len(x.Ranges) > 1000000 {
		return fs.ErrInvalid
	}
	if e := extractStructure(x.Head, x.OutputSize, x.MaxZoom); e != nil {
		return e
	}
	n := int64(len(x.Head))
	for _, r := range x.Ranges {
		if r[0] < tileStart || r[1] <= 0 || r[0] > tileEnd-r[1] || n > x.OutputSize-r[1] {
			return fs.ErrInvalid
		}
		n += r[1]
	}
	if n != x.OutputSize || math.IsNaN(x.Bounds[0]) || math.IsNaN(x.Bounds[1]) || math.IsNaN(x.Bounds[2]) || math.IsNaN(x.Bounds[3]) || x.Bounds[0] < -180 || x.Bounds[2] > 180 || x.Bounds[1] < -90 || x.Bounds[3] > 90 || x.Bounds[0] >= x.Bounds[2] || x.Bounds[1] >= x.Bounds[3] {
		return fs.ErrInvalid
	}
	return nil
}
func extractStructure(head []byte, size int64, maxZoom int) error {
	if len(head) < 127 || string(head[:7]) != "PMTiles" || head[7] != 3 || head[101] > byte(maxZoom) || head[100] > head[101] {
		return fs.ErrInvalid
	}
	u := func(i int) uint64 { return binary.LittleEndian.Uint64(head[i : i+8]) }
	if u(56) != uint64(len(head)) || size < int64(len(head)) || u(64) != uint64(size-int64(len(head))) {
		return fs.ErrInvalid
	}
	for _, i := range []int{8, 24, 40} {
		if u(i) > uint64(len(head)) || u(i+8) > uint64(len(head))-u(i) {
			return fs.ErrInvalid
		}
	}
	if u(8) < 127 || u(16) == 0 {
		return fs.ErrInvalid
	}
	return extractDirectories(head, size-int64(len(head)), maxZoom)
}
func (l *Library) readExtractReceipt(p Package) (extractReceipt, error) {
	var r extractReceipt
	var e error
	if e = l.safe(p.receipt(), false); e != nil {
		return r, e
	}
	raw, e := l.read(p.receipt())
	if e != nil {
		return r, e
	}
	plan, e := p.extractPlan()
	if e != nil {
		return r, e
	}
	if json.Unmarshal(raw, &r) != nil || r.Schema != 1 || r.Package.ID != p.ID || r.Package.Kind != p.Kind || r.Package.Version != p.Version || r.Package.ExtractID != p.ExtractID || r.Package.Digest != "" || r.Package.Size != p.Size || r.Package.URL != p.URL || r.Package.Country != p.Country || r.Package.Purpose != p.Purpose || r.ExtractID != p.ExtractID || r.OutputSize != p.Size || !validSHA(r.ObservedSHA256) || r.SourceETag != plan.SourceETag || r.SourceHeaderSHA256 != plan.SourceHeaderSHA256 {
		return r, fs.ErrInvalid
	}
	return r, nil
}
func (l *Library) contentDigest(p Package) (string, error) {
	if p.ExtractID == "" {
		return p.Digest, nil
	}
	r, e := l.readExtractReceipt(p)
	return r.ObservedSHA256, e
}
func (l *Library) verifyExtract(p Package, f *os.File) error {
	plan, e := p.extractPlan()
	if e != nil {
		return e
	}
	r, e := l.readExtractReceipt(p)
	if e != nil {
		return e
	}
	if e = transfer.Check(f, p.Size, r.ObservedSHA256, nil); e != nil {
		return e
	}
	head := make([]byte, len(plan.Head))
	if _, e = f.ReadAt(head, 0); e != nil {
		return e
	}
	if !bytes.Equal(head, plan.Head) {
		return transfer.BadDigest
	}
	return extractStructure(head, p.Size, plan.MaxZoom)
}
func (l *Library) installExtract(ctx context.Context, p Package, progress, checked func(int64), stageOnly bool) error {
	plan, e := p.extractPlan()
	if e != nil {
		return e
	}
	if e = l.writer(); e != nil {
		return e
	}
	if f, e := l.verified(p); e == nil {
		f.Close()
		return nil
	}
	if transfer.Plan(p.Size, l.received(p), l.Status().Free, 1<<20).Shortage > 0 {
		return fs.ErrInvalid
	}
	if e = l.safe(p.stage(), true); e != nil {
		return e
	}
	f, e := l.root.OpenFile(p.stage(), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || !transfer.SingleLink(f) {
		return fs.ErrPermission
	}
	before, e := l.root.Lstat(p.stage())
	if e != nil || !os.SameFile(st, before) {
		return fs.ErrPermission
	}
	c := &http.Client{Timeout: 24 * time.Hour, CheckRedirect: p.checkRedirect}
	if e = l.downloadExtract(ctx, c, p, plan, f, progress); e != nil {
		return e
	}
	if stageOnly {
		return nil
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	observed, e := observeExtract(ctx, f, p.Size, checked)
	if e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	// exFAT may assign a new file ID when the initially empty file grows.
	// Compare the current open descriptor with the current path, as for other
	// resumable packages; a replaced path or extra hard link is still rejected.
	completed, statErr := f.Stat()
	current, e := l.root.Lstat(p.stage())
	if statErr != nil || e != nil || !os.SameFile(completed, current) || !transfer.SingleLink(f) {
		return fs.ErrPermission
	}
	if e = l.writer(); e != nil {
		return e
	}
	if e = l.safe(p.Path(), true); e != nil {
		return e
	}
	if _, e = l.root.Lstat(p.Path()); e == nil {
		backup := fmt.Sprintf("Updates/damaged/%s-%d", p.ID, time.Now().UnixNano())
		if e = l.safe(backup, true); e != nil {
			return e
		}
		if e = l.root.Rename(p.Path(), backup); e != nil {
			return e
		}
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = l.root.Rename(p.stage(), p.Path()); e != nil {
		return e
	}
	receipt := extractReceipt{1, p, p.ExtractID, observed, plan.SourceETag, plan.SourceHeaderSHA256, p.Size}
	raw, e := json.Marshal(receipt)
	if e != nil {
		return e
	}
	if e = l.save(p.receipt(), raw); e != nil {
		return e
	}
	_ = l.root.Remove(p.stage() + ".checkpoint")
	l.checks.Delete(p.Path())
	l.indexMap(p)
	return nil
}
func extractRange(ctx context.Context, c *http.Client, plan *ExtractPlan, start, end int64) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", plan.SourceURL, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
	req.Header.Set("If-Match", plan.SourceETag)
	req.Header.Set("Accept-Encoding", "identity")
	res, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	if res.StatusCode == 404 || res.StatusCode == 410 {
		res.Body.Close()
		return nil, fmt.Errorf("map source is no longer available (HTTP %d); update CarryOnDrive to obtain current map download choices", res.StatusCode)
	}
	expected := fmt.Sprintf("bytes %d-%d/%d", start, end-1, plan.SourceSize)
	if res.StatusCode != 206 || res.Header.Get("Content-Range") != expected || res.Header.Get("ETag") != plan.SourceETag || (res.ContentLength >= 0 && res.ContentLength != end-start) || res.Header.Get("Content-Encoding") != "" {
		res.Body.Close()
		return nil, fmt.Errorf("extract source changed or invalid range: HTTP %d", res.StatusCode)
	}
	return res, nil
}
func (l *Library) downloadExtract(ctx context.Context, c *http.Client, p Package, plan *ExtractPlan, f *os.File, progress func(int64)) error {
	res, e := extractRange(ctx, c, plan, 0, 127)
	if e != nil {
		return e
	}
	header, e := io.ReadAll(io.LimitReader(res.Body, 128))
	res.Body.Close()
	if e != nil {
		return e
	}
	tileStart, tileEnd, sourceOK := plan.sourceBounds()
	if !sourceOK || len(header) != 127 || digestBytes(header) != plan.SourceHeaderSHA256 || string(header[:7]) != "PMTiles" || header[7] != 3 || binary.LittleEndian.Uint64(header[56:64]) != uint64(tileStart) || binary.LittleEndian.Uint64(header[64:72]) != uint64(tileEnd-tileStart) {
		return fs.ErrInvalid
	}
	// Only checkpointed, rehashed bytes are resumed. Uncommitted suffixes are discarded.
	var checkpoint extractCheckpoint
	var raw []byte
	ce := l.safe(p.stage()+".checkpoint", false)
	if ce == nil {
		raw, ce = l.read(p.stage() + ".checkpoint")
	}
	st, e := f.Stat()
	if e != nil {
		return e
	}
	offset := int64(0)
	h := sha256.New()
	if ce == nil && json.Unmarshal(raw, &checkpoint) == nil && checkpoint.ExtractID == p.ExtractID && checkpoint.Offset >= int64(len(plan.Head)) && checkpoint.Offset <= st.Size() && checkpoint.Offset <= p.Size && validSHA(checkpoint.SHA256) {
		if _, e = f.Seek(0, 0); e != nil {
			return e
		}
		if _, e = io.CopyN(h, f, checkpoint.Offset); e != nil {
			return e
		}
		if hex.EncodeToString(h.Sum(nil)) == checkpoint.SHA256 {
			prefix := make([]byte, len(plan.Head))
			if _, e = f.ReadAt(prefix, 0); e == nil && bytes.Equal(prefix, plan.Head) {
				offset = checkpoint.Offset
			}
		}
	}
	if offset == 0 {
		h.Reset()
	}
	if e = f.Truncate(offset); e != nil {
		return e
	}
	if _, e = f.Seek(offset, 0); e != nil {
		return e
	}
	save := func() error {
		if e := f.Sync(); e != nil {
			return e
		}
		raw, e := json.Marshal(extractCheckpoint{p.ExtractID, offset, hex.EncodeToString(h.Sum(nil))})
		if e != nil {
			return e
		}
		return l.save(p.stage()+".checkpoint", raw)
	}
	if offset == 0 {
		if _, e = f.Write(plan.Head); e != nil {
			return e
		}
		h.Write(plan.Head)
		offset = int64(len(plan.Head))
		if e = save(); e != nil {
			return e
		}
	}
	if progress != nil {
		progress(offset)
	}
	skip := offset - int64(len(plan.Head))
	remaining := append([]span{}, plan.Ranges...)
	for len(remaining) > 0 && skip >= remaining[0][1] {
		skip -= remaining[0][1]
		remaining = remaining[1:]
	}
	if len(remaining) > 0 {
		remaining[0][0] += skip
		remaining[0][1] -= skip
	}
	for len(remaining) > 0 {
		start := remaining[0][0]
		end := start + remaining[0][1]
		count := 1
		for count < len(remaining) && remaining[count][0] >= end && remaining[count][0]-end < 65536 && remaining[count][0]+remaining[count][1]-start <= 16<<20 {
			end = remaining[count][0] + remaining[count][1]
			count++
		}
		res, e = extractRange(ctx, c, plan, start, end)
		if e != nil {
			return e
		}
		var copyErr error
		for _, part := range remaining[:count] {
			if _, copyErr = io.CopyN(io.Discard, res.Body, part[0]-start); copyErr != nil {
				break
			}
			var n int64
			n, copyErr = io.CopyN(io.MultiWriter(f, h), res.Body, part[1])
			offset += n
			if copyErr != nil {
				break
			}
			start = part[0] + part[1]
		}
		var extra [1]byte
		extraN, extraErr := res.Body.Read(extra[:])
		res.Body.Close()
		if copyErr != nil {
			return copyErr
		}
		if extraN != 0 || extraErr != io.EOF {
			return io.ErrUnexpectedEOF
		}
		if e = save(); e != nil {
			return e
		}
		if progress != nil {
			progress(offset)
		}
		remaining = remaining[count:]
	}

	if offset != p.Size {
		return io.ErrUnexpectedEOF
	}
	return ctx.Err()
}

// Validate every directory reference in the trusted prefix, without tile downloads.
func extractDirectories(head []byte, payload int64, maxZoom int) error {
	if head[97] != 2 {
		return fs.ErrInvalid
	} // generated plans use gzip directories
	u := func(i int) int64 { return int64(binary.LittleEndian.Uint64(head[i : i+8])) }
	block := func(off, n int64) ([]dirEntry, error) {
		if off < 127 || n <= 0 || off > int64(len(head))-n {
			return nil, fs.ErrInvalid
		}
		z, e := gzip.NewReader(bytes.NewReader(head[off : off+n]))
		if e != nil {
			return nil, e
		}
		raw, e := io.ReadAll(io.LimitReader(z, 32<<20))
		z.Close()
		if e != nil {
			return nil, e
		}
		if len(raw) >= 32<<20 {
			return nil, fs.ErrInvalid
		}
		return directory(raw)
	}
	root, e := block(u(8), u(16))
	if e != nil {
		return e
	}
	maxID := int64(((uint64(1) << (2 * (maxZoom + 1))) - 1) / 3)
	var addressed, entries int64
	check := func(rows []dirEntry) error {
		var previous int64 = -1
		for _, row := range rows {
			if row.id < 0 || row.id <= previous || row.run <= 0 || row.id >= maxID || row.run > maxID-row.id || row.offset < 0 || row.length <= 0 || row.offset > payload-row.length {
				return fs.ErrInvalid
			}
			previous = row.id
			addressed += row.run
			entries++
		}
		return nil
	}
	previousRoot := int64(-1)
	for _, row := range root {
		if row.id < 0 || row.id <= previousRoot || row.id >= maxID {
			return fs.ErrInvalid
		}
		previousRoot = row.id
		if row.run > 0 {
			if e = check([]dirEntry{row}); e != nil {
				return e
			}
			continue
		}
		if row.run < 0 || row.offset < 0 || row.length <= 0 || row.offset > u(48)-row.length {
			return fs.ErrInvalid
		}
		rows, e := block(u(40)+row.offset, row.length)
		if e != nil {
			return e
		}
		if e = check(rows); e != nil {
			return e
		}
	}
	if addressed != u(72) || entries != u(80) {
		return fs.ErrInvalid
	}
	return nil
}

func (l *Library) archivedExtracts(current []Package) []PackageState {
	known := map[string]bool{}
	for _, p := range current {
		known[p.documentID()] = true
	}
	const dir = "Config/receipts/extracts"
	files, _ := fs.ReadDir(l.root.FS(), dir)
	var out []PackageState
	for _, entry := range files {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		name := dir + "/" + entry.Name()
		if l.safe(name, false) != nil {
			continue
		}
		raw, e := l.read(name)
		var receipt extractReceipt
		if e != nil || json.Unmarshal(raw, &receipt) != nil {
			continue
		}
		p := receipt.Package
		if known[p.documentID()] || p.receipt() != name {
			continue
		}
		if _, e = l.readExtractReceipt(p); e != nil {
			continue
		}
		if e = l.extractStatus(p); e != nil {
			continue
		}
		p.LegacyMap = true
		out = append(out, PackageState{Package: p, Ready: true, Archived: true})
	}
	return out
}

func (l *Library) extractStatus(p Package) error {
	if _, e := l.readExtractReceipt(p); e != nil {
		return e
	}
	info, e := l.root.Lstat(p.Path())
	if e != nil {
		return e
	}
	receipt, e := l.root.Lstat(p.receipt())
	if e != nil {
		return e
	}
	same := func(key string, current os.FileInfo) bool {
		v, ok := l.checks.Load(key)
		if !ok {
			return false
		}
		c := v.(fileCheck)
		return c.err == nil && os.SameFile(c.info, current) && c.info.Size() == current.Size() && c.info.ModTime().Equal(current.ModTime())
	}
	if same(p.Path(), info) && same("extract-receipt:"+p.receipt(), receipt) {
		return nil
	}
	f, e := l.verified(p)
	if e != nil {
		return e
	}
	f.Close()
	l.checks.Store("extract-receipt:"+p.receipt(), fileCheck{info: receipt, at: time.Now()})
	return nil
}

func decodeExtractPlan(data []byte, id string) (*ExtractPlan, error) {
	if len(data) > extractPlanLimit || !validSHA(id) || digestBytes(data) != id {
		return nil, fs.ErrInvalid
	}
	var plan ExtractPlan
	if e := json.Unmarshal(data, &plan); e != nil {
		return nil, e
	}
	if e := plan.validate(); e != nil {
		return nil, e
	}
	return &plan, nil
}

// Compute a real output checksum including resumed bytes, with cancellation.
func observeExtract(ctx context.Context, f *os.File, size int64, progress func(int64)) (string, error) {
	h := sha256.New()
	buf := make([]byte, 128<<10)
	var total int64
	for {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		n, e := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			total += int64(n)
			if progress != nil {
				progress(total)
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
		if total > size {
			return "", fs.ErrInvalid
		}
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	if total != size {
		return "", io.ErrUnexpectedEOF
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
