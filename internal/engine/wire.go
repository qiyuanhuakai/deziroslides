package engine

import (
	"math"
	"strconv"
)

// Automatic contact and bow conventions adapted from perfect-arrows.
// The MIT notice is included in perfect-arrows.LICENSE.
func autoContact(b Box, pad, angle float64) (Point, Point) {
	// Ray from the centre of the unrotated bounding box to its padded
	// outline. Test the nearest side first, then intersect the corner arc.
	x, y := b[0]+b[2]*.5, b[1]+b[3]*.5
	w, h := b[2]*.5+pad, b[3]*.5+pad
	dy, dx := math.Sincos(angle)
	ax, ay := math.Abs(dx), math.Abs(dy)
	dist := min(w/ax, h/ay)
	mid := Point{x, y}
	if w*ay <= h*ax {
		mid[0] += math.Copysign(w, dx)
	} else {
		mid[1] += math.Copysign(h, dy)
	}
	u, v := w-pad+1, h-pad+1
	if dist*ax > u && dist*ay > v {
		dist = u*ax + v*ay + math.Sqrt(max(0, pad*pad-square(u*ay-v*ax)))
	}
	return Point{x + dx*dist, y + dy*dist}, mid
}
func rayAngle(a float64) float64 {
	// The legacy connector quantizes rays to three significant digits.
	a = math.Mod(a, math.Pi*2)
	scale := 100.
	if math.Abs(a) < 1 {
		if a == 0 {
			return 0
		}
		scale = math.Pow10(2 - int(math.Floor(math.Log10(math.Abs(a)))))
	}
	if math.IsInf(scale, 0) {
		return 0
	}
	return math.Round(a*scale) / scale
}
func automatic(a, b Box, curve float64) (Point, Point, Point, float64) {
	const pi = math.Pi
	x, y := a[0]+a[2]/2, a[1]+a[3]/2
	u, v := b[0]+b[2]/2, b[1]+b[3]/2
	dist := math.Hypot(x-u, y-v)
	if dist == 0 {
		start, end := Point{x, a[1] - 5}, Point{u, b[1] - 9}
		return start, start.lerp(end, .5), end, math.Atan2(end[1]-start[1], u-x)
	}
	angle := math.Atan2(v-y, u-x)
	if angle < 0 {
		angle += pi * 2
	}
	rot := 1.
	if (int(4*(1+angle/pi))%2 == 0) != (curve < 0) {
		rot = -1
	}
	card := math.Abs(math.Mod(angle, pi/2)-pi/4) / (pi / 4)
	if card < 1 && card > .85 {
		card = .99
	}
	collision := math.Abs(x-u) < (a[2]+b[2])*.5+14 && math.Abs(y-v) < (a[3]+b[3])*.5+14
	start, _ := autoContact(a, 5, angle)
	end, _ := autoContact(b, 9, angle+pi)
	if !collision && math.Mod(card, .5) == 0 {
		return start, start.lerp(end, .5), end, angle
	}
	fraction := math.Hypot(end[0]-start[0], end[1]-start[1]) / dist
	overlap, near := 0., unit(1-4*fraction)
	turn, angleOffset := near*card*pi/2, (1-card*card)*pi/8
	if collision {
		turn = card * pi / 2
		overlap = unit(fraction)
	}
	theta := max(pi/24, turn+angleOffset*(1-overlap))
	if overlap >= .5 {
		theta = pi
	}
	start, mid := autoContact(a, 5, rayAngle(angle+theta*rot))
	start = start.lerp(mid, max(.15, overlap))
	arc := math.Abs(curve) * (1 + (clamp(1-fraction, -2, 2)*card-overlap)*.5)
	if collision {
		arc = max(.5, arc)
	}
	if overlap >= .5 {
		end, _ = autoContact(b, 9, math.Atan2(mid[1]-y, mid[0]-x))
	} else {
		turnEnd := (1-fraction)*pi/12 + card*near*pi/16 + overlap*pi/8 + (turn+angleOffset)*.5
		end, mid = autoContact(b, 9, rayAngle(angle+pi-max(turnEnd, pi/24)*rot))
		end = end.lerp(mid, .25+overlap*.25)
	}
	mid = start.lerp(end, .5)
	k := min(.5, arc) * rot
	dx, dy := k*(start[1]-end[1]), k*(end[0]-start[0])
	if collision && (mid[0]-u)*dx+(mid[1]-v)*dy < 0 {
		dx, dy = -dx, -dy
	}
	ctrl := Point{mid[0] + dx, mid[1] + dy}
	return start, ctrl, end, math.Atan2(end[1]-ctrl[1], end[0]-ctrl[0])
}

// Wire is the projected quadratic or elbow connector and its arrowheads.
type Wire struct {
	Path       [7]float64 `json:"path"`
	Route      []Point    `json:"route,omitempty"`
	ArrowStart *float64   `json:"arrowStart,omitempty"`
	Arrow      bool       `json:"arrow"`
	Width      float64    `json:"width"`
	Alpha      float64    `json:"alpha"`
	Draw       float64    `json:"draw"`
	Box        Box        `json:"box"`
}

func (g *Geometry) contact(id string, anchor Object) *Projection {
	if id != "" {
		return g.Objects[id]
	}
	if anchor["x"] == nil || anchor["y"] == nil {
		return nil
	}
	p := g.Page(num(anchor["x"], 0), num(anchor["y"], 0))
	return &Projection{Box: Box{p[0], p[1]}, Alpha: 1, center: p, perspective: 1000}
}
func (p *Projection) pin(o Object, width, height float64) Point {
	u, v := num(o["u"], .5), num(o["v"], .5)
	port := int(num(o["port"], -1))
	if k, ok := o["port"].(string); ok {
		if i, e := strconv.Atoi(k); e == nil {
			port = i
		}
	}
	if p.Outline != nil && port >= 0 && port < len(p.Outline.Ports) {
		pos := p.Outline.Ports[port]
		u, v = float64(pos[0]), float64(pos[1])
	}
	pt := p.At(u, v)
	if p.Alpha == 0 {
		return boundaryPoint(pt, width, height, 8, 8)
	}
	return pt
}
func (g *Geometry) Wire(f Frame, o Object, width, height float64) *Wire {
	fx, anchor := f.FX[str(o["id"])], obj(o["x-anchor"])
	if o["visible"] == false || f.Layers[str(o["x-layerId"])] == false {
		return nil
	}
	from, to := obj(anchor["from"]), obj(anchor["to"])
	a, b := g.contact(str(o["from"]), from), g.contact(str(o["to"]), to)
	if a == nil || b == nil {
		return nil
	}
	keep := anchor["hidden"] == "boundary" && (a.Alpha != 0 || b.Alpha != 0)
	if !keep && (a.Alpha == 0 || b.Alpha == 0) {
		return nil
	}
	alpha := num(o["opacity"], 1) * num(fx["alpha"], 1)
	if alpha == 0 {
		return nil
	}
	curve := num(o["curve"], 0)
	start, ctrl, end, angle := automatic(a.Box, b.Box, curve)
	if from != nil || to != nil || keep {
		if from != nil || a.Alpha == 0 {
			start = a.pin(from, width, height)
		}
		if to != nil || b.Alpha == 0 {
			end = b.pin(to, width, height)
		}
		dx, dy := end[0]-start[0], end[1]-start[1]
		k := curve / max(.001, math.Hypot(dx, dy))
		ctrl = Point{(start[0]+end[0])*.5 - dy*k, (start[1]+end[1])*.5 + dx*k}
		angle = math.Atan2(end[1]-ctrl[1], end[0]-ctrl[0])
	} else if str(o["from"]) == str(o["to"]) {
		l, t, w := a.Box[0], a.Box[1], a.Box[2]
		start, end, ctrl = Point{l + w*.2, t}, Point{l + w*.8, t}, Point{l + w*.5, t - 100}
		angle = math.Atan2(end[1]-ctrl[1], end[0]-ctrl[0])
	}
	if off := obj(fx["controlOffset"]); off != nil {
		ctrl[0] += num(off["x"], 0)
		ctrl[1] += num(off["y"], 0)
		angle = math.Atan2(end[1]-ctrl[1], end[0]-ctrl[0])
	}
	r := &Wire{Width: num(obj(o["style"])["strokeWidth"], 3) * num(fx["scale"], 1), Alpha: alpha, Draw: num(fx["draw"], 1), Arrow: or(obj(o["x-appearance"])["arrow"], anchor["arrow"]) != false}
	first := ctrl
	if anchor["router"] == "elbow" {
		i, j := start, end
		axis := 0
		if truth(anchor["vertical"]) {
			axis = 1
		}
		mid := (i[axis]+j[axis])*.5 + num(anchor["bend"], 0)
		i[axis], j[axis] = mid, mid
		r.Route = []Point{i, j}
		ctrl = i.lerp(j, .5)
		first = i
		if first == start {
			first = j
		}
		last := j
		if last == end {
			last = i
		}
		angle = math.Atan2(end[1]-last[1], end[0]-last[0])
	}
	if truth(anchor["arrowStart"]) {
		v := math.Atan2(start[1]-first[1], start[0]-first[0])
		r.ArrowStart = &v
	}
	x, y, c, d, u, v := start[0], start[1], ctrl[0], ctrl[1], end[0], end[1]
	if !finite(x + y + c + d + u + v + angle) {
		return nil
	}
	r.Path = [7]float64{x, y, c, d, u, v, angle}
	l, t := min(x, c, u), min(y, d, v)
	r.Box = Box{l, t, max(x, c, u) - l, max(y, d, v) - t}
	return r
}
