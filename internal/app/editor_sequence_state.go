package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

func (t *motionTimeline) editingValues(base map[string]O) map[string]O {
	values := maps.Clone(base)
	for id, p := range t.frame.TimelineProbe {
		if o := values[id]; o != nil {
			values[id] = store.With(o, p)
		}
	}
	return values
}
func (t *motionTimeline) sampleEdit(patches map[string]O) {
	m := map[string]O{}
	if t.pose != nil {
		maps.Copy(m, t.pose.finish)
	}
	for id, p := range patches {
		m[id] = store.With(m[id], p)
	}
	opts := O{"handles": true, "timelineProbe": t.selection, "edit": m, "flat": t.cv.Ortho}
	t.includePoseObjects(opts)
	if edits := t.overlays(nil); len(edits) > 0 {
		opts["timelineDraft"] = edits
	}
	f, err := t.eval.Sample(t.idx, float64(t.head), opts)
	if err != nil {
		t.report(err)
		return
	}
	t.frame = &stage.Delta{Frame: *f}
	t.repaint()
}
func (t *motionTimeline) sampleObjects(i, ms int) (map[string]O, error) {
	f, err := t.eval.Sample(i, float64(ms), O{"timelineProbe": t.selection})
	if err != nil {
		return nil, err
	}
	out := map[string]O{}
	for _, id := range t.selection {
		if o := t.cv.Plan.At(i).S.Elements[id]; o != nil {
			out[id] = store.With(o, f.TimelineProbe[id])
		}
	}
	return out, nil
}

var poseKeys = []string{"x", "y", "z", "w", "h", "scale", "rotateZ", "rotateX", "rotateY", "opacity", "visible", "style.bg", "style.color", "style.fontSize", "style.strokeWidth"}

// Switching the selection or saving commits a valid capture as one operation.
// A conflicting draft stays visible until the author resolves or cancels it.
func (t *motionTimeline) finishPose() bool {
	if t.pose == nil || t.writing {
		return true
	}
	if t.isNextPose() {
		t.warn("poseConfirm")
		t.notify(t.msg("poseConfirm"))
		return false
	}
	if len(t.pose.finish) > 0 {
		t.poseCommand("seqEnd")
	}
	if t.pose != nil && (len(t.pose.finish) == 0 || t.notice.Peek() == t.msg("seqUnchanged")) {
		t.leave()
	}
	if t.pose != nil {
		t.notify(t.notice.Peek())
		return false
	}
	return true
}

func (t *motionTimeline) poseCommand(op string) {
	if t.isNextPose() && op == "seqEnd" {
		t.commitNextPose()
		return
	}
	if len(t.selection) == 0 {
		t.warn("needSelection")
		return
	}
	if op == "seqRecord" {
		if t.idx == 0 && t.source > 0 {
			t.seek(1)
		}
		start, err := t.sampleObjects(t.idx, t.head)
		if err != nil {
			t.report(err)
			return
		}
		for _, id := range t.selection {
			if o := start[id]; o == nil || o["x-locked"] == true {
				t.warn("unlockFirst")
				return
			}
		}
		t.pose = &seqPose{start: start, finish: map[string]O{}, rev: t.cv.Revision}
		t.mode = "seqAction"
		t.sampleAt(t.head, nil)
		t.touch()
		t.warn("seqCaptureHint")
		return
	}
	var from, to map[string]O
	if op == "seqPrevious" {
		if t.idx == 0 {
			t.warn("needStep")
			return
		}
		var err error
		from, err = t.sampleObjects(t.idx-1, t.cv.Plan.At(t.idx-1).Duration)
		if err != nil {
			t.report(err)
			return
		}
		to, err = t.sampleObjects(t.idx, t.cv.Plan.At(t.idx).Duration)
		if err != nil {
			t.report(err)
			return
		}
	} else {
		if t.pose == nil {
			t.warn("seqCaptureStart")
			return
		}
		if t.pose.rev != t.cv.Revision {
			// A note or an edit to another object may advance the revision.
			now, err := t.sampleObjects(t.idx, t.head)
			if err != nil || !reflect.DeepEqual(now, t.pose.start) {
				t.warn("seqPoseChanged")
				return
			}
			t.pose.rev = t.cv.Revision
		}
		from = t.pose.start
		to = map[string]O{}
		for id, v := range from {
			to[id] = store.With(v, t.pose.finish[id])
		}
	}
	var cmds []any
	step := t.step
	if step == "" {
		step = store.Unique("step")
		cmds = append(cmds, O{"type": "insert_step", "step": O{"id": step, "ops": []any{}}, "after_step_id": nil})
	}
	last := ""
	for _, id := range t.selection {
		if from[id] == nil || to[id] == nil {
			continue
		}
		if from[id]["x-locked"] == true || to[id]["x-locked"] == true {
			t.warn("unlockFirst")
			return
		}
		for _, prop := range poseKeys {
			if !store.PropertyAvailable(prop, from[id]) {
				continue
			}
			a, b := currentKeyValue(prop, from[id], nil), currentKeyValue(prop, to[id], nil)
			if reflect.DeepEqual(a, b) || a == nil || b == nil {
				continue
			}
			keys := []any{O{"t": 0, "value": a}, O{"t": 1, "value": b}}
			if prop != "visible" {
				store.Obj(keys[0])["ease"] = "smooth"
			}
			last = store.Unique("state")
			cmds = append(cmds, t.insertTrack(step, id, prop, last, keys, 0, cmp.Or(t.duration, 600)))
		}
	}
	if last == "" {
		t.warn("seqUnchanged")
		return
	}
	t.writing = true
	defer func() { t.writing = false }()
	if err := t.apply(cmds, step, t.cv.Revision); err != nil {
		t.report(err)
		return
	}
	t.pose = nil
	t.onion = true
	t.selectLane(t.lookup["m"+last], false, false)
	t.moveHead(t.duration)
}
func (t *motionTimeline) insertTrack(step, id, prop, name string, keys []any, start, span int) O {
	targets := []string{}
	if id != "" {
		targets = append(targets, id)
	}
	a := O{"kind": "keyframes", "id": name, "version": 1, "targets": targets, "property": prop, "keys": keys, "durationMs": span, "at": start, "ease": "linear", "staggerMs": 0}
	return O{"type": "edit_timeline", "operation": "insert", "step_id": step, "scene_id": t.scene, "action": a}
}
func (t *motionTimeline) input(k, v string) (bool, error) {
	if t.writing || t.playIndex != 0 || !t.h.shell.MotionOpen() || (!t.active() && !t.auto) {
		return false, nil
	}
	var changes map[string]O
	switch k {
	case "delete":
		if !t.isNextPose() {
			return false, nil
		}
		return true, t.removePoseObjects()
	case "visible":
		state := t.stateAt().Elements
		if t.active() {
			state = t.editingValues(state)
		}
		on := slices.ContainsFunc(t.selection, func(id string) bool { return state[id]["visible"] == false })
		changes = map[string]O{}
		for _, id := range t.selection {
			changes[id] = O{"visible": on}
		}
	case "patch":
		var data struct {
			Revision         uint64
			Patches, Offsets map[string]O
		}
		if err := json.Unmarshal([]byte(v), &data); err != nil {
			return true, err
		}
		if data.Revision != t.cv.Revision {
			return true, errors.New("CONFLICT")
		}
		if len(data.Offsets) > 0 {
			if t.pose != nil {
				return true, errors.New(t.msg("seqDriven"))
			}
			t.warn("seqConstraint")
			return false, nil
		}
		changes = data.Patches
	default:
		group, key, _ := strings.Cut(k, ".")
		if group == "camera" {
			if t.pose != nil || propertyCatalog[cameraProperty(k)] == nil {
				return false, nil
			}
			n, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return true, errors.New(t.msg("invalid"))
			}
			changes = map[string]O{"": {key: n}}
			break
		}
		if group != "prop" && group != "style" {
			return false, nil
		}
		prop := key
		if group == "style" {
			prop = "style." + prop
		}
		spec := store.Obj(propertyCatalog[prop])
		if spec == nil {
			return false, nil
		}
		var value any = v
		if spec["type"] != "color" {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return true, errors.New(t.msg("invalid"))
			}
			value = n
		}
		changes = map[string]O{}
		for _, id := range t.selection {
			changes[id] = O{key: value}
			if group == "style" {
				changes[id] = O{"style": O{key: value}}
			}
		}
	}
	if len(changes) == 0 {
		return false, nil
	}
	for id, patch := range changes {
		if id == "" {
			continue
		}
		if o := t.stateAt().Elements[id]; o == nil || o["x-locked"] == true {
			return true, errors.New(t.msg("unlockFirst"))
		}
		for k := range patch {
			if t.isNextPose() && (k == "content" || k == "text") {
				continue
			}
			if k != "style" && propertyCatalog[k] == nil {
				if t.pose == nil && !t.auto {
					return false, nil
				}
				return true, errors.New(t.msg("seqNotKey"))
			}
		}
	}
	if t.pose != nil {
		if t.isNextPose() {
			t.pose.next.stopPreview()
			t.pose.next.compare = false
		}
		if t.pose.rev != t.cv.Revision {
			now, err := t.sampleObjects(t.idx, t.head)
			if err != nil || !reflect.DeepEqual(now, t.pose.start) {
				return true, errors.New(t.msg("seqPoseChanged"))
			}
			t.pose.rev = t.cv.Revision
		}
		for id, o := range changes {
			if t.pose.start[id] == nil {
				return true, errors.New(t.msg("seqCaptureStart"))
			}
			t.pose.finish[id] = store.With(t.pose.finish[id], o)
		}
		t.sampleAt(t.head, nil)
		t.touch()
		if t.isNextPose() {
			t.notice.Set("")
			t.publishTime()
		} else {
			t.warn("seqCaptureHint")
		}
		return true, nil
	}
	cmds, needChoice, err := t.recordChanges(changes, "")
	if err != nil {
		return true, err
	}
	if !needChoice && len(cmds) > 0 {
		step := t.step
		if step == "" {
			step = recID(store.Obj(store.Obj(cmds[0])["step"]))
		}
		return true, t.apply(cmds, step, t.cv.Revision)
	}
	if !needChoice {
		return false, nil
	}
	d := t.newDialog("seqWrite", 435)
	d.build = func() {
		mode := d.enum("seqWrite", "seqInsert", "seqInsert seqOffsetKeys seqBasic", "")
		d.hint(t.msg("seqWriteHint"))
		d.apply = func() error {
			if t.cv.Revision != d.rev {
				return errors.New("CONFLICT")
			}
			if mode.Peek() == "seqBasic" {
				t.writing = true
				defer func() { t.writing = false }()
				t.leave()
				return t.h.act(k, v)
			}
			cmds, _, err := t.recordChanges(changes, mode.Peek())
			if err != nil {
				return err
			}
			return t.apply(cmds, t.step, d.rev)
		}
	}
	d.show()
	return true, nil
}
func (t *motionTimeline) driver(id, prop string) *seqLane {
	if l := t.fieldTrack(id, prop); l != nil && l.start <= t.head+t.offset && l.end >= t.head+t.offset {
		return l
	}
	return nil
}
func (t *motionTimeline) recordChanges(changes map[string]O, mode string) ([]any, bool, error) {
	needChoice := false
	step := t.step
	index := t.idx
	if index == 0 {
		index = min(1, len(t.cv.Plan.Steps))
	}
	base, err := t.sampleObjects(index, t.head)
	if err != nil {
		return nil, false, err
	}
	if changes[""] != nil {
		f, err := t.eval.Sample(index, float64(t.head), nil)
		if err != nil {
			return nil, false, err
		}
		base[""] = store.With(t.cv.Plan.At(index).S.Camera, f.CameraState)
	}
	vals := map[*seqLane]any{}
	var cmds []any
	if step == "" {
		step = store.Unique("step")
	}
	fail := func(k string) ([]any, bool, error) { return nil, false, errors.New(t.msg(k)) }
	for _, id := range slices.Sorted(maps.Keys(changes)) {
		if t.midTransform(id) {
			return fail("timePairGuard")
		}
		o := base[id]
		if o == nil {
			return fail("seqOutside")
		}
		next := store.With(o, changes[id])
		props := poseKeys
		if id == "" {
			props = []string{"camera.focus", "camera.zoom", "camera.roll", "camera.tiltX", "camera.tiltY"}
		}
		for _, prop := range props {
			if id != "" && !store.PropertyAvailable(prop, o) {
				continue
			}
			val, prior := currentKeyValue(prop, next, next), currentKeyValue(prop, o, o)
			if val == nil || prior == nil || reflect.DeepEqual(val, prior) {
				continue
			}
			if t.inTime() {
				key := strings.TrimPrefix(prop, "camera.")
				if prop == "camera.focus" {
					key = "x"
				}
				if t.motionSources(id, key).mixed() || prop == "camera.focus" && t.motionSources(id, "y").mixed() {
					return fail("timeLayerGuide")
				}
			}
			if l := t.driver(id, prop); l != nil {
				for _, owner := range l.targets {
					if changes[owner] == nil {
						return fail("seqSharedTrack")
					}
				}
				if t.locked(l) {
					return fail("seqLocked")
				}
				if !t.auto && t.keyAt(l) < 0 && mode == "" {
					needChoice = true
					continue
				}
				if l.raw["blend"] == "add" {
					return fail("seqDriven")
				}
				name := store.Str(l.raw["property"])
				if name == prop {
					if prior, ok := vals[l]; ok && !reflect.DeepEqual(val, prior) {
						return fail("seqSharedTrack")
					}
					vals[l] = val
				} else {
					fields := store.Obj(vals[l])
					if fields == nil {
						// A sibling component may itself be overlaid by a second
						// channel. Preserve this lane's key, not its composited value.
						fields = t.sourceVector(l, id)
						if fields == nil {
							return fail("seqOutside")
						}
					}
					fields[prop] = val
					vals[l] = fields
				}
				continue
			}
			if !t.auto && mode == "" {
				needChoice = true
				continue
			}
			if mode == "seqOffsetKeys" {
				return fail("seqNumeric")
			}
			span := max(1, t.duration+t.offset)
			if w := t.cv.Plan.At(index).Window; w != nil {
				span = w.Total
			}
			if span == 1 {
				span = 800
			}
			ratio := min(1., float64(t.head+t.offset)/float64(span))
			keys := []any{O{"t": 0, "value": prior}, O{"t": 1, "value": val}}
			if t.auto && t.recordFrom > 0 && t.recordFrom < t.head+t.offset {
				keys = slices.Insert(keys, 1, any(O{"t": float64(t.recordFrom) / float64(span), "value": prior}))
			}
			if ratio == 0 {
				store.Obj(keys[0])["value"] = val
			} else if ratio < 1 {
				keys = slices.Insert(keys, len(keys)-1, any(O{"t": ratio, "value": val}))
			}
			cmds = append(cmds, t.insertTrack(step, id, prop, store.Unique("key"), keys, 0, span))
		}
	}
	for _, l := range t.lanes {
		value, ok := vals[l]
		if !ok {
			continue
		}
		if mode == "seqOffsetKeys" {
			a := store.Str(l.raw["property"])
			spec := store.Obj(propertyCatalog[a])
			if spec["type"] != "number" && spec["type"] != "vector" {
				return fail("seqNumeric")
			}
			origin := currentKeyValue(a, base[l.owner], base[l.owner])
			if spec["type"] == "vector" && t.inTime() {
				key := t.focusTarget(l)
				if own := t.sourceVector(l, key); own != nil {
					origin = own
				}
			}
			list := []any{}
			for _, v := range store.List(l.raw["keys"]) {
				q := store.Obj(v)
				var dst any = store.Num(q["value"], 0) + store.Num(value, 0) - store.Num(origin, 0)
				if spec["type"] == "vector" {
					vector := store.Copy(store.Obj(q["value"]))
					for field, x := range store.Obj(value) {
						vector[field] = store.Num(vector[field], 0) + store.Num(x, 0) - store.Num(store.Obj(origin)[field], 0)
					}
					dst = vector
				}
				list = append(list, store.With(q, O{"value": dst}))
			}
			cmds = append(cmds, l.patch(O{"keys": list}, "preset"))
			continue
		}
		c, _, err := t.keyEdit(l, value, true)
		if err != nil {
			return nil, false, err
		}
		cmds = append(cmds, c)
	}
	if len(cmds) > 0 && t.step == "" {
		cmds = slices.Insert(cmds, 0, any(O{"type": "insert_step", "after_step_id": nil, "step": O{"id": step, "ops": []any{}}}))
	}
	return cmds, needChoice, nil
}

func (t *motionTimeline) sourceVector(l *seqLane, id string) O {
	lo, hi := targetInterval(l.spec, l.start, l.end, id)
	q := channelAt(l.spec, lo, hi, t.head+t.offset)
	if !q.inside {
		return nil
	}
	v, err := stage.AuthorMotion("sampleKeys", O{"property": l.raw["property"], "keys": l.raw["keys"], "t": q.ratio})
	if err != nil {
		return nil
	}
	return store.Obj(v["value"])
}
