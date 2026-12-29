package app

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type readField func() (any, error)

func (d *editDialog) typedValue(key string, param O, value any) readField {
	kind := store.Str(param["type"])
	switch kind {
	case "number":
		n := d.num(key, store.Num(value, 0))
		return func() (any, error) {
			return numberField(n, store.Num(param["min"], -1e100), store.Num(param["max"], 1e100))
		}
	case "boolean":
		f := d.flag(key, value == true)
		return func() (any, error) { return f.Peek(), nil }
	case "enum":
		choices := []desktop.Choice{}
		for _, v := range vals(store.List(param["options"])) {
			choices = append(choices, desktop.Choice{ID: v, Label: v})
		}
		field := d.pick(key, store.Str(value), choices)
		return func() (any, error) { return field.Peek(), nil }
	case "image", "reference", "table":
		var options []any
		if kind == "image" {
			for _, v := range store.List(d.deck()["assets"]) {
				o := store.Obj(v)
				if strings.HasPrefix(store.Str(o["mediaType"]), "image/") {
					options = append(options, O{"id": recID(o), "title": o["filename"]})
				}
			}
		} else if kind == "table" {
			options = store.List(d.deck()["datasets"])
		} else {
			options = d.objectChoices()
		}
		cur := cmp.Or(store.Str(value), recID(store.Obj(value)))
		field := d.listSelect(key, cur, options, "")
		return func() (any, error) {
			if field.Peek() == cur && value != nil {
				return value, nil
			}
			return field.Peek(), nil
		}
	case "richText", "list":
		text := store.Str(value)
		if kind == "list" {
			text = strings.Join(vals(store.List(value)), "\n")
		}
		f := d.area(key, text, 83, kind == "richText")
		return func() (any, error) {
			if kind == "list" {
				return strings.Split(f.Peek(), "\n"), nil
			}
			return f.Peek(), nil
		}
	}
	field := d.field(key, valText(value))
	return func() (any, error) { return field.Peek(), nil }
}

func componentName(o O) string {
	return cmp.Or(store.Str(o["title"]), store.Str(o["name"]), store.Str(o["label"]), shortLabel(o), recID(o))
}
func (d *editDialog) componentsForm() {
	list := store.List(d.local()["instances"])
	choices := "paramExample paramBuild memberLayoutTool"
	initial := "paramExample"
	if d.targetID() != "" {
		initial = "paramBuild"
	}
	if len(list) > 0 {
		choices += " paramEditor paramCopy paramVersion paramUpgrade"
		initial = "paramEditor"
	}
	var draft editDraft
	d.build = func() {
		mode := d.enum("semSetting", initial, choices, "")
		ui.Dynamic(func() {
			draft = nil
			switch mode.Get() {
			case "paramBuild":
				draft = d.componentBuild()
			case "paramExample":
				draft = d.insertExample()
			case "memberLayoutTool":
				draft = d.memberLayout()
			default:
				options := []desktop.Choice{}
				current := ""
				for _, r := range list {
					inst := store.Obj(r)
					def := store.Find(d.deck(), "components", store.Str(inst["componentId"]))
					for _, id := range store.Obj(inst["slots"]) {
						if slices.Contains(d.selection, store.Str(id)) {
							current = recID(inst)
							break
						}
					}
					options = append(options, desktop.Choice{ID: recID(inst), Label: fmt.Sprintf("%s  ·  v%v  ·  %s", componentName(def), def["version"], recID(inst))})
				}
				pick := d.pick("paramSelect", cmp.Or(current, options[0].ID), options)
				ui.Dynamic(func() {
					inst := lookup(list, pick.Get())
					def := store.Find(d.deck(), "components", store.Str(inst["componentId"]))
					draft = d.manageComponent(mode.Peek(), inst, def)
				})
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		if draft == nil {
			return nil, nil, errors.New(d.T("paramNoFields"))
		}
		return draft()
	})
}

func (d *editDialog) insertExample() editDraft {
	return d.exampleForm("flow", store.Examples)
}
func (d *editDialog) exampleForm(initial string, choices []string) editDraft {
	key := d.enum("paramExample", initial, strings.Join(choices, " "), "example.")
	d.hint(d.T("example.explain"))
	var doc O
	var err error
	ui.Dynamic(func() {
		doc, err = d.api.Example(key.Get(), d.Language)
		if err != nil {
			d.hint(d.h.fileError(err))
			return
		}
		if db, e := store.New(doc, ""); e == nil {
			if plan, e := db.Read().InspectScene(recID(recAt(store.List(doc["scenes"]), 0))); e == nil {
				d.planPlayer(plan, nil, 0)
			}
		}
	})
	return func() ([]any, O, error) {
		if err != nil {
			return nil, nil, err
		}
		var cs []any
		for _, k := range []string{"entities", "components", "datasets", "assets", "references"} {
			for _, raw := range store.List(doc[k]) {
				cs = append(cs, upsert(k, store.Obj(raw)))
			}
		}
		scenes := store.List(doc["scenes"])
		for _, sc := range scenes[1:] {
			cs = append(cs, upsert("scenes", store.Obj(sc)))
		}
		page := recAt(store.List(doc["slides"]), 0)
		cs = append(cs, O{"type": "insert_slide", "after_slide_id": d.page, "slide": page, "scene": scenes[0]})
		return cs, O{"focus": recID(page)}, nil
	}
}

type paramChoice struct {
	item                   O
	on, live               *ui.Signal[bool]
	initial, help          string
	name, units, low, high *inputValue
}

func (d *editDialog) componentBuild() editDraft {
	uid, iid := store.Unique("component"), store.Unique("instance")
	all := d.objectChoices()
	if len(all) == 0 {
		d.hint(d.T("semNoObject"))
		return nil
	}
	name := d.field("semName", d.T("componentEditor"))
	d.hint(d.T("paramInternals"))
	members := map[string]*ui.Signal[bool]{}
	choices := map[string][]*paramChoice{}
	d.header("paramMembers")
	for _, raw := range all {
		o := store.Obj(raw)
		id := recID(o)
		label := componentName(o)
		members[id] = d.flag(label, slices.Contains(d.selection, id))
		offer := func(k, t string, value any) {
			p := O{"id": id + "_" + strings.ReplaceAll(k, ".", "_"), "type": t, "default": value, "bindings": []any{O{"slot": "slot_" + id, "property": k}}}
			enabled := len(choices[id]) == 0
			name := label + " · " + d.T(k)
			ch := &paramChoice{item: p, on: ui.NewSignal(enabled), initial: name, name: ui.NewSignal(name), units: ui.NewSignal(""), low: ui.NewSignal(""), high: ui.NewSignal("")}
			if k == "visible" || k == "w" || k == "h" {
				ch.live = ui.NewSignal(false)
				if t == "number" {
					ch.low.Set("1")
					ch.high.Set(numStr(max(2048, 2*store.Num(value, 1))))
					ch.units.Set("px")
					ch.item["step"] = 1.
				}
			}
			choices[id] = append(choices[id], ch)
		}
		switch o["type"] {
		case "text":
			offer("content", "richText", store.Str(o["content"]))
		case "shape":
			offer("text", "text", store.Str(o["text"]))
		}
		if o["assetId"] != nil {
			offer("assetId", "image", o["assetId"])
		}
		if o["datasetId"] != nil {
			offer("datasetId", "table", o["datasetId"])
		}
		if o["type"] != "edge" && o["type"] != "group" {
			for _, k := range []string{"w", "h"} {
				if o[k] != nil {
					offer(k, "number", o[k])
				}
			}
			for _, k := range []string{"bg", "color"} {
				style := store.Str(store.Obj(o["style"])[k])
				if !strings.HasPrefix(style, "#") {
					style = map[string]string{"bg": "#ffffff", "color": "#202428"}[k]
				}
				offer("style."+k, "color", style)
			}
		}
		offer("visible", "boolean", o["visible"] != false)
		if o["type"] == "shape" {
			if w, ok := store.Obj(o["style"])["borderWidth"]; ok {
				offer("style.borderWidth", "number", w)
			}
		}
	}
	for _, it := range store.List(d.local()["steps"]) {
		st := store.Obj(it)
		for _, item := range store.List(st["motion"]) {
			a := store.Obj(item)
			ids := vals(store.List(a["targets"]))
			if len(ids) != 1 || members[ids[0]] == nil || a["locked"] == true {
				continue
			}
			id := ids[0]
			label := componentName(lookup(all, id))
			choices[id] = append(choices[id], d.motionChoices(st, a, id, label)...)
		}
	}
	d.hint(d.T("componentExposure"))
	d.header("paramExpose")
	for _, raw := range all {
		id := recID(store.Obj(raw))
		ui.Dynamic(func() {
			if !members[id].Get() {
				return
			}
			for _, v := range choices[id] {
				d.Toggle(v.initial, v.on.Peek(), v.on.Set)
				ui.Dynamic(func() {
					if !v.on.Get() {
						return
					}
					d.Field(d.T("paramName"), v.name)
					if v.help != "" {
						d.hint(v.help)
					}
					if v.live != nil {
						d.Toggle(d.T("componentLive"), v.live.Peek(), v.live.Set)
					}
					if v.item["type"] == "number" {
						ui.Row().Style(centeredRow).Children(func() {
							d.Field(d.T("paramMin"), v.low).Style(fillRest)
							d.Field(d.T("paramMax"), v.high).Style(fillRest)
							d.Field(d.T("paramUnit"), v.units).Style(fillRest)
						})
					}
				})
			}
		})
	}
	sc := d.local()
	events := store.List(sc["events"])
	if len(events) > 0 {
		d.header("paramEvents")
	}
	expose := d.setOf(events, nil, componentName)
	return func() ([]any, O, error) {
		nodes, params, steps, relations, published := []any{}, []any{}, []any{}, []any{}, []any{}
		var keys []string
		slots := O{}
		for _, raw := range all {
			id := recID(store.Obj(raw))
			if !members[id].Peek() {
				continue
			}
			nodes = append(nodes, raw)
			slot := "slot_" + id
			keys = append(keys, slot)
			slots[slot] = id
			for _, v := range choices[id] {
				if !v.on.Peek() {
					continue
				}
				p := store.With(v.item, O{"label": v.name.Peek()})
				for k, f := range map[string]*inputValue{"min": v.low, "max": v.high} {
					if f.Peek() != "" {
						n, err := numberField(f, -1e100, 1e100)
						if err != nil {
							return nil, nil, err
						}
						p[k] = n
					}
				}
				optString(p, "unit", v.units.Peek())
				if v.live != nil && v.live.Peek() {
					p["presenter"] = true
					if p["type"] == "number" && (p["min"] == nil || p["max"] == nil) {
						return nil, nil, errors.New(d.T("componentRange"))
					}
				}
				p["animatable"] = false
				params = append(params, p)
			}
		}
		if len(params) == 0 || strings.TrimSpace(name.Peek()) == "" {
			return nil, nil, errors.New(d.T("paramNoFields"))
		}
		inside := func(id string) bool { return slots["slot_"+id] != nil }
		for _, id := range expose() {
			published = append(published, lookup(events, id))
		}
		for _, raw := range store.List(sc["steps"]) {
			step := store.Obj(raw)
			ops, motion := []any{}, []any{}
			for _, it := range store.List(step["ops"]) {
				op := store.Obj(it)
				if inside(store.Str(op["targetId"])) || inside(recID(store.Obj(op["element"]))) {
					ops = append(ops, it)
				}
			}
			for _, it := range store.List(step["motion"]) {
				targets := vals(store.List(store.Obj(it)["targets"]))
				if len(targets) > 0 && !slices.ContainsFunc(targets, func(v string) bool { return !inside(v) }) {
					motion = append(motion, it)
				}
			}
			if len(ops)+len(motion) > 0 {
				steps = append(steps, O{"id": recID(step), "ops": ops, "motion": motion})
			}
		}
		for _, it := range store.List(sc["relations"]) {
			r := store.Obj(it)
			sources := append(vals(store.List(r["sourceIds"])), store.Str(r["sourceId"]))
			if inside(store.Str(r["targetId"])) && !slices.ContainsFunc(sources, func(v string) bool { return v != "" && !inside(v) }) {
				relations = append(relations, it)
			}
		}
		def := O{"id": uid, "atomic": true, "name": name.Peek(), "family": uid, "version": 1, "slots": keys, "parameters": params, "elements": nodes, "events": published, "steps": steps, "relations": relations, "fallback": O{"kind": "elements", "stepId": recID(d.currentStep())}}
		inst := O{"id": iid, "componentId": uid, "slots": slots}
		return []any{upsert("components", def), sceneRecord(d.scene, "instances", inst)}, nil, nil
	}
}

func (d *editDialog) manageComponent(mode string, inst, def O) editDraft {
	common := O{"scene_id": d.scene, "instance_id": recID(inst)}
	if mode == "paramCopy" {
		duplicate := d.flag("paramDuplicate", false)
		return func() ([]any, O, error) {
			return []any{store.With(common, O{"type": "duplicate_instance", "copy_data": duplicate.Peek(), "step_id": recID(d.currentStep())})}, nil, nil
		}
	}
	params := store.List(def["parameters"])
	readers := map[string]readField{}
	reset := map[string]*ui.Signal[bool]{}
	labels := func(row O) string {
		key := map[bool]string{true: "labelEn", false: "labelZh"}[d.Language == "en"]
		return cmp.Or(store.Str(row[key]), store.Str(row["label"]), recID(row))
	}
	if mode == "paramEditor" {
		values := store.Obj(inst["values"])
		pin := d.flag("paramPinned", inst["pinned"] == true)
		detach := d.flag("paramDetach", false)
		d.hint(d.T("paramLocal"))
		for _, v := range params {
			row := store.Obj(v)
			id := recID(row)
			start, has := values[id]
			if !has {
				start = row["default"]
			}
			reset[id] = d.flag(labels(row)+"  ·  "+d.T("paramDefault"), !has)
			ui.Dynamic(func() {
				if !reset[id].Get() {
					readers[id] = d.typedValue(labels(row), row, start)
				} else {
					d.hint(reviewValue(row["default"]))
				}
			})
		}
		return func() ([]any, O, error) {
			if detach.Peek() {
				return []any{store.With(common, O{"type": "detach_instance"})}, nil, nil
			}
			var cs []any
			if pin.Peek() != (inst["pinned"] == true) {
				cs = append(cs, store.With(common, O{"type": "set_parameter", "pinned": pin.Peek()}))
			}
			for _, v := range params {
				id := recID(store.Obj(v))
				inherit := reset[id].Peek()
				old, has := values[id]
				var next any
				if inherit && !has {
					continue
				}
				if !inherit {
					value, err := readers[id]()
					if err != nil {
						return nil, nil, err
					}
					next = value
					if has && store.Digest(old) == store.Digest(next) {
						continue
					}
				}
				cs = append(cs, store.With(common, O{"type": "set_parameter", "parameter_id": id, "value": next, "reset": inherit}))
			}
			return cs, nil, nil
		}
	}
	family := func(o O) string { return cmp.Or(store.Str(o["family"]), store.Str(o["name"])) }
	newest := store.Num(def["version"], 1)
	var newer []any
	for _, raw := range store.List(d.deck()["components"]) {
		o := store.Obj(raw)
		if family(o) == family(def) && store.Num(o["version"], 0) > store.Num(def["version"], 1) {
			newer = append(newer, o)
			newest = max(newest, store.Num(o["version"], 0))
		}
	}
	var next *inputValue
	mapping := map[string]*inputValue{}
	if mode == "paramUpgrade" {
		if len(newer) == 0 {
			d.hint(d.T("noComponentUpdate"))
			return nil
		}
		slices.SortStableFunc(newer, func(a, b any) int {
			return cmp.Compare(store.Num(store.Obj(b)["version"], 0), store.Num(store.Obj(a)["version"], 0))
		})
		var opts []desktop.Choice
		for _, raw := range newer {
			o := store.Obj(raw)
			opts = append(opts, desktop.Choice{ID: recID(o), Label: fmt.Sprintf("%s · v%v", componentName(o), o["version"])})
		}
		next = d.pick("paramTarget", opts[0].ID, opts)
		ui.Dynamic(func() {
			dst := store.List(lookup(newer, next.Get())["parameters"])
			for _, v := range params {
				param := store.Obj(v)
				id := recID(param)
				var compatible []any
				for _, raw := range dst {
					if store.Obj(raw)["type"] == param["type"] {
						compatible = append(compatible, raw)
					}
				}
				cur := ""
				if lookup(compatible, id) != nil {
					cur = id
				}
				mapping[id] = d.listSelect(labels(param)+" · "+d.T("paramMap"), cur, compatible, "none")
			}
		})
	} else {
		next = ui.NewSignal(store.Unique("component"))
		for _, v := range params {
			param := store.Obj(v)
			readers[recID(param)] = d.typedValue(labels(param), param, param["default"])
		}
	}
	d.hint(d.T("paramNewVersion"))
	selected := map[string]map[string]*ui.Signal[bool]{}
	for _, raw := range store.List(d.deck()["scenes"]) {
		sc := store.Obj(raw)
		sid := recID(sc)
		selected[sid] = map[string]*ui.Signal[bool]{}
		for _, obj := range store.List(sc["instances"]) {
			row := store.Obj(obj)
			if row["componentId"] != recID(def) {
				continue
			}
			label := sid + " · " + recID(row)
			if row["pinned"] == true {
				d.hint(label + "   " + d.T("paramPinned"))
				continue
			}
			selected[sid][recID(row)] = d.flag(label, sid == d.scene && recID(row) == recID(inst))
		}
	}
	return func() ([]any, O, error) {
		var cs []any
		remap := O{}
		if mode == "paramVersion" {
			defaults := []any{}
			for _, v := range params {
				row := store.Obj(v)
				value, err := readers[recID(row)]()
				if err != nil {
					return nil, nil, err
				}
				defaults = append(defaults, store.With(row, O{"default": value}))
			}
			cs = append(cs, upsert("components", store.With(def, O{"id": next.Peek(), "version": newest + 1, "parameters": defaults})))
		} else {
			for id, f := range mapping {
				if f.Peek() != "" {
					remap[id] = f.Peek()
				}
			}
		}
		for _, sid := range slices.Sorted(maps.Keys(selected)) {
			group := selected[sid]
			var picked []string
			for _, id := range slices.Sorted(maps.Keys(group)) {
				if group[id].Peek() {
					picked = append(picked, id)
				}
			}
			if len(picked) > 0 {
				cs = append(cs, O{"type": "upgrade_instances", "scene_id": sid, "instance_ids": picked, "component_id": next.Peek(), "mapping": remap})
			}
		}
		return cs, nil, nil
	}
}
