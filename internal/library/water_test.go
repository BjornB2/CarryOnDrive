package library

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWaterPackages(t *testing.T) {
	if os.Getenv("COD_WATER_VOLUME") != "/Volumes/TEST" && os.Getenv("COD_WATER_NETWORK") != "1" {
		t.Skip("requires live publisher endpoints")
	}
	dir := fixture(t)
	if os.Getenv("COD_WATER_VOLUME") == "/Volumes/TEST" {
		var err error
		dir, err = os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-water-")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Mkdir(dir+"/Launchers", 0700); err != nil {
			t.Fatal(err)
		}
		t.Log(dir)
	}
	l := open(t, dir)
	queue := NewKiwix(l)
	var ids []string
	for _, p := range waterPackages {
		ids = append(ids, p.documentID())
	}
	if err := queue.StartBatch(ids); err != nil {
		queue.Close()
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Minute)
	for {
		count := 0
		for _, b := range queue.LibraryState().Installed {
			if b.Category == "maps" && b.Format == "GZ" {
				count++
			}
		}
		if count == len(ids) {
			break
		}
		if time.Now().After(deadline) {
			job := queue.Snapshot().Job
			queue.Close()
			t.Fatal(job)
		}
		time.Sleep(100 * time.Millisecond)
	}
	queue.Close()
	l.Close()
	l = open(t, dir)
	defer l.Close()
	w := NewKiwix(l)
	defer w.Close()
	for _, p := range waterPackages {
		data, err := l.MapBytes(p.documentID(), 0, p.Size)
		if err != nil {
			t.Fatal(err)
		}
		r, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		var fc struct{ Features []json.RawMessage }
		expected := map[string]int{"water-drijvend": 10039, "water-vast": 8304, "water-all-vnds": 1701, "water-brgare": 3675, "water-lokare": 383, "water-hrbbsn": 1725}
		if err = json.NewDecoder(r).Decode(&fc); err != nil || len(fc.Features) == 0 {
			t.Fatal(p.ID, err, len(fc.Features))
		}
		if n, ok := expected[p.ID]; ok && len(fc.Features) != n {
			t.Fatal(p.ID, len(fc.Features), n)
		}
		r.Close()
		if _, _, err = w.Packages(t.Context(), "remove", p.documentID()); err != nil {
			t.Fatal(err)
		}
		if _, err = l.MapBytes(p.documentID(), 0, p.Size); err == nil {
			t.Fatal("removed layer readable")
		}
	}
}

func TestWaterMetadata(t *testing.T) {
	for _, p := range waterPackages {
		if p.text != "" || !strings.HasPrefix(p.URL, "https://") || p.Country == "" || p.Size <= 0 || len(p.Digest) != 64 {
			t.Fatal(p.ID)
		}
	}
}

func TestWaterDownloadOfflineFixture(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			fmt.Fprint(w, `{"type":"FeatureCollection","links":[{"rel":"next","href":"https://example.invalid/redirect"}]}`)
			return
		}
		fmt.Fprint(w, `{"type":"FeatureCollection","features":[{"type":"Feature","id":"a","properties":{"benaming":"A"},"geometry":{"type":"MultiPoint","coordinates":[[4,52]]}}]}`)
	}))
	defer server.Close()
	p := waterPackages[0]
	p.URL = server.URL + "/redirect"
	if _, e := p.fetchWater(t.Context(), server.Client()); e == nil {
		t.Fatal("cross-origin pagination")
	}
	p.URL = server.URL + "/layer"
	data, e := p.fetchWater(t.Context(), server.Client())
	if e != nil || len(data) == 0 {
		t.Fatal(e)
	}
}
