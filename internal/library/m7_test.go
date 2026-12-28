package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestM7Downloads(t *testing.T) {
	ids := os.Getenv("COD_M7_DOWNLOADS")
	if ids == "" {
		t.Skip()
	}
	dir, e := os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-m7-")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	t.Log(dir)
	l := open(t, dir)
	defer l.Close()
	items, e := initialPackages()
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range strings.Split(ids, ",") {
		found := false
		for _, p := range items {
			if p.ID != id {
				continue
			}
			found = true
			if e = l.installPackage(t.Context(), p); e != nil {
				t.Error(id, e)
				continue
			}
			f, err := l.verified(p)
			if err != nil {
				t.Error(err)
				continue
			}
			f.Close()
			t.Log("verified", id, p.Size)
		}
		if !found {
			t.Error(id)
		}
	}
}

func TestPinRadioCLI(t *testing.T) {
	dir := os.Getenv("COD_CLI_PINS")
	if dir == "" {
		t.Skip()
	}
	out := map[string]Package{}
	for id, plan := range cliPlans {
		var b bytes.Buffer
		if e := assembleCLI(&b, plan, func(a cliFile) ([]byte, error) { return os.ReadFile(dir + "/" + a.Digest) }); e != nil {
			t.Fatal(e)
		}
		out[id] = Package{Size: int64(b.Len()), Digest: fmt.Sprintf("%x", sha256.Sum256(b.Bytes()))}
	}
	raw, _ := json.Marshal(out)
	if e := os.WriteFile(dir+"/pins.json", raw, 0600); e != nil {
		t.Fatal(e)
	}
}

func TestWadaBatchOnDrive(t *testing.T) {
	if os.Getenv("COD_WADA_TEST") != "1" {
		t.Skip()
	}
	dir, e := os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-m7-wada-")
	if e != nil {
		t.Fatal(e)
	}
	t.Log(dir)
	if e = os.Mkdir(dir+"/Launchers", 0700); e != nil {
		t.Fatal(e)
	}
	l := open(t, dir)
	defer l.Close()
	if e = l.SavePreferences(Preferences{Connection: "auto", Language: "nl", Preferred: []string{"nld", "eng"}, Countries: []string{"NL"}}); e != nil {
		t.Fatal(e)
	}
	w := NewKiwix(l)
	defer w.Close()
	var ids []string
	for _, b := range w.LibraryState().Books {
		if strings.HasPrefix(b.ID, "document:wadamesh-") {
			ids = append(ids, b.ID)
		}
	}
	if len(ids) != 56 {
		t.Fatal(len(ids))
	}
	if e = w.StartBatch(ids); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(4 * time.Minute)
	for len(w.State().Queue) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Second)
	}
	n := 0
	for _, b := range w.LibraryState().Installed {
		if strings.HasPrefix(b.ID, "document:wadamesh-") {
			n++
		}
	}
	if n != len(ids) {
		t.Fatalf("installed %d, job %v", n, w.State().Job)
	}
}
