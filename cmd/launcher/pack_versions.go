package main

import (
	"carryondrive/internal/library"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type generation struct {
	dir  string
	def  firmwarePack
	info packState
}

func gen(p *packs, i int, dir string) generation { return generation{dir, p.defs[i], p.states[i]} }
func (p *packs) target(i int, base string) generation {
	if p.latest[i].dir != "" {
		return p.latest[i]
	}
	return gen(p, i, base)
}
func (p *packs) selected(i int, base string) generation {
	if p.live[i].dir != "" {
		return p.live[i]
	}
	return p.target(i, base)
}
func radioChoice(i int) string { return fmt.Sprintf("Config/radio-%d.txt", i) }
func (g generation) exists(i int) bool {
	r, e := os.OpenRoot(g.dir)
	if e != nil {
		return false
	}
	defer r.Close()
	return string(embeddedRevision(r, i)) == g.def.Revision
}
func (p *packs) setLive(i int, g generation) {
	p.live[i] = g
	s := &p.states[i]
	s.Firmware = g.info.Firmware
	s.ClientVersion = g.info.ClientVersion
	s.AndroidVersion = g.info.AndroidVersion
	s.APKURL = g.info.APKURL
	s.APKSize = g.info.APKSize
	s.Store = g.info.Store
	s.Total = g.info.Total
	s.Revision = g.def.Revision
}
func radioVersions(l *library.Library) *packs {
	p := packsFrom(l.RadioIndex())
	p.dir = l.Status().Path
	p.saveOffers = l.SaveRadioReleaseOffers
	base, prior := newPacks(), packsFrom(l.PreviousRadioIndex())
	for i := range p.defs {
		for _, x := range []*packs{base, prior, p} {
			p.rememberRadio(i, x.defs[i], false)
		}
	}
	for i := range p.defs {
		makeGen := func(x *packs) generation {
			dir := p.dir
			if x.defs[i].Revision != base.defs[i].Revision {
				dir = filepath.Join(dir, "LoRa", "versions", fmt.Sprint(i), x.defs[i].Revision)
			}
			return gen(x, i, dir)
		}
		next, old := makeGen(p), makeGen(prior)
		if next.def.Revision == old.def.Revision || !old.exists(i) {
			old = makeGen(base)
		}
		p.latest[i] = next
		p.setLive(i, next)
		if old.def.Revision == next.def.Revision || !old.exists(i) {
			continue
		}
		choice, _ := os.ReadFile(filepath.Join(p.dir, radioChoice(i)))
		if !next.exists(i) || string(choice) == old.def.Revision {
			p.setLive(i, old)
			if next.exists(i) {
				p.other[i] = next
			}
		} else {
			p.other[i] = old
		}
	}
	p.loadRadioOffers()
	return p
}
func (p *packs) saveChoice(i int, g generation) error {
	root, e := os.OpenRoot(p.dir)
	if e != nil {
		return e
	}
	defer root.Close()
	name := radioChoice(i)
	if e = root.WriteFile(name+".tmp", []byte(g.def.Revision), 0600); e != nil {
		return e
	}
	return root.Rename(name+".tmp", name)
}
func (p *packs) switchGeneration(i int, g generation, ping func()) error {
	if g.dir == "" {
		return fs.ErrInvalid
	}
	r, e := os.OpenRoot(g.dir)
	if e != nil {
		return e
	}
	defer r.Close()
	for _, a := range append([]asset{g.def.Client, g.def.Android}, g.def.Files...) {
		ping()
		if _, e = readAsset(r, a); e != nil {
			return e
		}
	}
	if _, e = loadWeb(r, i, g.def); e != nil {
		return e
	}
	return p.prepareGeneration(i, g, false, ping)
}
