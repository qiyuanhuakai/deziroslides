package app

import (
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type editGesture struct {
	graph                    *graphDrag
	outline                  *stage.ShapeGeometry
	ow, oh                   float32
	renderer                 *stage.Renderer
	snaps                    *snapIndex
	copying, final           bool
	toggle                   string
	mods                     ui.Modifiers
	pending, watch           func()
	last                     time.Time
	mode, dir                string
	start, pt                ui.Point
	tr                       canvasTransform
	pan                      editorZoom
	box                      ui.Rect
	state                    store.State
	frame                    *stage.Delta
	ids                      []string
	rev                      uint64
	patches                  map[string]O
	moved, extend, effectKey bool
	guide                    int
}

func (d *editGesture) marquee() ui.Rect {
	return ui.Rect{X: min(d.start.X, d.pt.X), Y: min(d.start.Y, d.pt.Y), W: max(d.start.X, d.pt.X) - min(d.start.X, d.pt.X), H: max(d.start.Y, d.pt.Y) - min(d.start.Y, d.pt.Y)}
}
func (e *nativeEditor) move(x, y float32) {
	if e.follow != nil {
		_, id := e.hit(x, y)
		e.hoverFollow(id)
		return
	}
	if e.partDrag != nil {
		return
	}
	if e.drag != nil || e.frame == nil {
		return
	}
	if e.seq != nil && e.seq.playIndex != 0 {
		e.seq.trialMove(x, y)
		return
	}
	if e.crop != nil {
		g := e.crop.hit(e.tr(), x, y)
		if g.dir == "" {
			e.cursor.Set(s.CursorDefault)
		} else if e.crop.dragging == "pan" {
			e.cursor.Set(s.CursorGrabbing)
		} else {
			e.cursor.Set(g.cursor)
		}
		return
	}
	if e.placing != "" {
		e.cursor.Set(s.CursorCrosshair)
		return
	}
	cur := s.CursorDefault
	if e.shapeHandle(x, y).key != "" || e.hitChartAdd(x, y, false) || e.activeCell() != nil && e.tableGutterAt(x, y, false) {
		e.cursor.Set(s.CursorPointer)
		return
	}
	hit, id := e.hit(x, y)
	g := e.gripAt(x, y)
	switch {
	case e.brush != nil && !e.panKey:
		cur = s.CursorCopy
		if id != "" && e.stateAt().Elements[id]["x-locked"] == true {
			cur = s.CursorNotAllowed
		}
	case e.panKey:
		cur = s.CursorGrab
	case e.rulers.Peek() && (x < 21 || y < 21):
		cur = s.CursorCrosshair
	case g.dir != "":
		cur = g.cursor
		id = ""
	case hit.Pane != nil:
		cur = s.CursorPointer
	case id != "":
		o := e.stateAt().Elements[id]
		switch {
		case o["x-locked"] == true || e.cv.ReadOnly:
			cur = s.CursorNotAllowed
		case len(e.selection) == 1 && e.selection[0] == id && e.frame.ByID(id) != nil && e.frame.ByID(id).Kind == "table":
			n := e.frame.ByID(id)
			tr := e.tr()
			pos := partPoint(n, tr, x, y)
			if axis, _, cursor := tableDivider(stage.TableGrid(n), pos, tr); axis != "" {
				cur = cursor
			} else {
				cur = s.CursorText
			}
		case len(e.selection) == 1 && e.selection[0] == id && e.frame.ByID(id) != nil && e.frame.ByID(id).Kind == "chart":
			cur = s.CursorPointer
			n := e.frame.ByID(id)
			tr := e.tr()
			if mark := e.chartScene(n).Hit(n, partPoint(n, tr, x, y), 4/gridScale(n, tr)); mark.IsLabel() {
				cur = s.CursorGrab
			}
		case o["type"] == "text":
			cur = s.CursorMove
			if hit.Node != nil {
				at := e.tr().local(x, y)
				u, v, _ := hit.Node.Local(at.X, at.Y)
				margin := float32(5) / e.tr().k
				if u > margin && v > margin && u < hit.Node.Width-margin && v < hit.Node.Height-margin {
					cur = s.CursorText
				}
			}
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
	if e.follow != nil {
		if ev.Kind == ui.PointerPress {
			if ev.Button != 0 {
				e.stopFollow()
				return
			}
			_, id := e.hit(ev.X, ev.Y)
			if id == "" {
				e.stopFollow()
				return
			}
			e.pickFollow(id)
		}
		return
	}
	if e.frame == nil {
		return
	}
	if e.perf != nil && e.perf.active {
		if ev.Kind == ui.PointerPress {
			e.traceAction("perfSelection")
		} else if e.drag != nil {
			e.traceAction("perfDrag")
		}
	}
	if ev.Kind == ui.PointerPress && (e.clock.playing || e.clock.pending != nil) {
		e.freezeDrawn()
	}
	if e.seq != nil && e.seq.playIndex != 0 {
		e.seq.trialPointer(ev)
		return
	}
	if b := e.brush; b != nil && b.rangeDraft != nil {
		if ev.Kind != ui.PointerPress {
			e.fail(e.dragBrush(ev))
			return
		}
		b.rangeDraft = nil
		e.repaint()
	}
	if e.film != nil && e.film.press(ev) {
		return
	}
	if e.partPointer(ev) {
		return
	}
	if e.crop != nil && e.cropPointer(ev) {
		return
	}
	x, y := ev.X, ev.Y
	if t := e.text; t != nil && t.dragging && ev.Kind != ui.PointerPress {
		t.drag(ev.Kind, ui.Point{X: x, Y: y})
		return
	}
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
		if t := e.seq; t != nil && t.active() && t.press(ev) {
			return
		}
		tr := e.tr()
		pt := ui.Point{X: x, Y: y}
		d := &editGesture{renderer: e.renderer, start: pt, pt: pt, pan: e.pan, tr: tr, state: e.stateAt(), frame: e.frame, rev: e.cv.Revision, ids: e.selection, extend: ev.Mods&(ui.Ctrl|ui.Cmd|ui.Shift) != 0, effectKey: ev.Mods&ui.Alt != 0}
		if t := e.seq; t != nil && t.active() && e.frame.TimelineProbe != nil {
			d.state.Elements = t.editingValues(d.state.Elements)
		}
		if ev.Button == 2 || e.panKey {
			d.mode = "pan"
			e.drag = d
			e.cursor.Set(s.CursorGrabbing)
			return
		}
		if e.brush != nil {
			_, target := e.hit(x, y)
			if e.brush.sample != nil && target != "" {
				e.fail(e.pressBrush(target, pt))
			} else {
				e.fail(e.paintOnto(target))
			}
			return
		}
		if e.placing != "" {
			d.mode = e.placing
			if d.mode == "placeShape" && !wireShape(e.shapeKind) {
				d.ow, d.oh = defaultShapeSize(e.shapeKind)
				if g, err := e.eval.Shapes(O{"shape": e.shapeKind, "w": d.ow, "h": d.oh}); err == nil && len(g) > 0 {
					d.outline = g[0]
				}
			}
			e.drag = d
			e.cursor.Set(s.CursorCrosshair)
			return
		}
		if e.rulers.Peek() && e.beginGuide(d, ev.Clicks >= 2) {
			return
		}
		if e.shapePress(ev) {
			return
		}
		if (e.part != nil || e.gripAt(x, y).dir == "") && e.clickPart(ev) {
			return
		}
		if e.part != nil {
			e.clearPart()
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
			if ev.Clicks < 2 && e.diagramPointer(d, id) {
				return
			}
			if id != "" && !d.extend && ev.Mods&(ui.Ctrl|ui.Cmd) == 0 && e.selectComponent(id, ev.Clicks >= 2) {
				if ev.Clicks >= 2 {
					return
				}
			} else if id != "" && ev.Mods&(ui.Ctrl|ui.Cmd) != 0 && !e.cv.ReadOnly && d.state.Elements[id]["x-locked"] != true {
				if slices.Contains(e.selection, id) {
					d.toggle = id
				} else {
					e.choose(selectedIDs(e.selection, id, true))
				}
			} else {
				e.choose(selectedIDs(e.selection, id, d.extend))
			}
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
				e.editAt(id, &pt)
				return
			}
			d.mode = "move"
		}
		if e.cv.ReadOnly {
			if d.mode == "move" && d.effectKey && !d.extend && e.inTime() {
				d.mode = "probe"
				e.drag = d
			}
			return
		}
		d.ids = slices.Clone(e.selection)
		for _, id := range d.ids {
			if o := d.state.Elements[id]; o == nil || o["x-locked"] == true || o["type"] == "edge" {
				if d.mode == "move" && d.effectKey && !d.extend && e.inTime() {
					d.mode = "probe"
					e.drag = d
					return
				}
				if o["x-locked"] == true {
					e.notify(e.h.prefs.T("lockedDrag"))
				}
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
		d := e.drag
		d.final = true
		d.stop()
		e.dragTo(x, y, ev.Mods)
		e.drag = nil
		e.toolDrag(false)
		e.snapped = guideSet{}
		e.cursor.Set(s.CursorDefault)
		e.repaint()
		if !d.moved && !d.extend && (d.mode == "marquee" || (d.mode == "move" || d.mode == "probe") && d.effectKey) && e.pickFrameEffect(d) {
			return
		}
		switch d.mode {
		case "graphPoint":
			e.fail(e.finishGraphDrag(d))
			return
		case "pan":
			return
		case "placeShape":
			e.placing = ""
			e.fail(e.newShapeAt(d, e.shapeKind))
			return
		case "placeText":
			e.placing = ""
			e.newTextAt(d)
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
				b := trRect(d.tr, e.interactionNode(n))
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
			if !d.moved && d.toggle != "" {
				e.choose(selectedIDs(d.ids, d.toggle, true))
				return
			}
			if d.moved && len(d.patches) > 0 {
				if d.copying {
					err := e.dropCopy(d)
					if err != nil {
						e.frame = d.frame
						e.fail(err)
						e.repaint()
					}
					return
				}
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
		if d.mode == e.placing {
			e.placing = ""
		}
		d.stop()
		if d.mode == "pan" || e.pan != d.pan {
			e.setPan(d.pan)
		}
		e.frame = d.frame
	}
	e.drag = nil
	e.toolDrag(false)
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
		if t := e.seq; t != nil && t.active() {
			t.sampleAt(t.head, nil)
		} else {
			e.sample(math.Inf(1), nil)
		}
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
	if !d.moved && dx*dx+dy*dy < 9 {
		return
	}
	if !d.moved {
		if reason := e.timeDragBlock(d); reason != "" {
			d.toggle = ""
			e.abandonDrag()
			e.notify(e.h.prefs.T(reason))
			return
		}
	}
	d.mods = mods
	if !d.moved && !d.final && (d.mode == "move" || d.mode == "size" || d.mode == "marquee") {
		e.watchDrag(d)
	}
	if !d.moved && !d.final {
		e.toolDrag(true)
	}
	d.moved = true
	e.snapped = guideSet{}
	switch d.mode {
	case "graphPoint":
		e.dragGraph(d)
		return
	case "pan":
		z := d.pan
		z.x += dx
		z.y += dy
		e.setPan(z)
		return
	case "marquee", "placeText", "placeShape", "probe":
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
	ratio := mods&ui.Shift != 0
	if d.mode == "size" && len(d.ids) > 0 {
		all := true
		for _, id := range d.ids {
			obj := d.state.Elements[id]
			if obj["type"] == "group" {
				ratio = true
				all = false
				break
			}
			if obj["lockAspect"] != true && obj["x-lockAspect"] != true {
				all = false
			}
		}
		if all {
			ratio = !ratio
		}
	}
	d.copying = d.mode == "move" && mods&(ui.Ctrl|ui.Cmd) != 0
	if d.mode == "move" {
		if d.copying {
			e.cursor.Set(s.CursorCopy)
		} else {
			e.cursor.Set(s.CursorMove)
		}
	}
	if d.mode == "move" || d.mode == "size" {
		dx, dy = e.snapDrag(d, dx, dy, mods, ratio)
	}
	d.patches = map[string]O{}
	for _, id := range d.ids {
		d.patches[id] = d.patch(id, dx, dy, ratio)
	}
	e.scheduleDrag(d)
}
func roundCoord(x float64) float64 { return math.Round(x*1000) / 1000 }
func (d *editGesture) patch(id string, dx, dy float32, ratio bool) O {
	obj := d.state.Elements[id]
	if obj["type"] == "group" && (d.mode == "size" || d.mode == "turn") {
		return d.groupPatch(id, dx, dy, ratio)
	}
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
				p, q := d.tr.local(d.start.X, d.start.Y), d.tr.local(d.start.X+dx, d.start.Y+dy)
				x0, y0, _ := n.Local(p.X, p.Y)
				x1, y1, _ := n.Local(q.X, q.Y)
				dw, dh := sx*float64(x1-x0), sy*float64(y1-y0)
				if ratio {
					if sy == 0 || sx != 0 && math.Abs(dw/w) > math.Abs(dh/h) {
						dh = dw * h / w
					} else {
						dw = dh * w / h
					}
				}
				nw, nh := max(1., w+dw), max(1., h+dh)
				if ratio {
					factor := max(nw/w, nh/h)
					nw, nh = w*factor, h*factor
				}
				mode := store.Str(n.Style["boxMode"])
				newMode := mode
				if obj["type"] == "text" && (mode == "wrap" || mode == "grow") {
					if sy != 0 || ratio {
						newMode = "fixed"
					} else {
						newMode = "wrap"
						if d.renderer != nil {
							temp := *n
							temp.DraftText()
							temp.Width = float32(nw)
							temp.Style = store.With(n.Style, O{"boxMode": newMode})
							_, h2 := d.renderer.Growth(&temp)
							nh = float64(h2)
							sy = 1 // auto height is anchored at the top
						}
					}
				}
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
				patch := O{"x": roundCoord(ox + a - pivotX), "y": roundCoord(oy + b - pivotY), "w": roundCoord(nw), "h": roundCoord(nh)}
				if newMode != mode {
					patch["style"] = O{"boxMode": newMode}
				}
				return patch
			}
		}
		fx, fy := max(.01, 1+sx*float64(dx/max(1, d.box.W))), max(.01, 1+sy*float64(dy/max(1, d.box.H)))
		if ratio {
			if sy == 0 || sx != 0 && math.Abs(fx-1) > math.Abs(fy-1) {
				fy = fx
			} else {
				fx = fy
			}
		}
		anchorX, anchorY := d.box.X, d.box.Y
		if sx == 0 {
			anchorX += d.box.W / 2
		}
		if sy == 0 {
			anchorY += d.box.H / 2
		}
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

func (d *editGesture) stop() {
	if d.pending != nil {
		d.pending()
		d.pending = nil
	}
	if d.watch != nil {
		d.watch()
		d.watch = nil
	}
}
func (e *nativeEditor) scheduleDrag(d *editGesture) {
	// The first event and the final coordinates bypass the frame limiter.
	sample := func() {
		if e.drag != d {
			return
		}
		d.pending = nil
		d.last = time.Now()
		if t := e.seq; t != nil && t.active() {
			t.sampleEdit(d.patches)
		} else {
			e.sample(math.Inf(1), d.patches)
		}
	}
	if d.final || e.ctx == nil {
		sample()
		return
	}
	if d.pending != nil {
		return
	}
	delay := time.Second/120 - time.Since(d.last)
	if delay <= 0 {
		sample()
	} else {
		d.pending = e.ctx.After(delay, sample)
	}
}
func (e *nativeEditor) watchDrag(d *editGesture) {
	if e.ctx == nil {
		return
	}
	d.watch = e.ctx.After(time.Second/60, func() {
		if e.drag != d || d.final {
			return
		}
		d.watch = nil
		mods := e.ctx.Modifiers()
		pan := e.pan
		r := e.plane.Bounds()
		edge := func(v, length float32) float32 {
			if v < 20 {
				return min(14, (20-v)*.4)
			}
			if v > length-20 {
				return -min(14, (v+20-length)*.4)
			}
			return 0
		}
		pan.x += edge(d.pt.X, r.W)
		pan.y += edge(d.pt.Y, r.H)
		changed := d.mods != mods
		if pan != e.pan {
			old := e.pan
			e.setPan(pan)
			x, y := e.pan.x-old.x, e.pan.y-old.y
			if x != 0 || y != 0 {
				d.tr.x += x
				d.tr.y += y
				d.start.X += x
				d.start.Y += y
				d.box.X += x
				d.box.Y += y
				changed = true
			}
		}
		if changed {
			e.dragTo(d.pt.X, d.pt.Y, mods)
		}
		e.watchDrag(d)
	})
}

func (e *nativeEditor) dropCopy(d *editGesture) error {
	h := e.h
	if h.scope == "step-only" {
		return outputProblem("INVALID_SCOPE")
	}
	if e.cv.Revision != d.rev {
		return outputProblem("CONFLICT")
	}
	var selection []string
	_, err := h.doc.Change(d.rev, false, func(doc O, p *store.Plan) error {
		var err error
		selection, err = store.DuplicateAt(doc, p, h.sceneID, h.index, h.scope, d.ids, d.patches)
		return err
	})
	if err != nil {
		return err
	}
	h.selection = selection
	h.refresh()
	return nil
}
