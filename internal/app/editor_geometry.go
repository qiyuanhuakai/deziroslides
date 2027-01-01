package app

import (
	"fmt"
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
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
	h := e.frame.Hit(pt.X, pt.Y, 5/tr.k, func(n *stage.Node) bool { return e.insidePicture(n, pt.X, pt.Y) })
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
		if n.Master || n.ComparisonOnly || e.inTime() && n.Alpha <= .002 {
			continue
		}
		if slices.Contains(ids, n.ID) || slices.Contains(ids, e.member(n.ID, state)) {
			n = e.interactionNode(n)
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
		cur := g.cursor
		if n != nil && g.d != "turn" && n.Kind != "edge" {
			a, b := n.Point(n.Width/2, n.Height/2)
			dx, dy := g.x-.5, g.y-.5
			x, y := n.Point(n.Width/2+dx, n.Height/2+dy)
			cur = orientedCursor(x-a, y-b)
		}
		out = append(out, grip{pt, g.d, cur})
	}
	return out
}
func (e *nativeEditor) handles(tr canvasTransform) (ui.Rect, []grip) {
	box, node := e.selectedBox(tr, e.selection)
	if e.cv.ReadOnly || len(e.selection) == 0 {
		return box, nil
	}
	state := e.stateAt()
	uniform := false
	for _, id := range e.selection {
		if d, ok := e.controlFor(id, "x"); ok && d.Kind == "diagram" {
			return box, nil
		}
		o := state.Elements[id]
		if o == nil || o["x-locked"] == true || o["type"] == "edge" || o["x-plane"] == true {
			return box, nil
		}
		if o["type"] == "group" {
			uniform = true
		}
	}
	grips := handles(tr, box, node, true, len(e.selection) == 1)
	pad := float32(5.6)
	if e.h.prefs.Metrics().Touch {
		pad += 2
	}
	if len(e.selection) > 1 {
		p := [4]ui.Point{{X: box.X, Y: box.Y}, {X: box.X + box.W, Y: box.Y}, {X: box.X + box.W, Y: box.Y + box.H}, {X: box.X, Y: box.Y + box.H}}
		outsetGrips(grips, p, pad+1)
	} else if node != nil && node.Kind == "text" {
		outsetGrips(grips, nodeCorners(tr, node), pad)
	}
	if uniform {
		grips = slices.DeleteFunc(grips, func(g grip) bool { return len(g.dir) == 1 })
	}
	return box, grips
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

func prepareProjection(plan *store.Plan, hardware bool, free uint64) bool {
	if !hardware || plan == nil || free != 0 && free < 128<<20 {
		return false
	}
	for i := range plan.Steps {
		if len(plan.Steps[i].Motion) > 0 {
			return true
		}
	}
	return false
}

func (e *nativeEditor) paint(p *ui.Painter, r ui.Rect) {
	noteEditorSize(r.W, r.H, p.Scale(), e.h.show != nil)
	e.scaleDPI = p.Scale()
	e.gpu.observe(p)
	// First-page motion is available before the rest of the document.
	// Keep driver preparation off the UI and overlap it with indexing.
	if e.cv.Navigator.Indexing && prepareProjection(e.cv.Plan, e.gpu.info.Hardware, e.gpu.info.Free) && resource.Shared.PrefetchOK() {
		if gpu, ok := any(p).(interface{ PrepareProjection() }); ok {
			gpu.PrepareProjection()
		}
	}
	if e.perf != nil && e.perf.active {
		defer e.startPaint()()
	}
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
	e.renderer.Paint(p, sheet, e.liveFrame())
	if e.inTime() && !e.previewing.Peek() && e.drag == nil && e.frame.EditFrame != nil {
		e.clock.drawn = drawnMoment{e.clock.address, e.cv.Revision, e.clock.ms, e.frame}
	}
	if c := &e.clock; c.enabled && !c.stats.queued.IsZero() {
		c.stats.LastDrawLagUS = time.Since(c.stats.queued).Microseconds()
		c.stats.queued = time.Time{}
	}
	if e.previewing.Peek() {
		return
	}
	if e.follow != nil {
		e.drawFollow(p, tr, r, accent)
		return
	}
	if e.h.shell.Navigation.Peek() == "linksNav" {
		e.drawLinks(p, tr, accent)
	}
	if g := e.clock.ghost; g != nil && g.hasBox && e.inTime() && len(e.selection) == 0 && slices.Contains(e.clock.focus, g.id) {
		for i, pt := range g.corners {
			next := g.corners[(i+1)%4]
			dashed(p, tr.point(pt.X, pt.Y), tr.point(next.X, next.Y), accent, 1.35)
		}
	}
	if t := e.seq; t != nil && t.active() && t.drawScene(p, tr, accent) {
		return
	}
	if e.rulers.Peek() {
		e.paintGuides(p, tr, r, stroke, accent)
	}
	if d := e.editingSource(); d != nil {
		if n := d.shown; n != nil && !d.writing {
			partBorder(p, tr, n, ui.Rect{W: n.Width, H: n.Height}, accent, false)
		}
		return
	}
	if e.crop != nil {
		e.paintCrop(p, tr, accent)
		return
	}
	if b := e.brush; b != nil && b.rangeDraft != nil {
		b.rangeDraft.paintSelection(p, tr, accent)
		return
	}
	if e.text != nil {
		e.text.paintSelection(p, tr, accent)
		return
	}
	if e.part != nil {
		e.paintPart(p, tr, accent)
		return
	}
	if n := e.selectedChart(); n != nil {
		e.paintChartAdd(p, tr, n, accent)
	}
	e.paintMembers(p, tr, accent)
	b, g := e.handles(tr)
	wire := false
	if len(e.selection) == 1 {
		if n := e.frame.ByID(e.selection[0]); n != nil {
			wire = n.Kind == "edge"
		}
	}
	if b.W > 0 && !wire {
		positions := map[string]ui.Point{}
		for _, pt := range g {
			positions[pt.dir] = pt.Point
		}
		if len(g) < 4 {
			p.Border(b, accent, 1.5, 0)
		} else {
			for _, edge := range [][2]string{{"nw", "ne"}, {"ne", "se"}, {"sw", "se"}, {"sw", "nw"}} {
				a, b := positions[edge[0]], positions[edge[1]]
				if len(e.selection) > 1 {
					dashed(p, a, b, accent, 1.15)
				} else {
					drawSegment(p, a.X, a.Y, b.X, b.Y, 3.2, s.RGBA(255, 255, 255, .66))
					drawSegment(p, a.X, a.Y, b.X, b.Y, 1.65, accent)
				}
			}
			if to, ok := positions["turn"]; ok {
				from := positions["n"]
				if _, ok := positions["n"]; !ok {
					lo, hi := positions["nw"], positions["ne"]
					from = ui.Point{X: (lo.X + hi.X) * .5, Y: (lo.Y + hi.Y) * .5}
				}
				drawSegment(p, from.X, from.Y, to.X, to.Y, 1.2, accent)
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
	e.paintShapeTools(p, tr, accent)
	if f := e.film; f != nil {
		f.paint(p, tr, accent)
	}
	if d := e.drag; d != nil && (d.mode == "marquee" || d.mode == "placeText") && d.moved {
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
	e.paintSnap(p, tr, r, b, snap)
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
