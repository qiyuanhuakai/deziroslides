package app

import (
	"errors"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
	"strings"
)

// The property panel samples the editing clock on selection or release. The
// frame ticker repaints the canvas without rebuilding text fields every frame.
func (t *motionTimeline) fieldValues() (map[string]O, O) {
	t.change.Get()
	if !t.active() || t.playIndex != 0 {
		return nil, nil
	}
	return t.frame.TimelineProbe, t.frame.CameraState
}

func (t *motionTimeline) fieldTrack(id, prop string) *seqLane {
	if t.inTime() && t.clock.ms == t.head && t.idx == t.cv.Index {
		key := strings.TrimPrefix(prop, "camera.")
		if prop == "camera.focus" {
			key = "x"
		}
		if m := t.timeDriver(id, key); m != nil && m.source == t.source && m.Spec["kind"] == "keyframes" {
			if l := t.lookup["m"+recID(m.Spec)]; l != nil && !l.disabled {
				return l
			}
		}
	}
	var found *seqLane
	for _, l := range t.lanes {
		if l.kind != "keyframes" || l.disabled || (id == "" && len(l.targets) > 0) || (id != "" && !slices.Contains(l.targets, id)) {
			continue
		}
		k := store.Str(l.raw["property"])
		if k != prop && !slices.Contains(store.List(store.Obj(propertyCatalog[k])["components"]), any(prop)) {
			continue
		}
		if t.offset+t.head >= l.start && t.offset+t.head <= l.end {
			return l
		}
		if found == nil {
			found = l
		}
	}
	return found
}
func cameraProperty(k string) string {
	if k == "camera.x" || k == "camera.y" {
		return "camera.focus"
	}
	return k
}
func (t *motionTimeline) fieldKey(prop string) (string, string, func()) {
	prop = cameraProperty(prop)
	none := func() (string, string, func()) { return "", "", nil }
	if t.cv == nil || t.pose != nil || t.playIndex != 0 || propertyCatalog[prop] == nil || !t.h.shell.MotionOpen() {
		return none()
	}
	ids := slices.Clone(t.selection)
	camera := strings.HasPrefix(prop, "camera.")
	if camera != (len(ids) == 0) {
		return none()
	}
	if camera {
		ids = []string{""}
	}
	glyph, tip := "", ""
	for _, id := range ids {
		o := t.cv.Plan.At(t.source).S.Elements[id]
		if t.inTime() {
			o = t.stateAt().Elements[id]
		}
		if !store.PropertyAvailable(prop, o) || o["x-locked"] == true {
			return none()
		}
		if t.inTime() {
			if t.midTransform(id) {
				return "◩", t.msg("timePairGuard"), func() { t.editTransformPair(id) }
			}
			key := strings.TrimPrefix(prop, "camera.")
			if prop == "camera.focus" {
				key = "x"
				if !t.motionSources(id, key).mixed() {
					key = "y"
				}
			}
			if t.motionSources(id, key).mixed() {
				return "◩", t.msg("timeLayerGuide"), func() { t.openTimeField(id, key) }
			}
		}
		g, help := "◇", t.msg("seqNewField")
		if l := t.fieldTrack(id, prop); l != nil {
			g, help = "◈", t.msg("seqTrackField")
			if t.keyAt(l) >= 0 {
				g, help = "◆", t.msg("seqAtField")
			}
			if l.raw["property"] != prop || t.locked(l) || t.head+t.offset < l.start || t.head+t.offset > l.end {
				help = fmt.Sprintf(t.msg("seqDrivenField"), l.visualName(t))
			}
		}
		if t.auto {
			from := min(t.recordFrom, t.head+t.offset)
			if lane := t.fieldTrack(id, prop); lane != nil {
				start, end := targetInterval(lane.spec, lane.start, lane.end, id)
				from = int(start)
				for _, v := range store.List(lane.raw["keys"]) {
					at := int(math.Round(start + store.Num(store.Obj(v)["t"], 0)*(end-start)))
					if at < t.head+t.offset && at >= from {
						from = at
					}
				}
			}
			help = fmt.Sprintf(t.msg("recordSpan"), from, t.head+t.offset) + " · " + help
		}
		if glyph == "" {
			glyph, tip = g, help
		} else if glyph != g {
			glyph, tip = "◩", t.msg("seqMixedField")
		}
	}
	if camera {
		ids = nil
	}
	rev := t.cv.Revision
	return glyph, tip, func() {
		if !slices.Equal(t.selection, ids) || t.cv.Revision != rev {
			t.warn("CONFLICT")
			return
		}
		t.report(t.newKeyTracks(prop, ids, rev))
	}
}

// Mixed selections insert only missing keys. An occupied time selects the
// existing key. A grouped position/transform track owns its component fields.
func (t *motionTimeline) newKeyTracks(prop string, ids []string, rev uint64) error {
	if t.cv.Revision != rev {
		return errors.New("CONFLICT")
	}
	step := t.step
	var cmds []any
	if t.source == 0 {
		step = store.Unique("step")
		cmds = append(cmds, O{"type": "insert_step", "after_step_id": nil, "step": O{"id": step, "ops": []any{}}})
	}
	st := t.cv.Plan.At(t.source).S
	if t.inTime() {
		st = t.stateAt()
	}
	span := t.duration + t.offset
	if w := t.cv.Plan.At(t.idx).Window; w != nil {
		span = w.Total
	}
	if span <= 0 {
		span = 800
	}
	camera := len(ids) == 0
	if camera {
		ids = []string{""}
	}
	index := t.idx
	if index == 0 {
		index = t.source
	}
	sample, err := t.eval.Sample(index, float64(t.head), t.editOptions(index, O{"timelineProbe": ids}))
	if err != nil {
		return err
	}
	if len(ids) == 1 && t.idx > 0 {
		if l := t.fieldTrack(ids[0], prop); l != nil && !t.locked(l) && t.head+t.offset >= l.start && t.head+t.offset <= l.end {
			t.keyTarget = ids[0]
			t.selectLane(l, false, false)
			t.reveal(l)
			t.insertAtHead(l)
			return nil
		}
	}
	focus := []string{}
	jump := -1
	skipped := 0
	for _, id := range ids {
		if l := t.fieldTrack(id, prop); l != nil {
			if slices.Contains(focus, l.uid) {
				continue
			}
			if t.locked(l) {
				skipped++
				if len(ids) > 1 {
					continue
				}
			}
			focus = append(focus, l.uid)
			if t.head+t.offset < l.start || t.head+t.offset > l.end {
				if len(ids) > 1 {
					return errors.New(t.msg("seqOutside"))
				}
				jump = min(t.duration, max(0, l.start-t.offset))
				continue
			}
			if t.keyAt(l) < 0 && !t.locked(l) {
				c, _, err := t.keyEdit(l, nil, false)
				if err != nil {
					return err
				}
				cmds = append(cmds, c)
			}
			continue
		}
		object := st.Elements[id]
		if !camera && (object == nil || object["x-locked"] == true) {
			return errors.New(t.msg("unlockFirst"))
		}
		if !store.PropertyAvailable(prop, object) {
			return errors.New(t.msg("fx.unavailable"))
		}
		v := currentKeyValue(prop, store.With(object, sample.TimelineProbe[id]), store.With(st.Camera, sample.CameraState))
		keys := []any{O{"t": 0, "value": v}, O{"t": 1, "value": v}}
		if clock := float64(t.offset+t.head) / float64(span); clock > 0 && clock < 1 {
			keys = slices.Insert(keys, 1, any(O{"t": clock, "value": v}))
		}
		name := store.Unique("track")
		c := t.insertTrack(step, id, prop, name, keys, 0, span)
		cmds = append(cmds, c)
		focus = append(focus, "m"+name)
	}
	if len(focus) == 0 {
		return errors.New(t.msg("seqLocked"))
	}
	if err := t.apply(cmds, step, rev); err != nil {
		return err
	}
	if t.idx == 0 && t.source != 0 {
		if err := t.h.act("seek", "1"); err != nil {
			return err
		}
	}
	if jump >= 0 {
		t.head = jump
	}
	if l := t.lookup[focus[len(focus)-1]]; l != nil {
		t.selected = focus[:len(focus)-1]
		t.selectLane(l, len(t.selected) > 0, false)
		t.keyIndex = t.keyAt(l)
		t.sampleAt(t.head, nil)
		t.reveal(l)
		t.touch()
	}
	if skipped > 0 {
		return fmt.Errorf(t.msg("seqSkipped"), skipped)
	}
	return nil
}
