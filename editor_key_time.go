package main

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type channelPoint struct {
	index, left, right int
	from, to, local    int
	inside             bool
}

func srcStep(v *CanvasView) int { index, _ := stepTiming(v.Plan, v.Index); return index }

// Locate one target on a possibly staggered shared property channel. Cache
// the inverse times once per track and revision. A later easing crossing
// can still land on an existing key even if it isn't the first crossing.
func (e *nativeEditor) timeChannel(id string, m *clockDriver) channelPoint {
	if m.keyInfo != nil && m.keyMS == e.clock.ms {
		return *m.keyInfo
	}
	src, off := stepTiming(e.cv.Plan, e.cv.Index)
	now := e.clock.ms + off
	if m.source != src {
		now = m.End
		off = 0
	}
	lo, hi := targetInterval(m.Spec, m.Start, m.End, id)
	v := channelAt(m.Spec, lo, hi, now)
	if m.keyRatios == nil {
		m.keyRatios = nodeRatios(m.Spec)
	}
	keys := store.List(m.Spec["keys"])
	q := channelPoint{index: -1, inside: v.inside && src == m.source, local: now - off}
	if len(keys) < 2 || len(keys) != len(m.keyRatios) {
		return q
	}
	timeAt := func(i int) int { return int(math.Round(lo+m.keyRatios[i]*(hi-lo))) - off }
	switch {
	case now >= int(math.Round(hi)):
		q.index = len(keys) - 1
	case now <= int(math.Round(lo)):
		q.index = 0
	default:
		for i, key := range keys {
			k := store.Num(store.Obj(key)["t"], 0)
			if timeAt(i) == now-off || math.Abs(v.ratio-k) < 1e-8 {
				q.index = i
				break
			}
			if k > v.ratio && q.right == 0 {
				q.left, q.right = i-1, i
			}
		}
	}
	if q.index >= 0 {
		q.left, q.right = q.index, q.index
	}
	q.from, q.to = timeAt(q.left), timeAt(q.right)
	if !q.inside {
		q.local = q.from
	}
	m.keyInfo = &q
	m.keyMS = e.clock.ms
	return q
}

func (e *nativeEditor) channelIndex(m *clockDriver, id, key string) (int, string) {
	a := m.Spec
	if a["kind"] != "keyframes" {
		return -1, "seqDriven"
	}
	if a["locked"] == true || len(store.List(a["targets"])) > 1 || a["blend"] == "add" ||
		e.seq != nil && e.seq.lock["m"+recID(a)] {
		return -1, "seqKeyLocked"
	}
	q := e.timeChannel(id, m)
	if e.writeMode() == "timeFrom" {
		return -1, "TIME_KEYED"
	}
	if e.writeMode() == "timeOffset" {
		spec := store.Obj(propertyCatalog[store.Str(a["property"])])
		if !slices.Contains([]string{"number", "vector", "transform"}, store.Str(spec["type"])) {
			return -1, "seqNumeric"
		}
		return -1, ""
	}
	if q.index >= 0 {
		return q.index, ""
	}
	switch e.writeMode() {
	case "timeOrigin":
		return q.left, ""
	case "timeTarget":
		return q.right, ""
	}
	return -1, "TIME_KEYED"
}
func (e *nativeEditor) patchChannel(ed store.Edit, id, key string, value any, m *clockDriver) error {
	idx, reason := e.channelIndex(m, id, key)
	if reason != "" {
		return errors.New(e.h.prefs.T(reason))
	}
	a := m.Spec
	step := store.Find(ed.Doc, "steps", ed.Plan.ID(m.source))
	track := lookup(store.List(step["motion"]), recID(a))
	if track == nil {
		track = lookup(store.List(step["x-motion"]), recID(a))
	}
	keys := store.List(track["keys"])
	ref := store.List(a["keys"])
	if track["kind"] != "keyframes" || track["locked"] == true || track["property"] != a["property"] || len(ref) != len(keys) || len(keys) < 2 || idx >= len(keys) {
		return outputProblem("CONFLICT")
	}
	prop := store.Str(a["property"])
	vector := len(store.List(store.Obj(propertyCatalog[prop])["components"])) > 0
	if vector && !slices.Contains(store.List(store.Obj(propertyCatalog[prop])["components"]), any(key)) && !(prop == "camera.focus" && (key == "x" || key == "y")) {
		return errors.New(e.h.prefs.T("seqDriven"))
	}
	var delta float64
	if idx < 0 {
		v := currentKeyValue(prop, e.stateAt().Elements[id], e.stateAt().Camera)
		if vector {
			v = store.Obj(v)[key]
		}
		delta = store.Num(value, math.NaN()) - store.Num(v, math.NaN())
		if math.IsInf(delta, 0) || math.IsNaN(delta) {
			return errors.New(e.h.prefs.T("seqNumeric"))
		}
	}
	for i, raw := range keys {
		if idx >= 0 && i != idx {
			continue
		}
		row := store.Obj(raw)
		if store.Num(row["t"], -1) != store.Num(recAt(ref, i)["t"], -2) {
			return outputProblem("CONFLICT")
		}
		dest, field := row, "value"
		if vector {
			dest, field = store.Obj(row["value"]), key
		}
		if dest == nil || !store.Has(dest, field) {
			return outputProblem("CONFLICT")
		}
		if idx < 0 {
			dest[field] = store.Num(dest[field], 0) + delta
		} else {
			dest[field] = value
		}
	}
	delete(track, "preset")
	return nil
}

// Keep unkeyed fields on the original operation path. All channels in this
// gesture participate in a single store transaction and a single undo.
func (e *nativeEditor) writeTimedProperties(ed store.Edit, id string, patch O) error {
	flat := O{}
	for key, value := range patch {
		if key == "style" {
			for sub, v := range store.Obj(value) {
				flat["style."+sub] = v
			}
		} else {
			flat[key] = value
		}
	}
	other := O{}
	for _, key := range slices.Sorted(maps.Keys(flat)) {
		value := flat[key]
		stack := e.motionSources(id, key)
		if stack.mixed() {
			o := e.stateAt().Elements[id]
			if id == "" {
				o = e.stateAt().Camera
			}
			if reflect.DeepEqual(currentKeyValue(key, o, o), value) {
				continue
			}
			return errors.New(e.h.prefs.T("timeLayerGuide"))
		}
		if m := stack.last(); m != nil {
			if err := e.patchChannel(ed, id, key, value, m); err != nil {
				return err
			}
			continue
		}
		if e.writeMode() == "timeOffset" {
			o := e.stateAt().Elements[id]
			if id == "" {
				o = e.stateAt().Camera
			}
			if reflect.DeepEqual(currentKeyValue(key, o, o), value) {
				continue
			}
			return errors.New(e.h.prefs.T("seqNotKey"))
		}
		if k, ok := strings.CutPrefix(key, "style."); ok {
			store.Ensure(other, "style")[k] = value
		} else {
			other[key] = value
		}
	}
	if len(other) == 0 {
		return nil
	}
	return ed.PatchSource(e.clock.ms, id, other, e.writeMode())
}

func (e *nativeEditor) channelChoices(id string) {
	if e.seq == nil || e.clock.dragging || e.clock.playing {
		return
	}
	e.timeDriver(id, "")
	p := e.h.prefs
	var items []desktop.Choice
	source := srcStep(e.cv)
	for _, m := range e.clock.drivers[id] {
		a := m.Spec
		if m.source != source || a["kind"] != "keyframes" || (id == "" && !strings.HasPrefix(store.Str(a["property"]), "camera.")) {
			continue
		}
		point := e.timeChannel(id, m)
		if !point.inside {
			continue
		}
		label := store.Str(store.Obj(propertyCatalog[store.Str(a["property"])])[p.Language])
		op := "timeInsertKey"
		if point.index >= 0 {
			op = "timeKeyValue"
		}
		items = append(items, desktop.Choice{ID: "m" + recID(a), Label: fmt.Sprintf("%s · %s (%s)", label, p.T(op), recID(a))})
	}
	if len(items) == 0 {
		return
	}
	e.h.prefs.Select(p.T("timeInsertKey")+"  ·  "+clockText(e.clock.ms)+" s", "", items, func(key string) { e.editChannelAt(id, key) }).Style(s.Width(s.Fill)).Disabled(e.cv.ReadOnly)
}

func (e *nativeEditor) editChannelAt(id, uid string) {
	if !e.inTime() || e.cv.ReadOnly || !e.prepareSeek() {
		return
	}
	ms := e.clock.ms
	e.revealClockAction(uid, ms)
	t := e.seq
	l := t.lookup[uid]
	if l == nil || l.kind != "keyframes" || t.locked(l) {
		e.notify(e.h.prefs.T("seqLocked"))
		return
	}
	t.keyTarget = id
	if i := t.keyAt(l); i >= 0 {
		t.focusKey(l, i)
		t.editKeyValue(l)
		return
	}
	t.insertAtHead(l)
}
