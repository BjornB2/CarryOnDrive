package library

import (
	"carryondrive/internal/aicatalog"
	"carryondrive/internal/catalog"
	"carryondrive/internal/transfer"
	"context"

	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed guides.json
var guidesJSON []byte

//go:embed openstax.json
var textbooks []byte

//go:embed radio.html
var RadioGuide []byte

//go:embed usb.html
var USBGuide []byte

//go:embed software.json
var software []byte

type Package struct {
	AIFileName, AIText, AIRevision                                                       string `json:",omitempty"`
	AILocalHash                                                                          bool   `json:",omitempty"`
	LegacyMap                                                                            bool   `json:",omitempty"`
	ExtractID                                                                            string `json:",omitempty"`
	ManualOnly                                                                           bool   `json:",omitempty"`
	Platform, Purpose                                                                    string
	Series                                                                               string
	DescriptionNL, DescriptionEN                                                         string
	Requires                                                                             string
	SourceURL                                                                            string `json:",omitempty"`
	UnpackedSize                                                                         int64  `json:",omitempty"`
	DownloadAvailable                                                                    *bool  `json:",omitempty"`
	Category                                                                             string
	Profiles                                                                             string
	ID, Kind, Version, Publisher, Country, Language, NL, EN, Digest, URL, Topic, License string
	Size                                                                                 int64
	text                                                                                 string
}
type PackageState struct {
	Package
	Ready, Broken, Relevant, Archived bool
}

func (p Package) Path() string {
	if p.ID == aiWindowsPrerequisiteID {
		return windowsPrerequisitePath
	}
	if p.ID == aiNomicPackageID {
		return indexModelStoreSource + "/" + indexModelStoreManifest
	}
	if p.runtimeDirectory() != "" {
		return p.runtimeDirectory() + "/runtime-manifest.json"
	}
	if p.Purpose == "ai-file" {
		return "Software/AI/Blobs/" + p.Digest
	}
	if p.Purpose == "ai-set" {
		return "Software/AI/Packages/" + p.ID + "/README.txt"
	}
	if p.ID == intelEngine {
		return "Software/" + intelEngine + "/" + intelArchive
	}
	if isOllamaCatalogModel(p.ID) {
		return ollamaManifestPath(p.ID)
	}
	if mlxBundles[p.ID] != nil {
		return "Software/" + p.ID + "/model.bundle"
	}
	if p.ID == mlxEngine {
		return "Software/ai-mlx-arm64/mlx.bundle"
	}
	if p.Kind == "water" {
		return "Maps/" + p.ID + "-" + p.Version + ".geojson.gz"
	}
	if p.Kind == "map" {
		return "Maps/" + p.ID + "-" + p.Version + ".pmtiles"
	}
	if cliPlans[p.ID] != nil {
		return "Software/" + p.ID + "/" + p.ID + ".zip"
	}
	if p.Kind == "software" {
		return "Software/" + p.ID + "/" + path.Base(p.URL)
	}
	ext := "txt"
	if p.Kind == "pdf" {
		ext = "pdf"
	}
	return "Library/Packages/" + p.ID + "-" + p.Digest + "." + ext
}
func (p Package) receipt() string {
	if p.ExtractID != "" {
		return "Config/receipts/extracts/" + p.ID + "-" + p.ExtractID + ".json"
	}
	return "Config/receipts/packages/" + p.ID + "-" + p.Digest + ".json"
}
func localPackage(x catalog.Item) Package {
	return Package{Requires: strings.Join(x.Needs, ","), ID: x.ID, Kind: x.Kind, Version: x.Version, Publisher: x.Publisher, NL: x.Titles["nl"], EN: x.Titles["en"], Language: strings.Join(x.Languages, " / "), License: x.License, Size: int64(len(x.Text)), Digest: x.Hash(), text: x.Text}
}

var softwareID = regexp.MustCompile("^[a-z0-9][a-z0-9-]*$")
var softwareFile = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._+-]*$")

func validSoftware(p Package) bool {
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	digest, e := hex.DecodeString(p.Digest)
	return e == nil && len(digest) == 32 && p.Size > 0 &&
		softwareID.MatchString(p.ID) && softwareID.MatchString(p.Series) && softwareFile.MatchString(path.Base(p.URL)) &&
		p.Platform != "" && p.Purpose != "" && p.Kind == "software" && p.Category == "software" && p.Profiles == "" &&
		p.Version != "" && p.License != "" && p.Publisher != "" && p.DescriptionNL != "" && p.DescriptionEN != "" && p.NL != "" && p.EN != ""
}

func initialPackages() ([]Package, error) {
	var items []Package
	if e := json.Unmarshal(guidesJSON, &items); e != nil {
		return nil, e
	}
	var books []Package
	if err := json.Unmarshal(textbooks, &books); err != nil {
		return nil, err
	}
	items = append(items, books...)
	var apps []Package
	if err := json.Unmarshal(software, &apps); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, p := range items {
		seen[p.ID] = true
	}
	for _, p := range apps {
		if seen[p.ID] || !validSoftware(p) {
			return nil, fs.ErrInvalid
		}
		seen[p.ID] = true
		if isOllamaCatalogModel(p.ID) {
			p = ollamaPackage(p)
		}
		items = append(items, p)
	}
	return append(append(append(append(items, mapPackages...), waterPackages...), aiSetupDownloadPackages()...), intelPackage()), nil
}
func (l *Library) packages() ([]Package, error) {
	out, err := initialPackages()
	if err != nil {
		return nil, err
	}
	if d := l.definitions.Load(); d != nil {
		out = append(append([]Package{}, d.Packages...), out...)
	}
	out = append(out, l.releaseOfferPackages()...)
	c, e := l.Catalog()
	if e == nil {
		for _, x := range c.Items {
			if !strings.HasPrefix(x.ID, "local-") {
				continue
			}
			p := localPackage(x)
			p.Profiles = strings.Join(x.Profiles, ",")
			for cc, ids := range c.Countries {
				if slices.Contains(ids, x.ID) {
					p.Country += cc + " "
				}
			}
			p.Country = strings.TrimSpace(p.Country)
			out = append(out, p)
		}
	}
	// Immutable setup definitions and portable model formats cannot be replaced
	// by a refreshed catalog's legacy single-file metadata.
	for i, p := range out {
		if p.Kind == "map" {
			for _, old := range legacyMapPackages {
				if p.documentID() == old.documentID() {
					out[i].LegacyMap = true
					break
				}
			}
		}
		if fixed, ok := aiSetupPackage(p.ID); ok {
			out[i] = fixed
		}
		if p.ID == intelEngine {
			out[i] = intelPackage()
		}
		if isOllamaCatalogModel(p.ID) {
			out[i] = ollamaPackage(p)
		}
	}
	return append(l.waterOnDrive(out), l.aiCandidates()...), e
}

func (l *Library) verified(p Package) (*os.File, error) {
	if e := l.safe(p.Path(), false); e != nil {
		return nil, e
	}
	f, e := l.root.Open(p.Path())
	if e != nil {
		return nil, e
	}
	info, e := f.Stat()
	if e == nil && info.Size() != p.Size {
		e = transfer.BadDigest
	}
	if e == nil {
		if p.ExtractID != "" {
			e = l.verifyExtract(p, f)
		} else {
			e = l.aiCheck(context.Background(), f, p, nil)
		}
		if e == nil {
			e = l.verifyPublisher(p, p.Path())
		}
		if p.resumable() && (e == nil || errors.Is(e, transfer.BadDigest)) {
			l.checks.Store(p.Path(), fileCheck{info: info, at: time.Now(), err: e})
		}
	}
	if e == nil {
		_, e = f.Seek(0, 0)
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}

var localReceipt = regexp.MustCompile("^local-[a-z0-9-]{1,42}-[a-f0-9]{64}\\.json$")

// A removed country catalogue must not hide previously installed local text.
// Receipts can restore a local link, never a download URL or an install source.
func (l *Library) archivedTexts(current []Package) []PackageState {
	const dir = "Config/receipts/packages"
	if l.safe(dir+"/entry", false) != nil {
		return nil
	}
	entries, err := fs.ReadDir(l.root.FS(), dir)
	if err != nil {
		return nil
	}
	known := map[string]bool{}
	for _, p := range current {
		known[p.receipt()] = true
	}
	var out []PackageState
	for _, entry := range entries {
		path := dir + "/" + entry.Name()
		if known[path] || !localReceipt.MatchString(entry.Name()) {
			continue
		}
		raw, err := l.read(path)
		var p Package
		if err != nil || json.Unmarshal(raw, &p) != nil || p.Kind != "text" || p.receipt() != path || len(p.Digest) != 64 || p.Size < 1 || p.Size > 65536 {
			continue
		}
		p.Category = ""
		p.URL = ""
		p.Topic = ""
		f, err := l.verified(p)
		if err != nil {
			continue
		}
		f.Close()
		out = append(out, PackageState{Package: p, Ready: true, Archived: true})
	}
	return out
}

// Only reuse a recent result for listings. Opening a document always checks the payload.
type fileCheck struct {
	info os.FileInfo
	at   time.Time
	err  error
}

// A receipt is a listing hint only. Copy and preference changes always hash
// the open file against the built-in manifest, never against receipt data.
func (l *Library) listedPackage(p Package, info os.FileInfo) bool {
	if p.ExtractID != "" {
		return false
	}
	if !p.resumable() || !info.Mode().IsRegular() || info.Size() != p.Size || l.safe(p.Path(), false) != nil || l.safe(p.receipt(), false) != nil {
		return false
	}
	st, e := l.root.Lstat(p.receipt())
	if e != nil || st.ModTime().Before(info.ModTime()) {
		return false
	}
	raw, e := l.read(p.receipt())
	var r Package
	return e == nil && json.Unmarshal(raw, &r) == nil && r.Kind == p.Kind && r.ID == p.ID && r.Version == p.Version && r.Digest == p.Digest && r.Size == p.Size && r.URL == p.URL
}

func (l *Library) statusCheck(p Package) error {
	if p.aiSetupPackage() {
		return l.aiSetupStatus(p)
	}
	if p.Purpose == "ai-set" {
		return l.aiSetReady(p)
	}
	if p.ExtractID != "" {
		return l.extractStatus(p)
	}
	if isOllamaCatalogModel(p.ID) {
		return l.ollamaModelStatus(p.ID)
	}
	if p.Category != "textbooks" && !p.resumable() {
		f, e := l.verified(p)
		if e == nil {
			f.Close()
		}
		return e
	}
	info, e := l.root.Lstat(p.Path())
	if e != nil {
		return e
	}
	if v, ok := l.checks.Load(p.Path()); ok {
		c := v.(fileCheck)
		if (p.resumable() || time.Since(c.at) < time.Minute) && info.Size() == p.Size && os.SameFile(info, c.info) && info.ModTime().Equal(c.info.ModTime()) {
			return c.err
		}
	}
	if l.listedPackage(p, info) {
		l.checks.Store(p.Path(), fileCheck{info: info, at: time.Now()})
		return nil
	}
	f, e := l.verified(p)
	if e != nil {
		return e
	}
	defer f.Close()
	l.checks.Store(p.Path(), fileCheck{info: info, at: time.Now()})
	return nil
}
func (l *Library) packageStates() ([]PackageState, error) {
	items, e := l.packages()
	countries := l.Preferences().Countries
	var rows []PackageState
	for _, p := range items {
		row := PackageState{Package: p, Relevant: p.Country == "" || overlaps(countries, strings.Fields(p.Country))}
		err := l.statusCheck(p)
		if err == nil {
			row.Ready = true
		} else {
			_, receiptErr := l.root.Lstat(p.receipt())
			row.Broken = !errors.Is(err, fs.ErrNotExist) || receiptErr == nil
		}
		if p.LegacyMap {
			if !row.Ready {
				continue
			}
			row.Archived = true
		}
		rows = append(rows, row)
	}
	rows = append(rows, l.archivedExtracts(items)...)
	return append(rows, l.archivedTexts(items)...), e
}

func (p Package) stage() string {
	if p.ExtractID != "" {
		return "Updates/staging/maps/" + p.ExtractID + ".part"
	}
	return "Updates/staging/packages/" + p.Digest + ".part"
}
func (l *Library) received(p Package) int64 {
	if p.ID == aiE5ModelPackageID {
		return l.e5ModelReceived()
	}
	if p.ID == aiNomicPackageID {
		return l.nomicReceived()
	}
	if !p.resumable() || l.safe(p.stage(), false) != nil {
		return 0
	}
	st, err := l.root.Lstat(p.stage())
	if err != nil || st.Size() > p.Size {
		return 0
	}
	return st.Size()
}

func (p Package) checkRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) == 0 || len(via) > 4 || u.Scheme != "https" || u.User != nil {
		return fs.ErrPermission
	}
	from := via[0].URL.Host
	if u.Host == from {
		return nil
	}
	if p.resumable() && u.Port() == "" {
		switch from {
		case "huggingface.co":
			if (p.Purpose == "ai" || p.Purpose == "ai-file") && (strings.HasSuffix(u.Hostname(), ".cdn.hf.co") || u.Hostname() == "cas-bridge.xethub.hf.co") {
				return nil
			}
		case "github.com":
			if u.Host == "release-assets.githubusercontent.com" {
				return nil
			}
		case "cdimage.debian.org":
			if strings.HasSuffix(u.Host, ".ftp.acc.umu.se") && strings.HasPrefix(u.Path, "/debian-cd/") {
				return nil
			}
		case "downloads.sourceforge.net":
			if strings.HasSuffix(u.Host, ".dl.sourceforge.net") && strings.HasPrefix(u.Path, "/project/gparted/") {
				return nil
			}
		}
	}
	return fs.ErrPermission
}

// Network and embedded sources share the same validation and activation path.
func (l *Library) installPackage(ctx context.Context, p Package) error {
	return l.installWithProgress(ctx, p, nil)
}
func (l *Library) installWithProgress(ctx context.Context, p Package, progress func(int64)) error {
	return l.installTracked(ctx, p, progress, nil)
}
func (l *Library) installTracked(ctx context.Context, p Package, progress, checked func(int64)) error {
	if !p.downloadAllowed() && l.statusCheck(p) != nil {
		return errors.New("Deze runtime-download is nog niet gepubliceerd")
	}
	if p.ID == aiNomicPackageID {
		return l.installNomicPackage(ctx, p, progress, checked)
	}
	if p.runtimeDirectory() != "" {
		return l.installRuntimePackage(ctx, p, progress, checked)
	}
	if p.Purpose == "ai-set" {
		for _, id := range strings.Split(p.Requires, ",") {
			var found bool
			base, _ := l.packages()
			for _, d := range base {
				if d.ID == id {
					found = true
					f, e := l.verified(d)
					if e != nil {
						return fmt.Errorf("Benodigd bestand %s ontbreekt of is niet gecontroleerd. Probeer het volledige AI-pakket opnieuw: %w", d.AIFileName, e)
					}
					f.Close()
					break
				}
			}
			if !found {
				return fs.ErrInvalid
			}
		}
	}
	if isOllamaCatalogModel(p.ID) {
		if err := l.writer(); err != nil {
			return err
		}
		return l.installOllamaModel(ctx, p, progress, checked)
	}
	return l.transferPackage(ctx, p, progress, checked, false)
}

// A speculative transfer may only write a resumable stage. Activation and
// validation remain the responsibility of the head of the queue.
func (l *Library) transferPackage(ctx context.Context, p Package, progress, checked func(int64), stageOnly bool) error {
	if !p.downloadAllowed() && l.statusCheck(p) != nil {
		return errors.New("Deze runtime-download is nog niet gepubliceerd")
	}
	if p.ID == aiWindowsPrerequisiteID && !validWindowsPrerequisitePackage(p) {
		return fs.ErrInvalid
	}
	if p.aiSetupPackage() && p.ID != aiWindowsPrerequisiteID {
		if stageOnly {
			return fs.ErrInvalid
		}
		return l.installTracked(ctx, p, progress, checked)
	}
	if p.ExtractID != "" {
		return l.installExtract(ctx, p, progress, checked, stageOnly)
	}
	if isOllamaCatalogModel(p.ID) {
		// Generic speculative transfers use the legacy single-file staging format.
		// Registry blobs are installed and verified only by the normal queue head.
		if stageOnly {
			return fs.ErrInvalid
		}
		if err := l.writer(); err != nil {
			return err
		}
		return l.installOllamaModel(ctx, p, progress, checked)
	}
	if stageOnly && (!p.resumable() || ctx.Err() != nil) {
		return fs.ErrInvalid
	}
	if e := l.writer(); e != nil {
		return e
	}
	if f, e := l.verified(p); e == nil {
		f.Close()
		if stageOnly {
			return nil
		}
	} else {
		if p.Purpose == "ai" && aicatalog.EphemeralDownload(p.URL) {
			return errAIEphemeral
		}
		if transfer.Plan(p.Size, l.received(p), l.Status().Free, 1<<20).Shortage > 0 {
			return fs.ErrInvalid
		}
		stage := p.stage()
		if e := l.safe(stage, true); e != nil {
			return e
		}
		f, e := l.root.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if errors.Is(e, fs.ErrExist) && p.resumable() {
			before, err := l.root.Lstat(stage)
			if err != nil || !before.Mode().IsRegular() {
				return fs.ErrInvalid
			}
			f, e = l.root.OpenFile(stage, os.O_RDWR, 0600)
			if e == nil {
				after, err := f.Stat()
				if err != nil || !os.SameFile(before, after) || !transfer.SingleLink(f) {
					f.Close()
					return fs.ErrPermission
				}
			}
		} else if errors.Is(e, fs.ErrExist) {
			// Never append to an untrusted file left on removable media.
			if e = l.root.Remove(stage); e != nil {
				return e
			}
			f, e = l.root.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		}
		if e != nil {
			return e
		}
		if !p.resumable() {
			defer l.root.Remove(stage)
		}
		if p.URL == "" {
			_, e = io.WriteString(f, p.text)
		} else {
			timeout := 15 * time.Minute
			if p.resumable() {
				timeout = 24 * time.Hour
			}
			client := &http.Client{Timeout: timeout, CheckRedirect: p.checkRedirect}
			if p.ID == mlxEngine {
				e = downloadMLX(mlxParts, ctx, client, f, progress)
			} else if parts := mlxBundles[p.ID]; parts != nil {
				e = downloadMLX(parts, ctx, client, f, progress)
			} else if cliPlans[p.ID] != nil {
				e = p.downloadCLI(ctx, client, f, progress)
			} else if p.Kind == "water" {
				var data []byte
				data, e = p.fetchWater(ctx, client)
				if e == nil {
					_, e = f.Write(data)
				}
			} else if p.Kind == "map" {
				if d := l.definitions.Load(); d != nil && len(d.Maps[p.Digest].Head) > 0 {
					m := d.Maps[p.Digest]
					e = p.mapSpans(ctx, client, f, progress, m.Head, append([]span{}, m.Ranges...))
				} else {
					e = p.mapDownload(ctx, client, f, progress)
				}
			} else {
				e = transfer.Download(ctx, client, f, []string{p.URL}, p.Size, progress)
			}
			// Some public servers reset the initial connection from Go on macOS.
			// Retry only that failure, using the system client and the pinned PDF URL.
			var op *net.OpError
			if p.Kind == "pdf" && runtime.GOOS == "darwin" && errors.As(e, &op) && errors.Is(e, syscall.ECONNRESET) && ctx.Err() == nil {
				if e = f.Truncate(0); e == nil {
					_, e = f.Seek(0, 0)
				}
				if e == nil {
					cmd := exec.CommandContext(ctx, "/usr/bin/curl", "-q", "--fail", "--silent", "--proto", "=https", "--max-time", "900", "--max-filesize", strconv.FormatInt(p.Size, 10), "--", p.URL)
					cmd.Stdout = f
					e = cmd.Run()
				}
			}
		}
		if stageOnly {
			return errors.Join(e, f.Close())
		}
		if e == nil {
			e = l.aiCheck(ctx, f, p, checked)
			if e == nil && p.AIFileName != "" {
				e = checkAIArchive(ctx, f, p.AIFileName)
				if e == nil && strings.HasSuffix(strings.ToLower(p.AIFileName), ".gguf") {
					_, e = f.Seek(0, 0)
					var magic [4]byte
					if e == nil {
						_, e = io.ReadFull(f, magic[:])
						if string(magic[:]) != "GGUF" {
							e = fs.ErrInvalid
						}
					}
				}
			}
		}
		if e == nil {
			e = l.verifyPublisher(p, stage)
		}
		if e == nil && p.resumable() {
			original, err := f.Stat()
			current, statErr := l.root.Lstat(stage)
			if err != nil || statErr != nil || !os.SameFile(original, current) || !transfer.SingleLink(f) {
				e = fs.ErrPermission
			}
		}
		e = errors.Join(e, f.Sync(), f.Close())
		if errors.Is(e, transfer.BadDigest) && p.resumable() && l.writer() == nil {
			_ = l.root.Remove(stage)
		}
		if e != nil {
			return e
		}
		if e = l.writer(); e != nil {
			return e
		}
		if e = l.safe(p.Path(), true); e != nil {
			return e
		}
		if _, err := l.root.Lstat(p.Path()); err == nil {
			backup := fmt.Sprintf("Updates/damaged/%s-%d", p.ID, time.Now().UnixNano())
			if e = l.safe(backup, true); e != nil {
				return e
			}
			if e = l.root.Rename(p.Path(), backup); e != nil {
				return e
			}
		}
		if e = l.root.Rename(stage, p.Path()); e != nil {
			return e
		}
	}
	return l.recordPackage(p)
}

func (l *Library) recordPackage(p Package) error {
	data, e := json.Marshal(p)
	if e != nil {
		return e
	}
	if e := l.save(p.receipt(), data); e != nil {
		return e
	}
	l.indexMap(p)
	return nil
}

func (l *Library) installLocal(ctx context.Context, c catalog.Catalog, ids []string) error {
	items, e := c.Resolve(ids)
	if e != nil {
		return e
	}
	for _, x := range items {
		if x.Kind == "unavailable" || x.Text == "" {
			return fs.ErrInvalid
		}
	}
	for _, x := range items {
		if e = l.installPackage(ctx, localPackage(x)); e != nil {
			return e
		}
	}
	return nil
}

func (w *Kiwix) Packages(ctx context.Context, action, id string) ([]PackageState, *os.File, error) {
	l := w.l
	if !l.packageMu.TryLock() {
		return nil, nil, fs.ErrExist
	}
	defer l.packageMu.Unlock()
	rows, e := l.packageStates()
	if action == "" {
		return rows, nil, e
	}
	for _, r := range rows {
		key := r.ID
		if r.Archived {
			key += ":" + r.identity()
		}
		if key != id && r.documentID() != id {
			continue
		}
		switch action {
		case "prefer":
			if r.Kind != "software" || !r.Ready || r.Archived {
				return nil, nil, fs.ErrInvalid
			}
			f, err := l.verified(r.Package)
			if err != nil {
				return nil, nil, err
			}
			f.Close()
			return nil, nil, l.save(r.preferenceFile(), []byte(r.documentID()))
		case "copy":
			if r.Kind != "software" || !r.Ready || r.Archived || id != r.documentID() {
				return nil, nil, fs.ErrInvalid
			}
			f, err := l.verified(r.Package)
			if err != nil {
				return nil, nil, err
			}
			return []PackageState{r}, f, nil
		case "open":
			if r.resumable() {
				return nil, nil, fs.ErrPermission
			}
			f, err := l.verified(r.Package)
			return []PackageState{r}, f, err
		case "install":
			if r.Archived {
				return nil, nil, fs.ErrInvalid
			}
			if strings.HasPrefix(id, "local-") {
				c, err := l.Catalog()
				if err != nil {
					return nil, nil, err
				}
				e = l.installLocal(ctx, c, []string{id})
			} else {
				e = l.installPackage(ctx, r.Package)
			}
		case "remove":
			// Setup components can be shared by active providers and many models.
			// Removal needs a dedicated dependency-aware flow, never generic single-file removal.
			if r.aiSetupPackage() {
				return nil, nil, errors.New("Deze gedeelde AI-component kan niet afzonderlijk worden verwijderd terwijl andere modellen hem gebruiken")
			}
			if l.aiFileReferenced(r.Package) {
				return nil, nil, errors.New("Dit bestand wordt door een AI-pakket gedeeld. Verwijder eerst dat pakket.")
			}
			if r.Purpose == "ai-set" {
				return nil, nil, errors.New("Verwijder dit pakket via AI → Zelfstandig gebruiken.")
			}
			if e = l.writer(); e != nil {
				return nil, nil, e
			}
			if !r.Ready {
				return nil, nil, fs.ErrInvalid
			}
			if e = l.safe(r.receipt(), false); e == nil {
				e = l.root.Remove(r.receipt())
			}
			if e == nil || errors.Is(e, fs.ErrNotExist) {
				e = l.root.Remove(r.Path())
				if e == nil && r.Kind == "pdf" && l.safe(r.pdfIndex(), false) == nil {
					_ = l.root.Remove(r.pdfIndex())
				}
				if e == nil && r.Kind == "map" {
					l.streetJobs.Lock()
					delete(l.streetJobs.states, r.identity())
					l.streetJobs.Unlock()
					if l.safe(r.streetPath(), false) == nil {
						_ = l.root.Remove(r.streetPath())
					}
				}
			}
		default:
			return nil, nil, fs.ErrInvalid
		}
		if e != nil {
			return nil, nil, e
		}
		w.mu.Lock()
		e = w.guide()
		w.mu.Unlock()
		if e != nil {
			return nil, nil, e
		}
		rows, e = l.packageStates()
		return rows, nil, e
	}
	return nil, nil, fs.ErrNotExist
}
