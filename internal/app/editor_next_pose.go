package app

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// An inherited step is a single uncommitted end pose. IDs always come
// from the source frame. Similar names or geometry are never paired.
type nextPose struct {
	step, ease, entrance, exit string
	switchAt                   int
	added                      []string
	pending                    map[string]O
	duration                   *ui.Signal[string]
	split                      bool
	ms                         int
	compare                    bool
	origOnion                  bool
	origIndex, origMS          int
	origSelection              []string
	preview                    *stage.Delta
	stop                       func()
}

func (t *motionTimeline) isNextPose() bool { return t != nil && t.pose != nil && t.pose.next != nil }

func (t *motionTimeline) requestNextPose() {
	if t.cv == nil || t.cv.ReadOnly || t.cv.Navigator.Current == "" || !t.prepareSeek() {
		return
	}
	if t.inTime() && t.clock.ms > 0 && t.clock.ms < t.duration {
		d := t.newDialog("inheritPose", 460)
		d.build = func() {
			d.hint(fmt.Sprintf(t.msg("poseFromTime"), t.idx, t.clock.ms))
			d.Button(d.T("poseSplit"), true, false, func() { d.dismiss(); t.startNextPose(true) })
			d.Button(d.T("poseFromEnd"), false, false, func() { d.dismiss(); t.startNextPose(false) })
		}
		d.show()
		return
	}
	t.startNextPose(false)
}
func (t *motionTimeline) startNextPose(split bool) {
	if t.pose != nil || t.cv == nil || t.cv.ReadOnly {
		return
	}
	n := &nextPose{step: store.Unique("step"), duration: ui.NewSignal("600"), ease: "smooth", entrance: "fade", exit: "fade", pending: map[string]O{}, switchAt: 50, split: split, origOnion: t.onion, origIndex: t.idx, origMS: t.head, origSelection: slices.Clone(t.selection)}
	if !t.h.shell.MotionOpen() {
		t.h.shell.ShowMotion()
	}
	if !t.h.shell.MotionOpen() {
		return
	}
	t.h.shell.ShowAnimations()
	if t.idx == 0 && len(t.cv.Plan.Steps) > 0 && t.cv.Plan.OrdinarySlide() {
		t.seek(len(t.cv.Plan.Steps))
	}
	if split {
		if t.idx == 0 || t.head <= 0 || t.head >= t.duration {
			t.warn("seqSplitHint")
			return
		}
		n.ms = t.head + t.offset
	} else {
		// A pause refers to its original step. Continue at the end of
		// that step rather than orphaning the remaining time windows.
		if t.idx > 0 && t.idx != t.source {
			t.seek(t.source)
		}
		if t.idx > 0 {
			t.head = t.duration
		}
	}
	t.halt()
	t.selected = nil
	t.auto = false
	t.mode = "seqAction"
	t.base = nil
	t.overview = false
	st := t.cv.Plan.At(t.idx)
	if t.idx > 0 {
		t.sampleAt(t.head, nil)
	}
	base := t.stateAt()
	if base.Elements == nil {
		base = st.S
	}
	current, err := t.eval.Sample(t.idx, float64(t.head), O{"timelineProbe": base.Order, "editClock": true})
	if err != nil {
		t.report(err)
		return
	}
	start := make(map[string]O, len(base.Order))
	for _, id := range base.Order {
		start[id] = store.With(base.Elements[id], current.TimelineProbe[id])
	}
	t.onion = true
	t.pose = &seqPose{next: n, start: start, finish: map[string]O{}, rev: t.cv.Revision}
	t.sampleAt(t.head, nil)
	t.touch()
}
func (n *nextPose) stopPreview() {
	if n.stop != nil {
		n.stop()
		n.stop = nil
	}
	n.preview = nil
}
func (t *motionTimeline) cancelNextPose() {
	if !t.isNextPose() {
		return
	}
	n := t.pose.next
	n.stopPreview()
	t.onion = n.origOnion
	t.pose = nil
	t.leave()
	if t.idx != n.origIndex {
		t.seek(n.origIndex)
	}
	if t.idx > 0 {
		t.seekMoment(n.origMS)
	}
	t.choose(n.origSelection)
	t.touch()
}

type poseChange struct {
	id, prop string
	from, to any
}

func (t *motionTimeline) nextChanges() ([]poseChange, error) {
	p := t.pose
	if p == nil || p.rev != t.cv.Revision {
		return nil, errors.New("CONFLICT")
	}
	var changes []poseChange
	for _, id := range slices.Sorted(maps.Keys(p.finish)) {
		if p.next.pending[id] != nil {
			continue
		}
		from := p.start[id]
		to := store.With(from, p.finish[id])
		if from == nil || from["x-locked"] == true {
			return nil, errors.New(t.msg("unlockFirst"))
		}
		for _, k := range poseKeys {
			if !store.PropertyAvailable(k, from) {
				continue
			}
			a, b := currentKeyValue(k, from, nil), currentKeyValue(k, to, nil)
			if a == nil || b == nil || reflect.DeepEqual(a, b) {
				continue
			}
			if driver, ok := t.controlFor(id, k); ok {
				return nil, fmt.Errorf(t.msg("poseBlock"), objectName(from), k, t.driverName(driver))
			}
			changes = append(changes, poseChange{id, k, a, b})
		}
	}
	return changes, nil
}

func (t *motionTimeline) nextCommands() ([]any, string, int, error) {
	changes, err := t.nextChanges()
	if err != nil {
		return nil, "", 0, err
	}
	n := t.pose.next
	duration, err := strconv.Atoi(strings.TrimSpace(n.duration.Peek()))
	if err != nil || duration < 1 || duration+n.ms > 600000 {
		return nil, "", 0, errors.New(t.msg("MOTION_TIME"))
	}
	var cmds []any
	dest := n.step
	if n.split {
		// A stopBefore slices the original clock without resampling.
		// Existing effects retain their IDs, relative anchors and tails.
		dest = t.step
		cmds = append(cmds, O{"type": "edit_timeline", "operation": "split", "scene_id": t.scene, "step_id": t.cv.Plan.ID(t.idx), "new_step_id": n.step, "at_ms": n.ms, "title": t.msg("seqSplit")})
	} else {
		add := O{"type": "insert_step", "scene_id": t.scene, "after_step_id": nil, "step": O{"id": dest, "title": fmt.Sprintf(t.msg("animationStep"), t.idx+1), "ops": []any{}, "minDurationMs": duration}}
		if t.idx > 0 {
			add["after_step_id"] = t.cv.Plan.ID(t.idx)
		}
		cmds = append(cmds, add)
	}
	ops, err := t.nextPoseOps(dest, changes, duration)
	if err != nil {
		return nil, "", 0, err
	}
	if len(ops) == 0 && len(changes) == 0 {
		return nil, "", 0, errors.New(t.msg("seqUnchanged"))
	}
	cmds = append(cmds, ops...)
	for _, c := range changes {
		if c.prop == "visible" {
			continue
		}
		k := O{"t": 0, "value": c.from, "ease": n.ease}
		keys := []any{k, O{"t": 1, "value": c.to}}
		cmds = append(cmds, t.insertTrack(dest, c.id, c.prop, store.Unique("pose"), keys, n.ms, duration))
	}
	return cmds, dest, duration, nil
}
func (t *motionTimeline) previewNextPose() {
	if err := t.commitText(); err != nil {
		t.report(err)
		return
	}
	cmds, dest, duration, err := t.nextCommands()
	if err != nil {
		t.report(err)
		return
	}
	plan, err := store.PreviewCommands(t.h.doc.Read().Plan, t.scene, normalizeData[[]any](cmds))
	if err != nil {
		t.report(err)
		return
	}
	n := t.pose.next
	n.stopPreview()
	runner, err := stage.NewCanvasEvaluator(plan)
	if err != nil {
		t.report(err)
		return
	}
	source := plan.Index(dest)
	if n.split {
		source = plan.Index(n.step) + 1
	}
	i := source
	if i < 1 || i > len(plan.Steps) {
		t.warn("seqOutside")
		return
	}
	start := time.Now()
	var tick func()
	tick = func() {
		n.stop = nil
		if !t.isNextPose() || t.pose.next != n {
			return
		}
		i = source
		ms := int(time.Since(start).Milliseconds())
		if ms >= duration {
			n.preview = nil
			t.repaint()
			return
		}
		for i < len(plan.Steps) && ms > plan.At(i).Duration {
			ms -= plan.At(i).Duration
			i++
		}
		f, err := runner.Sample(i, float64(ms), O{"flat": t.cv.Ortho})
		if err != nil {
			n.stopPreview()
			t.report(err)
			return
		}
		n.preview = &stage.Delta{Frame: *f}
		t.repaint()
		n.stop = t.ctx.After(time.Second/60, tick)
	}
	tick()
}
func (t *motionTimeline) commitNextPose() {
	if err := t.commitText(); err != nil {
		t.report(err)
		return
	}
	if !t.isNextPose() {
		return
	}
	n := t.pose.next
	n.stopPreview()
	cmds, dest, span, err := t.nextCommands()
	if err != nil {
		t.report(err)
		return
	}
	t.writing = true
	defer func() { t.writing = false }()
	if err = t.apply(cmds, dest, t.cv.Revision); err != nil {
		t.report(err)
		return
	}
	t.pose = nil
	t.onion = n.origOnion
	t.notice.Set("")
	t.mode = "seqAction"
	start := n.ms + span
	if n.split {
		i := t.cv.Plan.Index(n.step) + 1
		for i < len(t.cv.Plan.Steps) {
			window := t.cv.Plan.At(i)
			if window.Window == nil || window.Window.Offset+window.Duration >= start {
				break
			}
			i++
		}
		if i != t.idx {
			t.seek(i)
		}
	}
	t.sampleAt(start-t.offset, nil)
	t.touch()
}
func (t *motionTimeline) nextPoseOptions() {
	p := t.h.prefs
	n := t.pose.next
	t.navTitle("inheritPose")
	t.navHint(fmt.Sprintf(t.msg("poseEditing"), t.idx+1))
	t.navHint(t.msg("poseDetails"))
	t.poseTransitionOptions()
	p.Toggle(t.msg("poseGhost"), t.onion, func(on bool) { t.onion = on; t.repaint() })
	ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(4)).Children(func() {
		ui.Text(t.msg("poseDuration")).Style(s.FontSize(12))
		p.Field(t.msg("poseDuration"), n.duration).Style(fillRest)
	})
	var options []desktop.Choice
	for _, k := range []string{"smooth", "linear", "in", "out"} {
		options = append(options, desktop.Choice{ID: k, Label: t.msg("animationEase." + k), Selected: n.ease == k})
	}
	p.ToolMenu(fmt.Sprintf(t.msg("animationEase"), t.msg("animationEase."+n.ease)), options, func(k string) { n.ease = k; t.touch() })
	ui.Row().Style(centeredRow, s.NoShrink(true), s.Wrap(true)).Children(func() {
		label := "poseStart"
		if n.compare {
			label = "poseFinish"
		}
		p.ToolKey(t.msg(label), n.compare, func() { n.stopPreview(); n.compare = !n.compare; t.sampleAt(t.head, nil); t.touch() })
		p.ToolAction("preview", t.msg("posePreview"), !t.pose.pendingChanges(), t.previewNextPose)
	})
	ui.Row().Style(centeredRow, s.NoShrink(true), s.Wrap(true)).Children(func() {
		p.Button(t.msg("apply"), true, !t.pose.pendingChanges(), t.commitNextPose)
		p.Button(t.msg("cancel"), false, false, t.cancelNextPose)
	})
	ui.Text(t.notice.Get).Style(s.Width(s.Fill), s.FontSize(12))
	if rows, err := t.nextChanges(); err != nil {
		t.navHint(err.Error())
	} else {
		for _, c := range rows {
			label := (&seqLane{kind: "keyframes", raw: O{"property": c.prop}}).visualName(t)
			t.navRow(t.label(c.id)+" · "+label, t.label(c.id), label, func() { t.choose([]string{c.id}) })
		}
	}
}

func (t *motionTimeline) captureBadge() {
	ui.Dynamic(func() {
		t.change.Get()
		if (!t.auto && !t.isNextPose()) || !t.h.shell.MotionOpen() {
			return
		}
		p := t.h.prefs
		text := ""
		if t.isNextPose() {
			text = fmt.Sprintf(t.msg("poseEditing"), t.idx+1)
		} else {
			current := t.msg("recordNone")
			if len(t.selection) > 0 {
				current = t.label(t.selection[0])
				if len(t.selection) > 1 {
					current += " +" + strconv.Itoa(len(t.selection)-1)
				}
			}
			text = fmt.Sprintf(t.msg("recordScope"), max(1, t.idx), current)
		}
		ui.Row().Style(centeredRow, s.Position(s.Absolute), s.Top(9), s.Left(12), s.Padding(4, 9), s.Gap(5), s.MaxWidth(s.Percent(84)), s.Radius(8), p.FloatingBar()).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex("#f25551")))
			ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.MinWidth(0), s.SingleLine(true)).Tooltip(text)
			if t.isNextPose() {
				p.ToolIcon("check", t.msg("apply"), false, false, t.commitNextPose)
				p.ToolIcon("closeWindow", t.msg("cancel"), false, false, t.cancelNextPose)
			} else {
				p.ToolIcon("seqStop", t.msg("seqAuto"), true, false, func() { t.run("seqAuto") })
			}
		})
	})
}
