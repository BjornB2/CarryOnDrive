package library

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type extractTransport func(*http.Request) (*http.Response, error)

func (fn extractTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func extractFixture(t *testing.T) (Package, *ExtractPlan, []byte, []byte) {
	t.Helper()
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	z.Write([]byte{2, 0, 1, 1, 1, 8, 6, 1, 0})
	z.Close()
	head := make([]byte, 127+compressed.Len())
	copy(head, "PMTiles")
	head[7] = 3
	put := func(i int, n uint64) { binary.LittleEndian.PutUint64(head[i:i+8], n) }
	put(8, 127)
	put(16, uint64(compressed.Len()))
	put(24, uint64(len(head)))
	put(40, uint64(len(head)))
	put(56, uint64(len(head)))
	put(64, 14)
	put(72, 2)
	put(80, 2)
	put(88, 2)
	head[97] = 2
	head[98] = 2
	head[99] = 1
	head[101] = 1
	copy(head[127:], compressed.Bytes())
	sourceHeader := append([]byte{}, head[:127]...)
	binary.LittleEndian.PutUint64(sourceHeader[56:64], uint64(extractTileStart))
	binary.LittleEndian.PutUint64(sourceHeader[64:72], uint64(extractTileEnd-extractTileStart))
	plan := &ExtractPlan{Schema: 1, SourceURL: extractSource, SourceETag: extractETag, SourceSize: extractSourceSize, SourceHeaderSHA256: digestBytes(sourceHeader), MaxZoom: 12, Head: head, Ranges: []span{{16390, 8}, {16384, 6}}, OutputSize: int64(len(head) + 14), Country: "TST", Bounds: [4]float64{1, 1, 2, 2}}
	if e := plan.validate(); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(plan)
	id := digestBytes(raw)
	extractPlans.Store(id, plan)
	t.Cleanup(func() { extractPlans.Delete(id) })
	p := Package{ExtractID: id, ID: "map-test-extract12", Version: "20261222", Kind: "map", Purpose: "compact", Category: "maps", Country: "TST", URL: extractSource, Size: plan.OutputSize}
	return p, plan, sourceHeader, []byte("ijklmnabcdefgh")
}
func mockExtractSource(t *testing.T, header, payload []byte, mutate func(*http.Response), requests *[]string) {
	t.Helper()
	before := http.DefaultTransport
	http.DefaultTransport = extractTransport(func(r *http.Request) (*http.Response, error) {
		if e := r.Context().Err(); e != nil {
			return nil, e
		}
		if r.URL.String() != extractSource || r.Header.Get("If-Match") != extractETag || r.Header.Get("Accept-Encoding") != "identity" {
			return nil, fmt.Errorf("unpinned source request")
		}
		var a, b int64
		if _, e := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &a, &b); e != nil {
			return nil, e
		}
		*requests = append(*requests, r.Header.Get("Range"))
		var data []byte
		if a == 0 && b == 126 {
			data = header
		} else if a >= 16384 && b < 16384+int64(len(payload)) {
			data = payload[a-16384 : b-16384+1]
		} else {
			return nil, fs.ErrInvalid
		}
		res := &http.Response{StatusCode: 206, Header: http.Header{"Content-Range": {fmt.Sprintf("bytes %d-%d/%d", a, b, extractSourceSize)}, "Etag": {extractETag}}, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data)), Request: r}
		if mutate != nil {
			mutate(res)
		}
		return res, nil
	})
	t.Cleanup(func() { http.DefaultTransport = before })
}
func TestExtractInstallResumeAndActualReceipt(t *testing.T) {
	p, plan, header, payload := extractFixture(t)
	l := open(t, fixture(t))
	defer l.Close()
	var requests []string
	mockExtractSource(t, header, payload, nil, &requests)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := l.installTracked(ctx, p, func(n int64) {
		if n > int64(len(plan.Head)) {
			cancel()
		}
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("interruption: %v", err)
	}
	if l.statusCheck(p) == nil {
		t.Fatal("partial marked installed")
	}
	if _, e := l.root.Lstat(p.receipt()); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal("partial receipt", e)
	}
	requests = nil
	if e := l.installPackage(t.Context(), p); e != nil {
		t.Fatal(e)
	}
	if strings.Join(requests, ",") != "bytes=0-126,bytes=16384-16389" {
		t.Fatal("did not resume exact remaining range", requests)
	}
	expected := append(append([]byte{}, plan.Head...), []byte("abcdefghijklmn")...)
	data, e := l.read(p.Path())
	if e != nil || !bytes.Equal(data, expected) {
		t.Fatal("wrong output", e)
	}
	r, e := l.readExtractReceipt(p)
	if e != nil || r.ObservedSHA256 != digestBytes(expected) || r.ObservedSHA256 == p.ExtractID || p.Digest != "" {
		t.Fatal("receipt is not actual content digest", r, e)
	}
	if !strings.HasSuffix(p.documentID(), ":extract-"+p.ExtractID) {
		t.Fatal(p.documentID())
	}
	if e = l.statusCheck(p); e != nil {
		t.Fatal(e)
	}
	// A same-size damaged file must fail actual checksum verification.
	f, e := l.root.OpenFile(p.Path(), os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	f.WriteAt([]byte("X"), int64(len(plan.Head)))
	f.Close()
	if f, e := l.verified(p); e == nil {
		f.Close()
		t.Fatal("corruption accepted")
	}
}
func TestExtractCorruptCheckpointRestarts(t *testing.T) {
	p, plan, header, payload := extractFixture(t)
	l := open(t, fixture(t))
	defer l.Close()
	var requests []string
	mockExtractSource(t, header, payload, nil, &requests)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_ = l.installTracked(ctx, p, func(n int64) {
		if n > int64(len(plan.Head)) {
			cancel()
		}
	}, nil)
	f, e := l.root.OpenFile(p.stage(), os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	f.WriteAt([]byte("X"), int64(len(plan.Head)))
	f.Close()
	requests = nil
	if e = l.installPackage(t.Context(), p); e != nil {
		t.Fatal(e)
	}
	if len(requests) != 3 {
		t.Fatal("damaged checkpoint was trusted", requests)
	}
}

func TestExtractRejectsStageReplacedDuringVerification(t *testing.T) {
	p, _, header, payload := extractFixture(t)
	l := open(t, fixture(t))
	defer l.Close()
	var requests []string
	mockExtractSource(t, header, payload, nil, &requests)
	replaced := false
	err := l.installTracked(t.Context(), p, nil, func(n int64) {
		if replaced || n != p.Size {
			return
		}
		// Keep the verified descriptor open, but replace its pathname with an
		// identical file. A digest alone cannot detect this substitution.
		stage := filepath.Join(l.state.Path, filepath.FromSlash(p.stage()))
		data, e := os.ReadFile(stage)
		if e != nil {
			t.Fatal(e)
		}
		renameOpenTestRoot(t, stage, stage+".original")
		if e = os.WriteFile(stage, data, 0600); e != nil {
			t.Fatal(e)
		}
		replaced = true
	})
	if !replaced || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("replaced stage accepted: replaced=%v err=%v", replaced, err)
	}
	for _, name := range []string{p.Path(), p.receipt()} {
		if _, e := l.root.Lstat(name); !errors.Is(e, fs.ErrNotExist) {
			t.Fatalf("replacement produced installed content or receipt: %s: %v", name, e)
		}
	}
}

func TestExtractRejectsHardlinkedStageBeforeDownload(t *testing.T) {
	p, _, header, payload := extractFixture(t)
	l := open(t, fixture(t))
	defer l.Close()
	if e := l.safe(p.stage(), true); e != nil {
		t.Fatal(e)
	}
	const sentinel = "unrelated file must stay unchanged"
	original := filepath.Join(l.state.Path, "sentinel")
	if e := os.WriteFile(original, []byte(sentinel), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Link(original, filepath.Join(l.state.Path, filepath.FromSlash(p.stage()))); e != nil {
		t.Skipf("hardlinks unavailable on test filesystem: %v", e)
	}
	var requests []string
	mockExtractSource(t, header, payload, nil, &requests)
	if e := l.installTracked(t.Context(), p, nil, nil); !errors.Is(e, fs.ErrPermission) {
		t.Fatalf("hardlinked stage accepted: %v", e)
	}
	if len(requests) != 0 {
		t.Fatal("download started before hardlink rejection", requests)
	}
	if data, e := os.ReadFile(original); e != nil || string(data) != sentinel {
		t.Fatal("linked original modified", e)
	}
	for _, name := range []string{p.Path(), p.receipt()} {
		if _, e := l.root.Lstat(name); !errors.Is(e, fs.ErrNotExist) {
			t.Fatalf("hardlink produced installed content or receipt: %s: %v", name, e)
		}
	}
}

func TestExtractSourcePinsFailClosed(t *testing.T) {
	for _, kind := range []string{"etag", "range", "status", "size", "encoding", "header", "truncated", "extra"} {
		t.Run(kind, func(t *testing.T) {
			p, _, header, payload := extractFixture(t)
			l := open(t, fixture(t))
			defer l.Close()
			var requests []string
			mockExtractSource(t, header, payload, func(res *http.Response) {
				switch kind {
				case "etag":
					res.Header.Set("ETag", "changed")
				case "range":
					res.Header.Set("Content-Range", "bytes 0-126/999")
				case "status":
					res.StatusCode = 200
				case "size":
					res.ContentLength++
				case "encoding":
					res.Header.Set("Content-Encoding", "gzip")
				case "header":
					if len(requests) == 1 {
						bad := append([]byte{}, header...)
						bad[99] ^= 1
						res.Body = io.NopCloser(bytes.NewReader(bad))
					}
				case "truncated":
					if len(requests) > 1 {
						res.Body = io.NopCloser(strings.NewReader("x"))
					}
				case "extra":
					if len(requests) > 1 {
						res.ContentLength = -1
						res.Body = io.NopCloser(strings.NewReader("abcdefghijklmnop"))
					}
				}
			}, &requests)
			if e := l.installPackage(t.Context(), p); e == nil {
				t.Fatal("bad source accepted")
			}
			if _, e := l.root.Lstat(p.receipt()); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("invalid source produced receipt", e)
			}
			if _, e := l.root.Lstat(p.Path()); !errors.Is(e, fs.ErrNotExist) {
				t.Fatal("invalid source installed", e)
			}
		})
	}
}
func TestExtractPlanAndModeValidation(t *testing.T) {
	p, plan, _, _ := extractFixture(t)
	for _, change := range []func(*ExtractPlan){func(x *ExtractPlan) { x.SourceURL = "https://example.org/a" }, func(x *ExtractPlan) { x.SourceETag = "changed" }, func(x *ExtractPlan) { x.SourceSize-- }, func(x *ExtractPlan) { x.OutputSize++ }, func(x *ExtractPlan) { x.Ranges = []span{{extractTileEnd, 1}} }, func(x *ExtractPlan) { x.Head = append([]byte{}, x.Head...); x.Head[101] = 15 }, func(x *ExtractPlan) { x.Head = append([]byte{}, x.Head...); x.Head[len(x.Head)-1] ^= 1 }} {
		changed := *plan
		change(&changed)
		if changed.validate() == nil {
			t.Fatal("invalid plan accepted")
		}
	}
	p.Digest = strings.Repeat("a", 64)
	if _, e := p.extractPlan(); e == nil {
		t.Fatal("mixed digest/extract mode accepted")
	}
	legacy := Package{ID: "same", Kind: "map", Digest: strings.Repeat("b", 64)}
	if legacy.documentID() != "document:same:"+legacy.Digest || !strings.Contains(legacy.stage(), legacy.Digest) || !strings.Contains(legacy.receipt(), legacy.Digest) {
		t.Fatal("legacy identity changed")
	}
}
func TestExtractMissingReceiptIsNotInstalled(t *testing.T) {
	p, plan, _, _ := extractFixture(t)
	l := open(t, fixture(t))
	defer l.Close()
	if e := l.safe(p.Path(), true); e != nil {
		t.Fatal(e)
	}
	if e := l.save(p.Path(), append(append([]byte{}, plan.Head...), []byte("abcdefghijklmn")...)); e != nil {
		t.Fatal(e)
	}
	if l.statusCheck(p) == nil {
		t.Fatal("file without completed receipt marked installed")
	}
}

func TestExtractRegistryIdentityIsPlanNotPayload(t *testing.T) {
	p, plan, _, _ := extractFixture(t)
	raw, e := json.Marshal(plan)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = decodeExtractPlan(raw, p.ExtractID); e != nil {
		t.Fatal(e)
	}
	changed := append([]byte{}, raw...)
	changed[len(changed)-2] ^= 1
	if _, e = decodeExtractPlan(changed, p.ExtractID); e == nil {
		t.Fatal("plan bytes changed without identity change")
	}
	plan.SourceURL = "https://example.org/planet"
	raw, _ = json.Marshal(plan)
	if _, e = decodeExtractPlan(raw, digestBytes(raw)); e == nil {
		t.Fatal("arbitrary source accepted even with matching plan hash")
	}
}

func TestExtractGeneratedPlans(t *testing.T) {
	dir := os.Getenv("COD_EXTRACT_PLAN_DIR")
	if dir == "" {
		t.Skip("metadata-only generated plan audit opt in")
	}
	names, e := filepath.Glob(filepath.Join(dir, "*.json.gz"))
	if e != nil || len(names) == 0 {
		t.Fatal("no plans", e)
	}
	for _, name := range names {
		raw, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		z, e := gzip.NewReader(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(io.LimitReader(z, extractPlanLimit+1))
		z.Close()
		if e != nil {
			t.Fatal(e)
		}
		id := strings.TrimSuffix(filepath.Base(name), ".json.gz")
		if _, e = decodeExtractPlan(data, id); e != nil {
			t.Errorf("%s: %v", filepath.Base(name), e)
		}
	}
	t.Logf("Validated %d actual metadata-only plans, no tile payload downloaded", len(names))
}
