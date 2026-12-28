package library

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSignedDefinitions(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	saved := definitionsKey
	defer func() { definitionsKey = saved }()
	definitionsKey, _ = x509.MarshalPKIXPublicKey(pub)
	dir := fixture(t)
	l := open(t, dir)
	sign := func(n int64) []byte {
		raw, _ := json.Marshal(Definitions{Revision: n})
		return append(ed25519.Sign(priv, raw), raw...)
	}
	if l.acceptDefinitions(sign(1)) != nil || l.acceptDefinitions(sign(2)) != nil {
		t.Fatal("valid feed")
	}
	corrupt := sign(3)
	corrupt[11] ^= 1
	if l.acceptDefinitions(corrupt) == nil || l.acceptDefinitions(sign(1)) == nil || l.DefinitionsRevision() != 2 {
		t.Fatal("rollback or signature")
	}
	l.Close()
	l = open(t, dir)
	if l.DefinitionsRevision() != 2 {
		t.Fatal("lost cache")
	}
	l.Close()
	if e = os.WriteFile(dir+"/"+current, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	l = open(t, dir)
	defer l.Close()
	if l.DefinitionsRevision() != 1 {
		t.Fatal("missing fallback")
	}
}

// Simulate a process disappearing mid-write on the actual volume, without
// touching a user's mounted library or unmounting any other open files.
func TestDefinitionsInterrupted(t *testing.T) {
	if os.Getenv("COD_CHILD_INTERRUPT") == "1" {
		dir := os.Getenv("COD_INTERRUPT_ROOT")
		f, e := os.OpenFile(dir+"/Config/catalog/.write-interrupted", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write([]byte("incomplete")); e != nil {
			t.Fatal(e)
		}
		if e = f.Sync(); e != nil {
			t.Fatal(e)
		}
		os.Exit(72)
	}
	if os.Getenv("COD_TEST_VOLUME") != "/Volumes/TEST" {
		t.Skip()
	}
	dir, e := os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-interrupted-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	if e = os.Mkdir(dir+"/Launchers", 0755); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile("../../out/defs/definitions.cod")
	if e != nil {
		t.Fatal(e)
	}
	l := open(t, dir)
	if e = l.acceptDefinitions(raw); e != nil {
		t.Fatal(e)
	}
	l.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestDefinitionsInterrupted$")
	cmd.Env = append(os.Environ(), "COD_CHILD_INTERRUPT=1", "COD_INTERRUPT_ROOT="+dir)
	if e = cmd.Run(); e == nil || cmd.ProcessState.ExitCode() != 72 {
		t.Fatal(e)
	}
	l = open(t, dir)
	defer l.Close()
	if l.DefinitionsRevision() != 1 {
		t.Fatal("lost signed revision")
	}
	if e = l.acceptDefinitions(raw[:len(raw)/2]); e == nil {
		t.Fatal("accepted truncated revision")
	}
	got, e := l.definitionFile(current)
	if e != nil || !bytes.Equal(got, raw) {
		t.Fatal("corrupt active catalog")
	}
}

func TestWaterFeed(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	prior := definitionsKey
	defer func() { definitionsKey = prior }()
	definitionsKey, _ = x509.MarshalPKIXPublicKey(pub)
	dir := fixture(t)
	if os.Getenv("COD_WATER_VOLUME") == "/Volumes/TEST" {
		var err error
		dir, err = os.MkdirTemp("/Volumes/TEST", "CarryOnDrive-feed-")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Mkdir(dir+"/Launchers", 0700); err != nil {
			t.Fatal(err)
		}
	}
	l := open(t, dir)
	old := waterPackages[0]
	raw, _ := json.Marshal(Definitions{Revision: 1, Water: json.RawMessage(`[{"Data":"AA=="}]`)})
	if l.acceptDefinitions(append(ed25519.Sign(priv, raw), raw...)) == nil {
		t.Fatal("embedded payload accepted")
	}
	newer := old
	newer.Version = "2027-01-01"
	newer.Digest = strings.Repeat("a", 64)
	sign := func(item Package) []byte {
		raw, _ := json.Marshal(Definitions{Revision: 1, Packages: []Package{item}})
		return append(ed25519.Sign(priv, raw), raw...)
	}
	bad := newer
	bad.URL = "https://invalid.example/test"
	if l.acceptDefinitions(sign(bad)) == nil {
		t.Fatal("invalid origin")
	}
	if e := l.save(incoming, sign(newer)); e != nil {
		t.Fatal(e)
	}
	if e := l.refreshDefinitions(t.Context()); e != nil {
		t.Fatal(e)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	if got, ok := l.document(newer.documentID()); !ok || got != newer {
		t.Fatal("metadata missing after restart")
	}
	offers := l.packageUpdates([]PackageState{{Package: old, Ready: true}, {Package: newer}}, 1<<30)
	if len(offers) != 1 || offers[0].New.ID != newer.documentID() {
		t.Fatal("missing update")
	}

}
