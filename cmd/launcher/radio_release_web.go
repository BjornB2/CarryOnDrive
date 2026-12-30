package main

// Firmware updates reuse reviewed web applications and known devices. Only
// generation-local firmware indexes are derived; no new web code is fetched.
import (
	"archive/zip"
	"bytes"
	"carryondrive/internal/transfer"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
)

type radioKnownTarget struct {
	Board    string `json:"board"`
	Platform string `json:"platform"`
}
type radioFirmwareManifest struct {
	Version string             `json:"version"`
	Targets []radioKnownTarget `json:"targets"`
}
type radioOverlayStamp struct {
	name string
	info os.FileInfo
}
type radioOverlayResult struct {
	files  map[string][]byte
	stamps []radioOverlayStamp
}
type radioOverlayEntry struct {
	once   sync.Once
	result radioOverlayResult
	err    error
}

var radioOverlayCache struct {
	sync.Mutex
	entries map[string]*radioOverlayEntry
}
var radioWebBlueprint struct {
	sync.Once
	defs     []firmwarePack
	web      *zip.Reader
	targets  []radioKnownTarget
	hardware []byte
	err      error
}

func radioOverlayBlueprint() ([]firmwarePack, *zip.Reader, []radioKnownTarget, []byte, error) {
	radioWebBlueprint.Do(func() {
		z, e := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
		if e != nil {
			radioWebBlueprint.err = e
			return
		}
		radioWebBlueprint.web = z
		raw, e := fs.ReadFile(z, "packs.json")
		if e != nil {
			radioWebBlueprint.err = e
			return
		}
		if json.Unmarshal(raw, &radioWebBlueprint.defs) != nil || len(radioWebBlueprint.defs) != 2 || len(radioWebBlueprint.defs[0].Versions["firmware"]) == 0 {
			radioWebBlueprint.err = fs.ErrInvalid
			return
		}
		version := strings.TrimPrefix(radioWebBlueprint.defs[0].Versions["firmware"][0], "v")
		raw, e = fs.ReadFile(z, "0/firmware/"+version+"/firmware-"+version+".json")
		if e != nil {
			radioWebBlueprint.err = e
			return
		}
		var manifest radioFirmwareManifest
		if json.Unmarshal(raw, &manifest) != nil || manifest.Version != version || len(manifest.Targets) == 0 || len(manifest.Targets) > 2048 {
			radioWebBlueprint.err = fs.ErrInvalid
			return
		}
		radioWebBlueprint.targets = manifest.Targets
		radioWebBlueprint.hardware, radioWebBlueprint.err = fs.ReadFile(z, "0/localapi/resource/deviceHardware")
	})
	return radioWebBlueprint.defs, radioWebBlueprint.web, radioWebBlueprint.targets, radioWebBlueprint.hardware, radioWebBlueprint.err
}
func radioOverlayMetadataPath(i int, name string) bool {
	if i == 1 {
		return name == "releases"
	}
	if name == "localapi/github/firmware/list" || name == "localapi/resource/deviceHardware" {
		return true
	}
	parts := strings.Split(name, "/")
	return len(parts) == 3 && parts[0] == "firmware" && (parts[2] == "release_notes.md" || parts[2] == "firmware-"+parts[1]+".json")
}

// May also be called for the root index before activating a prepared generation.
func (p *packs) radioReleaseOverlay(i int, g generation, name string) ([]byte, bool, error) {
	if i < 0 || i > 1 || !radioOverlayMetadataPath(i, name) {
		return nil, false, nil
	}
	base, web, targets, hardware, e := radioOverlayBlueprint()
	if e != nil {
		return nil, true, e
	}
	if g.def.Revision == base[i].Revision || len(g.def.Versions) == 0 {
		return nil, false, nil
	}
	if i == 0 && name == "localapi/resource/deviceHardware" {
		return append([]byte{}, hardware...), true, nil
	}
	raw, e := json.Marshal(g.def)
	if e != nil {
		return nil, true, e
	}
	sum := sha256.Sum256(raw)
	key := fmt.Sprintf("%d\x00%s\x00%x", i, g.dir, sum)
	for attempt := 0; attempt < 2; attempt++ {
		radioOverlayCache.Lock()
		if radioOverlayCache.entries == nil {
			radioOverlayCache.entries = map[string]*radioOverlayEntry{}
		}
		entry := radioOverlayCache.entries[key]
		if entry == nil {
			if len(radioOverlayCache.entries) >= 32 {
				for old := range radioOverlayCache.entries {
					delete(radioOverlayCache.entries, old)
					break
				}
			}
			entry = &radioOverlayEntry{}
			radioOverlayCache.entries[key] = entry
		}
		radioOverlayCache.Unlock()
		entry.once.Do(func() {
			if i == 0 {
				entry.result, entry.err = buildMeshtasticOverlay(g, web, targets)
			} else {
				entry.result, entry.err = buildMeshCoreOverlay(g, base[1])
			}
		})
		if entry.err != nil {
			radioOverlayCache.Lock()
			if radioOverlayCache.entries[key] == entry {
				delete(radioOverlayCache.entries, key)
			}
			radioOverlayCache.Unlock()
			return nil, true, entry.err
		}
		if !radioOverlayStampsMatch(g.dir, entry.result.stamps) {
			radioOverlayCache.Lock()
			if radioOverlayCache.entries[key] == entry {
				delete(radioOverlayCache.entries, key)
			}
			radioOverlayCache.Unlock()
			continue
		}
		if value, ok := entry.result.files[name]; ok {
			return append([]byte{}, value...), true, nil
		}
		return nil, true, fs.ErrNotExist
	}
	return nil, true, fs.ErrInvalid
}
func radioOverlayStampsMatch(dir string, stamps []radioOverlayStamp) bool {
	if len(stamps) == 0 {
		return true
	}
	r, e := os.OpenRoot(dir)
	if e != nil {
		return false
	}
	defer r.Close()
	for _, s := range stamps {
		st, e := r.Lstat(s.name)
		if e != nil || !st.Mode().IsRegular() || !os.SameFile(st, s.info) || st.Size() != s.info.Size() || !st.ModTime().Equal(s.info.ModTime()) {
			return false
		}
	}
	return true
}
func radioOverlayTag(tag, role string) (string, error) {
	m := radioTag.FindStringSubmatch(tag)
	if m == nil {
		return "", fs.ErrInvalid
	}
	prefix := ""
	if role != "firmware" {
		prefix = role + "-"
	}
	if m[1] != prefix {
		return "", fs.ErrInvalid
	}
	return strings.TrimPrefix(tag, prefix+"v"), nil
}

// Authenticate the whole ZIP, then read headers only. No firmware member is
// executed or extracted and no new hardware definition is invented.
func radioArchiveMembers(root *os.Root, a asset) (map[string]bool, radioOverlayStamp, error) {
	bad := func(e error) (map[string]bool, radioOverlayStamp, error) { return nil, radioOverlayStamp{}, e }
	if !radioDigest.MatchString(a.Digest) || a.Size <= 0 || a.Size > 1<<31 {
		return bad(fs.ErrInvalid)
	}
	before, e := root.Lstat(a.name())
	if e != nil {
		return bad(e)
	}
	if !before.Mode().IsRegular() || before.Size() != a.Size {
		return bad(fs.ErrInvalid)
	}
	f, e := root.Open(a.name())
	if e != nil {
		return bad(e)
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(before, opened) || !transfer.SingleLink(f) {
		return bad(fs.ErrPermission)
	}
	hash := sha256.New()
	n, e := io.Copy(hash, io.LimitReader(f, a.Size+1))
	if e != nil || n != a.Size || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != a.Digest {
		return bad(fs.ErrInvalid)
	}
	z, e := zip.NewReader(f, a.Size)
	if e != nil || len(z.File) > 20000 {
		return bad(fs.ErrInvalid)
	}
	names := map[string]bool{}
	for _, item := range z.File {
		if !item.Mode().IsRegular() {
			continue
		}
		if !fs.ValidPath(item.Name) || strings.Contains(item.Name, "\\") || len(item.Name) > 1024 {
			return bad(fs.ErrInvalid)
		}
		name := path.Base(item.Name)
		if strings.HasPrefix(name, "firmware-") && (strings.HasSuffix(name, ".bin") || strings.HasSuffix(name, ".uf2") || strings.HasSuffix(name, ".hex")) {
			if names[name] || item.UncompressedSize64 == 0 || item.UncompressedSize64 > 64<<20 {
				return bad(fs.ErrInvalid)
			}
			names[name] = true
		}
	}
	after, e := root.Lstat(a.name())
	if e != nil || !os.SameFile(before, after) || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return bad(fs.ErrPermission)
	}
	return names, radioOverlayStamp{a.name(), after}, nil
}
func buildMeshtasticOverlay(g generation, web *zip.Reader, known []radioKnownTarget) (radioOverlayResult, error) {
	result := radioOverlayResult{files: map[string][]byte{}}
	tags := g.def.Versions["firmware"]
	if len(tags) == 0 || len(tags) > 8 {
		return result, fs.ErrInvalid
	}
	root, e := os.OpenRoot(g.dir)
	if e != nil {
		return result, e
	}
	defer root.Close()
	platforms := map[string]bool{}
	for _, target := range known {
		platforms[target.Platform] = true
	}
	stable := []map[string]string{}
	seen := map[string]bool{}
	for _, tag := range tags {
		version, e := radioOverlayTag(tag, "firmware")
		if e != nil || seen[tag] {
			return result, fs.ErrInvalid
		}
		seen[tag] = true
		members := map[string]map[string]bool{}
		for _, a := range g.def.Files {
			if a.Tag != tag {
				continue
			}
			filename := path.Base(a.URL)
			suffix := "-" + version + ".zip"
			if !strings.HasPrefix(filename, "firmware-") || !strings.HasSuffix(filename, suffix) || a.URL != "https://github.com/meshtastic/firmware/releases/download/"+tag+"/"+filename {
				return result, fs.ErrInvalid
			}
			platform := strings.TrimSuffix(strings.TrimPrefix(filename, "firmware-"), suffix)
			if !platforms[platform] || members[platform] != nil {
				return result, fs.ErrInvalid
			}
			names, stamp, e := radioArchiveMembers(root, a)
			if e != nil {
				return result, e
			}
			members[platform] = names
			result.stamps = append(result.stamps, stamp)
		}
		manifest := radioFirmwareManifest{Version: version, Targets: []radioKnownTarget{}}
		for _, target := range known {
			names := members[target.Platform]
			prefix := "firmware-" + target.Board + "-" + version
			if names[prefix+".bin"] || names[prefix+".factory.bin"] || names[prefix+".uf2"] || names[prefix+".hex"] {
				manifest.Targets = append(manifest.Targets, target)
			}
		}
		if len(manifest.Targets) == 0 {
			return result, fmt.Errorf("no verified known Meshtastic targets for %s", tag)
		}
		prefix := "firmware/" + version + "/"
		manifestName := prefix + "firmware-" + version + ".json"
		data, e := json.Marshal(manifest)
		if e != nil {
			return result, e
		}
		result.files[manifestName] = data
		notes, _ := fs.ReadFile(web, "0/"+prefix+"release_notes.md")
		result.files[prefix+"release_notes.md"] = append([]byte{}, notes...)
		stable = append(stable, map[string]string{"id": tag, "title": "Meshtastic Firmware " + version, "page_url": "https://github.com/meshtastic/firmware/releases/tag/" + tag, "zip_url": "/" + manifestName, "release_notes": string(notes)})
	}
	result.files["localapi/github/firmware/list"], e = json.Marshal(map[string]any{"releases": map[string]any{"stable": stable, "alpha": []any{}}, "pullRequests": []any{}})
	return result, e
}
func buildMeshCoreOverlay(g generation, base firmwarePack) (radioOverlayResult, error) {
	result := radioOverlayResult{files: map[string][]byte{}}
	known := map[string]bool{}
	for _, a := range base.Files {
		key := radioAssetKey(1, path.Base(a.URL), a.Tag)
		if key != "" {
			known[key] = true
		}
	}
	type firmwareFile struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	type release struct {
		Type    string         `json:"type"`
		Version string         `json:"version"`
		Notes   string         `json:"notes"`
		Files   []firmwareFile `json:"files"`
	}
	releases := []release{}
	allowed := map[string]bool{}
	for _, role := range []string{"companion", "repeater", "room-server"} {
		tags := g.def.Versions[role]
		if len(tags) == 0 || len(tags) > 8 {
			return result, fs.ErrInvalid
		}
		for _, tag := range tags {
			version, e := radioOverlayTag(tag, role)
			if e != nil || allowed[tag] {
				return result, fs.ErrInvalid
			}
			allowed[tag] = true
			row := release{Type: role, Version: version, Files: []firmwareFile{}}
			seen := map[string]bool{}
			for _, a := range g.def.Files {
				if a.Tag != tag {
					continue
				}
				name := path.Base(a.URL)
				key := radioAssetKey(1, name, tag)
				if !known[key] || !radioDigest.MatchString(a.Digest) || a.Size <= 0 || a.URL != "https://github.com/meshcore-dev/MeshCore/releases/download/"+tag+"/"+name || seen[name] {
					return result, fs.ErrInvalid
				}
				seen[name] = true
				row.Files = append(row.Files, firmwareFile{name, "/firmware/" + tag + "/" + name})
			}
			if len(row.Files) == 0 {
				return result, fs.ErrInvalid
			}
			releases = append(releases, row)
		}
	}
	for _, a := range g.def.Files {
		if !allowed[a.Tag] {
			return result, fs.ErrInvalid
		}
	}
	var e error
	result.files["releases"], e = json.Marshal(releases)
	return result, e
}
