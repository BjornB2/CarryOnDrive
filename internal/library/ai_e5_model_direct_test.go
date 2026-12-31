package library

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"
)

func e5DirectFixture(t *testing.T) (*Library, Package, map[string][]byte) {
	t.Helper()
	l := open(t, fixture(t))
	t.Cleanup(l.Close)
	a, b, c, d := e5ModelOfficial, e5ModelManifest, e5ModelNotices, e5ModelProvenance
	desc := e5Downloads[aiE5ModelPackageID]
	t.Cleanup(func() {
		e5ModelOfficial, e5ModelManifest, e5ModelNotices, e5ModelProvenance = a, b, c, d
		e5Downloads[aiE5ModelPackageID] = desc
	})
	files := []string{"config.json", "tokenizer_config.json", "tokenizer.json", "1_Pooling/config.json", "README.md", "onnx/model_qint8_avx512_vnni.onnx"}
	data := map[string][]byte{}
	e5ModelOfficial = e5ModelUpstream{Version: 1, Revision: a.Revision}
	var m struct {
		Version int
		Files   []aiIndexRuntimeFile
	}
	m.Version = 1
	var total int64
	for _, name := range files {
		raw := []byte("fixture author model bytes " + name)
		data[name] = raw
		size := int64(len(raw))
		digest := modelStoreHash(raw)
		e5ModelOfficial.Files = append(e5ModelOfficial.Files, e5ModelUpstreamFile{Path: name, URL: "https://huggingface.co/intfloat/multilingual-e5-small/resolve/" + a.Revision + "/" + name, SHA256: digest, Size: size})
		m.Files = append(m.Files, aiIndexRuntimeFile{Path: name, Size: size, SHA256: digest})
		total += size
	}
	e5ModelProvenance = []byte("fixture provenance")
	e5ModelNotices = []byte("fixture MIT notice")
	m.Files = append(m.Files, aiIndexRuntimeFile{Path: "PROVENANCE.json", Size: int64(len(e5ModelProvenance)), SHA256: modelStoreHash(e5ModelProvenance)})
	e5ModelManifest, _ = json.Marshal(m)
	desc.ManifestSHA256 = modelStoreHash(e5ModelManifest)
	desc.NoticeSHA256 = modelStoreHash(e5ModelNotices)
	desc.NoticeSize = int64(len(e5ModelNotices))
	desc.UnpackedSize = total + int64(len(e5ModelManifest)+len(e5ModelNotices)+len(e5ModelProvenance))
	desc.FileCount = 9
	e5Downloads[aiE5ModelPackageID] = desc
	return l, e5DirectModelPackage(desc), data
}
func TestE5DirectOfficialPinsMatchRetainedInstalledIdentity(t *testing.T) {
	d := e5Downloads[aiE5ModelPackageID]
	a, e := runtimeManifestEntries(e5ModelManifest, d)
	if e != nil {
		t.Fatal(e)
	}
	var size int64
	for _, f := range e5ModelOfficial.Files {
		if !strings.HasPrefix(f.URL, "https://huggingface.co/intfloat/multilingual-e5-small/resolve/"+e5ModelOfficial.Revision+"/") {
			t.Fatal("wrong author source")
		}
		if a[f.Path].SHA256 != f.SHA256 || a[f.Path].Size != f.Size {
			t.Fatal("model changed")
		}
		size += f.Size
	}
	p := e5DirectModelPackage(d)
	if p.Size != size || p.Platform != "all" || p.Digest != d.ManifestSHA256 || strings.Contains(p.URL, "github.com") {
		t.Fatal("invalid model offer")
	}
	if modelStoreHash(e5ModelNotices) != d.NoticeSHA256 || modelStoreHash(e5ModelProvenance) != a["PROVENANCE.json"].SHA256 {
		t.Fatal("notices changed")
	}
}
func TestE5DirectResumeOfflineAndCorruption(t *testing.T) {
	l, p, data := e5DirectFixture(t)
	first := e5ModelOfficial.Files[0]
	f, e := l.openSetupStage(e5DirectStage(first))
	if e != nil {
		t.Fatal(e)
	}
	f.Write(data[first.Path][:7])
	f.Close()
	if l.received(p) != 7 {
		t.Fatal("resume byte count")
	}
	calls := 0
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		calls++
		name := strings.TrimPrefix(r.URL.Path, "/intfloat/multilingual-e5-small/resolve/"+e5ModelOfficial.Revision+"/")
		if r.URL.Host != "huggingface.co" || data[name] == nil {
			t.Fatal("unexpected source")
		}
		off := 0
		if name == first.Path {
			if r.Header.Get("Range") != "bytes=7-" {
				t.Fatal("not resumed")
			}
			off = 7
		}
		return setupReply(r, data[name], off), nil
	})
	if e = l.installRuntimePackage(t.Context(), p, nil, nil); e != nil {
		t.Fatal(e)
	}
	if calls != 6 {
		t.Fatal(calls)
	}
	if e = l.verifyRuntimeTree(t.Context(), e5ModelDirectory, e5Downloads[p.ID], true, true); e != nil {
		t.Fatal(e)
	}
	setupTransport(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("network during offline reuse")
		return nil, fs.ErrPermission
	})
	if e = l.installRuntimePackage(t.Context(), p, nil, nil); e != nil {
		t.Fatal(e)
	}
}
func TestE5DirectCancellationAndBadBytes(t *testing.T) {
	l, p, data := e5DirectFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if e := l.installRuntimePackage(ctx, p, nil, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		name := strings.TrimPrefix(r.URL.Path, "/intfloat/multilingual-e5-small/resolve/"+e5ModelOfficial.Revision+"/")
		bad := append([]byte(nil), data[name]...)
		bad[0] ^= 1
		return setupReply(r, bad, 0), nil
	})
	if e := l.installRuntimePackage(t.Context(), p, nil, nil); e == nil {
		t.Fatal("bad bytes accepted")
	}
	if _, e := l.root.Lstat(e5ModelDirectory); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal("bad model activated")
	}
}

func TestE5DirectRepairKeepsVerifiedFilesAndOldTreeUntilActivation(t *testing.T) {
	l, p, data := e5DirectFixture(t)
	first := e5ModelOfficial.Files[0]
	name := e5ModelDirectory + "/" + first.Path
	if e := l.safe(name, true); e != nil {
		t.Fatal(e)
	}
	f, e := l.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	f.Write(data[first.Path])
	f.Close()
	calls := 0
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		calls++
		name := strings.TrimPrefix(r.URL.Path, "/intfloat/multilingual-e5-small/resolve/"+e5ModelOfficial.Revision+"/")
		if name == first.Path {
			t.Fatal("verified old bytes downloaded again")
		}
		return setupReply(r, data[name], 0), nil
	})
	if e = l.installRuntimePackage(t.Context(), p, nil, nil); e != nil {
		t.Fatal(e)
	}
	if calls != 5 {
		t.Fatal(calls)
	}
	if e = l.verifyRuntimeTree(t.Context(), e5ModelDirectory, e5Downloads[p.ID], true, true); e != nil {
		t.Fatal(e)
	}
}
func TestE5DirectRejectedOfferDoesNotRequestNetwork(t *testing.T) {
	l, p, _ := e5DirectFixture(t)
	p.URL = "https://example.invalid/model"
	setupTransport(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid offer used network")
		return nil, fs.ErrPermission
	})
	if e := l.installRuntimePackage(t.Context(), p, nil, nil); !errors.Is(e, fs.ErrInvalid) {
		t.Fatal(e)
	}
}
func TestE5DirectLegacyQueuedOfferUsesAuthorInsteadOfRelease(t *testing.T) {
	l, _, data := e5DirectFixture(t)
	d := e5Downloads[aiE5ModelPackageID]
	p := Package{ID: d.ID, URL: d.URL, Digest: d.SHA256, Size: d.Size}
	calls := 0
	setupTransport(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "huggingface.co" {
			t.Fatal("old release ZIP downloaded")
		}
		name := strings.TrimPrefix(r.URL.Path, "/intfloat/multilingual-e5-small/resolve/"+e5ModelOfficial.Revision+"/")
		return setupReply(r, data[name], 0), nil
	})
	if e := l.installRuntimePackage(t.Context(), p, nil, nil); e != nil {
		t.Fatal(e)
	}
	if calls != 6 {
		t.Fatal(calls)
	}
}
