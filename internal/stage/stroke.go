package stage

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// PathLength on an HTML edge is normalized to one. MyGo dashes use
// physical slide units, so scale the phase by the length of this curve.
func wireLength(q [7]float32) float32 {
	x, y, length := q[0], q[1], float32(0)
	for j := 1; j <= 24; j++ {
		t := float32(j) / 24
		u := 1 - t
		a := u*u*q[0] + 2*u*t*q[2] + t*t*q[4]
		b := u*u*q[1] + 2*u*t*q[3] + t*t*q[5]
		length += float32(math.Hypot(float64(a-x), float64(b-y)))
		x, y = a, b
	}
	return length
}

func drawWire(p *ui.Painter, n *Node, path *ui.Path, width float32, ink s.Color) {
	a := n.Appearance
	dash, offset := value(a, "dash", 0), float32(0)
	glow, tone := value(a, "glow", 0), colorOf(a["color"], "#5ecbff", n.Alpha)
	for _, m := range n.Motion {
		switch m["kind"] {
		case "flow":
			dash = value(m, "dash", 8)
			offset = -wireLength(n.Path) * value(m, "r", 0) * value(m, "rate", 1)
			if m["reverse"] == true {
				offset = -offset
			}
		case "glow":
			glow, tone = 8*value(m, "intensity", 1), colorOf(m["color"], "#5ecbff", n.Alpha)
		case "write":
			path.Trim(0, traceFraction(m)*clamp(n.Draw))
		}
	}
	if dash > 0 {
		dash = max(.5, dash)
		path.Dash(offset, dash, dash)
	}
	if glow > 0 {
		for _, x := range []float32{2.5, 1.4, .65} {
			p.StrokePath(path, width+min(glow, 40)*x, tint(tone, .11))
		}
	}
	if a["gradient"] != nil {
		if a["color"] != nil {
			ink = colorOf(a["color"], "#528ee7", n.Alpha)
		}
		p.StrokePathGradient(path, width, ui.LinearGradient{From: ink, To: colorOf(a["gradient"], "#528ee7", n.Alpha), Angle: 90})
	} else {
		p.StrokePath(path, width, ink)
	}
}

func traceFraction(m store.O) float32 {
	return float32(engine.TraceProgress(m, store.Num(m["r"], 0)))
}
func traceWidth(m store.O) float32 { return float32(engine.TraceWidth(m)) }

func roundedPath(w, h, r float32) *ui.Path {
	r = min(w/2, h/2, max(0, r))
	d := r * .55228475
	return new(ui.Path).MoveTo(r, 0).LineTo(w-r, 0).CubeTo(w-r+d, 0, w, r-d, w, r).LineTo(w, h-r).CubeTo(w, h-r+d, w-r+d, h, w-r, h).LineTo(r, h).CubeTo(r-d, h, 0, h-r+d, 0, h-r).LineTo(0, r).CubeTo(0, r-d, r-d, 0, r, 0).Close()
}

func tracePath(n *Node, m store.O) *ui.Path {
	if pts, ok := m["controlPoints"].(*motionPoints); ok && len(pts.coords) > 1 {
		path := new(ui.Path).MoveTo(pts.coords[0].X, pts.coords[0].Y)
		for _, pt := range pts.coords[1:] {
			path.LineTo(pt.X, pt.Y)
		}
		return path
	}
	if pts := store.List(m["controlPoints"]); len(pts) > 1 {
		path := new(ui.Path)
		for i, pt := range pts {
			o := store.Obj(pt)
			x, y := value(o, "x", 0), value(o, "y", 0)
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		return path
	}
	if n.Type != "shape" && n.Kind != "shape" {
		return nil
	}
	if path := outline(n.Width, n.Height, n.Shape); path != nil {
		return path
	}
	return roundedPath(n.Width, n.Height, value(n.Style, "radius", 10))
}

func traceLine(p *ui.Painter, n *Node, m store.O, path *ui.Path) {
	portion := traceFraction(m)
	if portion == 0 {
		return
	}
	p.StrokePath(path.Trim(0, portion), traceWidth(m), traceInk(n, m, n.Alpha))
}

func traceInk(n *Node, m store.O, alpha float32) s.Color {
	return colorOf(engine.TraceColor(m, n.Style), "transparent", alpha)
}
