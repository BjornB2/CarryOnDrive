package library

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// These orchestration modules are application code. Native Node/libzim/Ollama,
// the extractor and SQLite helper still come from the verified pinned runtime.
// Keeping their original module URL preserves native-package resolution and
// avoids replacing installed runtimes merely to update orchestration.
//
//go:embed index-worker/*.mjs
var indexWorkerCode embed.FS

func indexWorkerPreloadURL(name string) string {
	value := filepath.ToSlash(name)
	if strings.HasPrefix(value, "//") {
		if host, rest, ok := strings.Cut(strings.TrimPrefix(value, "//"), "/"); ok {
			return (&url.URL{Scheme: "file", Host: host, Path: "/" + rest}).String()
		}
	}
	if filepath.VolumeName(name) != "" && !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return (&url.URL{Scheme: "file", Path: value}).String()
}

func (w *Kiwix) prepareIndexWorkerOverlay(jobTemp, worker string) (string, error) {
	if err := w.validateIndexModelStoreTemp(jobTemp); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(w.l.state.Path, worker)
	if err != nil || !filepath.IsAbs(worker) || !indexModelStoreWithin(w.l.state.Path, worker) {
		return "", fs.ErrInvalid
	}
	if err = w.l.safe(filepath.ToSlash(rel), false); err != nil {
		return "", err
	}
	info, err := os.Lstat(worker)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > 256<<10 {
		return "", fs.ErrInvalid
	}
	original, err := os.ReadFile(worker)
	if err != nil {
		return "", err
	}
	// The native binding differs between the two reviewed runtime families.
	napi := strings.Contains(string(original), "from '@leonsilicon/napi-libzim'")
	if !napi && !strings.Contains(string(original), "from '@openzim/libzim'") {
		return "", fs.ErrInvalid
	}
	dir := filepath.Join(jobTemp, "worker-code")
	if err = os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	for _, name := range []string{"worker.mjs", "e5-embedding.mjs", "index-batch.mjs", "embedding-diagnostics.mjs", "embedding-performance.mjs", "embedding-runner.mjs"} {
		data, e := indexWorkerCode.ReadFile("index-worker/" + name)
		if e != nil {
			return "", e
		}
		if name == "worker.mjs" && napi {
			text := strings.ReplaceAll(string(data), "@openzim/libzim", "@leonsilicon/napi-libzim")
			text = strings.ReplaceAll(text, "entry.item.data.data", "Buffer.from(entry.item.data)")
			data = []byte(text)
		}
		if e = os.WriteFile(filepath.Join(dir, name), data, 0600); e != nil {
			return "", e
		}
	}
	// Node22.23.5 (the pinned runtime) supports synchronous registerHooks.
	// Substitute exactly one module, leaving all native imports anchored in the
	// original verified runtime. Only our five fixed own-code modules are mapped.
	workerJSON, _ := json.Marshal(worker)
	preload := `import {registerHooks} from 'node:module';
import {readFileSync,realpathSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
const target=pathToFileURL(realpathSync(` + string(workerJSON) + `)).href;
const source=readFileSync(new URL('./worker.mjs',import.meta.url),'utf8');
const own=new Set(['./e5-embedding.mjs','./index-batch.mjs','./embedding-diagnostics.mjs','./embedding-performance.mjs','./embedding-runner.mjs']);
registerHooks({
 resolve(specifier,context,next){
  if(context.parentURL===target&&own.has(specifier))return {url:new URL(specifier,import.meta.url).href,shortCircuit:true};
  return next(specifier,context);
 },
 load(url,context,next){
  if(url===target)return {format:'module',source,shortCircuit:true};
  return next(url,context);
 }
});
`
	loader := filepath.Join(dir, "preload.mjs")
	if err = os.WriteFile(loader, []byte(preload), 0600); err != nil {
		return "", err
	}
	return loader, nil
}
