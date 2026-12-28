package stage

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// EffectHit is a route to authored data, not a draggable scene node.
type EffectHit struct {
	Object, Action, Kind string
}
type effectProbe struct {
	x, y, pad float32
	found     bool
}

func (q effectProbe) near(x, y, u, v, radius float32) bool {
	x, y = x-q.x, y-q.y
	dx, dy := u-q.x-x, v-q.y-y
	t := clamp(-(x*dx + y*dy) / max(1e-12, dx*dx+dy*dy))
	x, y = x+t*dx, y+t*dy
	r := radius + q.pad
	return x*x+y*y <= r*r
}

// Use the same arc length as the polyline reveal, including the partial
// final segment. Authored control points are in object-local coordinates.
func (q effectProbe) trace(pts []ui.Point, fraction, width float32) bool {
	if len(pts) < 2 || fraction <= 0 || width <= 0 {
		return false
	}
	length := func(a, b ui.Point) float32 { return float32(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))) }
	left := float32(math.Inf(1))
	if fraction < 1 {
		var total float32
		for i := 1; i < len(pts); i++ {
			total += length(pts[i-1], pts[i])
		}
		left = total * fraction
	}
	for i := 1; i < len(pts) && left > 0; i++ {
		a, b := pts[i-1], pts[i]
		if a == b {
			continue
		}
		if fraction < 1 {
			n := length(a, b)
			if n > left {
				b = ui.Point{X: a.X + (b.X-a.X)*left/n, Y: a.Y + (b.Y-a.Y)*left/n}
			}
			left -= n
		}
		if q.near(a.X, a.Y, b.X, b.Y, width/2) {
			return true
		}
	}
	return false
}
func effectRoute(n *Node, m store.O) EffectHit {
	return EffectHit{Object: n.ID, Action: store.Str(m["id"]), Kind: store.Str(m["kind"])}
}

// PickEffect is invoked only on an editor click. Ordinary object hit tests,
// hover, selection rectangles, presentation input and exports never run it.
func (f *Frame) PickEffect(x, y, pad float32) EffectHit {
	var found EffectHit
	if x < 0 || y < 0 || x > f.Width || y > f.Height {
		return found
	}
	budget := particleBudget
	for _, n := range f.Nodes {
		for _, m := range n.Motion {
			if m["kind"] != "particles" || m["active"] != true || budget <= 0 {
				continue
			}
			q := effectProbe{x: x, y: y, pad: pad}
			budget -= particles(nil, n, m, 1, budget, &q, nil)
			if q.found && !n.Master && !n.ComparisonOnly && store.Str(m["id"]) != "" {
				found = effectRoute(n, m)
			}
		}
	}
	if found.Action != "" {
		return found
	}
	var paths traceCache
	for i := len(f.Nodes) - 1; i >= 0; i-- {
		n := f.Nodes[i]
		if n.Master || n.ComparisonOnly || len(n.Motion) == 0 || n.Alpha <= .002 {
			continue
		}
		u, v, ok := n.inversePoint(x, y)
		if !ok {
			continue
		}
		sx, sy := n.Point(u, v)
		if !finitePoint(sx, sy) || math.Abs(float64(sx-x))+math.Abs(float64(sy-y)) > .5 {
			continue
		}
		var tolerance float32
		if pad > 0 {
			for _, pt := range [2]ui.Point{{X: x + pad, Y: y}, {X: x, Y: y + pad}} {
				if a, b, ok := n.inversePoint(pt.X, pt.Y); ok && finitePoint(a, b) {
					tolerance = max(tolerance, min(32, float32(math.Hypot(float64(a-u), float64(b-v)))))
				}
			}
		}
		q := effectProbe{x: u, y: v, pad: tolerance}
		for j := len(n.Motion) - 1; j >= 0; j-- {
			m := n.Motion[j]
			if store.Str(m["id"]) == "" || m["future"] == true {
				continue
			}
			switch m["kind"] {
			case "trace", "write":
				if pointCount(m["controlPoints"]) < 2 || traceInk(n, m, n.Alpha).A == 0 || n.Kind == "edge" || n.Kind == "svg" {
					continue
				}
				paths.points = paths.points[:0]
				if q.trace(paths.readTrace(m, 1).coords, traceFraction(m), value(m, "amount", 3)) {
					return effectRoute(n, m)
				}
			case "glow", "shadow":
				// A halo is a soft boundary. Limit picking to its narrow
				// visible vicinity so distant blank space stays unclaimed.
				strength := amount(m) * n.Alpha
				if n.Kind == "edge" || strength <= .01 {
					continue
				}
				dy := float32(0)
				if m["kind"] == "shadow" {
					dy = 5
					if colorOf(m["color"], "#000000", strength*.36).A == 0 {
						continue
					}
				} else if colorOf(m["color"], "#ffc465", strength).A == 0 {
					continue
				}
				dx := max(-u, u-n.Width, 0)
				dy = max(dy-v, v-dy-n.Height, 0)
				r := 2 + min(40, strength*15) + q.pad
				if dx*dx+dy*dy <= r*r {
					return effectRoute(n, m)
				}
			}
		}
	}
	return found
}
func finitePoint(x, y float32) bool { return !math.IsNaN(float64(x+y)) && !math.IsInf(float64(x+y), 0) }
