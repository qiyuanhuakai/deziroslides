package main

import (
	"cmp"
	"errors"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (d *editDialog) spaceMotion() {
	steps := store.List(d.local()["steps"])
	last := d.currentStep()
	current := store.Obj(last["x-space"])
	index := d.cv.Index
	fresh := store.Unique("spatial")
	var details editDraft
	d.build = func() {
		plan, err := d.h.doc.Read().InspectScene(d.scene)
		if err != nil {
			d.report(err)
			return
		}
		eval, err := stage.NewEvaluator(plan)
		if err != nil {
			d.report(err)
			return
		}
		replace := ui.NewSignal(false)
		if current != nil {
			replace = d.flag("replacePreset", false)
		}
		ui.Dynamic(func() {
			pos, id := index, fresh
			preset := O{"action": cmp.Or(store.Str(d.extra()["action"]), "explode"), "ids": d.selection}
			edit := replace.Get()
			if edit {
				pos--
				id = recID(last)
				preset = current
			}
			state := plan.At(pos).S
			kind := d.enum("spaceMotion", store.Str(preset["action"]), "explode assemble focus orbit stack peel flip front camera restoreCamera", "space_")
			var duration, easing *inputValue
			d.pair(func() { duration = d.num("duration", store.Num(preset["duration"], 720)) }, func() {
				easing = d.enum("ease", store.Str(preset["ease"]), "inOutCubic linear inOutQuad outCubic inCubic", "")
			})
			ui.Dynamic(func() {
				action := kind.Get()
				opts := O{"action": action}
				var origin O
				camera := slices.Contains([]string{"orbit", "focus", "front", "camera", "restoreCamera"}, action)
				returning := action == "assemble" || action == "restoreCamera"
				if returning {
					for i := pos - 1; i >= 0; i-- {
						prev := store.Obj(recAt(steps, i)["x-space"])
						verb := store.Str(prev["action"])
						if action == "assemble" && slices.Contains([]string{"explode", "stack", "peel"}, verb) || action == "restoreCamera" && slices.Contains([]string{"orbit", "focus", "camera", "front"}, verb) {
							origin = prev
							break
						}
					}
					if origin == nil {
						d.hint(d.T("noSpaceOrigin"))
					} else {
						d.hint(d.T("restoreOrigin") + " · " + d.T("space_"+store.Str(origin["action"])))
					}
				}
				fields := numericFields{}
				var read func() []string
				var axis, back *inputValue
				var centered, reverse, face *ui.Signal[bool]
				switch action {
				case "explode", "stack", "peel", "flip":
					direction := cmp.Or(store.Str(preset["axis"]), "z")
					choices := "x y z"
					if action == "flip" {
						choices = "x y"
						if direction == "z" {
							direction = "y"
						}
					}
					d.pair(func() { axis = d.enum("motionAxis", direction, choices, "") }, func() {
						if action == "flip" {
							back = d.field("backContent", store.Str(preset["back"]))
						} else {
							fields.add(d, "spacing", "planeGap", store.Num(preset["spacing"], 96), -1e6, 1e6)
						}
					})
					d.pair(func() { centered = d.flag("centerSpread", preset["centered"] == true) }, func() { reverse = d.flag("reverseSpace", preset["reverse"] == true) })
				case "orbit", "focus":
					if action == "orbit" {
						d.pair(func() { fields.add(d, "angleX", "angleX", store.Num(preset["angleX"], 16), -3600, 3600) }, func() { fields.add(d, "angleY", "angleY", store.Num(preset["angleY"], -28), -3600, 3600) })
						fields.add(d, "distance", "orbitDistance", store.Num(preset["distance"], 1200), 1, 1e7)
					} else {
						face = d.flag("faceOn", preset["faceOn"] == true)
					}
					fields.add(d, "padding", "spacePadding", store.Num(preset["padding"], 56), 0, 1e6)
				case "camera":
					add := func(k string) func() {
						return func() {
							if k == "" {
								return
							}
							lo, def := -1e8, 0.
							if k == "zoom" {
								lo, def = .001, 1
							}
							if k == "perspective" {
								lo, def = 1, 1200
							}
							fields.add(d, k, k, store.Num(store.Obj(preset["camera"])[k], store.Num(state.Camera[k], def)), lo, 1e8)
						}
					}
					for _, pair := range [][2]string{{"x", "y"}, {"tiltX", "tiltY"}, {"roll", "zoom"}, {"perspective", ""}} {
						d.pair(add(pair[0]), add(pair[1]))
					}
				}
				if !returning && action != "camera" && action != "front" {
					rows := []any{}
					planes := []string{}
					for _, id := range state.Order {
						o := state.Elements[id]
						if o == nil || o["type"] == "edge" || o["x-master"] == true || !camera && o["x-locked"] == true {
							continue
						}
						if action == "flip" && (o["type"] != "shape" && o["type"] != "text" || o["x-kind"] != nil) {
							continue
						}
						rows = append(rows, o)
						if o["x-plane"] == true {
							planes = append(planes, id)
						}
					}
					start := normalizeData[[]string](preset["ids"])
					rev := ui.NewSignal(0)
					ui.Row().Style(centeredRow).Children(func() {
						d.header("targetObjects")
						ui.Box().Style(fillRest)
						if len(planes) > 0 {
							d.Button(d.T("allPlanes"), false, false, func() { start = planes; rev.Set(rev.Peek() + 1) })
						}
						d.Button(d.T("clearSelection"), false, false, func() { start = nil; rev.Set(rev.Peek() + 1) })
					})
					ui.Column().Style(s.MaxHeight(242), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
						ui.Dynamic(func() { rev.Get(); read = d.setOf(rows, start, d.elementTitle) })
					})
				}
				details = func() ([]any, O, error) {
					if returning && origin == nil {
						return nil, nil, errors.New(d.T("noSpaceOrigin"))
					}
					ms, e := numberField(duration, 0, 3600000)
					if e != nil {
						return nil, nil, e
					}
					ids := []string{}
					if read != nil {
						ids = read()
					}
					opts["ids"] = ids
					if face != nil {
						opts["faceOn"] = face.Peek()
					}
					if back != nil {
						optString(opts, "back", back.Peek())
					}
					if axis != nil {
						opts["axis"] = axis.Peek()
						opts["centered"] = centered.Peek()
						opts["reverse"] = reverse.Peek()
					}
					out := opts
					if action == "camera" {
						out = O{}
						opts["camera"] = out
					}
					if e = fields.read(out); e != nil {
						return nil, nil, e
					}
					draft := O{"source": opts, "duration": ms, "ease": easing.Peek(), "origin": origin, "id": id}
					f, e := eval.Sample(pos, 0, O{"spatialDraft": draft})
					if e != nil {
						return nil, nil, e
					}
					recipe := store.Obj(f.Edits["recipe"])
					if recipe == nil {
						return nil, nil, errors.New(d.T("invalid"))
					}
					if !returning {
						count := len(store.List(recipe["ids"]))
						if count == 0 && (action == "flip" || action == "focus") {
							return nil, nil, errors.New(d.T("pickOneTarget"))
						}
						if count < 2 && !camera && action != "flip" {
							return nil, nil, errors.New(d.T("pickTwoTargets"))
						}
					}
					for k := range store.Obj(store.Obj(recipe["to"])["elements"]) {
						if state.Elements[k] == nil {
							return nil, nil, errors.New(d.T("missingSpatialTarget"))
						}
					}
					ops := store.List(f.Edits["ops"])
					step := O{"id": id, "title": d.T("space_" + action), "ops": ops, "x-space": recipe}
					opt := O{"step": id}
					if edit {
						generated := normalizeData[[]string](current["generated"])
						for _, raw := range store.List(last["ops"]) {
							if !slices.Contains(generated, store.Str(store.Obj(raw)["op_id"])) {
								ops = append(ops, raw)
							}
						}
						step = store.With(last, O{"ops": ops, "x-space": recipe})
						copy := slices.Clone(steps)
						copy[pos] = step
						return []any{d.setScene(O{"steps": copy})}, opt, nil
					}
					return []any{O{"type": "insert_step", "scene_id": d.scene, "step": step, "after_step_id": last["id"]}}, opt, nil
				}
			})
		})
	}
	d.transaction(func() ([]any, O, error) {
		if details == nil {
			return nil, nil, errors.New(d.T("invalid"))
		}
		return details()
	})
}
