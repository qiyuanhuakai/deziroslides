package app

import (
	"cmp"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (e *nativeEditor) objectName(id string) string {
	o := e.stateAt().Elements[id]
	label := cmp.Or(store.Str(o["name"]), objectName(o), id)
	if s := []rune(label); len(s) > 36 {
		label = string(s[:35]) + "…"
	}
	if label != id {
		label += "  ·  " + id
	}
	return label
}

func (e *nativeEditor) choicesAt(filter func(*stage.Node) bool) []string {
	var ids []string
	if e.frame == nil {
		return nil
	}
	state := e.stateAt()
	seen := map[string]bool{}
	for _, n := range e.frame.Nodes {
		if n.Master || n.ComparisonOnly || n.Alpha < .01 || !filter(n) {
			continue
		}
		id := e.member(n.ID, state)
		if id == "" || seen[id] {
			continue
		}
		ids = append(ids, id)
		seen[id] = true
	}
	return ids
}
func (e *nativeEditor) objectsAt(x, y float32) []string {
	tr := e.tr()
	at := tr.local(x, y)
	ids := e.choicesAt(func(n *stage.Node) bool { return n.On(at.X, at.Y, 4/tr.k) && e.insidePicture(n, at.X, at.Y) })
	slices.Reverse(ids)
	return ids
}

func (e *nativeEditor) cycleObject(back bool) bool {
	ids := e.choicesAt(func(*stage.Node) bool { return true })
	if len(ids) == 0 {
		return false
	}
	i := -1
	if len(e.selection) > 0 {
		i = slices.Index(ids, e.selection[len(e.selection)-1])
	}
	if back {
		i = (max(i, 0) + len(ids) - 1) % len(ids)
	} else {
		i = (i + 1) % len(ids)
	}
	e.choose([]string{ids[i]})
	e.plane.Focus()
	return true
}

func nodeCorners(tr canvasTransform, n *stage.Node) [4]ui.Point {
	if n.Kind == "edge" || n.Width <= 0 || n.Height <= 0 {
		b := tr.rect(n.Box)
		return [4]ui.Point{{X: b.X, Y: b.Y}, {X: b.X + b.W, Y: b.Y}, {X: b.X + b.W, Y: b.Y + b.H}, {X: b.X, Y: b.Y + b.H}}
	}
	point := func(x, y float32) ui.Point { return tr.point(n.Point(x, y)) }
	return [4]ui.Point{point(0, 0), point(n.Width, 0), point(n.Width, n.Height), point(0, n.Height)}
}

// Keep handles off the first and last glyphs. Offset the decoration in
// screen space, with a short miter even for a foreshortened text plane.
func outsetQuad(points [4]ui.Point, pad float32) [4]ui.Point {
	q := points
	unit := func(x, y float32) (float32, float32) {
		d := max(.01, float32(math.Hypot(float64(x), float64(y))))
		return x / d, y / d
	}
	for i, pt := range points {
		a, b := points[(i+3)%4], points[(i+1)%4]
		ax, ay := unit(pt.X-a.X, pt.Y-a.Y)
		bx, by := unit(pt.X-b.X, pt.Y-b.Y)
		k := pad / float32(math.Sqrt(float64(max(.3, 1-(ax*bx+ay*by)*(ax*bx+ay*by)))))
		q[i] = ui.Point{X: pt.X + (ax+bx)*k, Y: pt.Y + (ay+by)*k}
	}
	return q
}
func outsetGrips(list []grip, q [4]ui.Point, pad float32) {
	p := outsetQuad(q, pad)
	for i, v := range list {
		a, b := 0, 0
		switch v.dir {
		case "nw":
		case "ne":
			a, b = 1, 1
		case "se":
			a, b = 2, 2
		case "sw":
			a, b = 3, 3
		case "n", "turn":
			b = 1
		case "e":
			a, b = 1, 2
		case "s":
			a, b = 2, 3
		case "w":
			a = 3
		default:
			continue
		}
		list[i].X += ((p[a].X - q[a].X) + (p[b].X - q[b].X)) * .5
		list[i].Y += ((p[a].Y - q[a].Y) + (p[b].Y - q[b].Y)) * .5
	}
}
func dashed(p *ui.Painter, a, b ui.Point, ink s.Color, width float32) {
	n := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
	if n < .5 {
		return
	}
	ux, uy := (b.X-a.X)/n, (b.Y-a.Y)/n
	// Bound work even for an off-screen shape at high magnification.
	step := max(8, n/512)
	for k := float32(0); k < n; k += step {
		end := min(n, k+step*.58)
		drawSegment(p, a.X+ux*k, a.Y+uy*k, a.X+ux*end, a.Y+uy*end, width, ink)
	}
}

// Object outlines are inside the shared resize box. Color, stroke pattern and
// corner marks distinguish actual members from the transient hover target.
func (e *nativeEditor) paintMembers(p *ui.Painter, tr canvasTransform, ink s.Color) {
	if e.frame == nil || len(e.selection) == 0 && e.hover == "" {
		return
	}
	state := e.stateAt()
	atomic := len(e.selection) > 1 && e.selectedComponent(e.selection) != nil
	selected := map[string]bool{}
	for _, id := range e.selection {
		selected[id] = true
	}
	for _, n := range e.frame.Nodes {
		if n.Master || n.ComparisonOnly || n.Alpha < .01 {
			continue
		}
		id := e.member(n.ID, state)
		chosen := selected[id] || selected[n.ID]
		hot := !chosen && id != "" && id == e.hover && e.drag == nil
		if chosen && atomic || !chosen && !hot {
			continue
		}
		if n.Kind == "edge" {
			a := n.Path
			start := tr.point(a[0], a[1])
			path := new(ui.Path).MoveTo(start.X, start.Y)
			end := tr.point(a[4], a[5])
			if len(n.Route) > 0 {
				for _, v := range n.Route {
					q := tr.point(v[0], v[1])
					path.LineTo(q.X, q.Y)
				}
				path.LineTo(end.X, end.Y)
			} else {
				v := tr.point(a[2], a[3])
				path.QuadTo(v.X, v.Y, end.X, end.Y)
			}
			tint := ink
			tint.A = 51
			if hot {
				tint = s.RGBA(129, 148, 174, .18)
			}
			p.StrokePath(path, 6+tr.k*float32(store.Num(n.Style["strokeWidth"], 3)), tint)
			continue
		}
		if chosen && len(e.selection) == 1 && selected[n.ID] {
			continue
		}
		points := nodeCorners(tr, e.interactionNode(n))
		if n.Kind == "text" {
			points = outsetQuad(points, 1.9)
		}
		col := ink
		if id != "" && id == e.keyObject {
			col = s.RGB(235, 139, 34)
		}
		if chosen && n.Kind != "edge" {
			tint := col
			tint.A = 24
			path := new(ui.Path).MoveTo(points[0].X, points[0].Y)
			for _, at := range points[1:] {
				path.LineTo(at.X, at.Y)
			}
			p.FillPath(path.Close(), tint)
		}
		for i, a := range points {
			b := points[(i+1)%4]
			if hot {
				col = s.RGBA(129, 148, 174, .88)
				dashed(p, a, b, col, 1.05)
			} else {
				drawSegment(p, a.X, a.Y, b.X, b.Y, 2.7, s.RGBA(255, 255, 255, .43))
				drawSegment(p, a.X, a.Y, b.X, b.Y, 1.45, col)
			}
		}
		if chosen {
			for _, at := range points {
				r := ui.Rect{X: at.X - 2.5, Y: at.Y - 2.5, W: 5, H: 5}
				p.Fill(r, col, 1)
				p.Border(r, s.RGBA(255, 255, 255, .9), .8, 1)
			}
		}
	}
}

func orientedCursor(dx, dy float32) s.CursorShape {
	a := math.Atan2(float64(dy), float64(dx))
	i := (int(math.Round(a*4/math.Pi)) + 8) % 4
	return []s.CursorShape{s.CursorResizeEW, s.CursorResizeNWSE, s.CursorResizeNS, s.CursorResizeNESW}[i]
}

// Painter.Line is only for axis-aligned rules. A tilted resize box,
// insertion point or segment needs a stroked vector path.
func drawSegment(p *ui.Painter, x, y, u, v, width float32, ink s.Color) {
	if abs32(x-u) < .001 || abs32(y-v) < .001 {
		p.Line(x, y, u, v, width, ink)
		return
	}
	p.StrokePath(new(ui.Path).MoveTo(x, y).LineTo(u, v), width, ink)
}
