package reader

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type packageSpec struct {
	archive       string
	size          int64
	sha           string
	file          string
	installedSize int64
	digest        string
}

// Separate files can coexist on the same portable drive. Preserve the existing
// Apple Silicon installation. Windows needs its matching ICU libraries.
var packages = map[string]packageSpec{
	"darwin/arm64":  {"kiwix-tools_macos-arm64-3.8.2.tar.gz", 10283222, "5c64d43176627e558a117146b02ea36b7da2b0cd3a332cbff075cde05d9585f9", "kiwix-serve", 9855752, "33faa74863fc23765ed88eaeda2096d968ea771e437cfbbb1a1cdc670f42b277"},
	"darwin/amd64":  {"kiwix-tools_macos-x86_64-3.8.2.tar.gz", 10817537, "ae341280e97ad5902e7a4282a24340eac7d7061c267661c0ef2a88a34547f247", "kiwix-serve-darwin-amd64", 10082320, "fd4c5b07d0523fc1ed1bee52cea445f40efeebf14e30ee06efbbc9a230f1eec0"},
	"linux/amd64":   {"kiwix-tools_linux-x86_64-musl-3.8.2.tar.gz", 20226232, "6a09e5e054b606f03d1705cfca4ddab90cb2417c9effeb8382acb6066843e1fa", "kiwix-serve-linux-amd64", 19122440, "b52605db03ea0df58528d47ed5db2c29e154ea06f878e5bcb73500c8dedb517c"},
	"linux/arm64":   {"kiwix-tools_linux-aarch64-musl-3.8.2.tar.gz", 19093690, "87292a760c115ada0d185d76a15626247b447809cbc67ded623c9629283b2ae2", "kiwix-serve-linux-arm64", 17876368, "f0e47fbe5b00496fb637b4e3f5ce3328c67015c60b54345496c231bb16c80ba1"},
	"windows/amd64": windowsPackage("kiwix-tools_win-x86_64-3.8.1.zip", 18301924, "fcd01ed2b93e9a68632c7863c83b9f66bf64406a66357be1df7b8b75596f3e45"),
}

func windowsPackage(name string, size int64, hash string) packageSpec {
	return packageSpec{name, size, hash, name, size, hash}
}

var native = packages[runtime.GOOS+"/"+runtime.GOARCH]
var releasePath = "/release/kiwix-tools/" + native.archive
var unsupported = errors.New("Geen Kiwix-lezer beschikbaar voor dit platform")

func releaseRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) <= 4 && u.Scheme == "https" && u.User == nil && u.RawQuery == "" && u.EscapedPath() == releasePath {
		switch u.Host {
		case "mirror.download.kiwix.org", "master.download.kiwix.org", "download.kiwix.org":
			return nil
		}
	}
	return errors.New("Onverwachte Kiwix-downloadlocatie")
}

// Install is called only after an explicit local request. It never launches
// an executable or changes permissions on existing files.
func Install(ctx context.Context, root string) error {
	if native.file == "" {
		return unsupported
	}
	if !filepath.IsAbs(root) {
		return fs.ErrInvalid
	}
	base, e := os.OpenRoot(root)
	if e != nil {
		return e
	}
	defer base.Close()
	if st, e := base.Lstat("Apps"); e == nil {
		if !st.IsDir() {
			return fs.ErrInvalid
		}
		if _, e := base.Lstat("Apps/" + native.file); !errors.Is(e, fs.ErrNotExist) {
			if e == nil {
				return fs.ErrExist
			}
			return e
		}
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	client := http.Client{Timeout: 2 * time.Minute, CheckRedirect: releaseRedirect}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://download.kiwix.org"+releasePath, nil)
	if e != nil {
		return e
	}
	req.Header.Set("Accept-Encoding", "identity")
	response, e := client.Do(req)
	if e != nil {
		return e
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Kiwix HTTP %d", response.StatusCode)
	}
	return native.installArchive(ctx, base, response.Body)
}

func (p packageSpec) installArchive(ctx context.Context, base *os.Root, src io.Reader) error {
	blob, e := io.ReadAll(io.LimitReader(src, p.size+1))
	if e != nil {
		return e
	}
	if int64(len(blob)) != p.size || fmt.Sprintf("%x", sha256.Sum256(blob)) != p.sha {
		return errors.New("Kiwix-archief wijkt af van gecontroleerde versie")
	}
	if p.file == p.archive {
		return p.write(ctx, base, blob)
	}
	memberName := strings.TrimSuffix(p.archive, ".tar.gz") + "/kiwix-serve"
	zip, e := gzip.NewReader(bytes.NewReader(blob))
	if e != nil {
		return e
	}
	defer zip.Close()
	archive := tar.NewReader(zip)
	for {
		header, e := archive.Next()
		if e != nil {
			return e
		}
		if header.Name != memberName {
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Size != p.installedSize {
			return fs.ErrInvalid
		}
		payload, e := io.ReadAll(io.LimitReader(archive, p.installedSize+1))
		if e != nil {
			return e
		}
		if int64(len(payload)) != p.installedSize || fmt.Sprintf("%x", sha256.Sum256(payload)) != p.digest {
			return errors.New("Kiwix-integriteitscontrole mislukt")
		}
		return p.write(ctx, base, payload)
	}
}
func (p packageSpec) write(ctx context.Context, base *os.Root, payload []byte) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := base.Mkdir("Apps", 0700); e != nil && !errors.Is(e, fs.ErrExist) {
		return e
	}
	info, e := base.Lstat("Apps")
	if e != nil {
		return e
	}
	if !info.IsDir() {
		return fs.ErrInvalid
	}
	dir, e := base.OpenRoot("Apps")
	if e != nil {
		return e
	}
	defer dir.Close()
	name := p.file
	f, e := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	own, statErr := f.Stat()
	_, writeErr := f.Write(payload)
	e = errors.Join(statErr, writeErr, f.Sync(), f.Close(), ctx.Err())
	if e != nil && statErr == nil {
		if current, err := dir.Lstat(name); err == nil && os.SameFile(own, current) {
			_ = dir.Remove(name)
		}
	}
	return e
}
