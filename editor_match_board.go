package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"math"
)

func canLinkObjects(a, b O) bool {
	return a != nil && b != nil && a["type"] != "edge" && a["type"] == b["type"] && a["shape"] == b["shape"] && (a["type"] != "image" || a["assetId"] == b["assetId"])
}

// Retain only the two sampled endpoint frames while the matching pane is
// open. Both pointer picking and the connector use their actual slide scale.
type linkPane struct {
	frame  *stage.Delta
	render *stage.Renderer
	box    ui.Rect
	tr     canvasTransform
}

func (q *linkPane) fit(b ui.Rect) {
	q.box = b
	w, h := q.frame.Width, q.frame.Height
	k := min(b.W/w, b.H/h)
	q.tr = canvasTransform{x: b.X + (b.W-w*k)/2, y: b.Y + (b.H-h*k)/2, k: k, w: w, h: h}
}
func (q *linkPane) hit(p ui.Point) string {
	if q.tr.k <= 0 || !insideRect(q.box, p.X, p.Y) {
		return ""
	}
	pt := q.tr.local(p.X, p.Y)
	hit := q.frame.Hit(pt.X, pt.Y, 2/q.tr.k, func(n *stage.Node) bool { return n.Kind != "edge" })
	if hit.Pane != nil {
		return ""
	}
	return hit.ID()
}
func (q *linkPane) outline(p *ui.Painter, id string, ink s.Color) (ui.Rect, bool) {
	if n := q.frame.ByID(id); n != nil && n.Alpha > .005 {
		b := q.tr.rect(n.Box)
		b.X -= 2
		b.Y -= 2
		b.W += 4
		b.H += 4
		p.Border(b, s.RGB(250, 252, 254), 3, 3)
		p.Border(b, ink, 1.7, 3)
		return b, true
	}
	return ui.Rect{}, false
}
func (d *editDialog) transitionCanvas(source, dest string, picked *inputValue, rev *ui.Signal[int], active func(string) string, link func(string, string)) {
	var panes [2]linkPane
	for i, id := range []string{source, dest} {
		plan, err := d.h.doc.Read().InspectScene(id)
		if err != nil {
			return
		}
		ev, err := stage.NewEvaluator(plan)
		if err != nil {
			return
		}
		index := 0
		if i == 0 {
			index = len(plan.Steps)
		}
		f, err := ev.Sample(index, math.Inf(1), nil)
		if err != nil || f.Width <= 0 || f.Height <= 0 || len(f.Panes) > 0 {
			return
		}
		_, renderer := stage.Select(plan, "stageNative")
		ui.OnCleanup(renderer.Release)
		panes[i] = linkPane{frame: &stage.Delta{Frame: *f}, render: renderer}
	}
	sourcePane, destPane := &panes[0], &panes[1]
	var board ui.Element
	var start, over string
	var at ui.Point
	board = ui.Box().Label(d.T("seqDragPair")).Style(s.Width(s.Fill), s.Height(155), s.NoShrink(true), s.Radius(5), s.Cursor(s.CursorCrosshair), s.Overflow(s.Clip)).
		Draw(func(p *ui.Painter, b ui.Rect) {
			gap := float32(21)
			width := (b.W - gap) / 2
			if width <= 0 {
				return
			}
			for i := range panes {
				q := &panes[i]
				q.fit(ui.Rect{X: b.X + float32(i)*(width+gap), Y: b.Y, W: width, H: b.H})
				q.render.Paint(p, q.box, q.frame)
			}
			ink := s.Hex(d.cv.Theme.Accent)
			from, to := picked.Peek(), active(picked.Peek())
			if start != "" {
				from, to = start, over
			}
			a, ok := sourcePane.outline(p, from, ink)
			cut, match := destPane.outline(p, to, ink)
			if !ok {
				return
			}
			z := ui.Point{X: cut.X, Y: cut.Y + cut.H*.5}
			if !match {
				if start == "" {
					return
				}
				z = at
			}
			u := ui.Point{X: a.X + a.W, Y: a.Y + a.H*.5}
			drawSegment(p, u.X, u.Y, z.X, z.Y, 3.2, s.RGB(250, 252, 254))
			drawSegment(p, u.X, u.Y, z.X, z.Y, 1.8, ink)
			drawSeqArrow(p, u, z, ink)
		}).OnPointer(func(e ui.PointerEvent) {
		box := board.Bounds()
		// Painter bounds are relative to the current clip transform.
		at = ui.Point{X: sourcePane.box.X + e.X, Y: sourcePane.box.Y + e.Y}
		if box.W <= 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			start = sourcePane.hit(at)
			if start != "" {
				picked.Set(start)
				d.err.Set("")
			}
		case ui.PointerMove:
			if start == "" {
				return
			}
			over = destPane.hit(at)
		case ui.PointerRelease:
			if start != "" {
				if id := destPane.hit(at); id != "" {
					link(start, id)
				}
			}
			start, over = "", ""
		case ui.PointerCancel:
			start, over = "", ""
		default:
			return
		}
		board.Repaint()
	})
	ui.Dynamic(func() {
		rev.Get()
		picked.Get()
		board.Repaint()
		linked, total := 0, 0
		for _, n := range sourcePane.frame.Nodes {
			if n.Master || n.Alpha < .005 || n.Kind == "edge" {
				continue
			}
			total++
			if ptr := destPane.frame.ByID(active(n.ID)); ptr != nil && ptr.Alpha > .005 {
				linked++
			}
		}
		d.hint(fmt.Sprintf(d.T("seqMatchCount"), linked, total-linked))
	})
}
