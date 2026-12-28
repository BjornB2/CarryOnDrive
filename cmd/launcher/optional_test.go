package main

import (
	"net/http"
	"os"
	"path"
	"testing"
)

func TestInstallOptional(t *testing.T) {
	dir := os.Getenv("PACK_INSTALL_ROOT")
	if dir == "" {
		t.Skip()
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	p := newPacks()
	for i, d := range p.defs {
		if _, e := loadWeb(root, i, d); e != nil {
			if e := installWeb(root, i, d, func(int64) {}); e != nil {
				t.Error(e)
				continue
			}
		}
		if _, e := loadWeb(root, i, d); e != nil {
			t.Error(e)
		}
	}
}

func TestIndependentFlasherLifecycle(t *testing.T) {
	dir := os.Getenv("PACK_TEST_ROOT")
	if dir == "" {
		t.Skip()
	}
	p := newPacks()
	tmp := t.TempDir()
	root, e := os.OpenRoot(tmp)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	if e = root.MkdirAll("LoRa", 0755); e != nil {
		t.Fatal(e)
	}
	for i := range p.defs {
		p.defs[i].Files = nil
		p.defs[i].Android = p.defs[i].Client
		name := p.defs[i].Client.name()
		client, err := os.ReadFile(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err = root.MkdirAll(path.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err = root.WriteFile(name, client, 0600); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(dir + "/" + webPath(i))
		if err != nil {
			t.Fatal(err)
		}
		if err = root.WriteFile(webPath(i), data, 0600); err != nil {
			t.Fatal(err)
		}
		if err = p.prepare(i, tmp, false, func() {}); err != nil {
			t.Fatal(err)
		}
	}
	other := p.states[1].URL
	if e = p.remove(0, tmp, func() {}); e != nil {
		t.Fatal(e)
	}
	if _, e = root.Stat(webPath(0)); !os.IsNotExist(e) {
		t.Fatal("Meshtastic still installed")
	}
	r, e := http.Get(other)
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatal("MeshCore stopped")
	}
	if e = p.remove(1, tmp, func() {}); e != nil {
		t.Fatal(e)
	}
	if _, e = root.Stat("LoRa"); !os.IsNotExist(e) {
		t.Fatal("leftover")
	}
}

func TestFullPackDownload(t *testing.T) {
	dir := os.Getenv("PACK_FRESH_ROOT")
	if dir == "" {
		t.Skip()
	}
	p := newPacks()
	for i, d := range p.defs {
		if e := p.prepare(i, dir, true, func() {}); e != nil {
			t.Fatal(e)
		}
		if p.states[i].Done != d.Bytes {
			t.Fatal(p.states[i])
		}
		t.Log(i, "complete", d.Bytes)
	}
}

func TestDownloadAPKs(t *testing.T) {
	dir := os.Getenv("PACK_ANDROID_ROOT")
	if dir == "" {
		t.Skip()
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	for _, d := range newPacks().defs {
		if _, e := readAsset(root, d.Android); e != nil {
			if _, e = fetchAsset(root, d.Android); e != nil {
				t.Fatal(e)
			}
		}
	}
}
