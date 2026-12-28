package library

import (
	"carryondrive/internal/wiki"
	"runtime"
	"strings"
)

func needsRadioBrowsers(id string) bool {
	return strings.HasPrefix(id, "radio:") || strings.HasPrefix(id, "document:meshtastic-web:") || strings.HasPrefix(id, "document:meshcore-web:") || strings.HasPrefix(id, "document:radio-cli-")
}

func browserPlatform(os, arch string) string {
	switch os {
	case "darwin":
		return "-macos-universal"
	case "windows":
		if arch == "amd64" {
			arch = "x64"
		}
	case "linux":
	default:
		return ""
	}
	return "-" + os + "-" + arch
}

// Only the complete installers pinned in the software catalog. Newer
// definitions precede bundled versions. Never substitute a network stub.
func (w *Kiwix) radioInstallers() (missing []string, extra int64, local []wiki.Book, err error) {
	packages, err := w.l.packages()
	if err != nil {
		return
	}
	seen := map[string]bool{}
	queued := map[string]bool{}
	for _, b := range w.state.Queue {
		queued[b.ID] = true
	}
	suffix := browserPlatform(runtime.GOOS, runtime.GOARCH)
	for _, p := range packages {
		if p.Kind != "software" || p.Purpose != "browser" || seen[p.Series] {
			continue
		}
		switch p.Series {
		case "chrome-macos-universal", "chrome-windows-x64", "chrome-linux-amd64",
			"brave-macos-universal", "brave-windows-x64", "brave-windows-arm64", "brave-linux-amd64", "brave-linux-arm64":
		default:
			continue
		}
		seen[p.Series] = true
		b := PackageState{Package: p}.entry("en")
		if w.l.statusCheck(p) == nil {
			if suffix != "" && strings.HasSuffix(p.Series, suffix) {
				local = append(local, b)
			}
		} else if !queued[b.ID] {
			missing = append(missing, b.ID)
			extra += w.remaining(b)
		}
	}
	return
}

func (w *Kiwix) RadioBrowsers() (int64, []wiki.Book) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, extra, local, _ := w.radioInstallers()
	return extra, local
}
