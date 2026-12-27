package main

import (
	"errors"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type pathSelection struct{ index int }

func (e *nativeEditor) pathEntry() *pathSelection {
	if e.part != nil {
		p, _ := e.part.state.(*pathSelection)
		return p
	}
	return nil
}
func pathData(n *stage.Node) O {
	p := store.Obj(n.Appearance["geometry"])
	if len(store.List(p["points"])) < 2 {
		return shapeDefaults(n.Shape)
	}
	return p
}

type xy struct{ x, y float64 }

func (a xy) mix(b xy, t float64) xy { return xy{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }
func vertexPt(v O, key string) xy {
	x, y := store.Num(v["x"], 0), store.Num(v["y"], 0)
	if key == "out" || key == "in" {
		x = store.Num(v[key+"X"], x)
		y = store.Num(v[key+"Y"], y)
	}
	return xy{x, y}
}
func (a xy) put(v O, k string) {
	if k == "out" || k == "in" {
		v[k+"X"] = max(-2, min(3, a.x))
		v[k+"Y"] = max(-2, min(3, a.y))
		return
	}
	v["x"] = max(0, min(1, a.x))
	v["y"] = max(0, min(1, a.y))
}
func splitCurve(left, right O, t float64) (xy, xy, xy, xy, xy) {
	a, b, c, d := vertexPt(left, ""), vertexPt(left, "out"), vertexPt(right, "in"), vertexPt(right, "")
	q, r, u := a.mix(b, t), b.mix(c, t), c.mix(d, t)
	l, h := q.mix(r, t), r.mix(u, t)
	return q, l, l.mix(h, t), h, u
}

// De Casteljau subdivision leaves a cubic exactly where it was.
func insertVertex(p O, i int, t float64) int {
	pts := store.List(p["points"])
	if len(pts) >= 4096 {
		return i
	}
	if i >= len(pts)-1 && p["closed"] != true {
		i = len(pts) - 2
	}
	l, r, v := store.Obj(pts[i]), store.Obj(pts[(i+1)%len(pts)]), O{}
	if l["outX"] != nil || r["inX"] != nil {
		q, a, m, b, u := splitCurve(l, r, t)
		q.put(l, "out")
		a.put(v, "in")
		m.put(v, "")
		b.put(v, "out")
		u.put(r, "in")
	} else {
		vertexPt(l, "").mix(vertexPt(r, ""), t).put(v, "")
	}
	p["points"] = slices.Insert(pts, i+1, any(v))
	return i + 1
}
func pathAt(n *stage.Node, v ui.Point) (int, float64, float64) {
	p := pathData(n)
	pts := store.List(p["points"])
	end := len(pts) - 1
	if p["closed"] == true {
		end++
	}
	i, t, dist := 0, 0., math.Inf(1)
	for j := 0; j < end; j++ {
		l, r := store.Obj(pts[j]), store.Obj(pts[(j+1)%len(pts)])
		a, b := vertexPt(l, ""), vertexPt(r, "")
		steps := 1
		if l["outX"] != nil || r["inX"] != nil {
			steps = 40
		}
		for k := 1; k <= steps; k++ {
			if steps > 1 {
				_, _, b, _, _ = splitCurve(l, r, float64(k)/float64(steps))
			}
			x, y := float64(v.X)-a.x*float64(n.Width), float64(v.Y)-a.y*float64(n.Height)
			dx, dy := (b.x-a.x)*float64(n.Width), (b.y-a.y)*float64(n.Height)
			q := min(1, max(0, (x*dx+y*dy)/max(1e-8, dx*dx+dy*dy)))
			if d := math.Hypot(x-dx*q, y-dy*q); d < dist {
				dist = d
				i = j
				t = (float64(k-1) + q) / float64(steps)
			}
			a = b
		}
	}
	return i, max(.02, min(.98, t)), dist
}
func (ps *pathSelection) knobs(n *stage.Node, tr canvasTransform) []localGrip {
	var out []localGrip
	for i, v := range store.List(pathData(n)["points"]) {
		for _, k := range []string{"vertex", "in", "out"} {
			if k != "vertex" && (i != ps.index || store.Obj(v)[k+"X"] == nil) {
				continue
			}
			a := vertexPt(store.Obj(v), k)
			out = append(out, localGrip{k, i, tr.point(n.Point(float32(a.x)*n.Width, float32(a.y)*n.Height))})
		}
	}
	return out
}
func (ps *pathSelection) draw(p *ui.Painter, tr canvasTransform, n *stage.Node, c s.Color) {
	var origin ui.Point
	for _, g := range ps.knobs(n, tr) {
		if g.key == "vertex" {
			q := c
			if g.index == ps.index {
				q = s.RGB(249, 157, 19)
				origin = g.pt
			}
			shapeDot(p, g.pt, q, false)
		} else {
			drawSegment(p, origin.X, origin.Y, g.pt.X, g.pt.Y, 1.1, c)
			shapeDot(p, g.pt, s.RGB(255, 208, 57), true)
		}
	}
}
func (t *contextTarget) beginPathEdit(i int) {
	ps := &pathSelection{i}
	child := &canvasPart{kind: "pathPoints", owner: t.id, label: t.T("pathPoints"), state: ps, decorate: ps.draw}
	child.command = func(t *contextTarget, k, v string) bool {
		switch k {
		case "pathAdd", "pathDelete", "pathSmooth", "pathCorner", "pathClosed":
			t.fail(t.pathCommand(k, ps.index, .5))
			return true
		}
		return false
	}
	child.keyEvent = func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace {
			if now := t.targetTools(); now != nil {
				now.fail(now.pathCommand("pathDelete", ps.index, 0))
			}
			return true
		}
		return false
	}
	t.selectPart(child)
	t.notify(t.T("pathHelp"))
}
func (t *contextTarget) pathCommand(k string, i int, fraction float64) error {
	n := t.frame.ByID(t.id)
	if n == nil || !pathShape(n.Shape) {
		return nil
	}
	p := store.Copy(pathData(n))
	pts := store.List(p["points"])
	i = min(i, len(pts)-1)
	v := store.Obj(pts[i])
	switch k {
	case "pathAdd":
		i = insertVertex(p, i, fraction)
	case "pathDelete":
		if len(pts) <= 2 || len(pts) <= 3 && p["closed"] == true {
			return errors.New(t.T("pathMin"))
		}
		p["points"] = slices.Delete(pts, i, i+1)
		i = min(i, len(pts)-2)
	case "pathClosed":
		if len(pts) < 3 {
			return errors.New(t.T("pathMin"))
		}
		p["closed"] = p["closed"] != true
	case "pathCorner":
		for _, name := range []string{"inX", "inY", "outX", "outY"} {
			delete(v, name)
		}
	case "pathSmooth":
		at := vertexPt(v, "")
		left, right := i-1, i+1
		if p["closed"] == true {
			left = (left + len(pts)) % len(pts)
			right %= len(pts)
		}
		a, b := vertexPt(store.Obj(pts[max(0, left)]), ""), vertexPt(store.Obj(pts[min(len(pts)-1, right)]), "")
		h := xy{(b.x - a.x) / 6, (b.y - a.y) / 6}
		if left >= 0 {
			xy{at.x - h.x, at.y - h.y}.put(v, "in")
		}
		if right < len(pts) {
			xy{at.x + h.x, at.y + h.y}.put(v, "out")
		}
	}
	patch := O{t.field("appearance"): store.With(n.Appearance, O{"geometry": p})}
	changes := map[string]O{t.id: patch}
	if k == "pathDelete" || k == "pathAdd" {
		g, err := t.eval.Shapes(O{"shape": n.Shape, "w": n.Width, "h": n.Height, "params": p})
		if err != nil {
			return err
		}
		for key, v := range t.remapPorts(t.id, g[0]) {
			changes[key] = v
		}
	}
	if err := t.patchAll(changes); err != nil {
		return err
	}
	if ps := t.pathEntry(); ps != nil {
		ps.index = i
		t.repaint()
	}
	if len(changes) > 1 {
		t.notify(t.T("portsMoved"))
	}
	return nil
}
func (e *nativeEditor) pathPress(n *stage.Node, ev ui.PointerEvent, g localGrip) bool {
	ps := e.pathEntry()
	if ev.Clicks >= 2 && g.key == "" {
		tr := e.tr()
		i, l, d := pathAt(n, partPoint(n, tr, ev.X, ev.Y))
		if d*float64(gridScale(n, tr)) > 8 {
			return false
		}
		if ps == nil {
			e.targetTools().beginPathEdit(i)
		} else {
			e.fail(e.targetTools().pathCommand("pathAdd", i, l))
		}
		return true
	}
	if ps == nil || g.key == "" {
		return false
	}
	ps.index = g.index
	e.repaint()
	if ev.Clicks >= 2 {
		e.fail(e.targetTools().pathCommand("pathSmooth", g.index, .5))
		return true
	}
	tr := e.tr()
	e.geometryDrag(ev, n, func(v ui.PointerEvent) O {
		at := partPoint(n, tr, v.X, v.Y)
		pt := xy{float64(at.X / n.Width), float64(at.Y / n.Height)}
		p := store.Copy(pathData(n))
		o := store.Obj(store.List(p["points"])[g.index])
		a := vertexPt(o, "")
		pt.put(o, g.key)
		if g.key == "vertex" {
			b := vertexPt(o, "")
			for _, k := range []string{"in", "out"} {
				if o[k+"X"] != nil {
					h := vertexPt(o, k)
					xy{h.x + b.x - a.x, h.y + b.y - a.y}.put(o, k)
				}
			}
		} else if v.Mods&ui.Alt == 0 {
			other := "in"
			if g.key == "in" {
				other = "out"
			}
			if o[other+"X"] != nil {
				xy{2*a.x - pt.x, 2*a.y - pt.y}.put(o, other)
			}
		}
		return O{e.field("appearance"): store.With(n.Appearance, O{"geometry": p})}
	})
	return true
}
