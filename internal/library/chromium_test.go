package library

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestChromiumCatalog(t *testing.T) {
	for _, tc := range []struct{ system, cpu, folder, archive string }{
		{"darwin", "arm64", "Mac_Arm", "mac"},
		{"darwin", "amd64", "Mac", "mac"},
		{"windows", "amd64", "Win_x64", "win"},
		{"linux", "amd64", "Linux_x64", "linux"},
	} {
		p, ok := ChromiumPackage(tc.system, tc.cpu)
		file := "chrome-" + tc.archive + ".zip"
		if !ok || p.Path() != "Software/chromium-"+tc.system+"-"+tc.cpu+"/"+file || p.Requires != "" || p.Purpose != "browser" || p.Publisher != "The Chromium Authors" || p.URL != "https://storage.googleapis.com/chromium-browser-snapshots/"+tc.folder+"/"+p.Version+"/"+file {
			t.Fatalf("unexpected Chromium package for %v: %+v", tc, p)
		}
		if dir := os.Getenv("COD_CHROMIUM_ARCHIVES"); dir != "" {
			f, err := os.Open(filepath.Join(dir, p.ID, path.Base(p.Path())))
			if err != nil {
				t.Fatal(err)
			}
			h := sha256.New()
			n, err := io.Copy(h, f)
			f.Close()
			if err != nil || n != p.Size || fmt.Sprintf("%x", h.Sum(nil)) != p.Digest {
				t.Fatalf("%v: invalid archive: %v", tc, err)
			}
		}
	}
	if _, ok := ChromiumPackage("windows", "arm64"); ok {
		t.Fatal("unsupported architecture")
	}
	all, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	var brave, chrome bool
	for _, p := range all {
		if strings.Contains(p.Requires, "chromium-") {
			t.Fatalf("unexpected runtime dependency: %s", p.ID)
		}
		if p.Purpose == "browser" {
			brave = brave || strings.HasPrefix(p.ID, "brave-")
			chrome = chrome || strings.HasPrefix(p.ID, "chrome-")
		}
	}
	if !brave || !chrome {
		t.Fatal("M7 browser installers missing")
	}
}
