package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Build once per original pose. Store deltas in slide space so edge panning
// does not disturb a latched guide. No scan of all nodes during pointer motion.
type snapKind int

const (
	snapManual snapKind = iota
	snapPage
	snapMargin
	snapObject
	snapRow
	snapGap
	snapLength
	snapPort
	snapGrid
)

var snapLabels = [...]string{"snapManual", "snapPaper", "snapSafe", "snapPeers", "snapTextRow", "snapEqualGap", "snapSameSize", "snapPorts"}

func orInt(n, fallback int) int {
	if n <= 0 {
		return fallback
	}
	return n
}
func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

type snapGoal struct {
	delta, at, from, to float32
	kind                snapKind
	distance            float32
	measures            [2][2]float32
	source              string
}
type snapAxis struct {
	goals  []snapGoal
	held   snapGoal
	active bool
}
type snapIndex struct {
	axes  [2]snapAxis
	reach float32
	grid  float32
}
type snapSpan struct {
	lo, hi, cross, end float32
	id                 string
}

func spanOf(rect ui.Rect, axis int) snapSpan {
	if axis == 1 {
		return snapSpan{rect.Y, rect.Y + rect.H, rect.X, rect.X + rect.W, ""}
	}
	return snapSpan{rect.X, rect.X + rect.W, rect.Y, rect.Y + rect.H, ""}
}
func (d *editGesture) startRect() ui.Rect {
	b := d.box
	return ui.Rect{X: (b.X - d.tr.x) / d.tr.k, Y: (b.Y - d.tr.y) / d.tr.k, W: b.W / d.tr.k, H: b.H / d.tr.k}
}
func (d *editGesture) side(axis int) int {
	if strings.ContainsRune(d.dir, []rune{'w', 'n'}[axis]) {
		return -1
	}
	if strings.ContainsRune(d.dir, []rune{'e', 's'}[axis]) {
		return 1
	}
	return 0
}
func (e *nativeEditor) baseline(n *stage.Node) (float32, bool) {
	if n == nil || n.Kind != "text" || n.Width <= 0 {
		return 0, false
	}
	_, m, in := e.renderer.MeasuredText(n)
	if len(m.Lines) == 0 {
		return 0, false
	}
	_, y := n.Point(float32(in[0]), float32(in[1])+m.Lines[0].Baseline)
	_, v := n.Point(n.Width, float32(in[1])+m.Lines[0].Baseline)
	return y, abs32(y-v) < .01
}
func (e *nativeEditor) buildSnaps(d *editGesture) *snapIndex {
	pref := e.h.prefs
	set := &snapIndex{reach: float32(min(20, orInt(pref.SnapReach, 5)))}
	enabled := func(k snapKind) bool { return pref.SnapOff&(1<<k) == 0 }
	if pref.SnapGrid {
		set.grid = float32(min(512, orInt(pref.GridStep, 16)))
	}
	from := d.startRect()
	moving := d.mode == "move"
	selected := map[string]bool{}
	for _, id := range d.ids {
		selected[id] = true
	}
	rects := map[string]ui.Rect{}
	var peers []string
	var baseline float32
	var text bool
	if moving && len(d.ids) == 1 && enabled(snapRow) {
		baseline, text = e.baseline(d.frame.ByID(d.ids[0]))
	}
	for _, n := range d.frame.Nodes {
		if n.Master || n.ComparisonOnly || n.Alpha <= .01 || n.Kind == "edge" {
			continue
		}
		id := e.member(n.ID, d.state)
		if id == "" || selected[id] || selected[n.ID] || d.state.Elements[id]["visible"] == false {
			continue
		}
		if len(d.ids) > 0 && store.Str(d.state.Elements[id]["x-frameId"]) != store.Str(d.state.Elements[d.ids[0]]["x-frameId"]) {
			continue
		}
		b := ui.Rect{X: n.Box[0], Y: n.Box[1], W: n.Box[2], H: n.Box[3]}
		if _, ok := rects[id]; !ok {
			peers = append(peers, id)
		}
		rects[id] = mergeBounds(rects[id], b)
		if text && id == n.ID {
			if y, ok := e.baseline(n); ok {
				set.axes[1].add(snapGoal{delta: y - baseline, at: y, from: b.X, to: b.X + b.W, kind: snapRow, source: id})
			}
		}
	}
	for axis := range 2 {
		a := &set.axes[axis]
		b := spanOf(from, axis)
		size := b.hi - b.lo
		start, end := b.lo, b.hi
		side := d.side(axis)
		if !moving {
			if side == 0 {
				continue
			}
			if side == -1 {
				end = start
			} else {
				start = end
			}
		}
		add := func(x, lo, hi float32, k snapKind, id string) {
			if !enabled(k) {
				return
			}
			a.add(snapGoal{delta: x - start, at: x, from: lo, to: hi, kind: k, source: id})
			if moving {
				a.add(snapGoal{delta: x - (start+end)/2, at: x, from: lo, to: hi, kind: k, source: id})
				a.add(snapGoal{delta: x - end, at: x, from: lo, to: hi, kind: k, source: id})
			}
		}
		span, length := d.tr.w, d.tr.h
		g := e.guides[e.cv.Navigator.Scene]
		guides := g.x
		if axis == 1 {
			span, length = d.tr.h, d.tr.w
			guides = g.y
		}
		if e.rulers.Peek() {
			for _, goal := range guides {
				add(goal, 0, length, snapManual, "")
			}
		}
		for _, goal := range []float32{0, span / 2, span} {
			add(goal, 0, length, snapPage, "")
		}
		if safe := float32(orInt(pref.Margin, 32)); safe*2 < span {
			add(safe, safe, length-safe, snapMargin, "")
			add(span-safe, safe, length-safe, snapMargin, "")
		}
		var sorted []snapSpan
		for _, id := range peers {
			o := spanOf(rects[id], axis)
			o.id = id
			for _, z := range []float32{o.lo, (o.lo + o.hi) / 2, o.hi} {
				add(z, o.cross, o.end, snapObject, id)
			}
			if !moving && enabled(snapLength) {
				diff := float32(side) * (o.hi - o.lo - size)
				a.add(snapGoal{delta: diff, at: start + diff, from: o.cross, to: o.end, kind: snapLength, distance: o.hi - o.lo, source: id, measures: [2][2]float32{{o.lo, o.hi}, {b.lo + min(float32(side), 0)*-diff, b.hi + max(float32(side), 0)*diff}}})
			}
			if moving && enabled(snapGap) {
				sorted = append(sorted, o)
			}
		}
		slices.SortStableFunc(sorted, func(u, v snapSpan) int { return cmp.Compare(u.lo, v.lo) })
		// Each adjacent pair offers the midpoint and the two outside slots.
		for i := 1; i < len(sorted); i++ {
			l, r := sorted[i-1], sorted[i]
			gap := r.lo - l.hi
			cross, stop := max(l.cross, r.cross), min(l.end, r.end)
			if gap <= 0 || cross >= stop {
				continue
			}
			equal := func(left, dist, a1, a2 float32) {
				a.add(snapGoal{delta: left - b.lo, at: left, kind: snapGap, distance: dist, from: cross, to: stop, source: l.id, measures: [2][2]float32{{a1, a1 + dist}, {a2, a2 + dist}}})
			}
			if gap > size {
				half := (gap - size) / 2
				equal(l.hi+half, half, l.hi, r.lo-half)
			}
			equal(l.lo-gap-size, gap, l.lo-gap, l.hi)
			equal(r.hi+gap, gap, l.hi, r.hi)
		}
		slices.SortStableFunc(a.goals, func(a, b snapGoal) int { return cmp.Compare(a.delta, b.delta) })
	}
	return set
}
func (a *snapAxis) add(v snapGoal) { a.goals = append(a.goals, v) }
func priority(k snapKind) int {
	switch k {
	case snapManual:
		return 0
	case snapRow, snapLength, snapPort, snapGap:
		return 1
	case snapObject:
		return 2
	case snapGrid:
		return 4
	}
	return 3
}

func (a *snapAxis) solve(v, scale, reach, grid, origin, cross, end float32) float32 {
	ok := func(g snapGoal) bool { return g.kind != snapGap || cross < g.to && end > g.from }
	enter, release := reach/scale, reach*1.8/scale
	var best snapGoal
	errorMax := enter + 1/scale
	valid := false
	test := func(g snapGoal) {
		dist := abs32(g.delta - v)
		tie := abs32(dist-errorMax)*scale <= .35
		if dist <= enter && ok(g) && (!valid || !tie && dist < errorMax || tie && priority(g.kind) < priority(best.kind)) {
			best, errorMax, valid = g, dist, true
		}
	}
	i := sort.Search(len(a.goals), func(i int) bool { return a.goals[i].delta >= v-enter })
	for ; i < len(a.goals) && a.goals[i].delta <= v+enter; i++ {
		test(a.goals[i])
	}
	if grid > 0 {
		target := grid * float32(math.Round(float64((origin+v)/grid)))
		test(snapGoal{delta: target - origin, at: target, from: cross - 8, to: end + 8, kind: snapGrid})
	}
	if a.active && ok(a.held) {
		dist := abs32(a.held.delta - v)
		if dist <= release && (!valid || dist <= errorMax+2/scale) {
			return a.held.delta
		}
	}
	a.active, a.held = valid, best
	if valid {
		return best.delta
	}
	return v
}
func (e *nativeEditor) snapDrag(d *editGesture, dx, dy float32, mods ui.Modifiers, ratio bool) (float32, float32) {
	if !e.snap.Peek() || mods&ui.Alt != 0 {
		if d.snaps != nil {
			for i := range 2 {
				d.snaps.axes[i].active = false
			}
		}
		return dx, dy
	}
	if d.snaps == nil {
		d.snaps = e.buildSnaps(d)
	}
	g := d.snaps
	tr := d.tr
	raw := [2]float32{dx / tr.k, dy / tr.k}
	u := raw
	b := d.startRect()
	for axis := range 2 {
		a := &g.axes[axis]
		if d.mode == "size" && d.side(axis) == 0 || d.mode == "move" && mods&ui.Shift != 0 && raw[axis] == 0 {
			a.active = false
			continue
		}
		src := spanOf(b, axis)
		origin := src.lo
		if d.mode == "size" && d.side(axis) > 0 {
			origin = src.hi
		}
		u[axis] = a.solve(raw[axis], tr.k, g.reach, g.grid, origin, src.cross+raw[1-axis], src.end+raw[1-axis])
	}
	if d.mode == "size" && ratio && d.side(0) != 0 && d.side(1) != 0 && b.W > 0 && b.H > 0 {
		sx, sy := float32(d.side(0)), float32(d.side(1))
		axis := 0
		if abs32(raw[1]/b.H) > abs32(raw[0]/b.W) {
			axis = 1
		}
		if axis == 0 {
			u[1] = sx * sy * u[0] * b.H / b.W
		} else {
			u[0] = sx * sy * u[1] * b.W / b.H
		}
		a := &g.axes[1-axis]
		if abs32(a.held.delta-u[1-axis])*tr.k > .1 {
			a.active = false
		}
	}
	return u[0] * tr.k, u[1] * tr.k
}

func (e *nativeEditor) dragBadge(p *ui.Painter, r ui.Rect, at ui.Point, label string, bg s.Color) {
	if label == "" {
		return
	}
	w := min(r.W-10, float32(18+len([]rune(label))*8))
	if w < 35 {
		return
	}
	x, y := at.X+18, at.Y+21
	if x+w+4 > r.X+r.W {
		x = at.X - w - 18
	}
	if y+27 > r.Y+r.H {
		y = at.Y - 42
	}
	box := ui.Rect{X: max(r.X+3, min(x, r.X+r.W-w-3)), Y: max(r.Y+3, min(y, r.Y+r.H-27)), W: w, H: 24}
	p.Fill(box, bg, 7)
	e.renderer.Label(p, box, label, 12, 550, s.RGB(255, 255, 255), "center")
}
func (e *nativeEditor) paintSnap(p *ui.Painter, tr canvasTransform, r, b ui.Rect, ink s.Color) {
	d := e.drag
	if d == nil || !d.moved || d.mode == "pan" {
		return
	}
	if d.snaps != nil {
		for axis, a := range d.snaps.axes {
			if !a.active {
				continue
			}
			v := a.held
			from := spanOf(b, axis)
			point := func(u, w float32) ui.Point {
				if axis == 0 {
					return tr.point(u, w)
				}
				return tr.point(w, u)
			}
			start, stop := point(v.at, v.from), point(v.at, v.to)
			if v.kind != snapGap && v.kind != snapLength {
				if axis == 0 {
					p.Line(start.X, min(from.cross, start.Y)-5, start.X, max(from.end, stop.Y)+5, 1.3, ink)
				} else {
					p.Line(min(from.cross, start.X)-5, start.Y, max(from.end, stop.X)+5, start.Y, 1.3, ink)
				}
				continue
			}
			for j, pair := range v.measures {
				cross := v.from + (v.to-v.from)/2
				if v.kind == snapLength && j == 1 {
					if axis == 0 {
						cross = (from.cross - tr.y - 10) / tr.k
					} else {
						cross = (from.cross - tr.x - 10) / tr.k
					}
				}
				u, w := point(pair[0], cross), point(pair[1], cross)
				drawSegment(p, u.X, u.Y, w.X, w.Y, 1.25, ink)
				for _, sign := range []float32{-1, 1} {
					dx, dy := float32(5), sign*4
					if axis == 1 {
						dx, dy = dy, dx
					}
					drawSegment(p, u.X, u.Y, u.X+dx, u.Y+dy, 1.4, ink)
					drawSegment(p, w.X, w.Y, w.X-dx, w.Y-dy, 1.4, ink)
				}
				label := e.h.prefs.T("snapSpacingLabel")
				if v.kind == snapLength {
					label = e.h.prefs.T("snapSizeLabel")
				}
				mid := ui.Point{X: (u.X+w.X)/2 - 50, Y: (u.Y+w.Y)/2 - 49}
				e.dragBadge(p, r, mid, fmt.Sprintf("%s %.1f", label, v.distance), s.RGB(175, 45, 110))
			}
		}
	}
	var label string
	first := O{}
	if len(d.ids) > 0 {
		first = d.patches[d.ids[0]]
	}
	switch d.mode {
	case "move":
		x, y := (b.X-tr.x)/tr.k, (b.Y-tr.y)/tr.k
		before := d.startRect()
		label = fmt.Sprintf("X %.1f  Y %.1f    Δ %.1f, %.1f", x, y, x-before.X, y-before.Y)
		if d.copying {
			label = e.h.prefs.T("manualCopy") + "   " + label
		}
	case "size":
		w, h := b.W/tr.k, b.H/tr.k
		if len(d.ids) == 1 && first["w"] != nil {
			w, h = float32(store.Num(first["w"], 0)), float32(store.Num(first["h"], 0))
		}
		label = fmt.Sprintf("%.1f × %.1f    %.2f ∶ 1", w, h, w/max(.001, h))
	case "turn":
		label = fmt.Sprintf("%.1f°", store.Num(first["rotateZ"], 0))
	case "guide", "marquee":
		if d.mode == "guide" {
			pos := d.tr.local(d.pt.X, d.pt.Y)
			v := pos.X
			if d.dir == "y" {
				v = pos.Y
			}
			label = fmt.Sprintf("%s %.1f", strings.ToUpper(d.dir), v)
		} else {
			label = fmt.Sprintf("%.1f × %.1f", d.marquee().W/tr.k, d.marquee().H/tr.k)
		}
	}
	e.dragBadge(p, r, ui.Point{X: r.X + d.pt.X, Y: r.Y + d.pt.Y}, label, s.RGBA(27, 33, 47, .94))
}
