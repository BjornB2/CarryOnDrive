package library

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"
)

//go:embed definitions.pub
var definitionsKey []byte

const definitionLimit = 24 << 20
const incoming = "Updates/definitions.cod"
const current = "Config/catalog/definitions.cod"
const previous = "Config/catalog/definitions.previous"

type MapPlan struct {
	Head   []byte
	Ranges []span
}
type Definitions struct {
	Water    json.RawMessage
	Revision int64
	Packages []Package
	Maps     map[string]MapPlan
	Radio    json.RawMessage
}

var badDefinitions = errors.New("Pakketdefinities afgewezen. De vorige catalogus blijft beschikbaar.")

func parseDefinitions(data, keyBytes []byte) (*Definitions, error) {
	k, e := x509.ParsePKIXPublicKey(keyBytes)
	pub, ok := k.(ed25519.PublicKey)
	if e != nil || !ok || len(data) <= 64 || len(data) > definitionLimit || !ed25519.Verify(pub, data[64:], data[:64]) {
		return nil, badDefinitions
	}
	var d Definitions
	if json.Unmarshal(data[64:], &d) != nil || len(d.Water) > 0 && string(d.Water) != "null" && string(d.Water) != "[]" || d.Revision < 1 || len(d.Packages) > 5000 {
		return nil, badDefinitions
	}
	if string(d.Radio) == "null" {
		d.Radio = nil
	}
	if len(d.Radio) > 0 && !ValidRadio(d.Radio) {
		return nil, badDefinitions
	}
	base, e := initialPackages()
	if e != nil {
		return nil, e
	}
	builtin := map[string]Package{}
	seen := map[string]bool{}
	for _, p := range base {
		builtin[p.documentID()] = p
		seen[p.documentID()] = true
		seen[p.Path()] = true
	}
	extra := []Package{}
	for _, p := range d.Packages {
		if b, ok := builtin[p.documentID()]; ok && b == p {
			continue
		}
		extra = append(extra, p)
		if strings.ContainsAny(p.Version, "/\\") {
			return nil, badDefinitions
		}
		u, e := url.Parse(p.URL)
		hash, herr := hex.DecodeString(p.Digest)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || herr != nil || len(hash) != 32 || p.Size < 1 || p.Size > 1<<44 || !softwareID.MatchString(p.ID) || !fs.ValidPath(p.Path()) || seen[p.Path()] || seen[p.documentID()] {
			return nil, badDefinitions
		}
		seen[p.Path()] = true
		seen[p.documentID()] = true
		var match bool
		for _, b := range base {
			if b.Kind != p.Kind || key(b) != key(p) || b.Purpose != p.Purpose || b.Category != p.Category || !versionAfter(p.Version, b.Version) {
				continue
			}
			origin, _ := url.Parse(b.URL)
			if origin.Host != u.Host {
				continue
			}
			if u.Host == "github.com" {
				a, c := githubSource.FindString(b.URL), githubSource.FindString(p.URL)
				if a == "" || a != c {
					continue
				}
			}
			match = true
			break
		}
		if !match {
			return nil, badDefinitions
		}
		switch p.Kind {
		case "software":
			if !validSoftware(p) {
				return nil, badDefinitions
			}
		case "map":
			m := d.Maps[p.Digest]
			total := int64(len(m.Head))
			if !bytes.HasPrefix(m.Head, []byte("PMTiles")) || !softwareFile.MatchString(p.Version) || len(m.Ranges) == 0 {
				return nil, badDefinitions
			}
			for _, r := range m.Ranges {
				if r[0] < 0 || r[0] > 1<<50 || r[1] <= 0 || r[1] > p.Size-total {
					return nil, badDefinitions
				}
				total += r[1]
			}
			if total != p.Size {
				return nil, badDefinitions
			}
		case "water":
			if _, err := time.Parse("2006-01-02", p.Version); err != nil || p.Size > 8<<20 || !strings.HasPrefix(p.ID, "water-") {
				return nil, badDefinitions
			}
		case "pdf":
		default:
			return nil, badDefinitions
		}
	}
	d.Packages = extra
	return &d, nil
}

func (l *Library) definitionFile(name string) ([]byte, error) {
	if e := l.safe(name, false); e != nil {
		return nil, e
	}
	f, e := l.root.Open(name)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > definitionLimit {
		return nil, badDefinitions
	}
	return io.ReadAll(io.LimitReader(f, definitionLimit+1))
}
func (l *Library) loadDefinitions() {
	for _, name := range []string{current, previous} {
		if raw, e := l.definitionFile(name); e == nil {
			if d, e := parseDefinitions(raw, definitionsKey); e == nil {
				l.definitions.Store(d)
				return
			}
		}
	}
}
func (l *Library) DefinitionsRevision() int64 {
	if d := l.definitions.Load(); d != nil {
		return d.Revision
	}
	return 0
}
func (l *Library) RadioIndex() []byte {
	if d := l.definitions.Load(); d != nil {
		return d.Radio
	}
	return nil
}
func (l *Library) refreshDefinitions(ctx context.Context) error {
	raw, e := l.definitionFile(incoming)
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if len(raw) > 0 {
		if e = l.acceptDefinitions(raw); e != nil {
			return e
		}
	}
	address := os.Getenv("COD_DEFINITIONS_URL")
	if address == "" {
		return nil
	}
	u, e := url.Parse(address)
	if e != nil || u.User != nil || u.Host == "" || !(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "127.0.0.1") {
		return badDefinitions
	}
	c := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return badDefinitions
	}
	res, e := c.Do(req)
	if e != nil {
		return badDefinitions
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return badDefinitions
	}
	raw, e = io.ReadAll(io.LimitReader(res.Body, definitionLimit+1))
	if e != nil {
		return badDefinitions
	}
	return l.acceptDefinitions(raw)
}
func (l *Library) acceptDefinitions(raw []byte) error {
	d, e := parseDefinitions(raw, definitionsKey)
	if e != nil {
		return e
	}
	old := l.definitions.Load()
	if old != nil {
		if d.Revision < old.Revision {
			return badDefinitions
		}
		if d.Revision == old.Revision {
			if !reflect.DeepEqual(d, old) {
				return badDefinitions
			}
			return nil
		}
		ids := map[string]Package{}
		for _, p := range d.Packages {
			ids[p.documentID()] = p
		}
		for _, p := range old.Packages {
			if ids[p.documentID()] != p || !reflect.DeepEqual(old.Maps[p.Digest], d.Maps[p.Digest]) {
				return badDefinitions
			}
		}
		if len(old.Radio) > 0 && len(d.Radio) == 0 {
			return badDefinitions
		}
		if prior, e := l.definitionFile(current); e == nil {
			if _, e = parseDefinitions(prior, definitionsKey); e == nil {
				if e = l.save(previous, prior); e != nil {
					return e
				}
			}
		}
	}
	if e = l.save(current, raw); e != nil {
		return e
	}
	l.definitions.Store(d)
	return nil
}

func ValidRadio(data []byte) bool {
	type file struct {
		URL, Tag, Digest, Name string
		Size                   int64
	}
	var packs []struct {
		Repo, Revision  string
		Client, Android file
		Web, Files      []file
		Bytes           int64
		Versions        map[string][]string
	}
	if json.Unmarshal(data, &packs) != nil || len(packs) != 2 {
		return false
	}
	for i, p := range packs {
		if p.Repo != []string{"meshtastic/firmware", "meshcore-dev/MeshCore"}[i] || len(p.Revision) != 12 || len(p.Web) == 0 || len(p.Files) == 0 {
			return false
		}
		if _, e := hex.DecodeString(p.Revision); e != nil {
			return false
		}
		var total int64
		for _, f := range append(append([]file{p.Client, p.Android}, p.Web...), p.Files...) {
			u, e := url.Parse(f.URL)
			hash, herr := hex.DecodeString(strings.TrimPrefix(f.Digest, "sha256:"))
			if e != nil || u.Scheme != "https" || u.User != nil || herr != nil || len(hash) != 32 || f.Size <= 0 || f.Size > 1<<31 || strings.ContainsAny(f.Tag, "/\\") || f.Tag == ".." || f.Tag == "." {
				return false
			}
			switch u.Host {
			case "flasher.meshtastic.org", "cdn.jsdelivr.net", "github.com", "raw.githubusercontent.com", "files.liamcottle.net", "codeload.github.com":
			default:
				return false
			}
			total += f.Size
		}
		for _, f := range p.Files {
			if !strings.HasPrefix(f.URL, "https://github.com/"+p.Repo+"/releases/download/"+f.Tag+"/") {
				return false
			}
		}
		for _, f := range p.Web {
			if !fs.ValidPath(f.Name) {
				return false
			}
		}
		if total != p.Bytes {
			return false
		}
	}
	return true
}

// Retain the verified descriptor for the preceding radio generation.
func (l *Library) PreviousRadioIndex() []byte {
	raw, e := l.definitionFile(previous)
	if e != nil {
		return nil
	}
	d, e := parseDefinitions(raw, definitionsKey)
	if e != nil {
		return nil
	}
	return d.Radio
}
