package engine

import "encoding/json"

// A curve, a grid and a simulation trail all emit lines and subpaths.
// Keep the normalized coordinates together until a caller asks for
// document objects. The input may still belong to a solver or a prior
// frame. Neither the points nor a subpath is edited in place.
type generatedPoints []vertex

func localPoints(box Object, pts []vertex) generatedPoints {
	x, y, w, h := num(box["x"], 0), num(box["y"], 0), num(box["w"], 1), num(box["h"], 1)
	out := make(generatedPoints, len(pts))
	for i, p := range pts {
		p.x, p.y = (p.x-x)/w, (p.y-y)/h
		out[i] = p
	}
	return out
}

func (pts generatedPoints) JSONList() []any {
	out := make([]any, len(pts))
	for i, p := range pts {
		v := Object{"x": p.x, "y": p.y}
		if p.move {
			v["move"] = true
		}
		if p.close {
			v["close"] = true
		}
		out[i] = v
	}
	return out
}

func (pts generatedPoints) MarshalJSON() ([]byte, error) {
	// Match the field order of the document maps without expanding a
	// map and boxed numbers for every sample sent to a web player.
	type point struct {
		Close bool    `json:"close,omitempty"`
		Move  bool    `json:"move,omitempty"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	}
	wire := make([]point, len(pts))
	for i, v := range pts {
		wire[i] = point{v.close, v.move, v.x, v.y}
	}
	return json.Marshal(wire)
}

// Generated paths expose just two ports even when they cross a break.
// Allocate the commands in two contiguous arrays. Limit every command's
// capacity to its own coordinates so appending cannot affect its neighbor.
func (pts generatedPoints) outline(g *ShapeGeometry, w, h float64, closed bool) {
	last := len(pts) - 1
	closes := 0
	for i, p := range pts {
		if p.close || closed && (i == last || pts[i+1].move) {
			closes++
		}
	}
	g.Ports = g.Ports[:2]
	g.Ports[0] = [2]float32{float32(pts[0].x), float32(pts[0].y)}
	g.Ports[1] = [2]float32{float32(pts[last].x), float32(pts[last].y)}
	g.Ops = make([][]float32, 0, len(pts)+closes)
	data := make([]float32, 3*len(pts)+closes)
	for i, p := range pts {
		if i > 0 && !p.move && !pts[i-1].close {
			data[0] = 1
		}
		data[1], data[2] = float32(p.x*w), float32(p.y*h)
		g.Ops = append(g.Ops, data[:3:3])
		data = data[3:]
		if p.close || i == last || pts[i+1].move {
			if p.close || closed {
				data[0] = 4
				g.Ops = append(g.Ops, data[:1:1])
				data = data[1:]
			} else {
				g.Open = true
			}
		}
	}
}
