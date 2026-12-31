package library

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Actual pinned runtime/model bytes, isolated synthetic library, no user data.
func TestE5EmptyInstallationNativeAcceptance(t *testing.T) {
	artifacts := os.Getenv("COD_E5_ACCEPT_ARTIFACTS")
	baseZIP := os.Getenv("COD_E5_ACCEPT_BASE_ZIP")
	if artifacts == "" || baseZIP == "" {
		t.Skip("native E5 acceptance opt-in")
	}
	l, w, src := indexTestFixture(t)
	if w.AIIndexStatus().Model != aiE5IndexModel {
		t.Fatal("fresh install not E5")
	}
	// Retain the opt-in legacy ZIP-layout fixture independently of the
	// current embedded-runtime/direct-author setup offer.
	for _, id := range []string{aiHostRuntimeID(), e5HostRuntimeID(), aiE5ModelPackageID} {
		p, ok := aiSetupPackage(id)
		if !ok {
			t.Fatal(id)
		}
		d, ok := aiRuntimeDescriptor(id)
		if !ok {
			t.Fatal(id)
		}
		name := filepath.Join(artifacts, d.Filename)
		if id == aiHostRuntimeID() {
			name = baseZIP
		}
		raw, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		if modelStoreHash(raw) != d.SHA256 {
			t.Fatal("archive pin mismatch", id)
		}
		f, e := os.Open(name)
		if e != nil {
			t.Fatal(e)
		}
		stage := "Updates/staging/accept-" + id
		if e = l.safe(stage+"/probe", true); e != nil {
			t.Fatal(e)
		}
		if e = l.root.Remove(stage); e != nil {
			t.Fatal(e)
		}
		e = l.extractRuntime(t.Context(), f, stage, d)
		f.Close()
		if e != nil {
			t.Fatal(id, e)
		}
		target := p.runtimeDirectory()
		if e = l.safe(target+"/probe", true); e != nil {
			t.Fatal(e)
		}
		if e = l.root.Remove(target); e != nil {
			t.Fatal(e)
		}
		if e = l.root.Rename(stage, target); e != nil {
			t.Fatal(e)
		}
		if e = l.recordPackage(p); e != nil {
			t.Fatal(e)
		}
	}
	status := w.AIIndexStatus()
	if !status.Supported || status.Model != aiE5IndexModel || status.Dimensions != 384 {
		t.Fatal("installed E5 not ready", status)
	}
	if _, e := l.root.Lstat(indexModelStoreSource); !os.IsNotExist(e) {
		t.Fatal("new install required or created Nomic", e)
	}
	pages := []string{"De noodvoorraad bevat drinkwater, houdbaar voedsel en een zaklamp. Bewaar voldoende water op een koele plaats.", "Een fietsband repareer je met een bandenlichter, lijm en een passende pleister.", strings.Repeat("Deze lange Nederlandse bron beschrijft tuinieren, groente en fruit. ", 60) + "Voor dit afzonderlijke bewijs bewaart de buurttuin paarse aardappelen in krat zeven."}
	raw, _ := json.Marshal(pages)
	cache := filepath.Join(t.TempDir(), "pages.json")
	if e := os.WriteFile(cache, raw, 0600); e != nil {
		t.Fatal(e)
	}
	src.CacheFile = cache
	ctx, cancel, done, e := w.reserveIndexWorker("index")
	if e != nil {
		t.Fatal(e)
	}
	started := time.Now()
	_, e = w.runIndexWorker(ctx, "index", []aiIndexSource{src}, "")
	cancel()
	w.finishIndexWorker(done)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("actual E5 index: %s", time.Since(started))
	if row := w.AIIndexStatus().Sources[0]; row.State != "complete" || row.Chunks < 3 {
		t.Fatal("index incomplete", row)
	}
	db := filepath.Join(l.state.Path, filepath.FromSlash(indexProfile(aiE5IndexModel).DBDir), modelStoreHash([]byte(src.ID))+".sqlite")
	before, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	result, e := w.SearchAIIndex(context.Background(), AIIndexSearchRequest{Query: "Hoeveel drinkwater moet ik bewaren?", IDs: []string{src.ID}, QueryLanguage: "nl"})
	if e != nil || len(result.Hits) == 0 || len(result.Covered) != 1 {
		t.Fatal("native Dutch query failed", result, e)
	}
	after, e := os.ReadFile(db)
	if e != nil || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("query modified index", e)
	}
	restored := &aiIndexControl{}
	restored.load(l)
	if restored.model != aiE5IndexModel || !restored.records[src.ID].Complete {
		t.Fatal("restart lost E5 index")
	}
}
