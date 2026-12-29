package app

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A lane is a view onto an existing source action, never another saved track.
type seqLane struct {
	uid, id, kind, owner string
	targets              []string
	raw, spec            O
	times                []any
	order, start, end    int
	legacy, disabled     bool
}

func (l *seqLane) timing() any {
	if v := l.raw["at"]; v != nil {
		return v
	}
	if l.order > 0 {
		if l.raw["trigger"] == "with" {
			return "<<"
		}
		if l.raw["trigger"] == "after" {
			return "<"
		}
	}
	return nil
}
func (l *seqLane) cmd(op string) O {
	c := O{"type": "edit_timeline", "operation": op}
	if l.legacy {
		c["op_id"] = l.id
	} else {
		c["action_id"] = l.id
	}
	return c
}
func (l *seqLane) patch(patch O, unset ...string) O {
	c := l.cmd("patch")
	c["patch"] = patch
	if len(unset) > 0 {
		c["unset"] = unset
	}
	return c
}
func (l *seqLane) duration(ms int, p O) {
	if l.legacy {
		p["anim"] = store.With(store.Obj(l.raw["anim"]), O{"duration": ms})
	} else {
		p["durationMs"] = ms
		p["speed"] = 1
	}
}

// Imported and generated actions often store every transform as "update".
// Use the same specific name in the animation list and the timeline. Unknown
// or non-geometric changes must not look like a pure move.
func updateLabel(patch O) string {
	label := ""
	for key := range patch {
		var op string
		switch key {
		case "x", "y":
			op = "actionMove"
		case "w", "h":
			op = "poseScale"
		case "rotateZ":
			op = "rotate"
		default:
			return "update"
		}
		if label != "" && label != op {
			label = "actionTransform"
		} else {
			label = op
		}
	}
	return cmp.Or(label, "update")
}

func (l *seqLane) visualName(t *motionTimeline) string {
	if l.legacy {
		if l.kind == "update" {
			return t.msg(updateLabel(store.Obj(l.raw["set"])))
		}
		return t.msg(l.kind)
	}
	if l.kind == "keyframes" {
		key := store.Str(l.raw["property"])
		return cmp.Or(store.Str(store.Obj(propertyCatalog[key])[t.h.prefs.Language]), key)
	}
	if n := store.Str(store.Obj(seqCatalog[l.kind])[t.h.prefs.Language]); n != "" {
		return n
	}
	return l.kind
}

var seqCatalog = store.Obj(store.MotionCatalog()["x-catalog"])

type seqRow struct {
	lane     *seqLane
	owner    string
	children []*seqLane
}
type seqTime struct{ start, end int }
type seqBounds struct{ lo, hi int }
type motionTimeline struct {
	recordFrom int
	browser    animationBrowser
	*nativeEditor
	overview                                     bool
	pending                                      string
	pairBoxes                                    []seqEndpoint
	pathDraft                                    O
	cameraRect                                   *ui.Rect
	lineStart, lineEnd                           ui.Point
	base                                         map[string]O
	body                                         ui.Element
	change                                       *ui.Signal[int]
	readout, notice                              *ui.Signal[string]
	scene, step                                  string
	idx, source, offset, duration, limit         int
	lanes                                        []*seqLane
	rows                                         []seqRow
	lookup                                       map[string]*seqLane
	selected                                     []string
	fold, lock, muted, solo                      map[string]bool
	owners                                       []string
	top                                          int
	width, height, zoom, scroll                  float32
	head                                         int
	mode, playRange                              string
	playing, internal, filter, loop, auto, onion bool
	speed                                        float64
	playIndex, playTime, loopA, loopB            int
	trial                                        seqInteraction
	timer                                        func()
	drag                                         *seqGesture
	copied                                       []O
	clipboardKeys                                []any
	clipboardProp                                string
	keyIndex                                     int
	keyTarget                                    string
	keyMulti                                     []int
	editPoint                                    int
	pose                                         *seqPose
	writing                                      bool
}

func newMotionTimeline(e *nativeEditor) *motionTimeline {
	t := &motionTimeline{nativeEditor: e, browser: newAnimationBrowser(), change: ui.NewSignal(0), readout: ui.NewSignal(""), notice: ui.NewSignal(""), zoom: 1, speed: 1, mode: "seqObject", keyIndex: -1, editPoint: -1, playRange: "seqStep"}
	return t
}
func (t *motionTimeline) msg(k string) string { return t.h.prefs.T(k) }
func (t *motionTimeline) touch() {
	t.change.Set(t.change.Peek() + 1)
	t.paintRail()
}
func (t *motionTimeline) paintRail() {
	if t.body.Valid() {
		t.body.Repaint()
	}
}
func (t *motionTimeline) sync(sceneChange, sample bool) {
	if t.internal {
		return
	}
	if sample || !slices.Equal(t.selection, t.owners) {
		if picker := t.browser.picker.Peek(); picker != nil && !picker.valid() {
			picker.cancel()
		}
		if t.browser.plan != t.cv.Plan {
			t.browser.plan = nil
			t.browser.steps = nil
		}
	}
	if sceneChange {
		t.browser.reset()
		t.fold = map[string]bool{}
		t.lock = map[string]bool{}
		t.muted = map[string]bool{}
		t.solo = map[string]bool{}
		t.zoom = 1
		t.copied = nil
		t.clipboardKeys = nil
	}
	if sample {
		t.halt()
		t.drag = nil
		if sceneChange || t.writing {
			t.pose = nil
		}
		t.pending = ""
		t.pairBoxes = nil
		t.pathDraft = nil
		t.cameraRect = nil
		t.base = nil
		old := t.step
		t.scene = t.cv.Navigator.Scene
		plan := t.cv.Plan
		t.idx = t.cv.Index
		t.source = t.idx
		t.offset = 0
		if t.idx == 0 && len(plan.Steps) > 0 {
			t.source = 1
		}
		st := plan.At(t.source)
		t.duration = st.Duration
		needLanes := t.h.shell.MotionOpen() || t.h.shell.AnimationsOpen() || len(t.selected) > 0
		if !needLanes {
			t.lanes = nil
			t.lookup = nil
			t.rows = nil
		}
		if st.Window != nil {
			t.offset = st.Window.Offset
			t.source += st.Window.Ahead
		}
		t.step = plan.ID(t.source)
		t.limit = max(1, t.duration)
		if sceneChange || old != t.step {
			t.auto = false
			t.recordFrom = 0
		}
		if sceneChange || old != t.step || t.idx == 0 && t.pose == nil {
			t.selected = nil
			t.pose = nil
			t.keyIndex = -1
			t.keyTarget = ""
			t.keyMulti = nil
			t.editPoint = -1
			t.mode = "seqObject"
			t.loopA, t.loopB = 0, 0
			t.head = 0
			t.top = 0
			t.scroll = 0
		}
		t.head = min(t.head, t.duration)
		if t.clock.enabled && t.idx > 0 {
			t.head = t.clock.ms
		}
		t.notice.Set("")
		if needLanes {
			t.readLanes()
		}
		t.selected = slices.DeleteFunc(t.selected, func(s string) bool { return t.lookup[s] == nil })
		if t.pose != nil && t.pose.rev != t.cv.Revision {
			t.warn("seqPoseChanged")
		}
		if t.mode == "seqAction" && (len(t.selected) > 0 || t.pose != nil) {
			t.sampleAt(t.head, nil)
		}
	} else if !slices.Equal(t.selection, t.owners) {
		t.objectSelection()
		return
	}
	t.rowsForSelection()
	t.updateTime(t.idx, t.head)
	t.touch()
}
func (t *motionTimeline) readLanes() { t.loadLanes(true) }
func (t *motionTimeline) loadLanes(withKeys bool) {
	t.lanes = nil
	t.lookup = map[string]*seqLane{}
	if t.source == 0 {
		return
	}
	st := t.cv.Plan.At(t.source)
	info := recAt(store.List(t.cv.Plan.Doc["steps"]), t.source-1)
	ops := map[string]*store.Track{}
	for _, a := range st.Tracks {
		ops[a.OpID] = a
	}
	samples := map[string]store.MotionTrack{}
	for _, a := range st.Motion {
		samples[recID(a.Spec)] = a
	}
	add := func(l *seqLane) {
		if len(l.targets) > 0 {
			l.owner = l.targets[0]
		}
		t.lanes = append(t.lanes, l)
		t.lookup[l.uid] = l
	}
	for j, raw := range store.List(info["ops"]) {
		o := store.Obj(raw)
		id := store.Str(o["op_id"])
		op := ops[id]
		if op == nil {
			continue
		}
		l := &seqLane{uid: "o" + id, id: id, raw: o, spec: o, legacy: true, order: j, start: op.Start, end: op.End, kind: op.Action}
		if op.ID != "" {
			l.targets = []string{op.ID}
		}
		add(l)
	}
	for j, raw := range store.List(info["x-motion"]) {
		o := store.Obj(raw)
		id := recID(o)
		a, ok := samples[id]
		if !ok {
			a.Spec = o
			a.Start = int(store.Num(o["at"], 0))
			a.End = a.Start + int(store.Num(o["durationMs"], 280))
		}
		l := &seqLane{uid: "m" + id, id: id, raw: o, spec: a.Spec, order: j, start: a.Start, end: a.End, kind: store.Str(o["kind"]), disabled: !ok, targets: vals(store.List(a.Spec["targets"]))}
		if withKeys && l.kind == "keyframes" && l.spec["ease"] != "linear" {
			if got, err := stage.AuthorMotion("keyClock", O{"action": l.spec, "t": 0}); err == nil {
				l.times = store.List(got["times"])
			}
		}
		add(l)
	}
}
func (t *motionTimeline) rowsForSelection() {
	t.owners = slices.Clone(t.selection)
	t.rows = nil
	groups := map[string][]*seqLane{}
	var order []string
	for _, l := range t.lanes {
		if t.filter && len(t.selection) > 0 && !t.related(l) {
			continue
		}
		if groups[l.owner] == nil {
			order = append(order, l.owner)
		}
		groups[l.owner] = append(groups[l.owner], l)
	}
	sel := func(s string) int {
		if slices.Contains(t.selection, s) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(order, func(a, b string) int { return sel(a) - sel(b) })
	for _, id := range order {
		list := groups[id]
		t.rows = append(t.rows, seqRow{owner: id, children: list})
		if !t.fold[id] {
			for _, l := range list {
				t.rows = append(t.rows, seqRow{lane: l, owner: id})
			}
		}
	}
	t.top = min(t.top, max(0, len(t.rows)-1))
}
func (t *motionTimeline) related(l *seqLane) bool {
	for _, id := range l.targets {
		if slices.Contains(t.selection, id) {
			return true
		}
	}
	return false
}
func (t *motionTimeline) objectSelection() {
	if t.internal {
		return
	}
	if t.isNextPose() {
		t.rowsForSelection()
		t.sampleAt(t.head, nil)
		t.touch()
		return
	}
	if t.mode != "seqObject" {
		t.leave()
	}
	t.selected = nil
	t.keyTarget = ""
	t.top = 0
	t.keyIndex = -1
	t.keyMulti = nil
	t.editPoint = -1
	t.rowsForSelection()
	t.touch()
}
func (t *motionTimeline) leave() {
	if t.isNextPose() {
		t.cancelNextPose()
		return
	}
	wasPreview := t.playIndex != 0
	t.halt()
	t.pending = ""
	t.pairBoxes = nil
	t.pathDraft = nil
	t.base = nil
	t.cameraRect = nil
	t.overview = false
	if (wasPreview || t.mode != "seqObject") && t.cv != nil {
		t.mode = "seqObject"
		t.sample(math.Inf(1), nil)
	}
	t.drag = nil
	t.pose = nil
	t.keyIndex = -1
	t.keyMulti = nil
	t.editPoint = -1
	t.selected = nil
	t.notice.Set("")
	t.touch()
}
func (t *motionTimeline) current() *seqLane {
	if len(t.selected) > 0 {
		return t.lookup[t.selected[len(t.selected)-1]]
	}
	return nil
}
func (t *motionTimeline) locked(l *seqLane) bool { return l.raw["locked"] == true || t.lock[l.uid] }
func (t *motionTimeline) report(err error) {
	if err == nil {
		t.notice.Set("")
		return
	}
	if msg := t.msg(err.Error()); msg != err.Error() {
		t.notice.Set(msg)
		return
	}
	t.notice.Set(t.h.fileError(err))
}
func (t *motionTimeline) warn(k string) { t.notice.Set(t.msg(k)) }
func (t *motionTimeline) selectLane(l *seqLane, extend, seek bool) {
	if l == nil || t.pose != nil {
		return
	}
	t.halt()
	if t.idx == 0 {
		if err := t.h.act("seek", "1"); err != nil {
			t.report(err)
			return
		}
	}
	if extend {
		t.selected = selectedIDs(t.selected, l.uid, true)
	} else {
		t.selected = []string{l.uid}
	}
	if len(t.selected) == 0 {
		t.leave()
		return
	}
	t.keyIndex = -1
	t.keyMulti = nil
	t.keyTarget = t.focusTarget(l)
	t.editPoint = -1
	t.pose = nil
	t.mode = "seqAction"
	t.overview = strings.HasPrefix(l.kind, "camera.")
	t.pending = ""
	t.pairBoxes = nil
	t.base = nil
	t.pathDraft = nil
	t.cameraRect = nil
	t.notice.Set("")
	ids := []string{}
	for _, k := range t.selected {
		if it := t.lookup[k]; it != nil {
			for _, id := range it.targets {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
	}
	t.internal = true
	t.choose(ids)
	t.internal = false
	t.owners = slices.Clone(ids)
	if seek {
		ms := l.start - t.offset
		if t.inTime() {
			ms = t.clock.ms
		}
		t.sampleAt(ms, nil)
		if l.owner != "" && !slices.Contains(t.selection, l.owner) {
			t.warn("timeLocate")
		}
	}
	t.touch()
}
func (t *motionTimeline) apply(cmds []any, focus string, rev uint64) error {
	if len(cmds) == 0 {
		return nil
	}
	for _, v := range cmds {
		c := store.Obj(v)
		c["scene_id"] = t.scene
		if !store.Has(c, "step_id") && c["type"] == "edit_timeline" {
			c["step_id"] = t.step
		}
	}
	arg := O{"commands": cmds, "scene": t.scene, "revision": rev}
	if focus != "" {
		arg["step"] = focus
	}
	if t.h.sceneID != t.scene || t.h.doc.Read().Revision != rev {
		return errors.New("CONFLICT")
	}
	return t.h.act("page.commands", jsonText(arg))
}
func (t *motionTimeline) commit(cmds []any) bool {
	err := t.apply(cmds, "", t.cv.Revision)
	t.report(err)
	return err == nil
}
func (t *motionTimeline) updateTime(idx, ms int) {
	t.readout.Set(fmt.Sprintf("%02d   %d ms", idx, ms))
	t.paintRail()
}
func (t *motionTimeline) overlays(draft map[string]O) []any {
	isolate := t.playIndex != 0 && t.playRange == "seqSelected" && len(t.selected) > 0
	if !isolate && len(t.muted) == 0 && len(t.solo) == 0 && len(draft) == 0 {
		return nil
	}
	var changes []any
	only := slices.ContainsFunc(t.lanes, func(l *seqLane) bool { return t.solo[l.uid] })
	for _, l := range t.lanes {
		patch := draft[l.uid]
		skip := t.muted[l.uid] || only && !t.solo[l.uid] || isolate && !slices.Contains(t.selected, l.uid)
		if skip || patch != nil {
			changes = append(changes, store.With(O{"id": l.id, "op": l.legacy, "skip": skip}, patch))
		}
	}
	return changes
}
func (t *motionTimeline) frameAt(i, ms int, overrides map[string]O) error {
	if t.eval == nil {
		return errors.New("NO_SCENE")
	}
	editing := t.playIndex == 0
	opts := O{"handles": editing}
	if !editing && t.interactive() && !t.playing {
		opts["interactions"] = t.trial.history
		opts["preview"] = true
		opts["simulate"] = true
		opts["captureSimulation"] = true
	}
	if editing {
		t.editOptions(i, opts)
		opts["editClock"] = true
		opts["timelineProbe"] = t.selection
		if t.overview {
			opts["canvasOverview"] = true
		}
		t.includePoseObjects(opts)
		if t.pose != nil && (!t.isNextPose() || !t.pose.next.compare) && len(t.pose.finish) > 0 {
			opts["edit"] = t.pose.finish
		}
	}
	if t.cv.Ortho && editing {
		opts["flat"] = true
	}
	if i == max(1, t.idx) || (i == 0 && t.idx == 0) {
		if edits := t.overlays(overrides); len(edits) > 0 {
			opts["timelineDraft"] = edits
		}
	}
	f, err := t.eval.Sample(i, float64(ms), opts)
	if err == nil && editing && t.base == nil {
		if l := t.current(); l != nil && l.kind == "path" {
			if origin, e := t.eval.Sample(i, float64(max(0, l.start-t.offset)), t.editOptions(i, O{"timelineDraft": []any{O{"id": l.id, "skip": true}}, "timelineProbe": t.selection})); e == nil {
				t.base = origin.TimelineProbe
			}
		}
	}
	if err != nil {
		return err
	}
	t.frame = &stage.Delta{Frame: *f}
	if editing && i == t.cv.Index && len(overrides) == 0 && t.pose == nil {
		t.acceptMoment(ms, t.frame)
	}
	t.problem = ""
	t.repaint()
	return nil
}
func (t *motionTimeline) sampleAt(ms int, draft map[string]O) {
	end := t.duration
	if len(draft) > 0 {
		end = max(end, ms)
	}
	t.head = min(end, max(0, ms))
	if err := t.frameAt(t.idx, t.head, draft); err != nil {
		t.report(err)
	}
	t.updateTime(t.idx, t.head)
}
func (t *motionTimeline) moveHead(ms int) {
	t.halt()
	if t.idx == 0 && t.source != 0 {
		if err := t.h.act("seek", "1"); err != nil {
			t.report(err)
			return
		}
	}
	t.mode = "seqAction"
	t.sampleAt(ms, nil)
	t.touch()
}
func (t *motionTimeline) halt() {
	if t.timer != nil {
		t.timer()
		t.timer = nil
	}
	if t.playIndex != 0 || t.playing {
		t.playIndex = 0
		t.playing = false
		t.trial = seqInteraction{}
		t.previewing.Set(false)
		t.progress.Set(1)
		t.touch()
	}
}
func (t *motionTimeline) bounds(i int) seqBounds {
	b := seqBounds{0, t.cv.Plan.At(i).Duration}
	if i == max(1, t.idx) {
		if t.playRange == "seqSelected" && len(t.selected) > 0 {
			b.lo, b.hi = t.duration, 0
			for _, k := range t.selected {
				if l := t.lookup[k]; l != nil {
					b.lo = min(b.lo, max(0, l.start-t.offset))
					b.hi = max(b.hi, min(t.duration, l.end-t.offset))
				}
			}
		} else if t.playRange == "seqRegion" && t.loopB > t.loopA {
			b.lo, b.hi = min(t.duration, t.loopA), min(t.duration, t.loopB)
		}
	}
	b.hi = max(b.lo, b.hi)
	return b
}
func (t *motionTimeline) stopPlayback() {
	t.halt()
	t.notice.Set("")
	if t.mode == "seqObject" {
		t.sample(math.Inf(1), nil)
	} else {
		t.sampleAt(t.head, nil)
	}
	t.updateTime(t.idx, t.head)
	t.touch()
}
func (t *motionTimeline) toggle(dir int) {
	t.togglePreview(dir, "")
}

// The animation pane starts a range from its beginning. Keyboard and
// timeline controls resume from the playhead or the paused preview.
func (t *motionTimeline) togglePreview(dir int, scope string) {
	if !t.finishPose() {
		return
	}
	if t.playing {
		t.pausePreview()
		if t.interactive() {
			t.replayPreview(t.trial.history)
		}
		return
	}
	if t.ctx == nil || len(t.cv.Plan.Steps) == 0 && !t.interactive() {
		return
	}
	if err := t.commitText(); err != nil {
		t.report(err)
		return
	}
	t.clock.pause()
	t.clock.cancelSeek()
	t.stopFilm()
	t.cancelPreview()
	t.plane.Focus()
	t.hover = ""
	t.trial = seqInteraction{}
	t.notice.Set("")
	if scope != "" {
		t.playRange = scope
	}
	if len(t.cv.Plan.Steps) == 0 {
		// A static scene can still contain events and controls. Zero means stopped.
		t.playIndex = -1
		t.playTime = 0
		t.previewing.Set(true)
		t.replayPreview(nil)
		return
	}
	if t.playIndex == 0 {
		t.playIndex = max(1, t.idx)
		t.playTime = t.head
		if scope == "seqAcross" {
			t.playIndex = 1
		}
		b := t.bounds(t.playIndex)
		if dir > 0 && (scope != "" || t.playTime >= b.hi || t.playTime < b.lo) {
			t.playTime = b.lo
		}
		if dir < 0 && (t.playTime <= b.lo || t.playTime > b.hi) {
			t.playTime = b.hi
		}
	}
	t.playing = true
	t.previewing.Set(true)
	t.touch()
	last := time.Now()
	var tick func()
	tick = func() {
		if !t.playing {
			return
		}
		now := time.Now()
		delta := int(math.Round(float64(now.Sub(last)) * t.speed / float64(time.Millisecond)))
		if delta > 0 {
			last = now
		}
		t.playTime += dir * delta
		for {
			b := t.bounds(t.playIndex)
			if t.playTime >= b.lo && t.playTime <= b.hi && b.hi > b.lo {
				break
			}
			over := max(b.lo-t.playTime, t.playTime-b.hi, 0)
			next := t.playIndex + dir
			if t.playRange == "seqAcross" && next > 0 && next <= len(t.cv.Plan.Steps) {
				t.playIndex = next
				b = t.bounds(next)
			} else if t.loop {
				t.playIndex = max(1, t.idx)
				b = t.bounds(t.playIndex)
				over = 0
				if b.hi == b.lo {
					t.stopPlayback()
					return
				}
			} else {
				if t.interactive() {
					t.playTime = b.hi
					if dir < 0 {
						t.playTime = b.lo
					}
					t.replayPreview(nil)
				} else {
					i := t.playIndex
					ms := b.hi
					if dir < 0 {
						ms = b.lo
					}
					t.halt()
					if t.idx != i {
						if err := t.h.act("seek", strconv.Itoa(i)); err != nil {
							t.report(err)
							return
						}
					}
					t.seekMoment(ms)
				}
				return
			}
			if dir > 0 {
				t.playTime = b.lo + over
			} else {
				t.playTime = b.hi - over
			}
		}
		if err := t.frameAt(t.playIndex, t.playTime, nil); err != nil {
			t.stopPlayback()
			t.report(err)
			return
		}
		t.updateTime(t.playIndex, t.playTime)
		t.progress.Set(float64(t.playTime) / float64(max(1, t.cv.Plan.At(t.playIndex).Duration)))
		t.timer = t.ctx.After(16*time.Millisecond, tick)
	}
	tick()
}
func (t *motionTimeline) seek(i int) {
	t.stopPlayback()
	if i < 0 || i > len(t.cv.Plan.Steps) {
		return
	}
	t.report(t.h.act("seek", strconv.Itoa(i)))
}
func (t *motionTimeline) label(id string) string {
	if id == "" {
		return t.msg("camera")
	}
	o := t.stateAt().Elements[id]
	if o == nil {
		o = store.Definition(t.cv.Plan.Doc, id)
	}
	if o == nil && t.source > 0 {
		o = t.cv.Plan.At(t.source - 1).S.Elements[id]
	}
	name := cmp.Or(t.displayObjectName(o), id)
	return strings.Join(strings.Fields(name), " ")
}
