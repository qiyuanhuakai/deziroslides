package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
	"strings"
)

// Motion paths live in the target's parent coordinates. DragSpace is the
// inverse projection already used by the canvas to move this same object.
type seqSpace struct {
	anchor, origin xy
	m              [4]float64
}

func (t *motionTimeline) space(l *seqLane, a O) seqSpace {
	q := seqSpace{m: [4]float64{1, 0, 0, 1}}
	if strings.HasPrefix(l.kind, "camera.") {
		return q
	}
	id := l.owner
	raw := t.cv.Plan.At(t.source).S.Elements[id]
	v := store.With(raw, t.frame.TimelineProbe[id])
	q.origin = vertexPt(v, "")
	q.anchor = xy{q.origin.x + store.Num(v["w"], 0)*.5, q.origin.y + store.Num(v["h"], 0)*.5}
	if n := t.frame.ByID(id); n != nil {
		q.anchor = xy{float64(n.Box[0] + n.Box[2]/2), float64(n.Box[1] + n.Box[3]/2)}
		if m, ok := t.frame.DragSpace[id]; ok && math.Abs(m[0]*m[3]-m[1]*m[2]) > 1e-9 {
			q.m = m
		}
	}
	if a["relativePath"] == true {
		base := vertexPt(store.With(raw, t.base[id]), "")
		q.origin.x -= base.x
		q.origin.y -= base.y
	}
	return q
}
func (q seqSpace) point(tr canvasTransform, v xy) ui.Point {
	dx, dy := v.x-q.origin.x, v.y-q.origin.y
	m := q.m
	det := m[0]*m[3] - m[1]*m[2]
	return tr.point(float32(q.anchor.x+(m[3]*dx-m[2]*dy)/det), float32(q.anchor.y+(m[0]*dy-m[1]*dx)/det))
}
func (q seqSpace) local(tr canvasTransform, p ui.Point) xy {
	v := tr.local(p.X, p.Y)
	dx, dy := float64(v.X)-q.anchor.x, float64(v.Y)-q.anchor.y
	return xy{roundCoord(q.origin.x + q.m[0]*dx + q.m[2]*dy), roundCoord(q.origin.y + q.m[1]*dx + q.m[3]*dy)}
}
func motionAnchors(a O) []any {
	pts := store.List(a["path"])
	if !cubicPath(a) {
		return slices.Clone(pts)
	}
	out := []any{}
	for i := 0; i < len(pts); i += 3 {
		out = append(out, pts[i])
	}
	if (len(pts)-1)%3 != 0 {
		out = append(out, pts[len(pts)-1])
	}
	return out
}
func cubicPath(a O) bool {
	pts := store.List(a["path"])
	return len(pts) > 2 && a["curve"] != "linear" && !store.Has(recAt(pts, 0), "t")
}
func pathLerp(a, b O, u float64) O {
	pt := O{}
	for _, k := range []string{"x", "y", "z", "w", "h", "zoom", "roll", "tiltX", "tiltY", "t"} {
		x, y := store.Num(a[k], 0), store.Num(b[k], 0)
		if store.Has(a, k) && store.Has(b, k) {
			pt[k] = x + (y-x)*u
		}
	}
	return pt
}
func pathSegments(a O, visit func(i int, segment []any)) {
	pts := store.List(a["path"])
	step := 1
	if cubicPath(a) {
		step = 3
	}
	for i := 0; i+1 < len(pts); i += step {
		visit(i, pts[i:min(len(pts), i+step+1)])
	}
}
func pathSubdivision(segment []any, u float64) []any {
	if len(segment) < 2 {
		return nil
	}
	// Promote a quadratic or linear tail to a complete cubic before splitting.
	a, b := store.Obj(segment[0]), store.Obj(segment[len(segment)-1])
	c, d := pathLerp(a, b, 1./3), pathLerp(a, b, 2./3)
	if len(segment) == 4 {
		c, d = recAt(segment, 1), recAt(segment, 2)
	} else if len(segment) == 3 {
		c = pathLerp(a, recAt(segment, 1), 2./3)
		d = pathLerp(b, recAt(segment, 1), 2./3)
	}
	q, r, s := pathLerp(a, c, u), pathLerp(c, d, u), pathLerp(d, b, u)
	x, y := pathLerp(q, r, u), pathLerp(r, s, u)
	return []any{a, q, x, pathLerp(x, y, u), y, s, b}
}
func addPathAnchor(a O, idx int, u float64) (O, int) {
	pts := slices.Clone(store.List(a["path"]))
	if idx < 0 || idx+1 >= len(pts) {
		return nil, -1
	}
	at := idx + 1
	if cubicPath(a) {
		end := min(idx+4, len(pts))
		out := pathSubdivision(pts[idx:end], u)
		pts = slices.Replace(pts, idx, end, out...)
		at = idx + 3
	} else {
		pts = slices.Insert(pts, at, any(pathLerp(recAt(pts, idx), recAt(pts, at), u)))
	}
	if len(pts) > 256 {
		return nil, -1
	}
	return O{"path": pts}, at
}
func pathMeasure(pts []ui.Point, u float32) ui.Point {
	var p [4]ui.Point
	copy(p[:], pts)
	for n := len(pts) - 1; n > 0; n-- {
		for k := 0; k < n; k++ {
			p[k].X += (p[k+1].X - p[k].X) * u
			p[k].Y += (p[k+1].Y - p[k].Y) * u
		}
	}
	return p[0]
}
func nearestPath(a O, pts []ui.Point, target ui.Point) (int, float64, float64) {
	best, j, v := math.Inf(1), -1, 0.
	pathSegments(a, func(i int, seg []any) {
		points := pts[i : i+len(seg)]
		prior := points[0]
		n := 48
		if len(seg) == 2 {
			n = 1
		}
		for k := 1; k <= n; k++ {
			next := pathMeasure(points, float32(k)/float32(n))
			dx, dy := next.X-prior.X, next.Y-prior.Y
			u := min(1, max(0, ((target.X-prior.X)*dx+(target.Y-prior.Y)*dy)/max(.0001, dx*dx+dy*dy)))
			if d := math.Hypot(float64(target.X-prior.X-u*dx), float64(target.Y-prior.Y-u*dy)); d < best {
				best = d
				j = i
				v = min(.999, max(.001, (float64(k-1)+float64(u))/float64(n)))
			}
			prior = next
		}
	})
	return j, v, best
}
func (t *motionTimeline) pathUI(l *seqLane, tr canvasTransform) (O, []ui.Point, seqSpace) {
	a := l.spec
	if t.pathDraft != nil {
		a = store.With(a, t.pathDraft)
	}
	space := t.space(l, a)
	var points []ui.Point
	for _, raw := range store.List(a["path"]) {
		points = append(points, space.point(tr, vertexPt(store.Obj(raw), "")))
	}
	return a, points, space
}
func drawSeqArrow(p *ui.Painter, from, to ui.Point, ink s.Color) {
	a := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
	for _, d := range []float64{-.53, .53} {
		drawSegment(p, to.X, to.Y, to.X-float32(math.Cos(a+d))*10, to.Y-float32(math.Sin(a+d))*10, 2.2, ink)
	}
}
func (t *motionTimeline) drawPath(p *ui.Painter, tr canvasTransform, l *seqLane, ink s.Color) {
	a, pts, sp := t.pathUI(l, tr)
	if len(pts) < 2 {
		return
	}
	cubic := cubicPath(a)
	if l.kind == "path" {
		n := t.frame.ByID(l.owner)
		if n != nil {
			for i, v := range []ui.Point{pts[0], pts[len(pts)-1]} {
				w, h := n.Box[2]*tr.k, n.Box[3]*tr.k
				b := ui.Rect{X: v.X - w/2, Y: v.Y - h/2, W: w, H: h}
				if i == 0 {
					p.Fill(b, seqTint(ink, 40), 4)
				}
				p.Border(b, seqTint(ink, 160), 1.4, 4)
			}
		}
	}
	path := new(ui.Path).MoveTo(pts[0].X, pts[0].Y)
	pathSegments(a, func(i int, seg []any) {
		q := pts[i : i+len(seg)]
		if len(q) > 2 {
			for _, pair := range [][2]int{{0, 1}, {len(q) - 1, len(q) - 2}} {
				u, v := q[pair[0]], q[pair[1]]
				drawSegment(p, u.X, u.Y, v.X, v.Y, 1.2, seqTint(ink, 191))
			}
		}
		switch len(q) {
		case 4:
			path.CubeTo(q[1].X, q[1].Y, q[2].X, q[2].Y, q[3].X, q[3].Y)
		case 3:
			path.QuadTo(q[1].X, q[1].Y, q[2].X, q[2].Y)
		case 2:
			path.LineTo(q[1].X, q[1].Y)
		}
		if len(pts) < 32 {
			drawSeqArrow(p, pathMeasure(q, .55), pathMeasure(q, .6), ink)
		}
	})
	p.StrokePath(path, 2.1, ink)
	for i, v := range pts {
		h := cubic && i%3 != 0 && i != len(pts)-1
		col := ink
		if i == 0 {
			col = s.Hex("#139874")
		} else if i == len(pts)-1 {
			col = s.Hex("#dd604e")
		} else if h {
			col = s.Hex("#ffcf58")
		}
		if i == t.editPoint {
			p.Border(ui.Rect{X: v.X - 9, Y: v.Y - 9, W: 18, H: 18}, ink, 2, 9)
		}
		shapeDot(p, v, col, h)
	}
	here := sp.point(tr, sp.origin)
	if l.kind != "path" {
		here = tr.point(float32(store.Num(t.frame.CameraState["x"], 0)), float32(store.Num(t.frame.CameraState["y"], 0)))
	}
	p.Border(ui.Rect{X: here.X - 7, Y: here.Y - 7, W: 14, H: 14}, s.Hex("#ff934d"), 2.4, 7)
}
func moveKnot(a O, idx int, at xy, free bool) O {
	pts := slices.Clone(store.List(a["path"]))
	prev := vertexPt(recAt(pts, idx), "")
	put := func(j int, pos xy) {
		if j >= 0 && j < len(pts) {
			pts[j] = store.With(recAt(pts, j), O{"x": roundCoord(pos.x), "y": roundCoord(pos.y)})
		}
	}
	put(idx, at)
	if cubicPath(a) {
		if idx%3 == 0 || idx == len(pts)-1 {
			for _, j := range []int{idx - 1, idx + 1} {
				if j >= 0 && j < len(pts) {
					h := vertexPt(recAt(pts, j), "")
					put(j, xy{h.x + at.x - prev.x, h.y + at.y - prev.y})
				}
			}
		} else if !free {
			anchor := idx - 1
			if idx%3 == 2 {
				anchor = idx + 1
			}
			if anchor < len(pts) {
				center := vertexPt(recAt(pts, anchor), "")
				put(2*anchor-idx, xy{2*center.x - at.x, 2*center.y - at.y})
			}
		}
	}
	return O{"path": pts}
}
func (t *motionTimeline) pathPointer(ev ui.PointerEvent, l *seqLane) bool {
	tr := t.tr()
	a, pts, space := t.pathUI(l, tr)
	at := ui.Point{X: ev.X, Y: ev.Y}
	draw := t.pending == "seqDraw"
	idx := -1
	for i, p := range pts {
		if math.Hypot(float64(p.X-ev.X), float64(p.Y-ev.Y)) <= 9 {
			idx = i
			break
		}
	}
	if !draw && idx < 0 {
		if ev.Clicks < 2 {
			return false
		}
		i, u, d := nearestPath(a, pts, at)
		if d > 9 {
			return false
		}
		patch, j := addPathAnchor(a, i, u)
		if j >= 0 && t.commit([]any{l.patch(patch)}) {
			t.editPoint = j
		}
		return true
	}
	if t.locked(l) {
		t.warn("seqLocked")
		return true
	}
	t.editPoint = idx
	t.pending = ""
	t.repaint()
	var line []any
	add := func(p ui.Point) { v := space.local(tr, p); line = append(line, O{"x": v.x, "y": v.y}) }
	if draw {
		add(at)
	}
	reset := func() { t.pathDraft = nil; t.sampleAt(t.head, nil) }
	t.newPartDrag(func(v ui.PointerEvent) error {
		pt := ui.Point{X: v.X, Y: v.Y}
		final := v.Kind == ui.PointerRelease
		if draw {
			if len(line) < 256 {
				last := space.point(tr, vertexPt(recAt(line, len(line)-1), ""))
				if distance := math.Hypot(float64(last.X-pt.X), float64(last.Y-pt.Y)); distance >= 10 || final && distance > .3 {
					add(pt)
				}
			}
			if len(line) < 2 {
				return nil
			}
			t.pathDraft = O{"path": line, "curve": "linear"}
		} else {
			if t.pathDraft == nil && math.Hypot(float64(v.X-at.X), float64(v.Y-at.Y)) < 1.5 {
				return nil
			}
			pt.X += pts[idx].X - at.X
			pt.Y += pts[idx].Y - at.Y
			t.pathDraft = moveKnot(a, idx, space.local(tr, pt), v.Mods&ui.Alt != 0)
		}
		if final {
			patch := t.pathDraft
			t.pathDraft = nil
			if !t.commit([]any{l.patch(patch)}) {
				reset()
			}
			return nil
		}
		t.sampleAt(t.head, map[string]O{l.uid: {"spec": t.pathDraft}})
		return nil
	}, reset, s.CursorMove)
	return true
}
func (t *motionTimeline) changePath(op string, l *seqLane) {
	a := l.spec
	pts := store.List(a["path"])
	if len(pts) < 2 {
		return
	}
	patch := O{}
	switch op {
	case "seqDraw":
		t.pending = op
		t.warn("seqDrawHint")
		return
	case "seqReuse":
		t.pending = op
		t.warn("seqReuseHint")
		return
	case "seqRelative":
		base := vertexPt(store.With(t.cv.Plan.At(t.source).S.Elements[l.owner], t.base[l.owner]), "")
		sign := -1.
		if a["relativePath"] == true {
			sign = 1
		}
		list := []any{}
		for _, v := range pts {
			p := store.Obj(v)
			q := vertexPt(p, "")
			list = append(list, store.With(p, O{"x": q.x + base.x*sign, "y": q.y + base.y*sign}))
		}
		patch = O{"path": list, "relativePath": a["relativePath"] != true}
	case "seqStraight":
		patch = O{"path": motionAnchors(a), "curve": "linear"}
	case "seqSmooth":
		anchors := motionAnchors(a)
		out := []any{anchors[0]}
		if len(anchors) > 86 || store.Has(recAt(anchors, 0), "t") {
			t.warn("seqTimedPath")
			return
		}
		for i := 1; i < len(anchors); i++ {
			left, right := recAt(anchors, i-1), recAt(anchors, i)
			u, v := pathLerp(left, right, 1./3), pathLerp(left, right, 2./3)
			for _, key := range []string{"x", "y"} {
				u[key] = store.Num(left[key], 0) + (store.Num(right[key], 0)-store.Num(recAt(anchors, max(0, i-2))[key], 0))/6
				v[key] = store.Num(right[key], 0) - (store.Num(recAt(anchors, min(i+1, len(anchors)-1))[key], 0)-store.Num(left[key], 0))/6
			}
			out = append(out, u, v, right)
		}
		patch = O{"path": out, "curve": "bezier"}
	case "seqDeletePoint":
		i := t.editPoint
		if i <= 0 || i >= len(pts)-1 || cubicPath(a) && i%3 != 0 {
			t.warn("seqEndpoint")
			return
		}
		from, to := i, i+1
		if cubicPath(a) {
			from--
			to++
		}
		patch["path"] = slices.Delete(slices.Clone(pts), from, to)
		t.editPoint = -1
	case "seqResetPath":
		patch = O{"path": []any{O{"x": 0, "y": 0}, O{"x": 240, "y": 0}}, "relativePath": true, "curve": "linear"}
	default:
		return
	}
	t.commit([]any{l.patch(patch)})
}
