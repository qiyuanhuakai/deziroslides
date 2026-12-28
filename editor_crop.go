package main

import (
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type cropSession struct {
	node                                        *stage.Node
	hidden                                      *stage.Delta
	rev                                         uint64
	scene                                       string
	timed                                       bool
	position                                    timeAddress
	ms                                          int
	ratio                                       float32
	full, window, initial, initialWindow, outer ui.Rect
	startFull, startWindow                      ui.Rect
	at                                          ui.Point
	dragging                                    string
	original                                    bool
	panel                                       int
	label                                       *ui.Signal[string]
}

func (e *nativeEditor) beginCrop(id string) error {
	if e.inTime() && e.clock.playing {
		e.freezeDrawn()
	}
	if e.frame == nil || e.cv.ReadOnly || e.stateAt().Elements[id]["x-locked"] == true {
		return errors.New(e.h.prefs.T("unlockFirst"))
	}
	n := e.frame.ByID(id)
	if n == nil || n.Master {
		return errors.New(e.h.prefs.T("needSelection"))
	}
	if n.Kind != "image" && n.Kind != "svg" || store.Str(n.Data["videoAssetId"]) != "" {
		return errors.New(e.h.prefs.T("fx.unavailable"))
	}
	full, visible, _ := e.renderer.PictureRects(n)
	box, _ := stage.ImageBounds(n)
	if min(full.W, full.H, visible.W, visible.H) <= 0 {
		return errors.New(e.h.prefs.T("cropInvalid"))
	}
	e.endBrush()
	e.crop = &cropSession{node: n, rev: e.cv.Revision, scene: e.h.sceneID, panel: -1, full: full, window: visible, initial: full, initialWindow: visible, outer: box, label: ui.NewSignal("")}
	frame := *e.frame
	frame.Nodes = make([]*stage.Node, 0, len(frame.Nodes))
	for _, current := range e.frame.Nodes {
		if current != n {
			frame.Nodes = append(frame.Nodes, current)
		}
	}
	e.crop.hidden = &frame
	e.crop.timed = e.inTime()
	e.crop.position, e.crop.ms = e.clock.address, e.clock.ms
	e.crop.info()
	e.notify(e.h.prefs.T("cropDragHint"))
	e.plane.Focus()
	e.toolsChanged()
	e.repaint()
	return nil
}
func (c *cropSession) info() {
	c.label.Set(fmt.Sprintf("%.0f × %.0f · %.0f%%", c.window.W, c.window.H, 100*c.full.W/c.initial.W))
}
func (c *cropSession) reset() {
	c.ratio = 0
	c.full = c.initial
	c.window = c.initialWindow
	c.original = false
	c.info()
}
func (c *cropSession) source() O {
	f, w := c.full, c.window
	if c.node != nil {
		w = stage.MirrorRect(w, f, c.node.Style)
	}
	x := max(0., min(.99999, (w.X-f.X)/f.W))
	y := max(0., min(.99999, (w.Y-f.Y)/f.H))
	return O{"space": "source", "x": float64(x), "y": float64(y), "width": float64(min(1-x, w.W/f.W)), "height": float64(min(1-y, w.H/f.H))}
}
func (c *cropSession) changeRatio(k string) {
	ratio := map[string]float32{"source": c.full.W / c.full.H, "square": 1, "wide": 16. / 9, "standard": 4. / 3}[k]
	c.ratio = ratio
	if ratio <= 0 {
		return
	}
	w := c.window
	width := min(w.W, w.H*ratio)
	height := width / ratio
	c.window = ui.Rect{X: w.X + (w.W-width)/2, Y: w.Y + (w.H-height)/2, W: width, H: height}
	c.info()
}
func (c *cropSession) limit() {
	f, w := &c.full, c.window
	f.X = min(w.X, max(w.X+w.W-f.W, f.X))
	f.Y = min(w.Y, max(w.Y+w.H-f.H, f.Y))
	c.info()
}
func (c *cropSession) zoom(f ui.Rect, at ui.Point, by float32) {
	lo := max(c.window.W/f.W, c.window.H/f.H)
	scale := max(lo, min(by, min(64*c.window.W/f.W, 64*c.window.H/f.H)))
	c.full = ui.Rect{X: at.X + (f.X-at.X)*scale, Y: at.Y + (f.Y-at.Y)*scale, W: f.W * scale, H: f.H * scale}
	c.limit()
}
func (c *cropSession) fit(mode string) {
	w := c.outer
	if mode == "contain" {
		w = c.initialWindow
	}
	f, _ := stage.PictureGeometry(w, c.initial.W, c.initial.H, mode, nil)
	c.full = f
	c.window = w
	if mode == "contain" {
		c.window = f
	}
	c.ratio = 0
	c.info()
}
func (c *cropSession) grips(tr canvasTransform) []grip {
	node := partNode(c.node, c.window)
	return handles(tr, tr.rect(node.Box), node, true, false)
}
func (c *cropSession) hit(tr canvasTransform, x, y float32) grip {
	best := float32(121)
	var g grip
	for _, v := range c.grips(tr) {
		d := (v.X-x)*(v.X-x) + (v.Y-y)*(v.Y-y)
		if d < best {
			best = d
			g = v
		}
	}
	if g.dir != "" {
		return g
	}
	pt := partPoint(c.node, tr, x, y)
	if insideRect(c.full, pt.X, pt.Y) {
		g.dir = "pan"
		g.cursor = s.CursorGrab
	}
	return g
}
func (c *cropSession) drag(pt ui.Point, mods ui.Modifiers) {
	dx, dy := pt.X-c.at.X, pt.Y-c.at.Y
	f, w := c.startFull, c.startWindow
	if c.dragging == "pan" {
		f.X += dx
		f.Y += dy
		c.full = f
		c.limit()
		return
	}
	left, top := strings.Contains(c.dragging, "w"), strings.Contains(c.dragging, "n")
	if len(c.dragging) == 2 && mods&ui.Alt == 0 {
		anchor := ui.Point{X: w.X, Y: w.Y}
		if left {
			anchor.X += w.W
		}
		if top {
			anchor.Y += w.H
		}
		sx, sy := c.at.X-anchor.X, c.at.Y-anchor.Y
		c.zoom(f, anchor, 1+(sx*dx+sy*dy)/max(1, sx*sx+sy*sy))
		return
	}
	minW, minH := min(w.W, max(1, f.W*.001)), min(w.H, max(1, f.H*.001))
	x, y, x2, y2 := w.X, w.Y, w.X+w.W, w.Y+w.H
	if left {
		x = max(f.X, min(x2-minW, x+dx))
	} else if strings.Contains(c.dragging, "e") {
		x2 = min(f.X+f.W, max(x+minW, x2+dx))
	}
	if top {
		y = max(f.Y, min(y2-minH, y+dy))
	} else if strings.Contains(c.dragging, "s") {
		y2 = min(f.Y+f.H, max(y+minH, y2+dy))
	}
	if ratio := c.ratio; ratio > 0 {
		cx, cy := w.X+w.W/2, w.Y+w.H/2
		if c.dragging == "n" || c.dragging == "s" {
			height := min(y2-y, 2*min(cx-f.X, f.X+f.W-cx)/ratio)
			if top {
				y = y2 - height
			} else {
				y2 = y + height
			}
			x = cx - height*ratio/2
			x2 = x + height*ratio
		} else {
			width := min(x2-x, 2*min(cy-f.Y, f.Y+f.H-cy)*ratio)
			if left {
				x = x2 - width
			} else {
				x2 = x + width
			}
			y = cy - width/ratio/2
			y2 = y + width/ratio
		}
	}
	c.window = ui.Rect{X: x, Y: y, W: x2 - x, H: y2 - y}
	c.info()
}
func (e *nativeEditor) cropPointer(ev ui.PointerEvent) bool {
	c := e.crop
	tr := e.tr()
	pt := partPoint(c.node, tr, ev.X, ev.Y)
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return true
		}
		g := c.hit(tr, ev.X, ev.Y)
		if g.dir == "" {
			if err := e.finishCrop(true); err != nil {
				e.fail(err)
				return true
			}
			return false
		}
		e.plane.Focus()
		c.startFull, c.startWindow, c.at, c.dragging = c.full, c.window, pt, g.dir
		e.toolDrag(true)
		if g.dir == "pan" {
			e.cursor.Set(s.CursorGrabbing)
		}
	case ui.PointerMove, ui.PointerRelease:
		if c.dragging == "" {
			return true
		}
		c.drag(pt, ev.Mods)
		if ev.Kind == ui.PointerRelease {
			c.dragging = ""
			e.toolDrag(false)
			e.cursor.Set(s.CursorDefault)
		}
	case ui.PointerCancel:
		if c.dragging != "" {
			c.full, c.window = c.startFull, c.startWindow
			c.dragging = ""
			e.toolDrag(false)
			c.info()
		}
	}
	e.repaint()
	return true
}
func (e *nativeEditor) cropKey(ev ui.KeyEvent) bool {
	c := e.crop
	switch ev.Key {
	case ui.KeyEscape:
		e.fail(e.finishCrop(false))
	case ui.KeyEnter:
		e.fail(e.finishCrop(true))
	case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown:
		dx, dy := float32(0), float32(0)
		switch ev.Key {
		case ui.KeyLeft:
			dx = -1
		case ui.KeyRight:
			dx = 1
		case ui.KeyUp:
			dy = -1
		case ui.KeyDown:
			dy = 1
		}
		if ev.Mods&ui.Shift != 0 {
			dx *= 10
			dy *= 10
		}
		c.full.X += dx
		c.full.Y += dy
		c.limit()
		e.repaint()
	default:
		return false
	}
	return true
}
func (e *nativeEditor) finishCrop(apply bool) error {
	c := e.crop
	if c == nil {
		return nil
	}
	e.crop = nil
	if apply && (c.full != c.initial || c.window != c.initialWindow) {
		if c.rev != e.cv.Revision || c.scene != e.h.sceneID || c.timed && (!e.inTime() || e.clock.address != c.position || e.clock.ms != c.ms) {
			e.crop = c
			return errors.New(e.h.prefs.T("editConflict"))
		}
		n := c.node
		w := c.window
		p := O{"crop": c.source(), "fit": "contain"}
		if n.Fit == "stretch" {
			p["fit"] = "stretch"
		}
		if c.window != c.initialWindow || n.Fit == "contain" || n.Fit == "" {
			p = e.localRectPatch(n, ui.Rect{X: w.X - c.outer.X, Y: w.Y - c.outer.Y, W: w.W + n.Width - c.outer.W, H: w.H + n.Height - c.outer.H})
			p["crop"] = c.source()
			p["fit"] = "contain"
			if n.Fit == "stretch" {
				p["fit"] = "stretch"
			}
		}
		if c.panel >= 0 {
			parent := e.frame.ByID(n.ID)
			panels := stage.PicturePanels(parent)
			if c.panel >= len(panels) {
				e.crop = c
				return errors.New("CONFLICT")
			}
			next, err := panelPatch(parent, panels[c.panel].Key, O{"fit": p["fit"], "crop": c.source()}, false)
			if err != nil {
				e.crop = c
				return err
			}
			p = next
		}
		if err := e.h.act("patch", jsonText(O{"revision": c.rev, "patches": O{n.ID: p}})); err != nil {
			e.crop = c
			return err
		}
	}
	e.toolDrag(false)
	e.toolsChanged()
	e.cursor.Set(s.CursorDefault)
	e.repaint()
	return nil
}
func (e *nativeEditor) paintCrop(p *ui.Painter, tr canvasTransform, accent s.Color) {
	c := e.crop
	p.Transform(partTransform(c.node, tr), func() { e.renderer.CropOverlay(p, c.node, c.full, c.window, c.original) })
	if c.original {
		return
	}
	w := c.window
	for i := 1; i < 3; i++ {
		k := float32(i) / 3
		for _, pair := range [][4]float32{{w.X + w.W*k, w.Y, w.X + w.W*k, w.Y + w.H}, {w.X, w.Y + w.H*k, w.X + w.W, w.Y + w.H*k}} {
			a := tr.point(c.node.Point(pair[0], pair[1]))
			b := tr.point(c.node.Point(pair[2], pair[3]))
			drawSegment(p, a.X, a.Y, b.X, b.Y, 1, s.RGBA(255, 255, 255, .55))
		}
	}
	partBorder(p, tr, c.node, w, s.RGB(255, 255, 255), false)
	for _, g := range c.grips(tr) {
		q := ui.Rect{X: g.X - 5, Y: g.Y - 5, W: 10, H: 10}
		if len(g.dir) == 1 {
			if g.dir == "n" || g.dir == "s" {
				q.X -= 4
				q.W += 8
				q.Y += 2
				q.H -= 4
			} else {
				q.Y -= 4
				q.H += 8
				q.X += 2
				q.W -= 4
			}
		}
		p.Fill(q, accent, 2)
		p.Border(q, s.RGB(255, 255, 255), 1.5, 2)
	}
}

func (e *nativeEditor) beginPanelCrop(parent *stage.Node, p stage.PicturePanel) error {
	node := p.Node()
	node.ID = parent.ID
	node.Transform = parent.Transform
	w, h := e.renderer.PictureSize(node.Asset)
	full, visible := stage.PictureGeometry(p.Photo, w, h, node.Fit, node.CropRect)
	full, visible = stage.MirrorRect(full, p.Photo, node.Style), stage.MirrorRect(visible, p.Photo, node.Style)
	if visible.W <= 0 || visible.H <= 0 {
		return errors.New(e.h.prefs.T("cropInvalid"))
	}
	frame := *e.frame
	frame.Nodes = append([]*stage.Node{}, frame.Nodes...)
	for i, src := range frame.Nodes {
		if src == parent {
			copy := *src
			copy.EditKey = "hidePanel:" + p.Key
			frame.Nodes[i] = &copy
			break
		}
	}
	e.crop = &cropSession{rev: e.cv.Revision, scene: e.h.sceneID, hidden: &frame, panel: p.Index, node: &node, full: full, initial: full, initialWindow: visible, window: visible, outer: p.Photo, label: ui.NewSignal("")}
	e.crop.timed = e.inTime()
	e.crop.position, e.crop.ms = e.clock.address, e.clock.ms
	e.crop.info()
	e.toolsChanged()
	e.plane.Focus()
	e.repaint()
	return nil
}
