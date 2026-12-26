package main

import (
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type editGesture struct {
	mode, dir     string
	start, pt     ui.Point
	tr            canvasTransform
	pan           editorZoom
	box           ui.Rect
	state         store.State
	frame         *stage.Delta
	ids           []string
	rev           uint64
	patches       map[string]O
	moved, extend bool
	guide         int
}

func (d *editGesture) marquee() ui.Rect {
	return ui.Rect{X: min(d.start.X, d.pt.X), Y: min(d.start.Y, d.pt.Y), W: max(d.start.X, d.pt.X) - min(d.start.X, d.pt.X), H: max(d.start.Y, d.pt.Y) - min(d.start.Y, d.pt.Y)}
}
func (e *nativeEditor) move(x, y float32) {
	if e.drag != nil || e.frame == nil {
		return
	}
	cur := s.CursorDefault
	hit, id := e.hit(x, y)
	switch {
	case e.panKey:
		cur = s.CursorGrab
	case e.rulers.Peek() && (x < 21 || y < 21):
		cur = s.CursorCrosshair
	case e.gripAt(x, y).dir != "":
		cur = e.gripAt(x, y).cursor
		id = ""
	case hit.Pane != nil:
		cur = s.CursorPointer
	case id != "":
		o := e.stateAt().Elements[id]
		switch {
		case o["x-locked"] == true:
			cur = s.CursorNotAllowed
		case o["type"] == "text":
			cur = s.CursorText
		default:
			cur = s.CursorMove
		}
	}
	e.cursor.Set(cur)
	if e.hover != id {
		e.hover = id
		e.repaint()
	}
}
func (e *nativeEditor) pointer(ev ui.PointerEvent) {
	if e.frame == nil {
		return
	}
	x, y := ev.X, ev.Y
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 1 {
			return
		}
		if err := e.commitText(); err != nil {
			e.fail(err)
			return
		}
		e.plane.Focus()
		if e.previewing.Peek() {
			e.preview()
			return
		}
		tr := e.tr()
		pt := ui.Point{X: x, Y: y}
		d := &editGesture{start: pt, pt: pt, pan: e.pan, tr: tr, state: e.stateAt(), frame: e.frame, rev: e.cv.Revision, ids: e.selection, extend: ev.Mods&(ui.Ctrl|ui.Cmd|ui.Shift) != 0}
		if ev.Button == 2 || e.panKey {
			d.mode = "pan"
			e.drag = d
			e.cursor.Set(s.CursorGrabbing)
			return
		}
		if e.rulers.Peek() && e.beginGuide(d, ev.Clicks >= 2) {
			return
		}
		if g := e.gripAt(x, y); g.dir != "" {
			d.mode = "size"
			d.dir = g.dir
			if g.dir == "turn" {
				d.mode = "turn"
			}
		} else {
			hit, id := e.hit(x, y)
			if hit.Pane != nil {
				if ev.Clicks >= 2 || hit.Head {
					e.do("page.scene", hit.Pane.SceneID)
				}
				return
			}
			e.choose(selectedIDs(e.selection, id, d.extend))
			if id == "" {
				d.mode = "marquee"
				if !d.extend {
					d.ids = nil
				}
				e.drag = d
				return
			}
			if !slices.Contains(e.selection, id) {
				return
			}
			if ev.Clicks >= 2 {
				e.editObject(id)
				return
			}
			d.mode = "move"
		}
		if e.cv.ReadOnly {
			return
		}
		d.ids = slices.Clone(e.selection)
		for _, id := range d.ids {
			if o := d.state.Elements[id]; o == nil || o["x-locked"] == true || o["type"] == "edge" {
				return
			}
		}
		d.box, _ = e.selectedBox(tr, d.ids)
		e.drag = d
	case ui.PointerMove:
		e.dragTo(x, y, ev.Mods)
	case ui.PointerCancel:
		e.abandonDrag()
	case ui.PointerRelease:
		if e.drag == nil {
			return
		}
		e.dragTo(x, y, ev.Mods)
		d := e.drag
		e.drag = nil
		e.snapped = guideSet{}
		e.cursor.Set(s.CursorDefault)
		e.repaint()
		switch d.mode {
		case "pan":
			return
		case "guide":
			e.finishGuide(d)
			return
		case "marquee":
			if !d.moved {
				return
			}
			box, ids := d.marquee(), slices.Clone(d.ids)
			for _, n := range e.frame.Nodes {
				if n.Master || n.Alpha <= .01 {
					continue
				}
				b := trRect(d.tr, n)
				if b.X > box.X+box.W || b.Y > box.Y+box.H || b.X+b.W < box.X || b.Y+b.H < box.Y {
					continue
				}
				id := e.member(n.ID, d.state)
				if id != "" && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			e.choose(ids)
		default:
			if d.moved && len(d.patches) > 0 {
				if e.rearrange(d) {
					e.sample(math.Inf(1), nil)
					return
				}
				e.fail(e.commitPatches(d.rev, d.patches))
			}
		}
	}
}
func trRect(tr canvasTransform, n *stage.Node) ui.Rect { return tr.rect(n.Box) }
func (e *nativeEditor) abandonDrag() {
	if d := e.drag; d != nil {
		if d.mode == "pan" {
			e.setPan(d.pan)
		}
		e.frame = d.frame
	}
	e.drag = nil
	e.snapped = guideSet{}
	e.cursor.Set(s.CursorDefault)
	e.repaint()
}
func (e *nativeEditor) commitPatches(rev uint64, patches map[string]O) error {
	if e.cv.Revision != rev {
		return outputProblem("CONFLICT")
	}
	req := O{"revision": rev, "patches": patches}
	if e.frame != nil && e.frame.Edits != nil {
		req["patches"] = e.frame.Edits["patches"]
		req["offsets"] = e.frame.Edits["offsets"]
	}
	err := e.h.act("patch", jsonText(req))
	if err != nil || e.cv.Revision == rev {
		e.sample(math.Inf(1), nil)
	}
	return err
}
func (e *nativeEditor) dragTo(x, y float32, mods ui.Modifiers) {
	d := e.drag
	if d == nil {
		return
	}
	d.pt = ui.Point{X: x, Y: y}
	dx, dy := x-d.start.X, y-d.start.Y
	if !d.moved && dx*dx+dy*dy < 3 {
		return
	}
	d.moved = true
	e.snapped = guideSet{}
	switch d.mode {
	case "pan":
		z := d.pan
		z.x += dx
		z.y += dy
		e.setPan(z)
		return
	case "marquee":
		e.repaint()
		return
	case "guide":
		v := d.tr.local(x, y)
		if d.dir == "x" {
			e.snapped.x = []float32{v.X}
		} else {
			e.snapped.y = []float32{v.Y}
		}
		e.repaint()
		return
	}
	if d.mode == "move" && mods&ui.Shift != 0 {
		if math.Abs(float64(dx)) > math.Abs(float64(dy)) {
			dy = 0
		} else {
			dx = 0
		}
	}
	if e.snap.Peek() && mods&ui.Alt == 0 && d.mode == "move" {
		dx, dy = e.snapDelta(d, dx, dy)
	}
	d.patches = map[string]O{}
	for _, id := range d.ids {
		d.patches[id] = d.patch(id, dx, dy, mods&ui.Shift != 0)
	}
	e.sample(math.Inf(1), d.patches)
}
func roundCoord(x float64) float64 { return math.Round(x*1000) / 1000 }
func (d *editGesture) patch(id string, dx, dy float32, ratio bool) O {
	obj := d.state.Elements[id]
	convert := func(x, y float32) (float64, float64) {
		u, v := float64(x/d.tr.k), float64(y/d.tr.k)
		if m, ok := d.frame.DragSpace[id]; ok {
			return m[0]*u + m[2]*v, m[1]*u + m[3]*v
		}
		return u, v
	}
	ox, oy := store.Num(obj["x"], 0), store.Num(obj["y"], 0)
	a, b := convert(dx, dy)
	switch d.mode {
	case "turn":
		centerX, centerY := d.box.X+d.box.W/2, d.box.Y+d.box.H/2
		angle := func(x, y float32) float64 { return math.Atan2(float64(y-centerY), float64(x-centerX)) * 180 / math.Pi }
		r := store.Num(obj["rotateZ"], 0) + math.Remainder(angle(d.pt.X, d.pt.Y)-angle(d.start.X, d.start.Y), 360)
		if ratio {
			r = math.Round(r/15) * 15
		}
		return O{"rotateZ": roundCoord(r)}
	case "size":
		w, h := store.Num(obj["w"], 1), store.Num(obj["h"], 1)
		sx, sy := 0., 0.
		if strings.Contains(d.dir, "w") {
			sx = -1
		} else if strings.Contains(d.dir, "e") {
			sx = 1
		}
		if strings.Contains(d.dir, "n") {
			sy = -1
		} else if strings.Contains(d.dir, "s") {
			sy = 1
		}
		if len(d.ids) == 1 {
			// Unproject both pointer positions into the original object.
			// Width and height are local lengths. The opposite grip stays fixed
			// even when the object is rotated or its parent is scaled.
			for _, n := range d.frame.Nodes {
				if n.ID != id {
					continue
				}
				p, q := d.tr.local(d.start.X, d.start.Y), d.tr.local(d.pt.X, d.pt.Y)
				x0, y0, _ := n.Local(p.X, p.Y)
				x1, y1, _ := n.Local(q.X, q.Y)
				dw, dh := sx*float64(x1-x0), sy*float64(y1-y0)
				if ratio && sx != 0 && sy != 0 {
					if math.Abs(dw/w) > math.Abs(dh/h) {
						dh = dw * h / w
					} else {
						dw = dh * w / h
					}
				}
				nw, nh := max(1., w+dw), max(1., h+dh)
				dw, dh = nw-w, nh-h
				moveX, moveY := (1-sx)*dw/2, (1-sy)*dh/2
				pivotX, pivotY := dw/2, dh/2
				if store.Has(obj, "pivotX") {
					pivotX = 0
				}
				if store.Has(obj, "pivotY") {
					pivotY = 0
				}
				u, v := n.Point(n.Width/2, n.Height/2)
				x, y := n.Point(n.Width/2+float32(pivotX-moveX), n.Height/2+float32(pivotY-moveY))
				a, b = convert((x-u)*d.tr.k, (y-v)*d.tr.k)
				return O{"x": roundCoord(ox + a - pivotX), "y": roundCoord(oy + b - pivotY), "w": roundCoord(nw), "h": roundCoord(nh)}
			}
		}
		fx, fy := max(.01, 1+sx*float64(dx/max(1, d.box.W))), max(.01, 1+sy*float64(dy/max(1, d.box.H)))
		if ratio && sx != 0 && sy != 0 {
			if math.Abs(fx-1) > math.Abs(fy-1) {
				fy = fx
			} else {
				fx = fy
			}
		}
		anchorX, anchorY := d.box.X, d.box.Y
		if sx < 0 {
			anchorX += d.box.W
		}
		if sy < 0 {
			anchorY += d.box.H
		}
		for _, n := range d.frame.Nodes {
			if n.ID == id {
				box := d.tr.rect(n.Box)
				a, b = convert((box.X-anchorX)*float32(fx-1), (box.Y-anchorY)*float32(fy-1))
				break
			}
		}
		return O{"x": roundCoord(ox + a), "y": roundCoord(oy + b), "w": roundCoord(max(1, w*fx)), "h": roundCoord(max(1, h*fy))}
	}
	return O{"x": roundCoord(ox + a), "y": roundCoord(oy + b)}
}
func (e *nativeEditor) snapDelta(d *editGesture, dx, dy float32) (float32, float32) {
	xs, ys := []float32{0, d.tr.w / 2, d.tr.w}, []float32{0, d.tr.h / 2, d.tr.h}
	if e.rulers.Peek() {
		g := e.guides[e.cv.Navigator.Scene]
		xs = append(xs, g.x...)
		ys = append(ys, g.y...)
	}
	for _, n := range d.frame.Nodes {
		if n.Master || n.Alpha < .05 || n.Kind == "edge" || slices.Contains(d.ids, n.ID) || slices.Contains(d.ids, e.member(n.ID, d.state)) {
			continue
		}
		b := n.Box
		xs = append(xs, b[0], b[0]+b[2]/2, b[0]+b[2])
		ys = append(ys, b[1], b[1]+b[3]/2, b[1]+b[3])
	}
	adjust := func(delta, start, size, origin float32, goals []float32, lines *[]float32) float32 {
		best, add := float32(5), float32(0)
		for _, p := range []float32{start, start + size/2, start + size} {
			for _, goal := range goals {
				shift := origin + goal*d.tr.k - p - delta
				if abs := float32(math.Abs(float64(shift))); abs < best {
					add, best = shift, abs
					*lines = []float32{goal}
				}
			}
		}
		return delta + add
	}
	return adjust(dx, d.box.X, d.box.W, d.tr.x, xs, &e.snapped.x), adjust(dy, d.box.Y, d.box.H, d.tr.y, ys, &e.snapped.y)
}
func (e *nativeEditor) beginGuide(d *editGesture, remove bool) bool {
	g := e.guides[e.cv.Navigator.Scene]
	d.guide = -1
	switch {
	case d.pt.X < 21:
		d.dir = "x"
	case d.pt.Y < 21:
		d.dir = "y"
	default:
		for i, x := range g.x {
			if math.Abs(float64(d.pt.X-d.tr.point(x, 0).X)) < 3 {
				d.dir = "x"
				d.guide = i
			}
		}
		for i, y := range g.y {
			if math.Abs(float64(d.pt.Y-d.tr.point(0, y).Y)) < 3 {
				d.dir = "y"
				d.guide = i
			}
		}
	}
	if d.dir == "" {
		return false
	}
	if remove && d.guide >= 0 {
		d.pt = ui.Point{}
		e.finishGuide(d)
		return true
	}
	d.mode = "guide"
	e.drag = d
	return true
}
func (e *nativeEditor) finishGuide(d *editGesture) {
	id := e.cv.Navigator.Scene
	g := e.guides[id]
	pt := d.tr.local(d.pt.X, d.pt.Y)
	lines, v := &g.x, pt.X
	if d.dir == "y" {
		lines = &g.y
		v = pt.Y
	}
	if d.guide >= 0 && d.guide < len(*lines) {
		*lines = slices.Delete(*lines, d.guide, d.guide+1)
	}
	if d.pt.X >= 21 && d.pt.Y >= 21 {
		*lines = append(*lines, v)
	}
	e.guides[id] = g
	e.repaint()
}
func (e *nativeEditor) rearrange(d *editGesture) bool {
	if e.cv.Index > 0 && e.cv.Scope != "global" {
		return false
	}
	for _, id := range d.ids {
		key := store.Str(d.state.Elements[id]["x-containerId"])
		if key == "" {
			continue
		}
		for _, raw := range store.List(store.Obj(e.cv.Plan.Doc["meta"])["x-containers"]) {
			con := store.Obj(raw)
			if con["id"] != key {
				continue
			}
			children := slices.Clone(store.List(con["children"]))
			from := slices.Index(children, any(id))
			if from < 0 {
				return true
			}
			for _, n := range d.frame.Nodes {
				to := slices.Index(children, any(n.ID))
				if to < 0 || to == from || !insideRect(d.tr.rect(n.Box), d.pt.X, d.pt.Y) {
					continue
				}
				if con["mode"] == "grid" {
					children[from], children[to] = children[to], children[from]
				} else {
					children = slices.Delete(children, from, from+1)
					children = slices.Insert(children, to, any(id))
				}
				patch := store.Copy(con)
				patch["children"] = children
				cmd := O{"type": "upsert_scene_item", "scene_id": e.h.sceneID, "collection": "containers", "record": patch}
				e.do("page.commands", jsonText(O{"revision": d.rev, "commands": []any{cmd}, "select": []string{id}}))
				return true
			}
		}
		return true
	}
	return false
}
