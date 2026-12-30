package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func overlayAsset(tag, name string, data []byte) asset {
	return asset{Tag: tag, URL: "https://example.test/" + name, Name: name, Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}
}
func overlayZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for n, b := range files {
		w, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(b); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func overlayWrite(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if e := os.MkdirAll(filepath.Dir(full), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(full, data, 0600); e != nil {
		t.Fatal(e)
	}
}
func overlayFixture(t *testing.T, i int, tag string) (*packs, generation, map[string][]byte) {
	t.Helper()
	p := newPacks()
	dir := t.TempDir()
	p.dir = dir
	d := firmwarePack{Revision: fmt.Sprintf("fixture-%d-%s", i, tag), Versions: map[string][]string{}}
	html := []byte("<html>Public synthetic pinned flasher</html>")
	var client []byte
	if i == 0 {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if e := tw.WriteHeader(&tar.Header{Name: "index.html", Size: int64(len(html)), Mode: 0600}); e != nil {
			t.Fatal(e)
		}
		tw.Write(html)
		tw.Close()
		client = buf.Bytes()
	} else {
		client = overlayZip(t, map[string][]byte{"web/index.html": html})
	}
	d.Client = overlayAsset("synthetic-client", "client.archive", client)
	overlayWrite(t, dir, d.Client.name(), client)
	apk := []byte("public APK fixture")
	d.Android = overlayAsset("synthetic-apk", "android.apk", apk)
	overlayWrite(t, dir, d.Android.name(), apk)
	webFiles := map[string][]byte{"revision": []byte(d.Revision)}
	if i == 0 {
		d.Web = []asset{overlayAsset("", "index.html", html)}
		webFiles["index.html"] = html
	} else {
		source := overlayZip(t, map[string][]byte{"pinned/index.html": html, "pinned/config.json": []byte(`{"device":[]}`)})
		a := overlayAsset("", "source.zip", source)
		a.Name = "source.zip"
		d.Web = []asset{a}
		webFiles["source.zip"] = source
	}
	overlayWrite(t, dir, webPath(i), overlayZip(t, webFiles))
	payloads := map[string][]byte{}
	if i == 0 {
		version := strings.TrimPrefix(tag, "v")
		d.Versions["firmware"] = []string{tag}
		name := "firmware-heltec-v3-" + version + ".factory.bin"
		data := []byte("public known Heltec firmware " + version)
		unknown := "firmware-never-approved-board-" + version + ".bin"
		archive := overlayZip(t, map[string][]byte{name: data, unknown: []byte("not a supported target"), "firmware-" + version + ".json": []byte(`{"version":"UNREVIEWED","targets":[{"board":"never-approved-board","platform":"esp32s3"}]}`)})
		a := overlayAsset(tag, "firmware-esp32s3-"+version+".zip", archive)
		a.URL = "https://github.com/meshtastic/firmware/releases/download/" + tag + "/" + path.Base(a.URL)
		d.Files = []asset{a}
		overlayWrite(t, dir, a.name(), archive)
		payloads["firmware/"+version+"/"+name] = data
	} else {
		base := newPacks().defs[1]
		for _, role := range []string{"companion", "repeater", "room-server"} {
			selected := base.Versions[role][0]
			if role == "companion" {
				selected = tag
			}
			d.Versions[role] = []string{selected}
			for _, old := range base.Files {
				if old.Tag != base.Versions[role][0] {
					continue
				}
				name := path.Base(old.URL)
				if role == "companion" {
					name = meshCoreVersionToken.ReplaceAllString(name, "-"+selected+"-aabbccd")
					name = strings.Replace(name, "-companion-v", "-v", 1)
				}
				data := []byte("public " + role + " firmware")
				a := overlayAsset(selected, name, data)
				a.URL = "https://github.com/meshcore-dev/MeshCore/releases/download/" + selected + "/" + name
				d.Files = append(d.Files, a)
				overlayWrite(t, dir, a.name(), data)
				payloads["firmware/"+selected+"/"+name] = data
				break
			}
		}
	}
	return p, generation{dir: dir, def: d, info: radioState(i, d)}, payloads
}
func overlayHTTP(t *testing.T, where string) []byte {
	t.Helper()
	r, e := http.Get(where)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	b, e := io.ReadAll(r.Body)
	if e != nil || r.StatusCode != 200 {
		t.Fatal(where, r.StatusCode, string(b), e)
	}
	return b
}

func TestRadioReleaseMeshtasticHTTPIndexAndManifestAreGenerationBound(t *testing.T) {
	old, oldGen, _ := overlayFixture(t, 0, "v2.7.26.54e0d8d")
	next, newGen, payloads := overlayFixture(t, 0, "v2.8.0.abcdef1")
	defer old.stop(0)
	defer next.stop(0)
	if e := old.prepareGeneration(0, oldGen, false, func() {}); e != nil {
		t.Fatal(e)
	}
	if e := next.prepareGeneration(0, newGen, false, func() {}); e != nil {
		t.Fatal(e)
	}
	for _, item := range []struct {
		p   *packs
		tag string
	}{{old, "v2.7.26.54e0d8d"}, {next, "v2.8.0.abcdef1"}} {
		var index struct {
			Releases struct {
				Stable []struct {
					ID  string `json:"id"`
					Zip string `json:"zip_url"`
				} `json:"stable"`
			} `json:"releases"`
		}
		raw := overlayHTTP(t, item.p.states[0].URL+"localapi/github/firmware/list")
		if json.Unmarshal(raw, &index) != nil || len(index.Releases.Stable) != 1 || index.Releases.Stable[0].ID != item.tag {
			t.Fatal("wrong generation list", string(raw))
		}
		var manifest radioFirmwareManifest
		raw = overlayHTTP(t, item.p.states[0].URL+strings.TrimPrefix(index.Releases.Stable[0].Zip, "/"))
		if json.Unmarshal(raw, &manifest) != nil || manifest.Version != strings.TrimPrefix(item.tag, "v") || len(manifest.Targets) != 1 || manifest.Targets[0].Board != "heltec-v3" || manifest.Targets[0].Platform != "esp32s3" {
			t.Fatal("unverified target admitted", string(raw))
		}
	}
	for name, want := range payloads {
		if got := overlayHTTP(t, next.states[0].URL+name); !bytes.Equal(got, want) {
			t.Fatal("wrong firmware bytes")
		}
	}
	_, _, _, hardware, e := radioOverlayBlueprint()
	if e != nil || !bytes.Equal(overlayHTTP(t, next.states[0].URL+"localapi/resource/deviceHardware"), hardware) {
		t.Fatal("device definitions changed", e)
	}
}
func TestRadioReleaseMeshCoreHTTPIndexUsesExactGenerationAssets(t *testing.T) {
	old, oldGen, _ := overlayFixture(t, 1, "companion-v1.19.0")
	next, newGen, payloads := overlayFixture(t, 1, "companion-v1.20.0")
	defer old.stop(1)
	defer next.stop(1)
	if e := old.prepareGeneration(1, oldGen, false, func() {}); e != nil {
		t.Fatal(e)
	}
	if e := next.prepareGeneration(1, newGen, false, func() {}); e != nil {
		t.Fatal(e)
	}
	for _, item := range []struct {
		p       *packs
		version string
	}{{old, "1.19.0"}, {next, "1.20.0"}} {
		var releases []struct {
			Type, Version string
			Files         []struct{ Name, URL string }
		}
		raw := overlayHTTP(t, item.p.states[1].URL+"releases")
		if json.Unmarshal(raw, &releases) != nil || len(releases) != 3 {
			t.Fatal(string(raw))
		}
		for _, release := range releases {
			if release.Type == "companion" && release.Version != item.version {
				t.Fatal("wrong companion generation", string(raw))
			}
			for _, file := range release.Files {
				if !strings.HasPrefix(file.URL, "/firmware/") || path.Base(file.URL) != file.Name {
					t.Fatal("unbound firmware route", file)
				}
			}
		}
	}
	for name, want := range payloads {
		if got := overlayHTTP(t, next.states[1].URL+name); !bytes.Equal(got, want) {
			t.Fatal("wrong firmware bytes")
		}
	}
}
func TestRadioReleaseOverlayRejectsTamperAndDoesNotMutateEmbeddedData(t *testing.T) {
	p, g, _ := overlayFixture(t, 0, "v2.8.0.abcdef1")
	if raw, handled, e := p.radioReleaseOverlay(0, g, "localapi/github/firmware/list"); e != nil || !handled || len(raw) == 0 {
		t.Fatal(handled, e)
	}
	raw, _, e := p.radioReleaseOverlay(0, g, "localapi/github/firmware/list")
	if e != nil {
		t.Fatal(e)
	}
	raw[0] = 'X'
	again, _, e := p.radioReleaseOverlay(0, g, "localapi/github/firmware/list")
	if e != nil || !json.Valid(again) {
		t.Fatal("caller changed cached metadata", e)
	}
	if _, handled, e := p.radioReleaseOverlay(0, g, "firmware/2.7.15.567b8ea/release_notes.md"); !handled || !os.IsNotExist(e) {
		t.Fatal("dropped generation metadata fell through", handled, e)
	}
	a := g.def.Files[0]
	file := filepath.Join(g.dir, filepath.FromSlash(a.name()))
	data, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	data[len(data)/2] ^= 1
	if e = os.WriteFile(file, data, 0600); e != nil {
		t.Fatal(e)
	}
	when := time.Now().Add(time.Second)
	os.Chtimes(file, when, when)
	if _, _, e = p.radioReleaseOverlay(0, g, "localapi/github/firmware/list"); e == nil {
		t.Fatal("cached metadata ignored changed firmware archive")
	}
	base := generation{dir: g.dir, def: newPacks().defs[0]}
	if _, handled, e := p.radioReleaseOverlay(0, base, "localapi/github/firmware/list"); handled || e != nil {
		t.Fatal("embedded generation route changed", handled, e)
	}
	if _, handled, e := p.radioReleaseOverlay(0, g, "firmware/2.8.0.abcdef1/firmware-heltec-v3-2.8.0.abcdef1.mt.json"); handled || e != nil {
		t.Fatal("per-device artifact was intercepted as a global index", handled, e)
	}
	if _, handled, e := p.radioReleaseOverlay(0, g, "_nuxt/pinned.js"); handled || e != nil {
		t.Fatal("updater attempted to supply web code", handled, e)
	}
}
func TestRadioReleaseOverlayRejectsUnknownDevicesAndCorruptZIP(t *testing.T) {
	p, g, _ := overlayFixture(t, 0, "v2.8.0.abcdef1")
	a := g.def.Files[0]
	data := overlayZip(t, map[string][]byte{"firmware-never-approved-board-2.8.0.abcdef1.bin": []byte("unknown")})
	a.Size = int64(len(data))
	a.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	g.def.Files = []asset{a}
	overlayWrite(t, g.dir, a.name(), data)
	if _, _, e := p.radioReleaseOverlay(0, g, "localapi/github/firmware/list"); e == nil {
		t.Fatal("guessed a new device")
	}
	data = []byte("not a zip")
	a.Size = int64(len(data))
	a.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	g.def.Files = []asset{a}
	overlayWrite(t, g.dir, a.name(), data)
	if _, _, e := p.radioReleaseOverlay(0, g, "localapi/github/firmware/list"); e == nil {
		t.Fatal("corrupt ZIP accepted")
	}
	// A new MeshCore board is not inferred from a plausible official filename.
	mc, mg, _ := overlayFixture(t, 1, "companion-v1.20.0")
	mg.def.Files[0].URL = "https://github.com/meshcore-dev/MeshCore/releases/download/companion-v1.20.0/UNKNOWN_companion_radio_ble-v1.20.0-aabbccd.bin"
	if _, _, e := mc.radioReleaseOverlay(1, mg, "releases"); e == nil {
		t.Fatal("unknown MeshCore target admitted")
	}
}
