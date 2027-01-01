package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var numbers = regexp.MustCompile("[0-9]+")

func versionAfter(a, b string) bool {
	x, y := numbers.FindAllString(a, -1), numbers.FindAllString(b, -1)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	for i := 0; i < max(len(x), len(y)); i++ {
		var left, right int
		if i < len(x) {
			left, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			right, _ = strconv.Atoi(y[i])
		}
		if left != right {
			return left > right
		}
	}
	return false
}
func module(b wiki.Book) string {
	if b.Purpose == "radio" {
		return "radio"
	}
	if b.Category == "maps" || b.Format == "PMTILES" {
		return "maps"
	}
	if b.Category == "software" {
		return "software"
	}
	return "documents"
}
func key(p Package) string {
	id := p.ID
	if p.Kind == "water" {
		return strings.Join([]string{p.Kind, id, p.Country, p.Purpose}, "|")
	}
	if p.Kind == "software" && p.Series != "" {
		id = p.Series
	}
	return strings.Join([]string{p.Kind, id, p.Platform, p.Publisher}, "|")
}

// Receipts describe previous installations only. Download targets always come from the trusted catalog.
func (l *Library) packageUpdates(rows []PackageState, free int64) []Update {
	var installed, offers []Package
	known := map[string]bool{}
	for _, r := range rows {
		if (r.Purpose == "radio" && !strings.HasPrefix(r.Series, "wadamesh-")) || r.Kind == "map" && r.Country == "REG" {
			continue
		}
		known[r.receipt()] = true
		if r.Ready {
			installed = append(installed, r.Package)
		}
		if !r.Archived {
			offers = append(offers, r.Package)
		}
	}
	const dir = "Config/receipts/packages"
	list, _ := fs.ReadDir(l.root.FS(), dir)
	for _, f := range list {
		name := dir + "/" + f.Name()
		if known[name] || !strings.HasSuffix(name, ".json") {
			continue
		}
		var p Package
		data, e := l.read(name)
		if e != nil || json.Unmarshal(data, &p) != nil || p.receipt() != name || len(p.Digest) != 64 || p.Size <= 0 || !fs.ValidPath(p.Path()) || path.Base(p.ID) != p.ID || l.safe(p.Path(), false) != nil {
			continue
		}
		if info, e := l.root.Lstat(p.Path()); e == nil && info.Mode().IsRegular() && info.Size() == p.Size {
			installed = append(installed, p)
		}
	}
	var result []Update
	locale := l.Preferences().Language
	for _, pair := range transfer.Newer(installed, offers, key, func(a, b Package) bool { return versionAfter(a.Version, b.Version) }) {
		old, next := pair[0], pair[1]
		if old.identity() == next.identity() || old.Path() == next.Path() {
			continue
		}
		oldBook, newBook := (PackageState{Package: old}).entry(locale), (PackageState{Package: next}).entry(locale)
		space := transfer.Plan(next.Size, l.received(next), free, workspace)
		if next.Purpose == "ai-set" {
			if l.aiPayloadSignature(old) == l.aiPayloadSignature(next) {
				newBook.Description = "Modelkaart/licentie/instructies bijgewerkt; modelgewichten en uitvoerbare bestanden ongewijzigd. / Model card/license/instructions updated; weights and executables unchanged."
			}
			plan, e := l.aiPlan([]string{next.documentID()})
			if e != nil {
				continue
			}
			newBook.Size = plan.Bytes
			space = transfer.Plan(plan.Download, 0, free, plan.Workspace+workspace)
		}
		result = append(result, Update{oldBook, newBook, space})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].New.Title < result[j].New.Title })
	return result
}

type Event struct {
	At, Title, Version, Module string
	Updated                    bool
}
type UpdateLog struct {
	ReleaseOfferSchema        int `json:",omitempty"`
	Releases                  []ReleaseNotice
	LastUpdate                string
	Attempt, Success, Failure string
	History                   []Event
	Used                      int64
	Day                       string
}

const logPath = "Config/update-history.json"

func (w *Kiwix) saveLog() {
	data, _ := json.Marshal(w.state.Log)
	if w.l.save(logPath, data) != nil {
		w.state.CheckError = "Updatehistorie kon niet worden opgeslagen."
	}
}
func (w *Kiwix) record(b wiki.Book, updated bool) {
	if updated {
		w.state.Log.LastUpdate = time.Now().UTC().Format(time.RFC3339)
	}
	h := w.state.Log.History
	w.state.Log.History = append([]Event{{time.Now().UTC().Format(time.RFC3339), b.Title, b.Date, module(b), updated}}, h[:min(len(h), 49)]...)
	w.saveLog()
}

// Propose retired editions only. The existing per-file confirmation remains mandatory.
func retired(books []wiki.Book, keep string) []wiki.Book {
	if keep == "" {
		return nil
	}
	count, err := strconv.Atoi(keep)
	if err != nil || count < 0 || count > 2 {
		return nil
	}
	groups := map[string][]wiki.Book{}
	for _, b := range books {
		if b.Broken {
			continue
		}
		k := series(b)
		if b.Format == "PDF" || b.Format == "PMTILES" || b.Format == "GZ" {
			k = editionChoice(b)
		} else if b.Format != "" {
			if b.SoftwareSeries == "" || b.Broken {
				continue
			}
			k = "app:" + b.SoftwareSeries + "|" + b.Platform
		}
		if k != "" {
			groups[k] = append(groups[k], b)
		}
	}
	var out []wiki.Book
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool {
			if g[i].Format != "" {
				return versionAfter(g[i].Date, g[j].Date)
			}
			return newer(g[i], g[j])
		})
		for i, b := range g {
			if i > count && !b.Preferred && b.Date != g[0].Date {
				out = append(out, b)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}
