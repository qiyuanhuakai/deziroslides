package app

import (
	"maps"
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Connected ends own only a reference and local fractions. No displacement
// is written to a connector when a parent group is translated.
func (e *nativeEditor) connectorEnd(at ui.Point, mods ui.Modifiers) (string, O, ui.Point) {
	tr := e.tr()
	pt := tr.local(at.X, at.Y)
	var best O
	var which string
	pref := e.h.prefs
	if !pref.NoSnap && pref.SnapOff&(1<<snapPort) == 0 && mods&ui.Alt == 0 {
		reach := float32(max(9, orInt(pref.SnapReach, 5)+4))
		dist := reach * reach
		for i := len(e.frame.Nodes) - 1; i >= 0; i-- {
			n := e.frame.Nodes[i]
			if n.Master || n.ComparisonOnly || n.Alpha <= .01 || n.Kind == "edge" || n.Kind == "group" {
				continue
			}
			box := tr.rect(n.Box)
			if at.X < box.X-reach || at.X > box.X+box.W+reach || at.Y < box.Y-reach || at.Y > box.Y+box.H+reach {
				continue
			}
			for j, a := range n.Ports() {
				x, y := n.Point(a[0]*n.Width, a[1]*n.Height)
				b := tr.point(x, y)
				dx, dy := b.X-at.X, b.Y-at.Y
				if q := dx*dx + dy*dy; q < dist {
					dist = q
					which = n.ID
					best = O{"port": j, "u": a[0], "v": a[1]}
					pt = ui.Point{X: x, Y: y}
				}
			}
		}
	}
	if best != nil {
		return which, best, pt
	}
	a := e.onPaper(pt)
	return "", O{"x": roundCoord(float64(a.X)), "y": roundCoord(float64(a.Y))}, pt
}
func (d *editGesture) lineTarget(k string) ui.Point {
	if !d.moved {
		dy := float32(0)
		if k == "elbow" || k == "curved" {
			dy = d.tr.k * 78
		}
		return ui.Point{X: d.start.X + d.tr.k*184, Y: d.start.Y + dy}
	}
	if d.mods&ui.Shift != 0 {
		dx, dy := float64(d.pt.X-d.start.X), float64(d.pt.Y-d.start.Y)
		theta := math.Round(math.Atan2(dy, dx)*4/math.Pi) * math.Pi / 4
		size := math.Hypot(dx, dy)
		return ui.Point{X: d.start.X + float32(size*math.Cos(theta)), Y: d.start.Y + float32(size*math.Sin(theta))}
	}
	return d.pt
}
func (e *nativeEditor) newWire(d *editGesture, k string) O {
	from, a, _ := e.connectorEnd(d.start, d.mods)
	to, b, _ := e.connectorEnd(d.lineTarget(k), d.mods)
	anchor := O{"from": a, "to": b, "arrow": k != "line", "arrowStart": k == "doubleArrow", "router": "direct"}
	curve := 0.
	switch k {
	case "elbow":
		anchor["router"] = "elbow"
	case "curved":
		anchor["router"] = "curve"
		curve = -64
	}
	return O{"type": "edge", "from": from, "to": to, "curve": curve, e.field("anchor"): anchor, "style": O{"color": "#3177c7", "strokeWidth": 3.}}
}

// Preserve endpoints on older auto-routed connectors until the user picks
// an explicit routing mode. Project their current tips back onto each box.
func (e *nativeEditor) explicitEnds(n *stage.Node) O {
	a := maps.Clone(n.Anchor)
	if a == nil {
		a = O{}
	}
	for i, end := range []string{"from", "to"} {
		if a[end] != nil {
			continue
		}
		obj := e.frame.ByID([]string{n.From, n.To}[i])
		if obj == nil {
			continue
		}
		x, y, _ := obj.Local(n.Path[i*4], n.Path[i*4+1])
		a[end] = O{"u": max(0, min(1, x/obj.Width)), "v": max(0, min(1, y/obj.Height))}
	}
	return a
}
func (t *contextTarget) wireAction(k, v string) error {
	n := t.frame.ByID(t.id)
	if n == nil || n.Kind != "edge" {
		return nil
	}
	a := t.explicitEnds(n)
	p := O{t.field("anchor"): a}
	switch k {
	case "lineRoute":
		if v == "curved" {
			a["router"] = "curve"
			if store.Num(t.item["curve"], 0) == 0 {
				p["curve"] = -64.
			}
		} else {
			p["curve"] = 0.
			delete(a, "bend")
			a["router"] = "direct"
			if v == "elbow" || v == "elbowV" {
				a["router"] = "elbow"
				a["vertical"] = v == "elbowV"
			}
		}
	case "lineReverse":
		p["from"], p["to"] = n.To, n.From
		a["from"], a["to"] = a["to"], a["from"]
		p["curve"] = -store.Num(t.item["curve"], 0)
	case "arrowHeads":
		a["arrow"], a["arrowStart"] = v != "none", v == "double"
		if app := store.Obj(t.item["x-appearance"]); app["arrow"] != nil {
			p[t.field("appearance")] = store.With(app, O{"arrow": v != "none"})
		}
	case "lineFromFree", "lineToFree":
		end, i := "from", 0
		if k == "lineToFree" {
			end, i = "to", 4
		}
		at := t.onPaper(ui.Point{X: n.Path[i], Y: n.Path[i+1]})
		p[end] = ""
		a[end] = O{"x": at.X, "y": at.Y}
	case "resetBend", "bend":
		value, _ := strconv.ParseFloat(v, 64)
		if len(n.Route) > 0 {
			a["bend"] = value
		} else {
			p["curve"] = value
		}
	}
	return t.patchAll(map[string]O{t.id: p})
}

type localGrip struct {
	key   string
	index int
	pt    ui.Point
}

func (e *nativeEditor) figureNode() *stage.Node {
	if e.frame == nil || len(e.selection) != 1 || e.cv.ReadOnly || e.stateAt().Elements[e.selection[0]]["x-locked"] == true {
		return nil
	}
	n := e.frame.ByID(e.selection[0])
	if n == nil || n.Master || n.Kind != "shape" && n.Kind != "edge" {
		return nil
	}
	return n
}
func shapeKnobs(n *stage.Node, tr canvasTransform) []localGrip {
	var out []localGrip
	if n.Kind == "edge" {
		a := n.Path
		return []localGrip{{"from", 0, tr.point(a[0], a[1])}, {"to", 1, tr.point(a[4], a[5])}, {"bend", 0, tr.point(n.EdgeLabel())}}
	}
	if g := n.Geometry; g != nil {
		for _, a := range g.Grips {
			out = append(out, localGrip{a.Key, 0, tr.point(n.Point(a.X, a.Y))})
		}
	}
	return out
}
func (e *nativeEditor) shapeHandle(x, y float32) localGrip {
	if n := e.figureNode(); n != nil {
		tr := e.tr()
		handles := shapeKnobs(n, tr)
		if entry := e.pathEntry(); entry != nil {
			handles = entry.knobs(n, tr)
		}
		for _, g := range handles {
			if abs32(g.pt.X-x) <= 7 && abs32(g.pt.Y-y) <= 7 {
				return g
			}
		}
	}
	return localGrip{}
}
func shapeDot(p *ui.Painter, center ui.Point, c s.Color, angular bool) {
	q := ui.Rect{X: center.X - 5, Y: center.Y - 5, W: 10, H: 10}
	if angular {
		path := new(ui.Path).MoveTo(center.X, center.Y-7).LineTo(center.X+7, center.Y).LineTo(center.X, center.Y+7).LineTo(center.X-7, center.Y).Close()
		p.FillPath(path, c)
		p.StrokePath(path, 1.3, s.RGB(92, 63, 7))
	} else {
		p.Fill(q, c, 5)
		p.Border(q, s.RGB(252, 252, 255), 1.4, 5)
	}
}
func (e *nativeEditor) paintShapeTools(p *ui.Painter, tr canvasTransform, accent s.Color) {
	n := e.figureNode()
	if n != nil {
		for _, g := range shapeKnobs(n, tr) {
			if g.key == "from" || g.key == "to" {
				shapeDot(p, g.pt, accent, false)
			} else {
				shapeDot(p, g.pt, s.RGB(255, 199, 45), true)
			}
		}
	}
	d := e.drag
	if e.placing == "placeShape" && wireShape(e.shapeKind) || n != nil && n.Kind == "edge" && e.partDrag != nil {
		for _, node := range e.frame.Nodes {
			if node.Kind == "edge" || node.Master || node.ComparisonOnly || node.Alpha <= .01 {
				continue
			}
			for _, a := range node.Ports() {
				pt := tr.point(node.Point(a[0]*node.Width, a[1]*node.Height))
				q := ui.Rect{X: pt.X - 3, Y: pt.Y - 3, W: 6, H: 6}
				p.Fill(q, s.RGB(255, 255, 255), 3)
				p.Border(q, accent, 1.4, 3)
			}
		}
	}
	if d == nil || d.mode != "placeShape" || !d.moved {
		return
	}
	if !wireShape(e.shapeKind) {
		r := d.shapeBounds(e.shapeKind)
		q := tr.rect([4]float32{r.X, r.Y, r.W, r.H})
		v := accent
		v.A = 36
		if d.outline != nil {
			p.Transform(ui.Matrix{A: q.W / d.ow, D: q.H / d.oh, X: q.X, Y: q.Y}, func() {
				path := d.outline.Path()
				if !d.outline.Open {
					p.FillPath(path, v)
				}
				p.StrokePath(path, 1.5/max(.01, max(q.W/d.ow, q.H/d.oh)), accent)
			})
		} else {
			p.Fill(q, v, 1)
			p.Border(q, accent, 1, 1)
		}
		return
	}
	_, _, a := e.connectorEnd(d.start, d.mods)
	_, _, b := e.connectorEnd(d.lineTarget(e.shapeKind), d.mods)
	a, b = tr.point(a.X, a.Y), tr.point(b.X, b.Y)
	path := new(ui.Path).MoveTo(a.X, a.Y)
	switch e.shapeKind {
	case "elbow":
		x := (a.X + b.X) * .5
		path.LineTo(x, a.Y).LineTo(x, b.Y).LineTo(b.X, b.Y)
	case "curved":
		dx, dy := b.X-a.X, b.Y-a.Y
		l := max(.01, float32(math.Hypot(float64(dx), float64(dy))))
		q := 64 * tr.k / l
		path.QuadTo((a.X+b.X)*.5+q*dy, (a.Y+b.Y)*.5-q*dx, b.X, b.Y)
	default:
		path.LineTo(b.X, b.Y)
	}
	p.StrokePath(path, 2.5, accent)
	shapeDot(p, a, accent, false)
	shapeDot(p, b, accent, false)
}

// Limit drafts to the current frame. Release applies the final pointer once
// to the original parameters, including a drag that outruns the timer.
func (e *nativeEditor) geometryDrag(start ui.PointerEvent, n *stage.Node, patch func(ui.PointerEvent) O) {
	t := e.targetTools()
	base := e.frame
	dirty := false
	var last time.Time
	cancel := func() {
		if e.cv.Revision == t.revision {
			e.frame = base
		}
	}
	e.newPartDrag(func(v ui.PointerEvent) error {
		if !dirty && abs32(v.X-start.X)+abs32(v.Y-start.Y) < 2 {
			return nil
		}
		if !dirty {
			dirty = true
			e.toolDrag(true)
		}
		if v.Kind != ui.PointerRelease && time.Since(last) < time.Second/90 {
			return nil
		}
		last = time.Now()
		p := patch(v)
		if p == nil {
			return nil
		}
		if v.Kind == ui.PointerRelease {
			cancel()
			if pathShape(n.Shape) && pathData(n)["motionId"] != nil {
				return t.writeShapeKey(n, store.Obj(store.Obj(p[e.field("appearance")])["geometry"]))
			}
			return t.patchAll(map[string]O{n.ID: p})
		}
		store.LowerObject(p)
		e.sample(math.Inf(1), map[string]O{n.ID: p})
		return nil
	}, cancel, s.CursorGrabbing)
}
func (e *nativeEditor) shapePress(ev ui.PointerEvent) bool {
	n := e.figureNode()
	if n == nil {
		return false
	}
	if pathShape(n.Shape) && e.generatedPath(n.ID) {
		return false
	}
	g := e.shapeHandle(ev.X, ev.Y)
	if pathShape(n.Shape) && e.pathPress(n, ev, g) {
		return true
	}
	if g.key == "" {
		if n.Kind == "edge" && ev.Clicks > 1 {
			if _, id := e.hit(ev.X, ev.Y); id == n.ID {
				e.targetTools().fieldDialog("lineLabel")
				return true
			}
		}
		return false
	}
	tr := e.tr()
	if n.Kind == "edge" {
		ends := e.explicitEnds(n)
		e.geometryDrag(ev, n, func(v ui.PointerEvent) O {
			pt := tr.local(v.X, v.Y)
			a := maps.Clone(ends)
			out := O{e.field("anchor"): a}
			if g.key == "from" || g.key == "to" {
				out[g.key], a[g.key], _ = e.connectorEnd(ui.Point{X: v.X, Y: v.Y}, v.Mods)
				return out
			}
			x, y, u, b := n.Path[0], n.Path[1], n.Path[4], n.Path[5]
			dx, dy := pt.X-(x+u)*.5, pt.Y-(y+b)*.5
			if len(n.Route) > 0 {
				a["bend"] = dx
				if a["vertical"] == true {
					a["bend"] = dy
				}
			} else {
				a["router"] = "curve"
				out["curve"] = roundCoord(2 * float64(dy*(u-x)-dx*(b-y)) / max(.01, math.Hypot(float64(u-x), float64(b-y))))
			}
			return out
		})
	} else {
		e.geometryDrag(ev, n, func(v ui.PointerEvent) O {
			pt := partPoint(n, tr, v.X, v.Y)
			x, y := max(0, min(1, pt.X/n.Width)), max(0, min(1, pt.Y/n.Height))
			a := store.With(store.Obj(n.Appearance["geometry"]), O{})
			if a == nil {
				a = O{}
			}
			if a["mirrorX"] == true {
				x = 1 - x
				pt.X = n.Width - pt.X
			}
			if a["mirrorY"] == true {
				y = 1 - y
			}
			switch g.key {
			case "tail":
				a["tailX"], a["tailY"] = x, y
			case "shaft":
				a["adjust"] = max(.035, min(.46, y))
			case "slant":
				a["adjust"] = min(.45, x)
			case "inner":
				a["adjust"] = max(.14, min(.95, y*1.80901699-1))
			case "radius":
				a["adjust"] = max(0, min(.5, pt.X/min(n.Width, n.Height)))
			}
			return O{e.field("appearance"): store.With(n.Appearance, O{"geometry": a})}
		})
	}
	return true
}
