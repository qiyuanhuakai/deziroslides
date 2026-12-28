package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Collect typed fields while building a form. Read and validate only at
// preview/apply time so intermediate, incomplete edits remain possible.
type numericFields map[string]struct {
	v        *inputValue
	min, max float64
}

func (ns numericFields) add(d *editDialog, k, label string, cur, lo, hi float64) {
	ns[k] = struct {
		v        *inputValue
		min, max float64
	}{d.num(label, cur), lo, hi}
}
func (ns numericFields) read(o O) error {
	for key, entry := range ns {
		n, err := numberField(entry.v, entry.min, entry.max)
		if err != nil {
			return fmt.Errorf("%s · %w", key, err)
		}
		o[key] = n
	}
	return nil
}
func (d *editDialog) placement(kind, target, source string, params O) O {
	if d.eval == nil {
		return nil
	}
	f, err := d.eval.Sample(d.cv.Index, d.editPosition(), d.editOptions(d.cv.Index, O{"placement": O{"target": target, "source": source, "kind": kind, "params": params}, "noViews": true}))
	if err != nil {
		return nil
	}
	return f.Placement
}
func (d *editDialog) unlinkRelation(r O) []any {
	if r["disabled"] == true {
		return nil
	}
	kind, target := store.Str(r["type"]), store.Str(r["targetId"])
	if kind == "fit" {
		f, err := d.eval.Sample(d.cv.Index, d.editPosition(), d.editOptions(d.cv.Index, O{"noViews": true}))
		if err != nil {
			return nil
		}
		patch := O{}
		for _, k := range []string{"x", "y", "zoom"} {
			if v, ok := f.CameraState[k]; ok {
				patch[k] = v
			}
		}
		if len(patch) == 0 {
			return nil
		}
		return []any{O{"type": "set_camera", "target": "base", "scene_id": d.scene, "patch": patch}}
	}
	params := store.Obj(r["params"])
	data := d.placement(kind, target, "", params)
	state := store.Obj(data["fields"])
	if state == nil {
		return nil
	}
	patch := O{}
	switch kind {
	case "anchor":
		patch = store.Obj(data["freeze"])
	case "visible":
		patch["visible"] = state["visible"] != false
	case "connect":
		patch["from"] = state["from"]
		patch["to"] = state["to"]
	case "data":
		key, sub, style := strings.Cut(cmp.Or(store.Str(params["property"]), "content"), ".")
		if style {
			if v, ok := store.Obj(state[key])[sub]; ok {
				patch[key] = O{sub: v}
			}
		} else if v, ok := state[key]; ok {
			patch[key] = v
		}
	default:
		if params["axis"] != "y" {
			patch["x"] = state["x"]
		}
		if params["axis"] != "x" {
			patch["y"] = state["y"]
		}
	}
	if len(patch) == 0 {
		return nil
	}
	cmd := patchObject(d.scene, target, patch)
	if kind == "anchor" {
		cmd["unset"] = []string{"anchor"}
	}
	return []any{cmd}
}
func (d *editDialog) relations() {
	items := store.List(d.local()["relations"])
	var choices []any
	initial := ""
	for _, entry := range items {
		row := store.Obj(entry)
		if row["targetId"] == d.targetID() {
			initial = recID(row)
		}
		choices = append(choices, O{"id": recID(row), "name": d.T("semKinds."+store.Str(row["type"])) + " · " + store.Str(row["targetId"])})
	}
	if v := store.Str(d.extra()["relation"]); v != "" && lookup(items, v) != nil {
		initial = v
	}
	d.recordForm("semRuler", initial, choices, "semNewLink", func(chosen O) editDraft {
		item := lookup(items, recID(chosen))
		fresh := cmp.Or(recID(item), store.Unique("relation"))
		remove, freeze := ui.NewSignal(false), ui.NewSignal(true)
		if item != nil {
			remove = d.flag("semUnbind", false)
			ui.Dynamic(func() {
				if remove.Get() {
					freeze = d.flag("semRemoveKeep", true)
					d.hint(d.T("semFreezeReason"))
				}
			})
		}
		kind := d.enum("semType", store.Str(item["type"]), "follow align arrange distribute connect anchor fit data visible", "semKinds.")
		var makeEdit editDraft
		ui.Dynamic(func() {
			k := kind.Get()
			var targets []any
			for _, raw := range d.objectChoices() {
				if (k == "connect") == (store.Obj(raw)["type"] == "edge") {
					targets = append(targets, raw)
				}
			}
			if len(targets) == 0 && k != "fit" {
				makeEdit = nil
				d.hint(d.T("semNoSource"))
				return
			}
			target := ui.NewSignal("camera")
			if k != "fit" {
				target = d.chooseObject(cmp.Or(store.Str(item["targetId"]), d.targetID()), targets, "semTargetNode")
			}
			ui.Dynamic(func() { makeEdit = d.relationFields(item, fresh, k, target.Get()) })
		})
		var from, to *inputValue
		if steps := store.List(d.local()["steps"]); len(steps) > 0 {
			d.pair(func() { from = d.listSelect("semFrom", store.Str(item["fromStep"]), steps, "base") }, func() { to = d.listSelect("semTo", store.Str(item["toStep"]), steps, "semUntilEnd") })
		}
		var disabled, soft *ui.Signal[bool]
		d.pair(func() { disabled = d.flag("semDisabled", item["disabled"] == true) }, func() { soft = d.flag("semSoft", item["strength"] == "soft") })
		var priority *inputValue
		ui.Dynamic(func() {
			if soft.Get() {
				priority = d.num("semPriority", store.Num(item["priority"], 0))
			}
		})
		return func() ([]any, O, error) {
			if remove.Peek() {
				cs := []any{removeRecord(d.scene, "relations", fresh)}
				if freeze.Peek() {
					cs = append(cs, d.unlinkRelation(item)...)
				}
				return cs, nil, nil
			}
			if makeEdit == nil {
				return nil, nil, errors.New(d.T("semNoSource"))
			}
			extra, record, err := makeEdit()
			if err != nil {
				return nil, nil, err
			}
			if from != nil {
				optString(record, "fromStep", from.Peek())
				optString(record, "toStep", to.Peek())
			}
			record["strength"] = "hard"
			if soft.Peek() {
				rank, err := numberField(priority, -1e8, 1e8)
				if err != nil {
					return nil, nil, err
				}
				record["strength"] = "soft"
				record["priority"] = rank
			}
			record["disabled"] = disabled.Peek()
			return append(extra, sceneRecord(d.scene, "relations", record)), nil, nil
		}
	})
}
func (d *editDialog) relationFields(old O, id, kind, target string) editDraft {
	sources := []any{}
	sourceIDs := []string{}
	for _, raw := range d.objectChoices() {
		o := store.Obj(raw)
		if recID(o) != target && o["type"] != "edge" && (kind != "anchor" || o["type"] != "group") {
			sources = append(sources, o)
		}
	}
	include := func(v string) {
		if lookup(sources, v) != nil && !slices.Contains(sourceIDs, v) {
			sourceIDs = append(sourceIDs, v)
		}
	}
	if old["type"] == kind {
		include(store.Str(old["sourceId"]))
		for _, v := range vals(store.List(old["sourceIds"])) {
			include(v)
		}
	}
	if len(sourceIDs) == 0 {
		for _, id := range d.selection {
			include(id)
		}
	}
	initial := slices.Clone(sourceIDs)
	for _, s := range sources {
		include(recID(store.Obj(s)))
	}
	n := 1
	if kind == "data" {
		n = 0
	} else if kind == "connect" || kind == "distribute" {
		n = 2
	}
	if len(sources) < n {
		d.hint(d.T("semNoSource"))
		return nil
	}
	var one, two *inputValue
	var selected func() []string
	if kind == "fit" {
		if len(initial) == 0 {
			initial = sourceIDs
		}
		selected = d.setOf(sources, initial, func(o O) string { return cmp.Or(store.Str(o["name"]), shortLabel(o), recID(o)) })
	} else if n > 0 {
		one = d.chooseObject(sourceIDs[0], sources, "semSourceNode")
		if n == 2 {
			two = d.chooseObject(sourceIDs[1], sources, "semSourceNode")
		}
	}
	params := O{}
	if old["type"] == kind {
		params = store.Obj(old["params"])
	}
	var axis *inputValue
	if slices.Contains([]string{"follow", "align", "distribute", "arrange"}, kind) {
		axis = d.enum("semAxis", cmp.Or(store.Str(params["axis"]), map[bool]string{true: "x", false: "both"}[kind == "align" || kind == "arrange"]), "x y both", "semAxis.")
	}
	numbers := numericFields{}
	var invert *ui.Signal[bool]
	var data editDraft
	add := func(k, label string, def, low, high float64) {
		numbers.add(d, k, label, store.Num(params[k], def), low, high)
	}
	switch kind {
	case "fit":
		add("padding", "semFit", 40, 0, 1e8)
	case "visible":
		invert = d.flag("semOpposite", params["invert"] == true)
	case "data":
		data = d.bindData(target, params)
	case "follow", "anchor", "align", "arrange", "distribute":
		ui.Dynamic(func() {
			var offset O
			if kind == "follow" || kind == "anchor" {
				src := one.Get()
				if old["type"] == kind && old["targetId"] == target && len(initial) > 0 && src == initial[0] {
					offset = params
				} else {
					offset = store.Obj(d.placement(kind, target, src, params)["offset"])
				}
			} else {
				offset = params
			}
			d.pair(func() { numbers.add(d, "dx", "semOffsetX", store.Num(offset["dx"], 0), -1e8, 1e8) }, func() { numbers.add(d, "dy", "semOffsetY", store.Num(offset["dy"], 0), -1e8, 1e8) })
		})
		uv := 0.
		if kind == "anchor" {
			uv = .5
		}
		d.pair(func() { add("u", "semU", uv, 0, 1) }, func() { add("v", "semV", uv, 0, 1) })
		if kind == "arrange" {
			d.pair(func() { add("index", "semN", 1, 0, 1e8) }, func() { add("gap", "semGap", 16, -1e8, 1e8) })
			add("columns", "semColumns", 2, 1, 1e8)
		}
		if kind == "distribute" {
			add("fraction", "semFraction", .5, 0, 1)
		}
	}
	return func() ([]any, O, error) {
		var ids []string
		if selected != nil {
			ids = selected()
		} else if one != nil {
			ids = []string{one.Peek()}
			if two != nil && one.Peek() != two.Peek() {
				ids = append(ids, two.Peek())
			}
		}
		if len(ids) < n {
			return nil, nil, errors.New(d.T("semNoSource"))
		}
		values := store.With(params, O{})
		if values == nil {
			values = O{}
		}
		if err := numbers.read(values); err != nil {
			return nil, nil, err
		}
		if axis != nil {
			values["axis"] = axis.Peek()
		}
		if invert != nil {
			values["invert"] = invert.Peek()
		}
		var extra []any
		if kind == "data" {
			if data == nil {
				return nil, nil, errors.New(d.T("semNoData"))
			}
			var err error
			extra, values, err = data()
			if err != nil {
				return nil, nil, err
			}
		}
		record := store.With(old, O{"id": id, "type": kind, "targetId": target, "sourceIds": ids, "params": values})
		delete(record, "sourceId")
		if len(ids) == 0 {
			delete(record, "sourceIds")
		}
		return extra, record, nil
	}
}
func (d *editDialog) bindData(target string, params O) editDraft {
	datasets := store.List(d.deck()["datasets"])
	if len(datasets) == 0 {
		d.hint(d.T("semNoData"))
		return nil
	}
	table := d.listSelect("semDataset", store.Str(params["datasetId"]), datasets, "")
	var row, column, value *inputValue
	ui.Dynamic(func() {
		obj := lookup(datasets, table.Get())
		curRow, curColumn := "", ""
		if recID(obj) == params["datasetId"] {
			curRow = store.Str(params["rowId"])
			curColumn = store.Str(params["columnId"])
		}
		d.pair(func() { row = d.listSelect("semRow", curRow, store.List(obj["rows"]), "") }, func() { column = d.listSelect("semColumn", curColumn, store.List(obj["columns"]), "") })
		ui.Dynamic(func() {
			value = d.field("semChangeSource", valText(store.Obj(store.Find(obj, "rows", row.Get())["values"])[column.Get()]))
		})
	})
	prop := d.enum("semProperty", store.Str(params["property"]), textProperty(store.Definition(d.local(), target))+" x y w h opacity style.fontSize style.color style.bg visible", "")
	format := d.enum("semFormat", store.Str(params["format"]), "text number percent", "")
	var absent, null *inputValue
	policy := "error=semFail hide=semHide empty=semEmpty fallback=semFallback"
	d.pair(func() { absent = d.selectEnum("semMissing", cmp.Or(store.Str(params["missing"]), "error"), policy) }, func() { null = d.selectEnum("semNull", cmp.Or(store.Str(params["null"]), "error"), policy) })
	fallback := d.field("semFallback", valText(params["fallback"]))
	d.hint(d.T("semWithSource"))
	return func() ([]any, O, error) {
		var cs []any
		obj := lookup(datasets, table.Peek())
		current := store.Obj(store.Find(obj, "rows", row.Peek())["values"])[column.Peek()]
		if valText(current) != value.Peek() {
			dst := store.Copy(obj)
			r := store.Find(dst, "rows", row.Peek())
			if r == nil || column.Peek() == "" {
				return nil, nil, errors.New(d.T("semNoData"))
			}
			values := store.Ensure(r, "values")
			var next any = value.Peek()
			switch current.(type) {
			case float64:
				num, err := numberField(value, -1e99, 1e99)
				if err != nil {
					return nil, nil, err
				}
				next = num
			case bool:
				flag, err := strconv.ParseBool(value.Peek())
				if err != nil {
					return nil, nil, err
				}
				next = flag
			}
			values[column.Peek()] = next
			cs = append(cs, upsert("datasets", dst))
		}
		result := store.With(params, O{"datasetId": table.Peek(), "rowId": row.Peek(), "columnId": column.Peek(), "property": prop.Peek(), "format": format.Peek(), "missing": absent.Peek(), "null": null.Peek()})
		if null.Peek() == "fallback" || absent.Peek() == "fallback" {
			result["fallback"] = fallback.Peek()
		}
		return cs, result, nil
	}
}
