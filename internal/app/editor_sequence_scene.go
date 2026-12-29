package app

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type seqPose struct {
	next          *nextPose
	start, finish map[string]O
	rev           uint64
}

func (t *motionTimeline) active() bool {
	return t != nil && t.mode == "seqAction" && t.h.shell.MotionOpen() && t.playIndex == 0 && t.frame != nil
}
func (t *motionTimeline) dataTarget(l *seqLane) O {
	if l == nil {
		return nil
	}
	v := t.cv.Plan.At(t.source).S.Elements[l.owner]
	if v["x-kind"] == "table" || v["x-kind"] == "chart" {
		return v
	}
	return nil
}
func (t *motionTimeline) sceneCommand(op string, l *seqLane) {
	switch op {
	case "seqRecord", "seqEnd", "seqPrevious":
		t.poseCommand(op)
		return
	case "seqView":
		t.overview = !t.overview
		t.sampleAt(t.head, nil)
		t.touch()
		return
	case "seqPairs":
		t.run("motionAdvanced")
		return
	case "seqPair":
		t.beginPairs(l)
		return
	case "seqData":
		t.dataMotion(l)
		return
	}
	if l == nil || t.locked(l) {
		t.warn("seqLocked")
		return
	}
	if strings.HasPrefix(l.kind, "camera.") {
		t.viewCommand(op, l)
		return
	}
	if l.kind == "path" {
		t.changePath(op, l)
	}
}
func (t *motionTimeline) drawScene(p *ui.Painter, tr canvasTransform, ink s.Color) bool {
	l := t.current()
	if l != nil && (t.pending == "seqPair" || t.pending == "link") {
		t.drawPairs(p, tr, l, ink)
		if t.pending == "seqPair" {
			return true
		}
	}
	if t.pending == "link" {
		a, b := t.lineStart, t.lineEnd
		a = tr.point(a.X, a.Y)
		b = tr.point(b.X, b.Y)
		drawSegment(p, a.X, a.Y, b.X, b.Y, 2, ink)
		drawSeqArrow(p, a, b, ink)
		return true
	}
	if t.pose != nil && !t.isNextPose() || t.onion {
		for _, id := range t.selection {
			src := t.cv.Plan.At(max(0, t.source-1)).S.Elements[id]
			if t.pose != nil {
				if t.isNextPose() && t.pose.next.pending[id] != nil {
					continue
				}
				src = t.pose.start[id]
			}
			if src != nil {
				t.ghostRect(p, tr, src, s.Hex("#ae7be6"), "")
			}
		}
	}
	if l == nil {
		return false
	}
	for _, id := range l.targets {
		n := t.frame.ByID(id)
		if n == nil || n.Alpha < .015 {
			o := t.cv.Plan.At(t.source).S.Elements[id]
			if o == nil {
				o = t.cv.Plan.At(max(0, t.source-1)).S.Elements[id]
			}
			if o != nil {
				t.ghostRect(p, tr, store.With(o, t.frame.TimelineProbe[id]), ink, t.msg("seqGhost"))
			}
		}
	}
	if l.kind == "path" && t.pose == nil {
		t.drawPath(p, tr, l, ink)
		return true
	}
	if strings.HasPrefix(l.kind, "camera.") && t.overview {
		t.drawView(p, tr, l, ink)
		if len(store.List(l.spec["path"])) > 1 {
			t.drawPath(p, tr, l, ink)
		}
		return true
	}
	return false
}
func (t *motionTimeline) ghostRect(p *ui.Painter, tr canvasTransform, o O, ink s.Color, label string) {
	x, y := float32(store.Num(o["x"], 0)), float32(store.Num(o["y"], 0))
	a := tr.point(x, y)
	box := ui.Rect{X: a.X, Y: a.Y, W: tr.k * float32(store.Num(o["w"], 80)), H: tr.k * float32(store.Num(o["h"], 46))}
	p.Fill(box, seqTint(ink, 32), 3)
	p.Border(box, seqTint(ink, 181), 1.5, 3)
	if label != "" {
		t.renderer.Label(p, box, label, 12, 640, ink, "center")
	}
}
func (t *motionTimeline) press(ev ui.PointerEvent) bool {
	if ev.Button != 0 || t.panKey {
		return false
	}
	l := t.current()
	if t.pending == "seqPair" && l != nil {
		return t.pairPointer(ev, l)
	}
	if t.pending == "seqReuse" && l != nil {
		return t.reuseLine(ev, l)
	}
	if t.pending == "seqCameraTarget" && l != nil {
		_, id := t.hit(ev.X, ev.Y)
		if id == "" {
			t.warn("fx.requiresTargets")
			return true
		}
		t.pending = ""
		t.commit([]any{l.patch(O{"targets": []string{id}}, "viewId", "rect", "camera", "path")})
		return true
	}
	if l != nil && t.pose == nil {
		view := strings.HasPrefix(l.kind, "camera.") && t.overview
		if l.kind == "path" || view && len(store.List(l.spec["path"])) > 1 {
			if t.pathPointer(ev, l) {
				return true
			}
		}
		if view && t.viewPointer(ev, l) {
			return true
		}
	}
	return false
}
func (t *motionTimeline) reuseLine(ev ui.PointerEvent, l *seqLane) bool {
	_, id := t.hit(ev.X, ev.Y)
	n := t.frame.ByID(id)
	if n == nil || n.ID == l.owner {
		t.warn("seqReuseHint")
		return true
	}
	tr := t.tr()
	space := t.space(l, l.spec)
	var points []any
	add := func(x, y float32) {
		q := space.local(tr, tr.point(x, y))
		points = append(points, O{"x": q.x, "y": q.y})
	}
	curve := "linear"
	if n.Kind == "edge" {
		v := n.Path
		add(v[0], v[1])
		if v[6] != 0 {
			add(v[2], v[3])
			curve = "bezier"
		}
		add(v[4], v[5])
	} else if n.Geometry != nil {
		// Flatten each segment onto the same frame as the selected target. This
		// includes parent transforms and the current orthographic view.
		var prev, start ui.Point
		for _, op := range n.Geometry.Ops {
			if len(op) == 0 {
				continue
			}
			if op[0] == 4 {
				add(start.X, start.Y)
				break
			}
			var seg []ui.Point
			for i := 1; i+1 < len(op); i += 2 {
				x, y := n.Point(op[i], op[i+1])
				seg = append(seg, ui.Point{X: x, Y: y})
			}
			if len(seg) == 0 {
				continue
			}
			if op[0] == 0 {
				if len(points) > 0 {
					break
				}
				start = seg[0]
			}
			if len(seg) > 1 {
				part := append([]ui.Point{prev}, seg...)
				for j := 1; j < 12; j++ {
					v := pathMeasure(part, float32(j)/12)
					add(v.X, v.Y)
				}
			}
			prev = seg[len(seg)-1]
			add(prev.X, prev.Y)
		}
	}
	if len(points) < 2 || len(points) > 256 {
		t.warn("seqReuseHint")
		return true
	}
	t.pending = ""
	t.commit([]any{l.patch(O{"path": points, "curve": curve})})
	return true
}
func (t *motionTimeline) pairPointer(ev ui.PointerEvent, l *seqLane) bool {
	if t.locked(l) {
		t.warn("seqLocked")
		return true
	}
	id := t.pairHit(ev.X, ev.Y, "")
	if id == "" {
		t.warn("seqPairHint")
		return true
	}
	tr := t.tr()
	t.lineStart = tr.local(ev.X, ev.Y)
	t.lineEnd = t.lineStart
	t.pending = "link"
	t.newPartDrag(func(v ui.PointerEvent) error {
		t.lineEnd = tr.local(v.X, v.Y)
		if v.Kind == ui.PointerRelease {
			t.pending = ""
			target := t.pairHit(v.X, v.Y, id)
			t.pairBoxes = nil
			if target == "" || id == target {
				return errors.New(t.msg("seqPairHint"))
			}
			src, dest := slices.Clone(l.targets), destinationIDs(l)
			if slices.Contains(src, target) || slices.Contains(dest, id) {
				return errors.New(t.msg("seqDuplicatePair"))
			}
			a := slices.Index(src, id)
			if l.kind == "split" {
				src = []string{id}
				if !slices.Contains(dest, target) {
					dest = append(dest, target)
				}
			} else if l.kind == "merge" {
				dest = []string{target}
				if a < 0 {
					src = append(src, id)
				}
			} else {
				if a < 0 {
					a = len(src)
					src = append(src, id)
				}
				if prior := slices.Index(dest, target); prior >= 0 && prior != a {
					return errors.New(t.msg("seqDuplicatePair"))
				}
				if a < len(dest) {
					dest[a] = target
				} else {
					dest = append(dest, target)
				}
			}
			// The renderer maps objects by position in targets and to.
			// Keep the optional glyph/outline index pairs intact.
			t.commit([]any{l.patch(O{"targets": src, "to": dest})})
		}
		return nil
	}, func() { t.pending = ""; t.pairBoxes = nil }, s.CursorCrosshair)
	return true
}
func (t *motionTimeline) viewportRect(l *seqLane) ui.Rect {
	if t.cameraRect != nil {
		return *t.cameraRect
	}
	v := l.spec
	if box := store.Obj(v["rect"]); box != nil {
		return ui.Rect{X: float32(store.Num(box["x"], 0)), Y: float32(store.Num(box["y"], 0)), W: float32(store.Num(box["w"], 0)), H: float32(store.Num(box["h"], 0))}
	}
	w, h := t.frame.Width, t.frame.Height
	cam := store.With(t.frame.CameraState, store.Obj(v["camera"]))
	z := float32(max(.001, store.Num(cam["zoom"], 1)))
	x, y := float32(store.Num(cam["x"], float64(w)/2)), float32(store.Num(cam["y"], float64(h)/2))
	return ui.Rect{X: x - w/z/2, Y: y - h/z/2, W: w / z, H: h / z}
}
func (t *motionTimeline) drawView(p *ui.Painter, tr canvasTransform, l *seqLane, ink s.Color) {
	r := t.viewportRect(l)
	b := tr.rect([4]float32{r.X, r.Y, r.W, r.H})
	p.Fill(b, seqTint(ink, 15), 3)
	p.Border(b, ink, 2, 3)
	shapeDot(p, ui.Point{X: b.X + b.W, Y: b.Y + b.H}, ink, false)
	t.renderer.Label(p, ui.Rect{X: b.X + 8, Y: b.Y + 4, W: 140, H: 21}, t.msg("seqViewBox"), 12, 620, ink, "left")
}
func (t *motionTimeline) viewPointer(ev ui.PointerEvent, l *seqLane) bool {
	tr := t.tr()
	at := tr.local(ev.X, ev.Y)
	origin := t.viewportRect(l)
	corner := math.Hypot(float64((origin.X+origin.W-at.X)*tr.k), float64((origin.Y+origin.H-at.Y)*tr.k)) < 13
	if !corner && !insideRect(origin, at.X, at.Y) {
		return false
	}
	if t.locked(l) {
		t.warn("seqLocked")
		return true
	}
	t.newPartDrag(func(v ui.PointerEvent) error {
		r := origin
		pt := tr.local(v.X, v.Y)
		dx, dy := pt.X-at.X, pt.Y-at.Y
		if t.cameraRect == nil && math.Abs(float64(dx))+math.Abs(float64(dy)) < 1 {
			return nil
		}
		if corner {
			r.W = max(20, r.W+dx)
			r.H = max(20, r.H+dy)
			if v.Mods&ui.Shift != 0 {
				r.H = r.W * origin.H / max(1, origin.W)
			}
		} else {
			r.X += dx
			r.Y += dy
		}
		t.cameraRect = &r
		if v.Kind == ui.PointerRelease {
			t.cameraRect = nil
			t.commit([]any{l.patch(O{"rect": O{"x": r.X, "y": r.Y, "w": r.W, "h": r.H}, "targets": []string{}, "padding": 0}, "viewId", "camera", "path", "lookPath")})
		}
		return nil
	}, func() { t.cameraRect = nil }, s.CursorMove)
	return true
}
func (t *motionTimeline) viewCommand(op string, l *seqLane) {
	switch op {
	case "seqViewReset":
		c := O{"x": t.frame.Width / 2, "y": t.frame.Height / 2, "zoom": 1, "roll": 0, "tiltX": 0, "tiltY": 0}
		t.commit([]any{l.patch(O{"camera": c, "targets": []string{}}, "rect", "path", "lookPath", "viewId")})
	case "seqCameraTarget":
		t.pending = op
		t.warn("seqTargetHint")
	case "seqViewRoute":
		if len(store.List(l.spec["path"])) > 1 {
			t.pending = "seqDraw"
			t.warn("seqDrawHint")
			return
		}
		from := t.cv.Plan.At(max(0, t.source-1)).S.Camera
		v := t.viewportRect(l)
		t.commit([]any{l.patch(O{"path": []any{O{"x": from["x"], "y": from["y"]}, O{"x": v.X + v.W/2, "y": v.Y + v.H/2}}, "curve": "linear"})})
	case "seqCameraSave":
		d := t.newDialog(op, 420)
		d.build = func() {
			name := d.field("title", "")
			pad := d.num("seqPadding", store.Num(l.spec["padding"], 0))
			d.single(func() (O, error) {
				n, err := numberField(pad, 0, 100000)
				if err != nil {
					return nil, err
				}
				row := O{"id": store.Unique("view"), "title": cmp.Or(strings.TrimSpace(name.Peek()), d.T("camera")), "padding": n}
				for _, k := range []string{"rect", "path", "lookPath", "curve", "targets"} {
					if store.Has(l.spec, k) {
						row[k] = l.spec[k]
					}
				}
				row["camera"] = store.Obj(l.spec["camera"])
				if row["camera"] == nil {
					row["camera"] = t.frame.CameraState
				}
				return O{"type": "upsert_scene_item", "scene_id": d.scene, "collection": "namedViews", "record": row}, nil
			})
		}
		d.show()
	}
}
func (t *motionTimeline) inspector() {
	ui.Dynamic(func() {
		t.change.Get()
		p := t.h.prefs
		if t.pose != nil {
			if t.isNextPose() {
				t.nextPoseOptions()
				return
			}
			ui.Text(t.msg("seqPoseMode")).Style(s.FontWeight(s.Bold))
			ui.Text(t.notice.Get).Style(s.Width(s.Fill), s.FontSize(12))
			ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
				p.ToolKey(t.msg("seqPoseApply"), true, func() { t.run("seqEnd") })
				p.ToolKey(t.msg("cancel"), false, t.leave)
			})
			return
		}
		ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
			p.ToolMenu(t.msg("addMotion"), t.catalog(false), t.run)
			p.ToolIcon("preview", t.msg("preview"), t.playing, t.source == 0 && !t.interactive(), func() { t.toggle(1) })
			p.ToolIcon("seqFilter", t.msg("seqFilter"), t.filter, false, func() { t.run("seqFilter") })
		})
		small := func(txt string) {
			ui.Text(txt).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		}
		if t.pending != "" {
			small(t.notice.Peek())
		}
		if len(t.lanes) == 0 {
			small(t.msg("seqEmpty"))
			return
		}
		current := t.current()
		if current != nil {
			ui.Divider()
			title := current.visualName(t)
			ui.Text(title).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.FontSize(14))
			small(fmt.Sprintf("%s   ·   %d – %d ms", t.label(current.owner), current.start, current.end))
			t.timingInputs(current)
			ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
				p.ToolMenu(t.msg("seqActionEdit"), t.specific(current), t.run)
				p.ToolMenu(t.msg("more"), t.laneChoices(current), t.run)
				if current.kind == "path" {
					p.ToolKey(t.msg("seqRelative"), current.raw["relativePath"] == true, func() { t.run("seqRelative") })
				}
			})
			if current.kind == "path" {
				small(t.msg("seqPathHint"))
			}
			if strings.HasPrefix(current.kind, "camera.") {
				small(t.msg("seqViewHint"))
			}
			if current.kind == "keyframes" {
				small(t.msg("seqKeyHint"))
			}
		}
		ui.Divider()
		small(t.msg("seqLegend"))
		for _, l := range t.lanes {
			if t.filter && len(t.selection) > 0 && !t.related(l) {
				continue
			}
			text := fmt.Sprintf("%s   ·   %s    %d ms", l.visualName(t), t.label(l.owner), l.end-l.start)
			p.ToolKey(text, slices.Contains(t.selected, l.uid), func() { t.selectLane(l, false, true); t.reveal(l) }).Style(s.Width(s.Fill), s.Overflow(s.Clip)).Tooltip(text)
		}
		ui.Dynamic(func() {
			if msg := t.notice.Get(); msg != "" {
				small(msg)
			}
		})
	})
}
func (t *motionTimeline) reveal(l *seqLane) {
	if t.fold[l.owner] {
		delete(t.fold, l.owner)
		t.rowsForSelection()
	}
	if i := slices.IndexFunc(t.rows, func(r seqRow) bool { return r.lane == l }); i >= 0 {
		t.top = max(0, i-1)
	}
	t.clamp()
	t.paintRail()
}
func (t *motionTimeline) timingInputs(l *seqLane) {
	p := t.h.prefs
	rev := t.cv.Revision
	start, dur := ui.NewSignal(fmt.Sprint(l.start)), ui.NewSignal(fmt.Sprint(l.end-l.start))
	ui.Row().Style(centeredRow).Children(func() {
		apply := func() {
			if t.locked(l) || rev != t.cv.Revision {
				t.warn("seqLocked")
				return
			}
			var a, b int
			if _, err := fmt.Sscan(start.Peek(), &a); err != nil {
				t.warn("MOTION_TIME")
				return
			}
			if _, err := fmt.Sscan(dur.Peek(), &b); err != nil {
				t.warn("MOTION_TIME")
				return
			}
			if a < 0 || b < 0 || a+b > 600000 || b != l.end-l.start && l.raw["durationLock"] == true {
				t.warn("MOTION_TIME")
				return
			}
			_, cmds, _, err := t.retime("shift", a-l.start, false)
			if err != nil {
				t.report(err)
				return
			}
			if b != l.end-l.start {
				data := O{}
				l.duration(b, data)
				cmds = append(cmds, l.patch(data))
			}
			t.commit(cmds)
		}
		p.Field(t.msg("at"), start).OnSubmit(apply).Style(fillRest).Tooltip(t.msg("at"))
		p.Field(t.msg("duration"), dur).OnSubmit(apply).Style(fillRest).Tooltip(t.msg("duration"))
		p.ToolIcon("check", t.msg("apply"), false, t.locked(l), apply)
	})
}
