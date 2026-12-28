package library

import (
	"archive/zip"
	"carryondrive/internal/transfer"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
)

//go:embed radio-cli.json
var cliMetadata []byte

type cliFile struct {
	URL, Digest string
	Size        int64
}

var cliPlans = func() map[string][]cliFile {
	var m map[string][]cliFile
	if json.Unmarshal(cliMetadata, &m) != nil {
		panic("invalid CLI metadata")
	}
	return m
}()

const cliReadme = `CarryOnDrive · MeshCore + Meshtastic CLI
NL · Pak de ZIP uit op een schrijfbaar systeemvolume. Gebruik uitsluitend het pakket voor jouw processor en besturingssysteem. Pak python.tar.gz hier uit en open een terminal in deze map. De onderstaande opdrachten gebruiken alleen lokale bestanden. Installeer in de meegeleverde Python-map, niet in de systeeminstallatie. Gebruik voor persoonlijke gegevens een eigen map op de schijf. Sluit webflashers voordat je een poort gebruikt.
EN · Extract on a writable system volume. Match OS and CPU. Extract python.tar.gz here, then open a terminal in this directory. The commands below use local files only. Install into the supplied runtime, never the system Python. Use a private folder on the drive for personal data. Close flashers before opening a port.

macOS / Linux
export HOME="$PWD/home"
mkdir -p "$HOME"
PY=./python/bin/python3
"$PY" -I -m pip install --no-index --no-cache-dir --find-links wheels setuptools wheel
"$PY" -I -m pip install --no-index --no-cache-dir --no-build-isolation --find-links wheels "meshtastic[cli]" meshcore-cli
./python/bin/meshtastic --help
./python/bin/meshcore-cli --help

Windows PowerShell
$env:USERPROFILE = "$PWD/home"
$env:APPDATA = $env:USERPROFILE
New-Item -ItemType Directory -Force $env:USERPROFILE
./python/python.exe -I -m pip install --no-index --no-cache-dir --find-links wheels setuptools wheel
./python/python.exe -I -m pip install --no-index --no-cache-dir --no-build-isolation --find-links wheels "meshtastic[cli]" meshcore-cli
./python/Scripts/meshtastic.exe --help
./python/Scripts/meshcore-cli.exe --help
`

func assembleCLI(out io.Writer, plan []cliFile, get func(cliFile) ([]byte, error)) error {
	z := zip.NewWriter(out)
	write := func(name string, b []byte) error {
		w, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	if e := write("README.txt", []byte(cliReadme)); e != nil {
		return e
	}
	for i, a := range plan {
		u, e := url.Parse(a.URL)
		if e != nil || u.Scheme != "https" || a.Size <= 0 || a.Size > 96<<20 {
			return badDefinitions
		}
		name := "wheels/" + path.Base(u.Path)
		if i == 0 {
			name = "python.tar.gz"
		}
		b, e := get(a)
		if e != nil {
			return e
		}
		if int64(len(b)) != a.Size || fmt.Sprintf("%x", sha256.Sum256(b)) != a.Digest {
			return transfer.BadDigest
		}
		if e = write(name, b); e != nil {
			return e
		}
	}
	return z.Close()
}

func (p Package) downloadCLI(ctx context.Context, c *http.Client, f *os.File, progress func(int64)) error {
	// Reuse only full, individually hash-checked local entries from an interrupted ZIP.
	st, e := f.Stat()
	if e != nil {
		return e
	}
	var off int64
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	off = 30 + int64(len("README.txt")+len(cliReadme)) + 16
	var done int64
	err := assembleCLI(f, cliPlans[p.ID], func(a cliFile) ([]byte, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		u, _ := url.Parse(a.URL)
		name := "wheels/" + path.Base(u.Path)
		if a.URL == cliPlans[p.ID][0].URL {
			name = "python.tar.gz"
		}
		start := off + 30 + int64(len(name))
		off = start + a.Size + 16
		var b []byte
		if start+a.Size <= st.Size() {
			b = make([]byte, a.Size)
			if _, e := f.ReadAt(b, start); e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != a.Digest {
				b = nil
			}
		}
		if b == nil {
			req, e := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
			if e != nil {
				return nil, e
			}
			res, e := c.Do(req)
			if e != nil {
				return nil, e
			}
			defer res.Body.Close()
			if res.StatusCode != 200 {
				return nil, fmt.Errorf("CLI HTTP %d", res.StatusCode)
			}
			b, e = io.ReadAll(io.LimitReader(res.Body, a.Size+1))
			if e != nil {
				return nil, e
			}
		}
		done += int64(len(b))
		if progress != nil {
			progress(done)
		}
		return b, nil
	})
	if err != nil {
		return err
	}
	return f.Truncate(p.Size)
}
