package library

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMapPlans(t *testing.T) {
	for _, p := range mapPackages {
		if p.ExtractID != "" {
			if _, e := p.extractPlan(); e != nil {
				t.Fatal(p.ID, e)
			}
			continue
		}
		if p.directMap() {
			if p.Size <= 0 || len(p.Digest) != 64 || (p.Purpose != "compact" && p.Purpose != "standard" && p.Purpose != "full") {
				t.Fatal(p.ID)
			}
			continue
		}
		base := "mapdata/" + strings.TrimPrefix(p.ID, "map-")
		header, e := mapData.ReadFile(base + ".head")
		if e != nil || len(header) < 127 || string(header[:7]) != "PMTiles" || binary.LittleEndian.Uint64(header[56:]) != uint64(len(header)) {
			t.Fatal(p.ID, e)
		}
		data, e := mapData.ReadFile(base + ".json")
		var spans []span
		if e != nil || json.Unmarshal(data, &spans) != nil {
			t.Fatal(p.ID)
		}
		n := int64(len(header))
		for _, r := range spans {
			if r[0] < 16384 || r[1] < 1 || r[0]+r[1] > 140166545322 {
				t.Fatal(p.ID)
			}
			n += r[1]
		}
		if n != p.Size || len(p.Digest) != 64 {
			t.Fatal(p.ID, n)
		}
	}
}
func TestMapWrongRange(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer s.Close()
	p := mapPackages[0]
	p.URL = s.URL
	if l.installPackage(t.Context(), p) == nil {
		t.Fatal("range mismatch accepted")
	}
	if _, err := l.root.Lstat(p.Path()); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestLiveMapDrive(t *testing.T) {
	if os.Getenv("COD_MAP_VOLUME") != "/Volumes/TEST" {
		t.Skip("opt in")
	}
	dir, e := os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-map-test-")
	if e != nil {
		t.Fatal(e)
	}
	t.Log("test map", dir)
	if e = os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"map-border12", "map-world6", "map-border14"} {
		l := open(t, dir)
		var p Package
		for _, i := range mapPackages {
			if i.ID == key {
				p = i
			}
		}
		if p.ID == "" {
			t.Fatal(key)
		}
		ctx, cancel := context.WithCancel(t.Context())
		err := l.installWithProgress(ctx, p, func(n int64) {
			if n > 1<<20 {
				cancel()
			}
		})
		cancel()
		received := l.received(p)
		l.Close()
		if err == nil || received < 1<<20 || received >= p.Size {
			t.Fatal(key, received, err)
		}
		l = open(t, dir)
		first := int64(-1)
		err = l.installWithProgress(t.Context(), p, func(n int64) {
			if first < 0 {
				first = n
			}
		})
		if err != nil || first != received {
			t.Fatal(first, received, err)
		}
		t.Log(key, first, p.Size)
		f, e := l.verified(p)
		if e != nil {
			t.Fatal(e)
		}
		f.Close()
		l.Close()
	}
}
