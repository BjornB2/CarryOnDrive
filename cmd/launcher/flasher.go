package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
)

func webPath(i int) string {
	return []string{"LoRa/meshtastic-webflasher.zip", "LoRa/meshcore-webflasher.zip"}[i]
}

// Only run code whose original bytes match the launcher catalog.
func loadWeb(root *os.Root, i int, d firmwarePack) (map[string][]byte, error) {
	f, e := root.Open(webPath(i))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	z, e := zip.NewReader(f, st.Size())
	if e != nil {
		return nil, e
	}
	rev, e := fs.ReadFile(z, "revision")
	if e != nil || string(rev) != d.Revision {
		return nil, fs.ErrInvalid
	}
	files := map[string][]byte{}
	for _, a := range d.Web {
		b, e := fs.ReadFile(z, a.Name)
		if e != nil || !a.valid(b) {
			return nil, fs.ErrInvalid
		}
		if i == 0 && strings.HasSuffix(a.Name, ".js") {
			for k, v := range map[string]string{"https://api.meshtastic.org": "/localapi", "https://release.meshtastic.org": "/firmware", "https://nightly.meshtastic.org": "/nightly"} {
				b = bytes.ReplaceAll(b, []byte(k), []byte(v))
			}
		}
		files[a.Name] = b
	}
	if i == 0 {
		files["localapi/resource/eventFirmware"] = files["data/event_firmware.json"]
		files["localapi/resource/maintenanceUf2"] = []byte("{}")
		files["nightly/index.json"] = []byte("{}")
		files["_vercel/insights/script.js"] = []byte{}
	} else {
		b := files["source.zip"]
		delete(files, "source.zip")
		src, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return nil, e
		}
		for _, f := range src.File {
			if !f.Mode().IsRegular() {
				continue
			}
			_, name, _ := strings.Cut(f.Name, "/")
			data, e := fs.ReadFile(src, f.Name)
			if e != nil {
				return nil, e
			}
			files[name] = data
		}
		var cfg map[string]any
		if json.Unmarshal(files["config.json"], &cfg) != nil {
			return nil, fs.ErrInvalid
		}
		for _, item := range cfg["device"].([]any) {
			device := item.(map[string]any)
			keep := []any{}
			for _, fw := range device["firmware"].([]any) {
				if fw.(map[string]any)["github"] != nil {
					keep = append(keep, fw)
				}
			}
			device["firmware"] = keep
		}
		files["config.json"], e = json.Marshal(cfg)
		if e != nil {
			return nil, e
		}
	}
	if len(files["index.html"]) == 0 {
		return nil, fs.ErrInvalid
	}
	return files, nil
}

func installWeb(root *os.Root, i int, d firmwarePack, progress func(int64)) error {
	return installWebContext(context.Background(), root, i, d, progress)
}
func installWebContext(ctx context.Context, root *os.Root, i int, d firmwarePack, progress func(int64)) error {
	var group sync.WaitGroup
	jobs := make(chan int)
	parts := make([][]byte, len(d.Web))
	errs := make([]error, len(parts))
	for range 4 {
		group.Go(func() {
			for j := range jobs {
				a := d.Web[j]
				for range 3 {
					parts[j], errs[j] = downloadAsset(ctx, a)
					if errs[j] == nil {
						progress(a.Size)
						break
					}
				}
			}
		})
	}
	for j := range parts {
		jobs <- j
	}
	close(jobs)
	group.Wait()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for j, b := range parts {
		if errs[j] != nil {
			return fmt.Errorf("%s: %w", d.Web[j].Name, errs[j])
		}
		f, e := w.CreateHeader(&zip.FileHeader{Name: d.Web[j].Name, Method: zip.Store})
		if e != nil {
			return e
		}
		if _, e = f.Write(b); e != nil {
			return e
		}
	}
	f, e := w.Create("revision")
	if e != nil {
		return e
	}
	if _, e = f.Write([]byte(d.Revision)); e != nil {
		return e
	}
	if e = w.Close(); e != nil {
		return e
	}
	if e = root.MkdirAll("LoRa", 0755); e != nil {
		return e
	}
	name := webPath(i)
	if e = root.WriteFile(name+".part", buf.Bytes(), 0600); e != nil {
		return e
	}
	return root.Rename(name+".part", name)
}
