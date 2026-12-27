package main

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"strings"
)

func (l *seqLane) displayRatio(i int) float64 {
	at := store.Num(recAt(store.List(l.raw["keys"]), i)["t"], 0)
	if i >= 0 && i < len(l.times) {
		return store.Num(l.times[i], at)
	}
	return at
}

func (t *motionTimeline) adjustKeys(l *seqLane, dx int, stretch bool) ([]any, error) {
	keys := slices.Clone(store.List(l.raw["keys"]))
	n := len(keys)
	span := float64(max(1, l.end-l.start))
	pick := t.keyMulti
	if len(pick) == 0 {
		pick = []int{t.keyIndex}
	}
	lo := 1.
	for _, i := range pick {
		lo = min(lo, l.displayRatio(i))
	}
	times := make([]float64, n)
	for i := range times {
		times[i] = l.displayRatio(i)
	}
	for _, i := range pick {
		if i <= 0 || i >= n-1 {
			if stretch {
				continue
			}
			return nil, errors.New(t.msg("seqEndpoint"))
		}
		orig := times[i]
		next := orig + float64(dx)/span
		if stretch {
			next = lo + (orig-lo)*float64(dx)/100
		}
		times[i] = next
	}
	// Drag distances refer to wall time. Store fractions after the cue's
	// outer easing curve, leaving every unselected interval byte-for-byte intact.
	var mapped []any
	if len(l.times) > 0 {
		got, err := stage.AuthorMotion("clockPositions", O{"action": l.spec, "times": times})
		if err != nil {
			return nil, err
		}
		mapped = store.List(got["keys"])
		if len(mapped) != n {
			return nil, errors.New(t.msg("MOTION_CURVE"))
		}
	}
	for _, i := range pick {
		if i <= 0 || i >= n-1 {
			continue
		}
		v := times[i]
		if mapped != nil {
			v = store.Num(mapped[i], v)
		}
		keys[i] = store.With(recAt(keys, i), O{"t": v})
	}
	if err := t.validateKeys(keys); err != nil {
		return nil, err
	}
	if t.drag != nil && t.drag.lane == l {
		t.drag.keyClock = make([]any, n)
		for j, u := range times {
			t.drag.keyClock[j] = u
		}
	}
	return keys, nil
}
func (t *motionTimeline) validateKeys(keys []any) error {
	if len(keys) > 512 {
		return errors.New(t.msg("kf.limit"))
	}
	prev := -1.
	for i, a := range keys {
		v := store.Num(store.Obj(a)["t"], -1)
		if v <= prev+1e-8 || v > 1 || i == 0 && v != 0 || i == len(keys)-1 && v != 1 {
			return errors.New(t.msg("MOTION_KEY_TIME"))
		}
		prev = v
	}
	return nil
}
func (t *motionTimeline) keyFraction(l *seqLane) float64 {
	v := max(0., min(1., float64(t.offset+t.head-l.start)/float64(max(1, l.end-l.start))))
	if l.spec["ease"] != "linear" {
		if got, err := stage.AuthorMotion("keyClock", O{"action": l.spec, "t": v}); err == nil {
			return min(1., max(0., store.Num(got["t"], v)))
		}
	}
	return v
}
func (t *motionTimeline) keyAt(l *seqLane) int {
	ms := t.offset + t.head
	for i, x := range t.keyTimes(l, seqTime{l.start, l.end}) {
		if ms == x {
			return i
		}
	}
	return -1
}
func (t *motionTimeline) keyEdit(l *seqLane, value any, overwrite bool) (O, int, error) {
	keys := slices.Clone(store.List(l.raw["keys"]))
	if len(keys) < 2 || t.offset+t.head < l.start || t.offset+t.head > l.end {
		return nil, -1, errors.New(t.msg("seqOutside"))
	}
	if t.locked(l) || l.disabled {
		return nil, -1, errors.New(t.msg("seqLocked"))
	}
	x := t.keyFraction(l)
	i := t.keyAt(l)
	if i < 0 {
		i = slices.IndexFunc(keys, func(v any) bool { return store.Num(store.Obj(v)["t"], 0) >= x })
		if i < 1 || math.Abs(x-store.Num(recAt(keys, i)["t"], 0)) < 1e-8 {
			return nil, -1, errors.New(t.msg("MOTION_KEY_TIME"))
		}
		if value == nil {
			result, err := stage.AuthorMotion("sampleKeys", O{"keys": keys, "property": l.raw["property"], "t": x})
			if err != nil {
				return nil, -1, err
			}
			value = result["value"]
		}
		keys = slices.Insert(keys, i, any(store.With(recAt(keys, i-1), O{"t": x, "value": value})))
	} else {
		if !overwrite || value == nil {
			return nil, i, errors.New(t.msg("seqOccupied"))
		}
		keys[i] = store.With(recAt(keys, i), O{"value": value})
	}
	if err := t.validateKeys(keys); err != nil {
		return nil, -1, err
	}
	return l.patch(O{"keys": keys}, "preset"), i, nil
}
func (t *motionTimeline) keyCommand(op string, l *seqLane) {
	if op == "seqKey" && (l == nil || l.kind != "keyframes") {
		t.propertyPicker()
		return
	}
	if l == nil || l.kind != "keyframes" {
		return
	}
	keys := store.List(l.raw["keys"])
	prop := store.Str(l.raw["property"])
	if len(keys) < 2 {
		return
	}
	if t.keyIndex >= len(keys) {
		t.keyIndex = -1
		t.keyMulti = nil
	}
	if t.keyIndex < 0 {
		t.keyIndex = t.keyAt(l)
	}
	if op == "seqPrevKey" || op == "seqNextKey" {
		ms := t.offset + t.head
		chosen := -1
		xs := t.keyTimes(l, seqTime{l.start, l.end})
		for i, x := range xs {
			if op == "seqPrevKey" && x < ms {
				chosen = i
			}
			if op == "seqNextKey" && x > ms {
				chosen = i
				break
			}
		}
		if chosen >= 0 {
			t.keyIndex = chosen
			t.keyMulti = nil
			t.moveHead(xs[chosen] - t.offset)
		}
		return
	}
	if op == "seqCopyKeys" {
		t.clipboardKeys = nil
		t.clipboardProp = prop
		for i, v := range keys {
			if slices.Contains(t.keyMulti, i) || i == t.keyIndex {
				t.clipboardKeys = append(t.clipboardKeys, store.Copy(store.Obj(v)))
			}
		}
		t.notice.Set(fmt.Sprintf(t.msg("seqCopied"), len(t.clipboardKeys)))
		return
	}
	if t.locked(l) {
		t.warn("seqLocked")
		return
	}
	switch op {
	case "seqKey":
		if t.keyAt(l) >= 0 {
			t.keyIndex = t.keyAt(l)
			t.editKeyValue(l)
			return
		}
		cmd, i, err := t.keyEdit(l, nil, false)
		if err != nil {
			t.report(err)
			return
		}
		if t.commit([]any{cmd}) {
			t.keyIndex = i
			t.keyMulti = nil
			t.touch()
		}
	case "seqKeyValue":
		t.editKeyValue(l)
	case "seqPasteKeys":
		if len(t.clipboardKeys) == 0 || t.clipboardProp != prop {
			t.warn("seqWrongType")
			return
		}
		merged := slices.Clone(keys)
		delta := t.keyFraction(l) - store.Num(recAt(t.clipboardKeys, 0)["t"], 0)
		for _, k := range t.clipboardKeys {
			next := store.Obj(k)
			merged = append(merged, store.With(next, O{"t": store.Num(next["t"], 0) + delta}))
		}
		slices.SortStableFunc(merged, func(a, b any) int {
			return cmp.Compare(store.Num(store.Obj(a)["t"], 0), store.Num(store.Obj(b)["t"], 0))
		})
		if err := t.validateKeys(merged); err != nil {
			t.report(err)
			return
		}
		t.commit([]any{l.patch(O{"keys": merged}, "preset")})
	case "seqOffsetKeys", "seqSpreadKeys":
		d := t.newDialog(op, 440)
		d.build = func() {
			value := 0.
			if op == "seqSpreadKeys" {
				value = 100
			}
			field := d.num(op, value)
			d.single(func() (O, error) {
				var out []any
				if op == "seqSpreadKeys" {
					n, err := d.integer(field, 1, 10000)
					if err != nil {
						return nil, err
					}
					out, err = t.adjustKeys(l, n, true)
					if err != nil {
						return nil, err
					}
				} else {
					n, err := numberField(field, -100000, 100000)
					if err != nil {
						return nil, err
					}
					for _, v := range keys {
						row := store.Obj(v)
						f := store.Num(row["value"], math.NaN())
						if math.IsNaN(f) {
							return nil, errors.New(t.msg("seqNumeric"))
						}
						out = append(out, store.With(row, O{"value": f + n}))
					}
				}
				c := l.patch(O{"keys": out}, "preset")
				c["scene_id"] = t.scene
				c["step_id"] = t.step
				return c, nil
			})
		}
		d.show()
	case "seqDeleteKey":
		if t.keyIndex < 0 {
			t.warn("seqChooseKey")
			return
		}
		if len(keys) == 2 {
			t.removeTrack(l)
			return
		}
		list := []any{}
		for i, k := range keys {
			if t.keyIndex == i || slices.Contains(t.keyMulti, i) {
				continue
			}
			list = append(list, k)
		}
		if len(list) < 2 {
			t.removeTrack(l)
			return
		}
		list[0] = store.With(recAt(list, 0), O{"t": 0})
		list[len(list)-1] = store.With(recAt(list, len(list)-1), O{"t": 1})
		if t.commit([]any{l.patch(O{"keys": list}, "preset")}) {
			t.keyMulti = nil
			t.keyIndex = -1
			t.touch()
		}
	}
}
func (t *motionTimeline) removeTrack(l *seqLane) {
	d := t.newDialog("seqDeleteKey", 450)
	d.build = func() {
		d.hint(t.msg("seqLastKey"))
		mode := d.enum("seqDeleteKey", "seqRevert", "seqRevert seqBake", "")
		d.transaction(func() ([]any, O, error) {
			rm := l.cmd("remove")
			rm["scene_id"] = t.scene
			rm["step_id"] = t.step
			cmds := []any{rm}
			if mode.Peek() == "seqBake" {
				key := store.Str(l.raw["property"])
				if strings.HasPrefix(key, "camera.") || key == "edge.control" || key == "anchor.offset" || l.raw["blend"] == "add" {
					return nil, nil, errors.New(t.msg("fx.unavailable"))
				}
				data, err := stage.AuthorMotion("sampleKeys", O{"property": key, "keys": l.raw["keys"], "t": t.keyFraction(l)})
				if err != nil {
					return nil, nil, err
				}
				for _, target := range l.targets {
					patch := O{key: data["value"]}
					if o := store.Obj(data["value"]); o != nil {
						patch = o
					}
					if prop, ok := strings.CutPrefix(key, "style."); ok {
						patch = O{"style": O{prop: data["value"]}}
					}
					cmds = append(cmds, patchObject(t.scene, target, patch))
				}
			}
			return cmds, nil, nil
		})
	}
	d.show()
}
func (t *motionTimeline) editKeyValue(l *seqLane) {
	d := t.newDialog("seqKeyValue", 530)
	m := &motionStudio{editDialog: d, objects: d.objectChoices(), refresh: ui.NewSignal(0)}
	a := store.Copy(l.raw)
	delete(a, "preset")
	prop := store.Str(a["property"])
	i := max(0, min(len(store.List(a["keys"]))-1, t.keyIndex))
	k := &keyEditor{motionStudio: m, action: a, keyDraft: &keyDraft{name: prop, keys: store.List(a["keys"]), blend: store.Str(a["blend"]), point: i}, choices: []desktop.Choice{{ID: prop, Label: m.propertyLabel(prop)}}, revision: ui.NewSignal(0)}
	d.keyCursor = ui.NewSignal(keyframeCursor{l.id, k.at(i)})
	d.build = func() {
		ui.Dynamic(func() { k.revision.Get(); k.buildKeys() })
		d.single(func() (O, error) {
			if err := k.commitKey(); err != nil {
				return nil, err
			}
			changes := O{"keys": k.keys}
			un := []string{"preset"}
			if k.blend == "" {
				un = append(un, "blend")
			} else {
				changes["blend"] = k.blend
			}
			c := l.patch(changes, un...)
			c["step_id"] = t.step
			c["scene_id"] = t.scene
			return c, nil
		})
	}
	d.show()
}
func (t *motionTimeline) propertyPicker() {
	d := t.newDialog("seqKey", 435)
	ids := slices.Clone(t.selection)
	choices := []desktop.Choice{}
	for _, v := range store.List(motionProp("action", "property")["enum"]) {
		key := store.Str(v)
		if len(ids) == 0 && !store.PropertyAvailable(key, nil) || slices.ContainsFunc(ids, func(id string) bool { return !store.PropertyAvailable(key, t.cv.Plan.At(t.source).S.Elements[id]) }) {
			continue
		}
		label := store.Str(store.Obj(propertyCatalog[key])[t.h.prefs.Language])
		state := "◇  "
		for _, lane := range t.lanes {
			if lane.raw["property"] == key && (t.related(lane) || len(ids) == 0 && lane.owner == "") {
				state = "◈  "
				if t.keyAt(lane) >= 0 {
					state = "◆  "
				}
				break
			}
		}
		choices = append(choices, desktop.Choice{ID: key, Label: state + cmp.Or(label, key)})
	}
	if len(choices) == 0 {
		t.warn("fx.unavailable")
		return
	}
	d.build = func() {
		prop := d.pick("kf.property", choices[0].ID, choices)
		d.hint(t.msg("seqKeyLegend"))
		d.apply = func() error {
			if d.rev != t.cv.Revision {
				return errors.New("CONFLICT")
			}
			return t.newKeyTracks(prop.Peek(), ids, d.rev)
		}
	}
	d.show()
}
