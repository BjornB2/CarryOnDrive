package library

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestReviewWater(t *testing.T) {
	path := os.Getenv("COD_WATER_REVIEW")
	if path == "" {
		t.Skip()
	}
	rows := waterList(waterCatalog)
	for i, p := range rows {
		data, e := p.fetchWater(t.Context(), &http.Client{Timeout: time.Minute, CheckRedirect: p.checkRedirect})
		if e != nil {
			t.Error(p.ID, e)
			continue
		}
		r, _ := gzip.NewReader(bytes.NewReader(data))
		var fc collection
		if e = json.NewDecoder(r).Decode(&fc); e != nil {
			t.Fatal(e)
		}
		r.Close()
		rows[i].Size = int64(len(data))
		rows[i].Digest = fmt.Sprintf("%x", sha256.Sum256(data))
		t.Log(p.ID, len(fc.Features), len(data), rows[i].Digest)
	}
	if !t.Failed() {
		raw, _ := json.MarshalIndent(rows, "", "  ")
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
