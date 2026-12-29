package app

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (e *nativeEditor) generatedPath(id string) bool {
	for _, v := range e.controlled(id) {
		if v.Kind == "diagram" {
			return true
		}
	}
	return false
}

func contourKey(p O, at float64) O {
	return store.Copy(O{"t": at, "points": p["points"], "closed": p["closed"] == true})
}

func contourAction(step O, id, action string) O {
	for _, v := range store.List(step["motion"]) {
		a := store.Obj(v)
		if a["kind"] == "shapePath" && (action == "" || recID(a) == action) && slices.Contains(vals(store.List(a["targets"])), id) {
			return a
		}
	}
	return nil
}

func (d *editDialog) shapeAction(id string, n *stage.Node) (string, O, bool) {
	sc := d.local()
	st := d.currentStep()
	if ref := store.Str(store.Obj(st["stopBefore"])["stepId"]); ref != "" {
		st = store.Find(sc, "steps", ref)
	}
	motionID := store.Str(pathData(n)["motionId"])
	if a := contourAction(st, id, motionID); a != nil {
		return recID(st), a, true
	}
	if motionID != "" || st == nil {
		for _, v := range store.List(sc["steps"]) {
			step := store.Obj(v)
			if a := contourAction(step, id, motionID); a != nil {
				return recID(step), a, true
			}
		}
	}
	p := pathData(n)
	start, end := contourKey(p, 0), contourKey(p, 1)
	for _, v := range store.List(end["points"]) {
		point := store.Obj(v)
		for _, k := range []string{"x", "inX", "outX"} {
			if point[k] != nil {
				point[k] = .5 + (store.Num(point[k], .5)-.5)*.72
			}
		}
	}
	return recID(st), O{"id": store.Unique("shape"), "version": 1, "kind": "shapePath", "targets": []any{id}, "durationMs": 1200, "trigger": "after", "ease": "linear", "shapeKeys": []any{start, end}}, false
}

type contourFields struct {
	source, order, from, until *inputValue
	keep, remove               *ui.Signal[bool]
}

func editContourKey(k O) contourFields {
	var order []string
	for _, v := range store.List(k["order"]) {
		order = append(order, strconv.Itoa(int(store.Num(v, 0))+1))
	}
	start, end := "0", "100"
	if values := store.List(k["trim"]); len(values) == 2 {
		start = numStr(store.Num(values[0], 0) * 100)
		end = numStr(store.Num(values[1], 1) * 100)
	}
	return contourFields{ui.NewSignal(""), ui.NewSignal(strings.Join(order, ", ")), ui.NewSignal(start), ui.NewSignal(end), ui.NewSignal(k["keepStart"] == true), ui.NewSignal(false)}
}

func (f contourFields) key(k O, sources map[string]O) (O, error) {
	start, err := numberField(f.from, 0, 100)
	if err != nil {
		return nil, err
	}
	end, err := numberField(f.until, start, 100)
	if err != nil {
		return nil, err
	}
	key := store.Copy(k)
	if p := sources[f.source.Peek()]; p != nil {
		key = contourKey(p, store.Num(k["t"], 0))
	}
	delete(key, "keepStart")
	if f.keep.Peek() {
		key["keepStart"] = true
	}
	delete(key, "trim")
	if start != 0 || end != 100 {
		key["trim"] = []any{start / 100, end / 100}
	}
	delete(key, "order")
	var order []any
	for _, s := range algorithmTokens(f.order.Peek()) {
		i, err := strconv.Atoi(s)
		if err != nil || i < 1 {
			return nil, errors.New("MOTION_PAIR")
		}
		order = append(order, i-1)
	}
	if len(order) > 0 {
		key["order"] = order
	}
	return key, nil
}

func (e *nativeEditor) openShapeTrack(id string) {
	n := e.frame.ByID(id)
	if n == nil || !pathShape(n.Shape) || e.generatedPath(id) || e.h.readonly {
		return
	}
	d := e.newDialog("shapeTrack", 600)
	sid, action, existing := d.shapeAction(id, n)
	if action["locked"] == true {
		e.notify(d.T("seqLocked"))
		return
	}
	createStep := sid == ""
	if createStep {
		sid = store.Unique("shapeStep")
	}
	d.build = func() {
		keys := store.List(action["shapeKeys"])
		fields := make([]contourFields, len(keys))
		var choices []desktop.Choice
		selected := len(keys) - 1
		best := math.Inf(1)
		fraction := store.Num(pathData(n)["fraction"], 1)
		for i, v := range keys {
			key := store.Obj(v)
			t := store.Num(key["t"], 0)
			fields[i] = editContourKey(key)
			choices = append(choices, desktop.Choice{ID: strconv.Itoa(i), Label: fmt.Sprintf("%02d    ·    %s%%", i+1, numStr(100*t))})
			if distance := math.Abs(t - fraction); distance < best {
				best = distance
				selected = i
			}
		}
		sources := map[string]O{}
		sourceOptions := []desktop.Choice{{ID: "", Label: d.T("shapeOwn")}}
		for _, node := range e.frame.Nodes {
			if node.ID == id || node.Master || !pathShape(node.Shape) || e.generatedPath(node.ID) {
				continue
			}
			src := pathData(node)
			if src["trimmed"] == true {
				continue
			}
			sources[node.ID] = src
			sourceOptions = append(sourceOptions, desktop.Choice{ID: node.ID, Label: node.ID})
		}
		var clock, duration *inputValue
		d.pair(func() { clock = d.pick("shapeFrame", strconv.Itoa(selected), choices) }, func() { duration = d.num("shapeTrackTime", store.Num(action["durationMs"], 1200)) })
		d.hint(d.T("shapeTrackHint"))
		ui.Dynamic(func() {
			i, _ := strconv.Atoi(clock.Get())
			f := fields[i]
			if i > 0 && i < len(keys)-1 {
				d.Toggle(d.T("shapeRemoveKey"), f.remove.Peek(), f.remove.Set)
			}
			ui.Dynamic(func() {
				if f.remove.Get() {
					return
				}
				if len(sourceOptions) > 1 {
					d.header("shapeCopyFrom")
					d.Select(d.T("shapeCopyFrom"), f.source.Peek(), sourceOptions, f.source.Set).Style(s.Width(s.Fill))
				}
				input := func(k string, v *inputValue) {
					d.header(k)
					d.Field(d.T(k), v).Style(s.Width(s.Fill))
				}
				d.pair(func() { input("shapeLengthA", f.from) }, func() { input("shapeLengthB", f.until) })
				if i != 0 {
					input("shapeMap", f.order)
					d.hint(d.T("shapeMapHint"))
					d.Toggle(d.T("shapeKeep"), f.keep.Peek(), f.keep.Set)
				}
			})
		})
		d.transaction(func() ([]any, O, error) {
			ms, err := d.integer(duration, 1, 600000)
			if err != nil {
				return nil, nil, err
			}
			var out, cmds []any
			for i, f := range fields {
				if f.remove.Peek() {
					continue
				}
				v, err := f.key(store.Obj(keys[i]), sources)
				if err != nil {
					return nil, nil, err
				}
				out = append(out, v)
			}
			if createStep {
				cmds = append(cmds, O{"type": "insert_step", "scene_id": d.scene, "after_step_id": nil, "step": O{"id": sid, "ops": []any{}, "title": d.T("shapeTrack")}})
			}
			a := store.With(action, O{"shapeKeys": out, "durationMs": ms})
			c := O{"type": "edit_timeline", "scene_id": d.scene, "step_id": sid, "operation": "insert", "action": a}
			if existing {
				c["operation"] = "replace"
				c["action_id"] = recID(action)
			}
			return append(cmds, c), O{"step": sid}, nil
		})
	}
	d.show()
}

// The sampled vertices follow correspondence order. Store them once in that
// order, without the renderer's private metadata or a second permutation.
func (t *contextTarget) writeShapeKey(n *stage.Node, p O) error {
	src := pathData(n)
	if src["trimmed"] == true || len(store.List(p["points"])) < 2 {
		return errors.New(t.T("shapePathSafe"))
	}
	if t.cv.Revision != t.revision {
		return errors.New("CONFLICT")
	}
	d := t.newDialog("shapeTrack", 600)
	sid, a, existing := d.shapeAction(n.ID, n)
	if !existing || a["locked"] == true || recID(a) != src["motionId"] {
		return errors.New(t.T("seqLocked"))
	}
	at := max(0., min(1., store.Num(src["fraction"], 1)))
	keys := slices.Clone(store.List(a["shapeKeys"]))
	i := 0
	for i < len(keys) && store.Num(store.Obj(keys[i])["t"], 0) < at-1e-6 {
		i++
	}
	k := contourKey(p, at)
	if i < len(keys) && math.Abs(store.Num(store.Obj(keys[i])["t"], 0)-at) <= 1e-6 {
		prev := store.Obj(keys[i])
		for _, field := range []string{"t", "keepStart", "trim"} {
			if v := prev[field]; v != nil {
				k[field] = v
			}
		}
		keys[i] = k
	} else {
		keys = slices.Insert(keys, i, any(k))
	}
	cmd := O{"type": "edit_timeline", "scene_id": d.scene, "step_id": sid, "operation": "replace", "action_id": recID(a), "action": store.With(a, O{"shapeKeys": keys})}
	if err := d.commit(cmd); err != nil {
		return err
	}
	t.notify(t.T("shapePathSaved"))
	return nil
}
