package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

type cadVec [3]float64
type cadCorner struct {
	Body                      string
	Origin, U, V              cadVec
	Span, Width, Height, Wall float64
	Axis                      int
	Sign                      float64
}

func cadInside(data string) (c cadCorner, ok bool) {
	var d struct {
		Bodies []struct {
			Name   string
			BBox   struct{ Min, Max cadVec }
			Planes []struct {
				Area     float64
				Centroid cadVec
				Normal   cadVec `json:"plane_normal"`
			}
		}
	}
	if json.Unmarshal([]byte(data), &d) != nil || len(d.Bodies) != 1 {
		return
	}
	b := d.Bodies[0]
	score := 0.
	for _, p := range b.Planes {
		for _, q := range b.Planes {
			for i := 0; i < 3; i++ {
				j, k := (i+1)%3, (i+2)%3
				u, v := p.Normal[i], q.Normal[j]
				if math.Abs(u) != 1 || math.Abs(v) != 1 || u*(q.Centroid[i]-p.Centroid[i]) <= 0 || v*(p.Centroid[j]-q.Centroid[j]) <= 0 {
					continue
				}
				lo, hi := b.BBox.Min, b.BBox.Max
				extent := func(a int, x, n float64) float64 {
					if n > 0 {
						return hi[a] - x
					}
					return x - lo[a]
				}
				x, y := p.Centroid[i], q.Centroid[j]
				w, h := extent(i, x, u), extent(j, y, v)
				wall := math.Min(extent(i, x, -u), extent(j, y, -v))
				if wall <= 0 || w <= 0 || h <= 0 || p.Area*q.Area <= score {
					continue
				}
				score = p.Area * q.Area
				c = cadCorner{Body: b.Name, U: p.Normal, V: q.Normal, Span: hi[k] - lo[k], Width: w, Height: h, Wall: wall, Axis: k, Sign: u * v}
				c.Origin[i], c.Origin[j], c.Origin[k] = x, y, (lo[k]+hi[k])/2
				ok = true
			}
		}
	}
	return
}
func (c cadCorner) compile(raw string) (string, error) {
	var p struct {
		Sides             int
		ReachX, ReachY    float64
		Extra             [][2]float64
		Points            [][2]float64
		Thickness, Offset float64
	}
	raw = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "```json"), "```"))
	if json.Unmarshal([]byte(raw), &p) != nil {
		return "", errors.New("invalid JSON")
	}
	if p.Sides != 0 {
		if p.Sides != len(p.Extra)+3 {
			return "", errors.New("wrong number of extra vertices")
		}
		p.Points = append([][2]float64{{0, 0}, {p.ReachX, 0}}, p.Extra...)
		p.Points = append(p.Points, [2]float64{0, p.ReachY})
	}
	if len(p.Points) < 3 || len(p.Points) > 32 || p.Thickness <= 0 || math.Abs(p.Offset)*2+p.Thickness > c.Span {
		return "", errors.New("invalid profile dimensions")
	}
	if p.Points[0] == p.Points[len(p.Points)-1] {
		p.Points = p.Points[:len(p.Points)-1]
	}
	var a, b bool
	for i, x := range p.Points {
		if x[0] < 0 || x[0] > c.Width || x[1] < 0 || x[1] > c.Height {
			return "", errors.New("profile outside face limits")
		}
		y := p.Points[(i+1)%len(p.Points)]
		a = a || x[0] == 0 && y[0] == 0 && x != y
		b = b || x[1] == 0 && y[1] == 0 && x != y
	}
	if !a || !b {
		return "", errors.New("must share an edge with each axis")
	}
	c.Origin[c.Axis] += p.Offset - c.Sign*p.Thickness/2
	cmd := func(id string, params cadData) cadData { return cadData{"command": id, "params": params} }
	data, e := json.Marshal(cadData{"commands": []cadData{
		cmd("sketch.create", cadData{"plane": cadData{"origin": c.Origin, "x_dir": c.U, "y_dir": c.V}}),
		cmd("sketch.line", cadData{"points": p.Points, "closed": true}),
		cmd("sketch.finish", cadData{}),
		cmd("solid.extrude", cadData{"distance": p.Thickness, "operation": "join", "targets": []string{c.Body}}),
	}})
	return string(data), e
}
func (c cadCorner) prompt() string {
	return fmt.Sprintf("Local cross section perpendicular to the shared edge. Origin is the inner corner. The two surfaces are the positive X and Y axes. Available X length %g mm and Y length %g mm. Existing wall thickness %g mm. Offset 0 centers the extrusion along the shared edge.", c.Width, c.Height, c.Wall)
}
