package library

import (
	"bytes"
	"carryondrive/internal/transfer"
	"compress/gzip"
	"context"
	"encoding/binary"
	"fmt"
	"github.com/paulmach/orb"
	"github.com/paulmach/orb/encoding/mvt"
	"io"
	"io/fs"
	"math"
	"os"
	"strings"
	"sync"
)

// PMTiles v3 uses delta-encoded IDs and Hilbert ordering. Walk the two
// required zoom levels without unpacking the archive onto the drive.
type dirEntry struct{ id, run, length, offset int64 }

func readBlock(f *os.File, off, n int64) ([]byte, error) {
	if off < 0 || n <= 0 || n > 16<<20 {
		return nil, fs.ErrInvalid
	}
	r, e := gzip.NewReader(io.NewSectionReader(f, off, n))
	if e != nil {
		return nil, e
	}
	defer r.Close()
	data, e := io.ReadAll(io.LimitReader(r, 32<<20))
	if len(data) >= 32<<20 {
		return nil, fs.ErrInvalid
	}
	return data, e
}
func directory(data []byte) ([]dirEntry, error) {
	buf := bytes.NewReader(data)
	var err error
	next := func() int64 {
		if err != nil {
			return 0
		}
		var v uint64
		v, err = binary.ReadUvarint(buf)
		return int64(v)
	}
	n := next()
	if n < 1 || n > int64(len(data)/4) {
		return nil, fs.ErrInvalid
	}
	rows := make([]dirEntry, n)
	var id int64
	for i := range rows {
		id += next()
		rows[i].id = id
	}
	for i := range rows {
		rows[i].run = next()
	}
	for i := range rows {
		rows[i].length = next()
	}
	for i := range rows {
		v := next()
		if v == 0 && i > 0 {
			rows[i].offset = rows[i-1].offset + rows[i-1].length
		} else {
			rows[i].offset = v - 1
		}
	}
	return rows, err
}
func tileXY(id int64, z int) (int64, int64) {
	t := id - ((1<<(2*z))-1)/3
	var x, y int64
	for s := int64(1); s < 1<<z; s *= 2 {
		rx, ry := (t>>1)&1, (t^(t>>1))&1
		if ry == 0 {
			if rx == 1 {
				x = s - 1 - x
				y = s - 1 - y
			}
			x, y = y, x
		}
		x += s * rx
		y += s * ry
		t >>= 2
	}
	return x, y
}

type locality struct {
	x, y float64
	name string
}
type localities map[int][]locality

func cell(x, y float64) int { return int(math.Floor(x*10))*10000 + int(math.Floor(y*10)) }
func (towns localities) nearest(x, y float64) string {
	k, best, name := cell(x, y), 0.005, ""
	for i := -1; i <= 1; i++ {
		for j := -1; j <= 1; j++ {
			for _, p := range towns[k+10000*i+j] {
				d := (p.x - x) * math.Cos(y*math.Pi/180)
				if v := d*d + (p.y-y)*(p.y-y); v < best {
					best, name = v, p.name
				}
			}
		}
	}
	return name
}

// MVT layers are length-delimited. Skip unrelated layers before decoding
// geometry (particularly buildings) in the detailed tiles.
func layerData(data []byte, name string) []byte {
	for len(data) > 0 && data[0] == 26 {
		n, k := binary.Uvarint(data[1:])
		if k <= 0 || n > uint64(len(data)-1-k) {
			break
		}
		end := 1 + k + int(n)
		if bytes.Contains(data[1+k:end], []byte(name)) {
			return data[:end]
		}
		data = data[end:]
	}
	return nil
}
func streetData(f *os.File, stop func() bool) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			out = nil
			err = fs.ErrInvalid
		}
	}()
	head := make([]byte, 127)
	if _, e := f.ReadAt(head, 0); e != nil {
		return nil, e
	}
	if string(head[:7]) != "PMTiles" || head[7] != 3 || head[97] != 2 || head[98] != 2 {
		return nil, fs.ErrInvalid
	}
	field := func(i int) int64 { return int64(binary.LittleEndian.Uint64(head[i:])) }
	towns := localities{}
	var buf bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	count := 0
	var walk func(int64, int64, int, int, string) error
	walk = func(off, n int64, depth, z int, layer string) error {
		if depth > 3 {
			return fs.ErrInvalid
		}
		data, e := readBlock(f, off, n)
		if e != nil {
			return e
		}
		rows, e := directory(data)
		if e != nil {
			return e
		}
		start := int64((1<<(2*z))-1) / 3
		for i, r := range rows {
			if r.id >= 4*start+1 {
				break
			}
			if r.run == 0 {
				if i+1 < len(rows) && rows[i+1].id <= start {
					continue
				}
				if e = walk(field(40)+r.offset, r.length, depth+1, z, layer); e != nil {
					return e
				}
				continue
			}
			if r.id < start {
				continue
			}
			if stop() {
				return fs.ErrClosed
			}
			raw, e := readBlock(f, field(56)+r.offset, r.length)
			if e != nil {
				return e
			}
			block := layerData(raw, layer)
			if block == nil {
				continue
			}
			ls, e := mvt.Unmarshal(block)
			if e != nil {
				return e
			}
			tx, ty := tileXY(r.id, z)
			seen := map[string]bool{}
			for _, l := range ls {
				if l.Name != layer {
					continue
				}
				for _, feature := range l.Features {
					name, _ := feature.Properties["name"].(string)
					if name == "" || seen[name] || strings.ContainsAny(name, "\t\n\r") {
						continue
					}
					var pt orb.Point
					switch g := feature.Geometry.(type) {
					case orb.Point:
						if layer == "places" && feature.Properties["kind"] != "locality" {
							continue
						}
						pt = g
					case orb.LineString:
						pt = g[len(g)/2]
					case orb.MultiLineString:
						pt = g[0][len(g[0])/2]
					default:
						continue
					}
					seen[name] = true
					scale := math.Exp2(float64(z))
					x := (float64(tx)+pt[0]/float64(l.Extent))*360/scale - 180
					y := math.Atan(math.Sinh(math.Pi*(1-2*(float64(ty)+pt[1]/float64(l.Extent))/scale))) * 180 / math.Pi
					if layer == "places" {
						k := cell(x, y)
						towns[k] = append(towns[k], locality{x, y, name})
						continue
					}
					kind := "street"
					if layer == "pois" {
						kind, _ = feature.Properties["kind"].(string)
						if strings.ContainsAny(kind, "\r\n\t") {
							continue
						}
						switch kind {
						case "pharmacy", "hospital", "clinic", "doctors", "drinking_water", "fire_station", "police", "supermarket", "fuel", "station", "library", "marina", "camp_site", "shelter", "bakery", "school", "dentist", "veterinary", "townhall", "bus_station", "ferry_terminal":
						default:
							continue
						}
					}
					if _, e = fmt.Fprintf(writer, "%s\t%s\t%.5f\t%.5f\t%s\n", name, towns.nearest(x, y), x, y, kind); e != nil {
						return e
					}
					count++
				}
			}
		}
		return nil
	}
	for _, layer := range []string{"places", "roads", "pois"} {
		z := min(int(head[101]), 14)
		if layer == "places" {
			z = min(z, 12)
		}
		if e := walk(field(8), field(16), 0, z, layer); e != nil {
			return nil, e
		}
	}
	if count == 0 {
		return nil, fs.ErrInvalid
	}
	err = writer.Close()
	return buf.Bytes(), err
}

type indexJobs struct {
	sync.Mutex
	wg     sync.WaitGroup
	closed bool
	states map[string]string
	tiles  map[string]int
	serial sync.Mutex
}

func (p Package) streetPath() string { return "Maps/Index/" + p.identity() + "-v2.tsv.gz" }
func (l *Library) indexMap(p Package) string {
	if p.Kind != "map" || p.Purpose == "world" {
		return ""
	}
	jobs := &l.streetJobs
	jobs.Lock()
	defer jobs.Unlock()
	if jobs.closed {
		return "error"
	}
	if state := jobs.states[p.identity()]; state != "" {
		return state
	}
	if l.safe(p.streetPath(), false) == nil {
		if info, e := l.root.Lstat(p.streetPath()); e == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return "ready"
		}
	}
	if l.writer() != nil {
		return "error"
	}
	if jobs.states == nil {
		jobs.states = map[string]string{}
		jobs.tiles = map[string]int{}
	}
	jobs.states[p.identity()] = "loading"
	jobs.tiles[p.identity()] = 0
	jobs.wg.Add(1)
	go func() {
		defer jobs.wg.Done()
		jobs.serial.Lock()
		defer jobs.serial.Unlock()
		state := "error"
		defer func() {
			jobs.Lock()
			if state == "ready" {
				delete(jobs.states, p.identity())
			} else if jobs.states[p.identity()] == "loading" {
				jobs.states[p.identity()] = state
			}
			jobs.Unlock()
		}()
		stopped := func() bool {
			jobs.Lock()
			defer jobs.Unlock()
			return jobs.closed || jobs.states[p.identity()] != "loading"
		}
		if stopped() || l.safe(p.Path(), false) != nil {
			return
		}
		f, e := l.root.Open(p.Path())
		if e != nil {
			return
		}
		defer f.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		digest, digestErr := l.contentDigest(p)
		if digestErr != nil {
			return
		}
		if transfer.CheckContext(ctx, f, p.Size, digest, func(int64) {
			if stopped() {
				cancel()
			}
		}) != nil {
			return
		}
		data, e := streetData(f, func() bool {
			jobs.Lock()
			defer jobs.Unlock()
			jobs.tiles[p.identity()]++
			return jobs.closed || jobs.states[p.identity()] != "loading"
		})
		if e != nil || stopped() {
			return
		}
		l.packageMu.Lock()
		defer l.packageMu.Unlock()
		if !stopped() && l.statusCheck(p) == nil && l.Status().Free > int64(len(data)) && l.save(p.streetPath(), data) == nil {
			state = "ready"
		}
	}()
	return "loading"
}
func (l *Library) StreetIndex(id string) (*os.File, string) {
	for _, p := range l.availableMaps() {
		if p.documentID() != id || l.statusCheck(p) != nil {
			continue
		}
		if s := l.indexMap(p); s != "ready" {
			return nil, s
		}
		if l.safe(p.streetPath(), false) == nil {
			if f, e := l.root.Open(p.streetPath()); e == nil {
				return f, "ready"
			}
		}
	}
	return nil, "error"
}
