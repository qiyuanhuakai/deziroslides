package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The clock belongs to one view, never to a document or an exported step.
// A reused scene can have several independent page and drill-down instances.
type timeAddress struct{ workspace, page, scene, path, step string }
type editMoment struct {
	address timeAddress
	enabled bool
	ms      int
	write   string
	focus   []string
}

func (m editMoment) clone() editMoment { m.focus = slices.Clone(m.focus); return m }
func timeKey(v *CanvasView) timeAddress {
	if v == nil || v.Plan == nil {
		return timeAddress{}
	}
	n := v.Navigator
	a := timeAddress{workspace: n.Workspace, page: n.Current, scene: n.Scene, step: v.Plan.ID(v.Index)}
	for _, part := range n.Trail {
		a.path += "\x00" + part.ID
	}
	return a
}

type drawnMoment struct {
	address  timeAddress
	revision uint64
	ms       int
	frame    *stage.Delta
}
type editClock struct {
	references    []int
	pagesKnown    bool
	branch        *editBranch
	transformBack *transformVisit
	branches      map[timeAddress]*editBranch
	drawn         drawnMoment
	ghost         *timeOutline
	media         map[string]*timeMovie
	clipHint      string
	editMoment
	saved                              map[timeAddress]editMoment
	logical                            store.State
	revision                           uint64
	events                             *clockEvents
	sources                            map[string]*store.ObjectSources
	inherited                          map[string]*instanceSources
	controls                           map[string][]store.FieldDriver
	controlPlan                        *store.Plan
	controlStep                        int
	drivers                            map[string][]*clockDriver
	changed                            *ui.Signal[uint64]
	rail                               ui.Element
	input                              *ui.Signal[string]
	field                              *ui.TextInputElement
	typing                             bool
	width                              float32
	pending, stop                      func()
	newest                             int
	generation                         uint64
	dragging, playing, focused, filter bool
	origin                             editMoment
	stats                              seekStats
}
type seekStats struct {
	Requests, Draws, Skipped    int
	LastSampleUS, LastDrawLagUS int64
	ChangePoints                int
	queued                      time.Time
}

func (c *editClock) signal() {
	if c.input != nil && !c.typing {
		c.input.Set(clockText(c.ms))
	}
	if c.changed != nil {
		c.changed.Set(c.changed.Peek() + 1)
	}
	if c.rail.Valid() {
		c.rail.Repaint()
	}
}
func (c *editClock) pause() {
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
	if c.playing {
		c.playing = false
		c.signal()
	}
}
func (c *editClock) cancelSeek() {
	if c.pending != nil {
		c.pending()
		c.pending = nil
		c.stats.Skipped++
	}
	c.generation++
	c.dragging = false
}
func (c *editClock) prepare(v *CanvasView, restore *editorPosition) {
	c.pause()
	c.cancelSeek()
	next := timeKey(v)
	if c.saved == nil || next.workspace != c.address.workspace {
		c.saved = make(map[timeAddress]editMoment)
		c.branches = nil
		c.editMoment = editMoment{}
		c.stats = seekStats{}
	}
	if c.address != next {
		if !sameTransformScene(c.address, next) {
			c.transformBack = nil
		}
		c.typing = false
		if c.enabled {
			c.saved[c.address] = c.clone()
		}
		c.editMoment = c.saved[next].clone()
		c.address = next
		if c.enabled {
			v.Selection = slices.Clone(c.focus)
		}
	}
	if restore != nil && restore.when.address == next {
		c.editMoment = restore.when.clone()
		v.Selection = slices.Clone(restore.selected)
	}
	c.revision = v.Revision
	c.logical = store.State{}
	c.drawn = drawnMoment{}
	c.ghost = nil
	c.events = nil
	c.sources = nil
	c.references = nil
	c.pagesKnown = false
	c.inherited = nil
	c.controls = nil
	c.controlPlan = nil
	c.drivers = nil
	c.restoreBranch(v)
	if (v.Index == 0 || next.step == "") && c.branch == nil {
		c.enabled = false
	}
	if c.enabled {
		c.ms = min(max(0, c.ms), v.Plan.At(v.Index).Duration)
		if len(v.Selection) > 0 {
			c.focus = slices.Clone(v.Selection)
		}
		c.focus = slices.DeleteFunc(c.focus, func(id string) bool { return !clockHasObject(v, id) })
	} else {
		c.ms = 0
		c.focus = nil
	}
	c.signal()
}
func clockHasObject(v *CanvasView, id string) bool {
	if v == nil || v.Plan == nil {
		return false
	}
	step := v.Plan.At(v.Index)
	if step.S.Elements[id] != nil || step.P.Elements[id] != nil || v.Index > 0 && v.Plan.At(v.Index - 1).S.Elements[id] != nil {
		return true
	}
	if step.Window != nil {
		step = v.Plan.At(v.Index + step.Window.Ahead)
	}
	return slices.ContainsFunc(step.Tracks, func(t *store.Track) bool { return t.ID == id && t.Action == "create" })
}
func (e *nativeEditor) inTime() bool {
	return e != nil && e.cv != nil && e.clock.enabled && e.clock.logical.Elements != nil && e.clock.revision == e.cv.Revision && (e.cv.Index > 0 || e.clock.branch != nil)
}
func (h *host) editorState(r store.Snapshot) store.State {
	e := h.editor
	if e != nil && e.seq.isNextPose() && e.cv != nil && e.cv.Revision == r.Revision && h.index == e.cv.Index && h.sceneID == e.cv.Navigator.Scene {
		return e.stateAt()
	}
	if e.inTime() && e.clock.revision == r.Revision && h.index == e.cv.Index && h.sceneID == e.cv.Navigator.Scene && h.slideID == e.cv.Navigator.Current {
		return e.clock.logical
	}
	return r.At(h.index).S
}
func (e *nativeEditor) stateAt() store.State {
	base := e.cv.Plan.At(e.cv.Index).S
	if e.inTime() {
		base = e.clock.logical
	}
	if e.seq.isNextPose() {
		return e.seq.poseState(base)
	}
	return base
}
func clockVisible(frame *stage.Frame, s store.State, id string) bool {
	if frame == nil || s.Elements[id] == nil {
		return false
	}
	for _, n := range frame.Nodes {
		if n.Alpha <= .002 || n.Master || n.ComparisonOnly || n.Box[2] <= 0 || n.Box[3] <= 0 {
			continue
		}
		owner := n.ID
		for depth := 0; owner != "" && depth < 64; depth++ {
			if owner == id {
				return true
			}
			owner = store.Str(s.Elements[owner]["parentId"])
		}
	}
	return false
}
func (e *nativeEditor) timeSelection(ids []string) []string {
	if !e.inTime() || e.frame == nil {
		return ids
	}
	logical := e.stateAt()
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !clockVisible(&e.frame.Frame, logical, id) })
}

// Publish object values and selection as a pair. No file refresh, thumbnail
// invalidation, script events or history operation accompanies navigation.
func (e *nativeEditor) publishTime() {
	if e.cv == nil || e.h == nil {
		return
	}
	ids := e.selection
	if e.inTime() {
		ids = e.timeSelection(e.clock.focus)
	}
	if !slices.Equal(ids, e.selection) {
		e.chartFocus = chartSelection{}
		if e.part != nil && !slices.Contains(ids, e.part.owner) {
			e.clearPart()
		}
		e.keyObject = ""
		e.hover = ""
	}
	e.selection = slices.Clone(ids)
	e.h.selection = slices.Clone(ids)
	if !slices.Equal(e.cv.Selection, ids) {
		v := *e.cv
		v.Selection = slices.Clone(ids)
		e.cv = &v
		if e.state != nil {
			e.state.Set(&v)
		}
	}
	if shell := e.h.shell; shell != nil && shell.Model != nil && shell.Model.Peek() != nil {
		m := *shell.Model.Peek()
		s := e.stateAt()
		m.Camera = s.Camera
		m.Objects = slices.DeleteFunc(s.Objects(), func(o O) bool { return o == nil || store.Has(o, "x-master") })
		m.Selected = slices.Clone(ids)
		shell.Model.Set(&m)
	}
	e.syncClockGrid()
	if !e.clock.playing && !e.clock.dragging || len(ids) > 0 {
		e.toolsChanged()
	}
	e.clock.signal()
}
func (e *nativeEditor) acceptMoment(ms int, d *stage.Delta) {
	c := &e.clock
	if (e.cv.Index == 0 && c.branch == nil) || d == nil || d.EditFrame == nil {
		return
	}
	if !c.enabled {
		c.focus = slices.Clone(e.selection)
		c.address = timeKey(e.cv)
	}
	c.ms = min(max(0, ms), e.cv.Plan.At(e.cv.Index).Duration)
	c.enabled = true
	c.revision = e.cv.Revision
	c.ghost = nil
	c.logical = d.EditFrame.State(e.cv.Plan.At(e.cv.Index).S)
	e.frame = d
	e.syncTimeMovies()
	if e.seq != nil {
		e.seq.head = c.ms
		if e.seq.idx == e.cv.Index {
			e.seq.updateTime(e.cv.Index, c.ms)
		}
	}
	e.publishTime()
}
func (e *nativeEditor) drawMoment(ms int) bool {
	if e.eval == nil || e.cv == nil || (e.cv.Index == 0 && e.clock.branch == nil) {
		return false
	}
	start := time.Now()
	ms = min(max(0, ms), e.cv.Plan.At(e.cv.Index).Duration)
	opts := e.editOptions(e.cv.Index, O{"handles": true, "editClock": true})
	if e.cv.Ortho {
		opts["flat"] = true
	}
	if t := e.seq; t != nil && t.active() {
		focus := e.clock.focus
		if !e.clock.enabled {
			focus = e.selection
		}
		opts["timelineProbe"] = focus
		if t.overview {
			opts["canvasOverview"] = true
		}
		if edits := t.overlays(nil); len(edits) > 0 {
			opts["timelineDraft"] = edits
		}
	}
	f, err := e.eval.SampleDelta(e.cv.Index, float64(ms), opts, e.frame)
	if err != nil {
		e.fail(err)
		return false
	}
	e.problem = ""
	e.acceptMoment(ms, f)
	e.clock.stats.Draws++
	e.clock.stats.LastSampleUS = time.Since(start).Microseconds()
	e.repaint()
	return true
}
func (e *nativeEditor) prepareSeek() bool {
	if e.cv == nil || e.eval == nil || e.drag != nil || e.partDrag != nil {
		return false
	}
	if e.seq != nil && !e.seq.finishPose() {
		return false
	}
	if _, err := e.beforeAction("editTime", ""); err != nil {
		e.fail(err)
		return false
	}
	e.stopFilm()
	if e.seq != nil && e.seq.playIndex != 0 {
		e.seq.halt()
	}
	e.cancelPreview()
	e.clock.pause()
	e.clock.cancelSeek()
	return true
}

// Ordinary slides open in the content view without step cards. Give
// their first automatic effect a ruler without changing selection, scope or
// playback until the author actually operates it.
func clockIndex(v *CanvasView) int {
	if v == nil || v.Plan == nil {
		return 0
	}
	if v.Index == 0 && len(v.Plan.Steps) > 0 && v.Plan.OrdinarySlide() {
		return 1
	}
	return v.Index
}
func (e *nativeEditor) beginClock() bool {
	if !e.prepareSeek() {
		return false
	}
	if e.cv.Index == 0 && len(e.cv.Plan.Steps) > 0 {
		if err := e.h.act("seek", "1"); err != nil {
			e.fail(err)
			return false
		}
	}
	return e.cv.Index > 0
}
func (e *nativeEditor) seekMoment(ms int) bool {
	return e.beginClock() && e.scheduleSeek(ms, true)
}

// Single-threaded with the native editor. Pointer moves share one timer.
// No queued coordinate may cross a revision, gesture or navigation boundary.
func (e *nativeEditor) scheduleSeek(ms int, final bool) bool {
	c := &e.clock
	c.stats.Requests++
	c.stats.queued = time.Now()
	c.newest = ms
	if c.pending != nil {
		c.stats.Skipped++
		if !final {
			return true
		}
		c.pending()
		c.pending = nil
	}
	if final || e.ctx == nil {
		c.generation++
		ok := e.drawMoment(ms)
		if e.seq != nil {
			e.seq.touch()
		}
		return ok
	}
	generation := c.generation
	revision, plan, index := e.cv.Revision, e.cv.Plan, e.cv.Index
	c.pending = e.ctx.After(8*time.Millisecond, func() {
		if generation != c.generation {
			return
		}
		c.pending = nil
		if e.cv != nil && e.cv.Plan == plan && e.cv.Revision == revision && e.cv.Index == index {
			e.drawMoment(c.newest)
		}
	})
	return true
}
func (e *nativeEditor) contentView() {
	if !e.prepareSeek() {
		return
	}
	c := &e.clock
	if t := e.seq; t != nil {
		t.leave()
	}
	ids := slices.Clone(c.focus)
	c.enabled = false
	c.forgetBranch()
	c.transformBack = nil
	e.clearTimeMovies()
	c.ghost = nil
	c.ms = 0
	c.focus = nil
	c.logical = store.State{}
	delete(c.saved, c.address)
	c.drawn = drawnMoment{}
	c.write = ""
	e.sample(math.Inf(1), nil)
	e.selection = slices.DeleteFunc(ids, func(id string) bool { return e.stateAt().Elements[id] == nil })
	if t := e.seq; t != nil {
		t.head = 0
		t.updateTime(t.idx, 0)
	}
	e.publishTime()
}
func (e *nativeEditor) toggleClock() {
	if e.clock.playing {
		e.clock.pause()
		return
	}
	if !e.beginClock() {
		return
	}
	c := &e.clock
	end := e.cv.Plan.At(e.cv.Index).Duration
	from := c.ms
	if !c.enabled || from >= end {
		from = 0
	}
	if end == 0 || e.ctx == nil {
		e.scheduleSeek(from, true)
		return
	}
	c.playing = true
	started := time.Now()
	var tick func()
	tick = func() {
		if !c.playing {
			return
		}
		ms := min(end, from+int(time.Since(started).Milliseconds()))
		c.stats.queued = time.Now()
		c.stats.Requests++
		if !e.drawMoment(ms) || ms == end {
			c.pause()
			return
		}
		c.stop = e.ctx.After(16*time.Millisecond, tick)
	}
	tick()
}

// The UI thread may receive a click after a clock tick but before the new
// sample was painted. Freeze the last complete drawn pose for hit testing.
func (e *nativeEditor) freezeDrawn() {
	c := &e.clock
	shown := c.drawn
	c.pause()
	c.cancelSeek()
	if shown.frame == nil || shown.revision != e.cv.Revision || shown.address != c.address || shown.frame == e.frame {
		return
	}
	e.acceptMoment(shown.ms, shown.frame)
	e.repaint()
}
