package main

import (
	"fmt"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type canvasTransform struct{ x, y, k, w, h float32 }

func (tr canvasTransform) point(x, y float32) ui.Point {
	return ui.Point{X: tr.x + x*tr.k, Y: tr.y + y*tr.k}
}
func (tr canvasTransform) local(x, y float32) ui.Point {
	return ui.Point{X: (x - tr.x) / tr.k, Y: (y - tr.y) / tr.k}
}
func (tr canvasTransform) rect(b [4]float32) ui.Rect {
	return ui.Rect{X: tr.x + b[0]*tr.k, Y: tr.y + b[1]*tr.k, W: b[2] * tr.k, H: b[3] * tr.k}
}

// Keep a fitted slide clear of the zoom strip even on a touch display.
func (e *nativeEditor) barInset() float32 { return e.h.prefs.Metrics().Control + 21 }
func (e *nativeEditor) transform(w, h float32) canvasTransform {
	width, height := float32(1280), float32(720)
	if f := e.frame; f != nil {
		width, height = f.Width, f.Height
	}
	pad := float32(26)
	if e.rulers.Peek() {
		pad += 14
	}
	body := max(60, h-e.barInset())
	k := max(.01, min((w-2*pad)/width, (body-2*pad)/height)) * e.pan.scale
	return canvasTransform{(w-width*k)/2 + e.pan.x, (body-height*k)/2 + e.pan.y, k, width, height}
}
func (e *nativeEditor) tr() canvasTransform { r := e.plane.Bounds(); return e.transform(r.W, r.H) }
func (e *nativeEditor) setPan(v editorZoom) {
	v.scale = max(.1, min(10, v.scale))
	e.pan = v
	tr := e.tr()
	r := e.plane.Bounds()
	dx, dy := max(0, (tr.w*tr.k-r.W)/2+40), max(0, (tr.h*tr.k-r.H+e.barInset())/2+40)
	v.x = min(dx, max(-dx, v.x))
	v.y = min(dy, max(-dy, v.y))
	e.pan = v
	e.display.Set(v)
	e.repaint()
}
func (e *nativeEditor) zoom(f, x, y float32) {
	tr := e.tr()
	pt := tr.local(x, y)
	z := e.pan
	z.scale = min(10, max(.1, z.scale*f))
	e.pan = z
	after := e.tr().point(pt.X, pt.Y)
	z.x += x - after.X
	z.y += y - after.Y
	e.setPan(z)
}
func insideRect(b ui.Rect, x, y float32) bool {
	return x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H
}
func mergeBounds(a, b ui.Rect) ui.Rect {
	if a.W == 0 && a.H == 0 {
		return b
	}
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}
func ownerOf(id string, state store.State) string {
	if state.Elements[id] == nil {
		return ""
	}
	for j := 0; j < 64; j++ {
		parent := store.Str(state.Elements[id]["parentId"])
		if parent == "" || state.Elements[parent] == nil || state.Elements[parent]["x-plane"] == true {
			return id
		}
		id = parent
	}
	return id
}
func (e *nativeEditor) hit(x, y float32) (stage.Hit, string) {
	if e.frame == nil {
		return stage.Hit{}, ""
	}
	tr := e.tr()
	pt := tr.local(x, y)
	h := e.frame.Hit(pt.X, pt.Y, 5/tr.k, nil)
	if h.Pane != nil {
		return h, ""
	}
	return h, e.member(h.ID(), e.stateAt())
}
func (e *nativeEditor) selectedBox(tr canvasTransform, ids []string) (ui.Rect, *stage.Node) {
	var box ui.Rect
	var current *stage.Node
	if e.frame == nil || len(ids) == 0 {
		return box, nil
	}
	state := e.stateAt()
	for _, n := range e.frame.Nodes {
		if n.Master {
			continue
		}
		if slices.Contains(ids, n.ID) || slices.Contains(ids, e.member(n.ID, state)) {
			if len(ids) == 1 && ids[0] == n.ID {
				current = n
			}
			box = mergeBounds(box, tr.rect(n.Box))
		}
	}
	return box, current
}

var grips = []struct {
	d      string
	x, y   float32
	cursor s.CursorShape
}{
	{"nw", 0, 0, s.CursorResizeNWSE}, {"ne", 1, 0, s.CursorResizeNESW}, {"sw", 0, 1, s.CursorResizeNESW}, {"se", 1, 1, s.CursorResizeNWSE},
	{"n", .5, 0, s.CursorResizeNS}, {"e", 1, .5, s.CursorResizeEW}, {"s", .5, 1, s.CursorResizeNS}, {"w", 0, .5, s.CursorResizeEW},
	{"turn", .5, 0, s.CursorGrab},
}

type grip struct {
	ui.Point
	dir    string
	cursor s.CursorShape
}

func handles(tr canvasTransform, b ui.Rect, n *stage.Node, resize, rotate bool) []grip {
	if b.W <= 0 || b.H <= 0 {
		return nil
	}
	var out []grip
	for _, g := range grips {
		if g.d == "turn" && !rotate || g.d != "turn" && !resize {
			continue
		}
		if (g.d == "e" || g.d == "w") && b.H < 32 || (g.d == "n" || g.d == "s") && b.W < 32 {
			continue
		}
		pt := ui.Point{X: b.X + g.x*b.W, Y: b.Y + g.y*b.H}
		if n != nil && n.Kind != "edge" {
			u, v := n.Point(g.x*n.Width, g.y*n.Height)
			pt = tr.point(u, v)
		}
		if g.d == "turn" {
			dx, dy := pt.X-b.X-b.W/2, pt.Y-b.Y-b.H/2
			length := max(.001, float32(math.Hypot(float64(dx), float64(dy))))
			pt.X += dx * 22 / length
			pt.Y += dy * 22 / length
		}
		out = append(out, grip{pt, g.d, g.cursor})
	}
	return out
}
func (e *nativeEditor) handles(tr canvasTransform) (ui.Rect, []grip) {
	box, node := e.selectedBox(tr, e.selection)
	if e.cv.ReadOnly || len(e.selection) == 0 {
		return box, nil
	}
	state := e.stateAt()
	resize, rotate := true, len(e.selection) == 1
	for _, id := range e.selection {
		o := state.Elements[id]
		if o == nil || o["x-locked"] == true || o["type"] == "edge" || o["x-plane"] == true {
			return box, nil
		}
		if o["type"] == "group" {
			resize = false
			rotate = false
		}
	}
	return box, handles(tr, box, node, resize, rotate)
}
func (e *nativeEditor) gripAt(x, y float32) grip {
	box, g := e.handles(e.tr())
	radius := float32(8)
	if e.h.prefs.Metrics().Touch {
		radius = 18
		// Leave the center of small objects available for moving.
		if x > box.X && x < box.X+box.W && y > box.Y && y < box.Y+box.H {
			radius = min(radius, max(8, min(box.W, box.H)*.33))
		}
	}
	best := radius * radius
	var match grip
	for _, pt := range g {
		if d := (pt.X-x)*(pt.X-x) + (pt.Y-y)*(pt.Y-y); d < best {
			match = pt
			best = d
		}
	}
	return match
}

// The rich text editor owns the glyphs while it is open. Retain the
// shape and its background, and keep the sampled frame intact for hits,
// cancellation and exports. A scaled or rotated label can extend beyond
// the editor's bounds, so covering it with a field is not sufficient.
func (e *nativeEditor) canvasFrame() *stage.Delta {
	if e.text == nil || e.frame == nil || e.text.scene != e.h.sceneID {
		return e.frame
	}
	for i, n := range e.frame.Nodes {
		if n.ID == e.text.id && !n.Master {
			view, node := *e.frame, *n
			view.Nodes = slices.Clone(view.Nodes)
			node.Text, node.SourceText, node.Motion = "", "", nil
			view.Nodes[i] = &node
			return &view
		}
	}
	return e.frame
}

func (e *nativeEditor) paint(p *ui.Painter, r ui.Rect) {
	tr := e.transform(r.W, r.H)
	tr.x += r.X
	tr.y += r.Y
	palette := e.cv.Theme
	base, stroke, accent := s.Hex(palette.Background), s.Hex(palette.Border), s.Hex(palette.Accent)
	p.Fill(r, base, 0)
	dot := stroke
	dot.A = 128
	for x := r.X + 14; x < r.X+r.W; x += 24 {
		for y := r.Y + 12; y < r.Y+r.H; y += 24 {
			if x < tr.x || y < tr.y || x > tr.x+tr.k*tr.w || y > tr.y+tr.k*tr.h {
				p.Fill(ui.Rect{X: x, Y: y, W: 1.7, H: 1.7}, dot, .8)
			}
		}
	}
	if e.frame == nil {
		return
	}
	sheet := ui.Rect{X: tr.x, Y: tr.y, W: tr.w * tr.k, H: tr.h * tr.k}
	p.Fill(ui.Rect{X: sheet.X - 4, Y: sheet.Y - 2, W: sheet.W + 8, H: sheet.H + 8}, s.RGBA(15, 28, 46, .055), 5)
	p.Fill(ui.Rect{X: sheet.X - 1, Y: sheet.Y - 1, W: sheet.W + 2, H: sheet.H + 2}, stroke, 1)
	e.renderer.Paint(p, sheet, e.canvasFrame())
	if e.previewing.Peek() {
		return
	}
	if e.rulers.Peek() {
		e.paintGuides(p, tr, r, stroke, accent)
	}
	if e.text != nil {
		return
	}
	if e.hover != "" && !slices.Contains(e.selection, e.hover) {
		b, _ := e.selectedBox(tr, []string{e.hover})
		if b.W > 0 {
			c := accent
			c.A = 144
			p.Border(b, c, 1, 0)
		}
	}
	b, g := e.handles(tr)
	if b.W > 0 {
		positions := map[string]ui.Point{}
		for _, pt := range g {
			positions[pt.dir] = pt.Point
		}
		if len(g) < 4 {
			p.Border(b, accent, 1.5, 0)
		} else {
			for _, edge := range [][2]string{{"nw", "ne"}, {"ne", "se"}, {"sw", "se"}, {"sw", "nw"}} {
				a, b := positions[edge[0]], positions[edge[1]]
				p.Line(a.X, a.Y, b.X, b.Y, 1.45, accent)
			}
			if to, ok := positions["turn"]; ok {
				from := positions["n"]
				if _, ok := positions["n"]; !ok {
					from = ui.Point{X: b.X + b.W/2, Y: b.Y}
				}
				p.Line(from.X, from.Y, to.X, to.Y, 1.2, accent)
			}
			for _, pt := range g {
				size := float32(9)
				if pt.dir == "turn" {
					size = 11
				}
				if e.h.prefs.Metrics().Touch {
					size += 4
				}
				r := ui.Rect{X: pt.X - size/2, Y: pt.Y - size/2, W: size, H: size}
				p.Fill(r, s.RGB(255, 255, 255), size/2)
				p.Border(r, accent, 1.65, size/2)
			}
		}
	}
	if d := e.drag; d != nil && d.mode == "marquee" && d.moved {
		box := d.marquee()
		box.X += r.X
		box.Y += r.Y
		glow := accent
		glow.A = 34
		p.Fill(box, glow, 1)
		p.Border(box, accent, 1, 1)
	}
	snap := s.RGB(236, 64, 138)
	for _, x := range e.snapped.x {
		pt := tr.point(x, 0)
		p.Line(pt.X, sheet.Y, pt.X, sheet.Y+sheet.H, 1, snap)
	}
	for _, y := range e.snapped.y {
		pt := tr.point(0, y)
		p.Line(sheet.X, pt.Y, sheet.X+sheet.W, pt.Y, 1, snap)
	}
}
func (e *nativeEditor) paintGuides(p *ui.Painter, tr canvasTransform, r ui.Rect, stroke, accent s.Color) {
	g := e.guides[e.cv.Navigator.Scene]
	for _, v := range g.x {
		x := tr.x + v*tr.k
		p.Line(x, r.Y, x, r.Y+r.H, 1, accent)
	}
	for _, v := range g.y {
		y := tr.y + v*tr.k
		p.Line(r.X, y, r.X+r.W, y, 1, accent)
	}
	face := s.Hex(e.cv.Theme.Background)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 21}, face, 0)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 21, H: r.H}, face, 0)
	p.Line(r.X, r.Y+21, r.X+r.W, r.Y+21, 1, stroke)
	p.Line(r.X+21, r.Y, r.X+21, r.Y+r.H, 1, stroke)
	stride := float32(5)
	for stride*tr.k < 9 {
		stride *= 2
	}
	for axis := range 2 {
		length := tr.w
		if axis == 1 {
			length = tr.h
		}
		for i := 0; float32(i)*stride <= length; i++ {
			v := float32(i) * stride
			c := float32(4)
			if i%5 == 0 {
				c = 8
			}
			x, y := tr.x+v*tr.k, tr.y+v*tr.k
			if axis == 0 {
				p.Line(x, r.Y+21-c, x, r.Y+21, 1, stroke)
			} else {
				p.Line(r.X+21-c, y, r.X+21, y, 1, stroke)
			}
			if i%5 != 0 {
				continue
			}
			b := ui.Rect{X: x - 17, Y: r.Y, W: 34, H: 13}
			if axis == 1 {
				b = ui.Rect{X: r.X, Y: y - 14, W: 20, H: 13}
			}
			e.renderer.Label(p, b, fmt.Sprint(v), 10, 400, s.Hex(e.cv.Theme.Muted), "center")
		}
	}
}
