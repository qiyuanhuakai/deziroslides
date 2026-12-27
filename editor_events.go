package main

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"

	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) subscenes() {
	book := d.h.doc.Read().Book
	rows := store.List(d.deck()["scenes"])
	options := []desktop.Choice{{ID: "", Label: d.T("sceneNew")}}
	for _, raw := range rows {
		o := store.Obj(raw)
		id := recID(o)
		label := d.T("subscene") + " · " + componentName(o)
		if slide := book.Roots[id]; slide != nil {
			label = d.T("page") + " · " + cmp.Or(store.Str(slide["title"]), id)
		}
		options = append(options, desktop.Choice{ID: id, Label: label})
	}
	fresh, event := store.Unique("detail"), store.Unique("event")
	id := ui.NewSignal(d.scene)
	var title *inputValue
	var attach, supplement, drop *ui.Signal[bool]
	d.build = func() {
		d.hint(d.T("sceneRefHint"))
		ui.Dynamic(func() {
			cur := id.Get()
			ui.Row().Style(centeredRow).Children(func() {
				d.Select(d.T("sceneChoose"), cur, options, id.Set).Style(fillRest)
				d.Button(d.T("sceneNew"), false, false, func() { id.Set("") })
			})
			parent := book.Roots[cur] != nil
			item := lookup(rows, cur)
			drop = ui.NewSignal(false)
			attach = ui.NewSignal(false)
			if !parent {
				name := store.Str(item["title"])
				if cur == "" {
					name = d.T("sceneDraft")
				}
				title = d.field("sceneTitle", name)
				supplement = d.flag("sceneExtra", item["supplement"] == true)
				if cur != "" {
					drop = d.flag("sceneRemove", false)
				}
			}
			if cur == "" && d.targetID() != "" {
				attach = d.flag("sceneAttach", true)
			}
			if item != nil {
				d.hint(fmt.Sprintf("%d %s · %d %s", len(store.Definitions(item)), d.T("sceneCount"), len(store.List(item["steps"])), d.T("step")))
				refs := []string{}
				for _, sc := range rows {
					ref := store.Obj(sc)
					uses := func(x any) bool { return store.Obj(x)["sceneId"] == cur }
					found := slices.ContainsFunc(store.List(ref["views"]), uses)
					for _, evt := range store.List(ref["events"]) {
						found = found || slices.ContainsFunc(store.List(store.Obj(evt)["actions"]), uses)
					}
					if found {
						refs = append(refs, componentName(ref))
					}
				}
				for _, raw := range store.List(d.deck()["links"]) {
					o := store.Obj(raw)
					for _, endpoint := range store.List(o["members"]) {
						if store.Obj(endpoint)["sceneId"] == cur {
							refs = append(refs, componentName(o))
							break
						}
					}
				}
				if len(refs) > 0 {
					d.hint(d.T("sceneUses") + " · " + strings.Join(refs, " / "))
				}
				if plan, err := d.h.doc.Read().InspectScene(cur); err == nil {
					d.planPlayer(plan, nil, 0)
				}
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		var cs []any
		cur := id.Peek()
		focus := cur
		if cur == "" {
			name := strings.TrimSpace(title.Peek())
			if name == "" {
				return nil, nil, errors.New(d.T("invalid"))
			}
			cs = append(cs, upsert("scenes", O{"id": fresh, "title": name, "supplement": supplement.Peek(), "base": O{"elements": []any{}}, "steps": []any{}}))
			if attach.Peek() {
				cs = append(cs, sceneRecord(d.scene, "events", O{"id": event, "on": O{"type": "activate", "elementId": d.targetID()}, "actions": []any{O{"type": "openScene", "sceneId": fresh, "returnPolicy": "restore"}}}))
			}
			focus = fresh
		} else if drop.Peek() {
			cs = append(cs, removeRecord("", "scenes", cur))
			focus = d.scene
			if cur == focus {
				focus = store.Str(d.slide()["sceneId"])
			}
		} else if book.Roots[cur] == nil {
			item := lookup(rows, cur)
			if title.Peek() != store.Str(item["title"]) || supplement.Peek() != (item["supplement"] == true) {
				cs = append(cs, O{"type": "set_scene", "scene_id": cur, "patch": O{"title": strings.TrimSpace(title.Peek()), "supplement": supplement.Peek()}})
			}
		}
		args := O{"focus_scene": focus}
		if slide := book.Roots[focus]; slide != nil {
			args["focus"] = recID(slide)
		}
		return cs, args, nil
	})
}
func (d *editDialog) childScenes() []any {
	roots := d.h.doc.Read().Book.Roots
	var rows []any
	for _, raw := range store.List(d.deck()["scenes"]) {
		id := recID(store.Obj(raw))
		if id != d.scene && roots[id] == nil {
			rows = append(rows, raw)
		}
	}
	return rows
}

type eventBuilder struct {
	formulaFields
	objects  []any
	target   string
	children map[string]O
}

func (d *editDialog) eventForm() {
	ev := eventBuilder{formulaFields: d.expressions(), children: map[string]O{}}
	for _, v := range d.objectChoices() {
		if t := store.Obj(v)["type"]; t != "group" && t != "edge" {
			ev.objects = append(ev.objects, v)
		}
	}
	ev.target = cmp.Or(d.targetID(), recID(recAt(ev.objects, 0)))
	list := store.List(d.local()["events"])
	current := ""
	for _, v := range list {
		item := store.Obj(v)
		if store.Obj(item["on"])["elementId"] == ev.target {
			current = recID(item)
			break
		}
	}
	makeRule := func() O {
		trigger := O{"type": "enter"}
		if ev.target != "" {
			trigger = O{"type": "activate", "elementId": ev.target}
		}
		return O{"id": store.Unique("event"), "on": trigger, "actions": []any{ev.defaultAction()}}
	}
	builder := d.rowsForm("ruleSelect", list, current, makeRule, ev.rule)
	builder.labelRow = func(o O) string {
		return cmp.Or(store.Str(o["title"]), d.T("on_"+store.Str(store.Obj(o["on"])["type"]))+"  →  "+d.T("act_"+store.Str(recAt(store.List(o["actions"]), 0)["type"])))
	}
	d.build = func() {
		builder.mount()
		ui.Dynamic(func() {
			builder.revision.Get()
			if len(builder.rows) == 0 {
				d.hint(d.T("noRule"))
				return
			}
			d.Button(d.T("testAction"), false, false, func() {
				if err := builder.save(); err != nil {
					d.report(err)
					return
				}
				on := store.Copy(store.Obj(recAt(builder.rows, builder.index)["on"]))
				idx := d.cv.Index
				if stop, ok := on["stepId"].(string); ok {
					idx = max(0, d.h.doc.Read().Book.Scenes[d.scene].Index(stop))
				}
				delete(on, "stepId")
				if on["type"] == "click" {
					on["type"] = "activate"
				}
				if on["type"] == "drag" {
					on["dx"] = 36.
					on["dy"] = 20.
				}
				var events []O
				if on["type"] != "enter" && on["type"] != "stop" {
					events = append(events, on)
				}
				d.simulateDraft(idx, events)
			})
		})
	}
	d.transaction(func() ([]any, O, error) {
		rows, err := builder.collect()
		if err != nil {
			return nil, nil, err
		}
		var cmds []any
		used := map[string]bool{}
		for _, v := range rows {
			for _, raw := range store.List(store.Obj(v)["actions"]) {
				id := store.Str(store.Obj(raw)["sceneId"])
				if ev.children[id] != nil && !used[id] {
					cmds = append(cmds, upsert("scenes", ev.children[id]))
					used[id] = true
				}
			}
		}
		return append(cmds, d.setScene(O{"events": rows})), nil, nil
	})
}
func (d *editDialog) simulateDraft(index int, events []O) {
	cmds, _, err := d.draft()
	if err != nil {
		d.report(err)
		return
	}
	r := d.h.doc.Read()
	if r.Revision != d.rev {
		d.report(errors.New("CONFLICT"))
		return
	}
	payload := normalizeData[[]any](cmds)
	var im preparedPreview
	d.async(func() error {
		plan, e := store.PreviewCommands(r.Plan, d.scene, payload)
		if e != nil {
			return e
		}
		im, e = prepareDraft(plan, index, math.Inf(1), O{"interactions": events})
		return e
	}, func() { d.previewImage.Set(im.bitmap()) })
}
func (v eventBuilder) defaultAction() O {
	if list := v.childScenes(); len(list) > 0 {
		return O{"type": "openScene", "returnPolicy": "restore", "sceneId": recID(recAt(list, 0))}
	}
	if layers := store.List(v.local()["layers"]); len(layers) > 0 {
		return O{"type": "toggleLayer", "layerId": recID(recAt(layers, 0))}
	}
	if len(v.vars) > 0 {
		def := recAt(v.vars, 0)
		return O{"type": "setVariable", "variableId": recID(def), "expr": def["initial"]}
	}
	if v.target == "" {
		return O{"type": "reset"}
	}
	return O{"type": "highlight", "ids": []any{v.target}}
}
func (v eventBuilder) rule(_ *rowEditor, row O) rowReader {
	title := v.field("ruleName", store.Str(row["title"]))
	trigger := store.Obj(row["on"])
	kind := v.enum("whenTrigger", store.Str(trigger["type"]), "activate click key hover drag selection enter stop control", "on_")
	var object, key *inputValue
	ui.Dynamic(func() {
		k := kind.Get()
		if k != "stop" && k != "enter" && k != "control" {
			object = v.listSelect("sourceItem", store.Str(trigger["elementId"]), v.objects, "noSource")
		} else {
			object = ui.NewSignal("")
		}
		if k == "key" {
			key = v.field("activationKey", cmp.Or(store.Str(trigger["key"]), "Enter"))
		}
	})
	initial := "*"
	if val, ok := trigger["stepId"].(string); ok {
		initial = val
	}
	choices := []desktop.Choice{{ID: "*", Label: v.T("anyStop")}, {ID: "", Label: v.T("base")}}
	for _, raw := range store.List(v.local()["steps"]) {
		o := store.Obj(raw)
		choices = append(choices, desktop.Choice{ID: recID(o), Label: componentName(o)})
	}
	step := v.pick("whereStop", initial, choices)
	check := v.flag("ruleGuard", row["when"] != nil)
	var guard readField
	ui.Dynamic(func() {
		if check.Get() {
			guard = v.expression("exprCondition", row["when"], O{"type": "boolean"}, 0)
		}
	})
	actions := v.rowsForm("ruleAction", store.List(row["actions"]), "", v.defaultAction, v.action)
	actions.labelRow = func(o O) string { return v.T("act_" + store.Str(o["type"])) }
	actions.mount()
	return func() (O, error) {
		on := store.With(trigger, O{"type": kind.Peek()})
		optString(on, "elementId", object.Peek())
		if kind.Peek() == "key" {
			on["key"] = key.Peek()
		} else {
			delete(on, "key")
		}
		if step.Peek() == "*" {
			delete(on, "stepId")
		} else {
			on["stepId"] = step.Peek()
		}
		list, err := actions.collect()
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, errors.New(v.T("ruleDefaults"))
		}
		out := store.With(row, O{"on": on, "actions": list})
		optString(out, "title", title.Peek())
		if check.Peek() {
			if out["when"], err = guard(); err != nil {
				return nil, err
			}
		} else {
			delete(out, "when")
		}
		return out, nil
	}
}
func (v eventBuilder) action(_ *rowEditor, item O) rowReader {
	sc := v.local()
	available := []string{"openScene", "return", "home", "select", "highlight", "space", "track", "jump", "reset"}
	for _, choice := range []struct {
		key  string
		list []any
	}{{"setVariable", v.vars}, {"toggleLayer", store.List(sc["layers"])}, {"setStage", store.List(sc["stages"])}, {"compare", store.List(sc["views"])}} {
		if len(choice.list) > 0 || item["type"] == choice.key {
			available = append(available, choice.key)
		}
	}
	if !slices.Contains(available, store.Str(item["type"])) {
		available = append(available, store.Str(item["type"]))
	}
	kind := v.enum("ruleAction", store.Str(item["type"]), strings.Join(available, " "), "act_")
	var read rowReader
	ui.Dynamic(func() {
		k := kind.Get()
		data := O{"type": k}
		if k == item["type"] {
			data = store.Copy(item)
		}
		read = v.actionFields(k, data)
	})
	return func() (O, error) { return read() }
}
func (v eventBuilder) actionFields(k string, a O) rowReader {
	sc := v.local()
	switch k {
	case "openScene":
		list := v.childScenes()
		id := cmp.Or(store.Str(a["sceneId"]), recID(recAt(list, 0)))
		child := v.listSelect("subscene", id, list, "sceneNew")
		fresh := store.Unique("detail")
		var name *inputValue
		ui.Dynamic(func() {
			if child.Get() == "" {
				name = v.field("sceneTitle", v.T("sceneDraft"))
			}
		})
		return func() (O, error) {
			id := child.Peek()
			if id == "" {
				id = fresh
				v.children[id] = O{"id": id, "title": name.Peek(), "base": O{"elements": []any{}}, "steps": []any{}}
			}
			return store.With(a, O{"sceneId": id, "returnPolicy": cmp.Or(store.Str(a["returnPolicy"]), "restore")}), nil
		}
	case "jump":
		page := v.pick("page", cmp.Or(store.Str(a["slideId"]), v.page), v.pageChoices())
		var step *inputValue
		ui.Dynamic(func() {
			pageID := page.Get()
			steps := store.List(store.Find(v.deck(), "scenes", store.Str(store.Find(v.deck(), "slides", pageID)["sceneId"]))["steps"])
			initial := ""
			if pageID == a["slideId"] {
				initial = store.Str(a["stepId"])
			}
			step = v.listSelect("step", initial, steps, "base")
		})
		return func() (O, error) { return store.With(a, O{"slideId": page.Peek(), "stepId": step.Peek()}), nil }
	case "setVariable":
		id := v.listSelect("chooseVariable", store.Str(a["variableId"]), v.vars, "")
		var read readField
		ui.Dynamic(func() {
			def := lookup(v.vars, id.Get())
			start, ok := a["expr"]
			if !ok {
				start = a["value"]
			}
			if id.Peek() != a["variableId"] || start == nil {
				start = def["initial"]
			}
			read = v.expression("exprValue", start, def, 0)
		})
		return func() (O, error) {
			value, err := read()
			out := store.With(a, O{"variableId": id.Peek(), "expr": value})
			delete(out, "value")
			return out, err
		}
	case "toggleLayer":
		id := v.listSelect("layers", store.Str(a["layerId"]), store.List(sc["layers"]), "")
		return func() (O, error) { return store.With(a, O{"layerId": id.Peek()}), nil }
	case "setStage":
		id := v.listSelect("phaseLabel", store.Str(a["stageId"]), store.List(sc["stages"]), "")
		progress := v.num("phaseProgress", store.Num(a["progress"], 1))
		return func() (O, error) {
			n, err := numberField(progress, 0, 1)
			return store.With(a, O{"stageId": id.Peek(), "progress": n}), err
		}
	case "track":
		locked := v.flag("lockTrack", a["locked"] != false)
		shared := v.flag("sessionWide", a["shared"] == true)
		return func() (O, error) { return store.With(a, O{"locked": locked.Peek(), "shared": shared.Peek()}), nil }
	case "compare":
		mode := v.enum("compareViews", cmp.Or(store.Str(a["mode"]), "overview"), "single pair four overview", "compare_")
		views := v.setOf(store.List(sc["views"]), vals(store.List(a["ids"])), componentName)
		linked := v.flag("cameraLink", a["linked"] == true)
		return func() (O, error) {
			ids := views()
			if n := map[string]int{"single": 1, "pair": 2}[mode.Peek()]; n > 0 && len(ids) != n {
				return nil, errors.New(v.T("invalid"))
			}
			return store.With(a, O{"mode": mode.Peek(), "ids": append([]string{}, ids...), "linked": linked.Peek()}), nil
		}
	case "highlight", "select", "space":
		var motion, axis *inputValue
		var back *ui.Signal[bool]
		numbers := numericFields{}
		if k == "space" {
			motion = v.enum("spaceMotion", store.Str(a["action"]), "focus orbit explode assemble stack peel flip restoreCamera front", "space_")
			ui.Dynamic(func() {
				numbers = numericFields{}
				axis = nil
				back = nil
				switch motion.Get() {
				case "orbit":
					v.pair(func() { numbers.add(v.editDialog, "angleX", "angleX", store.Num(a["angleX"], 16), -75, 75) }, func() { numbers.add(v.editDialog, "angleY", "angleY", store.Num(a["angleY"], -26), -75, 75) })
				case "focus":
					numbers.add(v.editDialog, "padding", "spacePadding", store.Num(a["padding"], 50), 0, 1e6)
				case "flip":
					axis = v.enum("motionAxis", cmp.Or(store.Str(a["axis"]), "y"), "x y", "")
					back = v.flag("backContent", a["back"] == true)
				case "explode", "stack", "peel":
					axis = v.enum("motionAxis", cmp.Or(store.Str(a["axis"]), "z"), "x y z", "")
					numbers.add(v.editDialog, "spacing", "planeGap", store.Num(a["spacing"], 84), -1e6, 1e6)
				}
			})
		}
		initial := vals(store.List(a["ids"]))
		if len(initial) == 0 {
			initial = []string{cmp.Or(store.Str(a["elementId"]), v.target)}
		}
		objects := v.objects
		if k == "space" {
			objects = append(slices.Clone(objects), store.List(sc["planes"])...)
		}
		selected := v.setOf(objects, initial, componentName)
		return func() (O, error) {
			out := store.With(a, O{"ids": append([]string{}, selected()...)})
			delete(out, "elementId")
			if motion != nil {
				if a["action"] != motion.Peek() {
					for _, key := range strings.Fields("angleX angleY spacing padding axis back") {
						delete(out, key)
					}
				}
				out["action"] = motion.Peek()
				if axis != nil {
					out["axis"] = axis.Peek()
				}
				if back != nil {
					out["back"] = back.Peek()
				}
			}
			if err := numbers.read(out); err != nil {
				return nil, err
			}
			return out, nil
		}
	}
	return func() (O, error) { return a, nil }
}
