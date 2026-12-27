package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func referenceText(o O) bool {
	if o["x-kind"] == "citation" {
		return true
	}
	return o["x-kind"] == "reference" && store.Obj(o["x-data"])["variant"] != "bibliography" && store.Obj(o["x-data"])["variant"] != "agenda"
}

func (t *contextTarget) sourceScene() O {
	return store.Find(t.h.doc.Read().Doc, "scenes", t.cv.Navigator.Scene)
}

func (t *contextTarget) bindContext() {
	if t.cv.Navigator.Scene == "" || t.h.doc == nil {
		return
	}
	sc := t.sourceScene()
	for _, raw := range store.List(sc["instances"]) {
		inst := store.Obj(raw)
		slots := store.Obj(inst["slots"])
		if len(slots) < len(t.ids) {
			continue
		}
		ids := map[string]bool{}
		for _, id := range slots {
			ids[store.Str(id)] = true
		}
		if !ids[t.id] || slices.ContainsFunc(t.ids, func(id string) bool { return !ids[id] }) {
			continue
		}
		t.instance = inst
		t.definition = store.Find(t.h.doc.Read().Doc, "components", store.Str(inst["componentId"]))
		if len(t.ids) > 1 && len(ids) == len(t.ids) {
			t.kind = "instance"
			t.label = componentName(t.definition)
		} else if len(t.ids) == 1 {
			// Keep the leaf visible even when the component name fills the
			// entire toolbar. The full hierarchy is available on hover.
			t.label += " · " + objectName(t.item)
		}
		break
	}
	if len(t.ids) != 1 {
		return
	}
	for _, raw := range store.List(sc["controls"]) {
		if row := store.Obj(raw); row["elementId"] == t.id {
			t.control = row
			break
		}
	}
	for _, raw := range store.List(sc["events"]) {
		if store.Obj(store.Obj(raw)["on"])["elementId"] == t.id {
			t.hotspot = true
			break
		}
	}
	if t.control != nil || t.hotspot {
		t.label = t.T("controlMarker") + " · " + t.label
	}
}

func (t *contextTarget) labelTip() string {
	if t.instance != nil && len(t.ids) == 1 && t.x == nil && t.child == nil {
		return componentName(t.definition) + " › " + t.label + "  ·  " + t.id
	}
	if len(t.ids) > 1 || t.id == "" {
		return t.label
	}
	return t.label + " · " + t.objectName(t.id)
}

func (t *contextTarget) slotIDs() []string {
	ids := []string{}
	slots := store.Obj(t.instance["slots"])
	for _, key := range store.List(t.definition["slots"]) {
		id := store.Str(slots[store.Str(key)])
		if id != "" && t.stateAt().Elements[id] != nil && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (t *contextTarget) overrides(param O) []O {
	if t.instance == nil {
		return nil
	}
	var out []O
	slots := store.Obj(t.instance["slots"])
	for _, raw := range store.List(t.sourceScene()["overrides"]) {
		row := store.Obj(raw)
		if param == nil {
			for _, id := range slots {
				if row["targetId"] == id {
					out = append(out, row)
					break
				}
			}
		} else {
			for _, item := range store.List(param["bindings"]) {
				b := store.Obj(item)
				if row["targetId"] == slots[store.Str(b["slot"])] && row["property"] == b["property"] && (row["scope"] == "global" || store.Str(row["stepId"]) == "") {
					out = append(out, row)
					break
				}
			}
		}
	}
	return out
}

func (t *contextTarget) paramTitle(param O) string {
	local := "labelZh"
	if t.Language == "en" {
		local = "labelEn"
	}
	return cmp.Or(store.Str(param[local]), store.Str(param["label"]), recID(param))
}
func (t *contextTarget) instanceMenu(tool string) []desktop.Choice {
	if t.instance == nil {
		return nil
	}
	var choices []desktop.Choice
	add := func(id, name string, on bool) {
		choices = append(choices, desktop.Choice{ID: tool + "=" + id, Label: name, Selected: on})
	}
	switch tool {
	case "instanceItems":
		if ids := t.slotIDs(); len(ids) > 1 {
			add("", t.T("instanceSelect"), t.kind == "instance")
		}
		for _, id := range t.slotIDs() {
			add(id, t.objectName(id), len(t.ids) == 1 && id == t.id)
		}
	case "instanceParams":
		for _, raw := range store.List(t.definition["parameters"]) {
			param := store.Obj(raw)
			val, custom := store.Obj(t.instance["values"])[recID(param)]
			if !custom {
				val = param["default"]
			}
			value := []rune(strings.Join(strings.Fields(reviewValue(val)), " "))
			if len(value) > 24 {
				value = append(value[:24], '…')
			}
			add(recID(param), t.paramTitle(param)+" · "+string(value), custom)
		}
	case "instanceFields":
		for _, row := range t.overrides(nil) {
			name := t.objectName(store.Str(row["targetId"])) + " · " + store.Str(row["property"])
			if step := store.Str(row["stepId"]); step != "" {
				name += " · " + step
			}
			add(recID(row), name, false)
		}
	}
	return choices
}

func (t *contextTarget) parameterDialog(param O) {
	d := t.newDialog("instanceParams", 480)
	d.title = t.paramTitle(param)
	d.build = func() {
		d.hint(componentName(t.definition) + "  ·  " + recID(t.instance))
		d.hint(t.T("instanceDefaultValue") + "  ·  " + reviewValue(param["default"]))
		val, custom := store.Obj(t.instance["values"])[recID(param)]
		if !custom {
			val = param["default"]
		}
		field := d.typedValue(t.paramTitle(param), param, val)
		reset := ui.NewSignal(false)
		if custom {
			reset = d.flag("paramDefault", false)
		}
		records := t.overrides(param)
		drop := ui.NewSignal(false)
		if len(records) > 0 {
			d.hint(t.T("instanceBlocked"))
			for _, row := range records {
				d.hint(t.objectName(store.Str(row["targetId"])) + " · " + store.Str(row["property"]) + " = " + reviewValue(row["value"]))
			}
			drop = d.flag("instanceUseParam", false)
		}
		d.transaction(func() ([]any, O, error) {
			var cmds []any
			if drop.Peek() {
				for _, row := range records {
					cmds = append(cmds, removeRecord(d.scene, "overrides", recID(row)))
				}
			}
			cmd := O{"type": "set_parameter", "scene_id": d.scene, "instance_id": recID(t.instance), "parameter_id": recID(param)}
			if reset.Peek() {
				cmd["reset"] = true
			} else {
				next, err := field()
				if err != nil {
					return nil, nil, err
				}
				if store.Digest(next) == store.Digest(val) {
					return cmds, nil, nil
				}
				cmd["value"] = next
			}
			return append(cmds, cmd), nil, nil
		})
	}
	d.show()
}
func (t *contextTarget) instanceVersion() {
	d := t.newDialog("instanceRefs", 630)
	d.build = func() {
		d.header("componentRefsHeading")
		count := 0
		for _, raw := range store.List(d.deck()["scenes"]) {
			sc := store.Obj(raw)
			for _, v := range store.List(sc["instances"]) {
				if store.Obj(v)["componentId"] == recID(t.definition) {
					count++
				}
			}
		}
		d.hint(fmt.Sprintf(t.T("instanceScope"), count))
		d.transaction(d.manageComponent("paramVersion", t.instance, t.definition))
	}
	d.show()
}
func (t *contextTarget) orderControl(where string) {
	rows := slices.Clone(store.List(t.sourceScene()["controls"]))
	p := slices.IndexFunc(rows, func(v any) bool { return recID(store.Obj(v)) == recID(t.control) })
	if p < 0 {
		return
	}
	q := map[string]int{"first": 0, "earlier": max(0, p-1), "later": min(len(rows)-1, p+1), "last": len(rows) - 1}[where]
	if p == q {
		return
	}
	row := rows[p]
	rows = slices.Insert(slices.Delete(rows, p, p+1), q, row)
	d := t.newDialog("controlOrder", 0)
	t.fail(d.commit(d.setScene(O{"controls": rows})))
}
func (t *contextTarget) boundTool(k, v string) bool {
	switch k {
	case "labelType":
		t.editObject(t.id)
	case "labelLink":
		t.tool("editContent")
	case "labelAuto":
		label, err := t.h.doc.Read().Book.ReferenceLabel(t.cv.Navigator.Scene, t.id)
		if err != nil {
			t.fail(err)
			break
		}
		data := store.With(store.Obj(t.item["x-data"]), O{"displayLabel": nil})
		t.fail(t.patchAll(map[string]O{t.id: {"data": data, "content": label}}))
	case "instanceItems":
		if v != "" {
			t.choose([]string{v})
		} else {
			t.choose(t.slotIDs())
		}
		t.plane.Focus()
	case "instanceParams":
		if param := store.Find(t.definition, "parameters", v); param != nil {
			t.parameterDialog(param)
		}
	case "instanceFields":
		for _, row := range t.overrides(nil) {
			if recID(row) != v {
				continue
			}
			d := t.newDialog("instanceFields", 432)
			d.ok = d.T("instanceInherit")
			d.build = func() {
				d.hint(t.objectName(store.Str(row["targetId"])) + " · " + store.Str(row["property"]))
				d.hint(reviewValue(row["value"]))
				d.apply = func() error { return d.commit(removeRecord(d.scene, "overrides", v)) }
			}
			d.show()
			break
		}
	case "instanceRefs":
		t.instanceVersion()
	case "paramDetach":
		d := t.newDialog(k, 410)
		d.build = func() {
			d.hint(componentName(t.definition) + " · " + recID(t.instance))
			d.hint(t.T("instanceKeep"))
			d.apply = func() error {
				return d.commit(O{"type": "detach_instance", "scene_id": d.scene, "instance_id": recID(t.instance)})
			}
		}
		d.show()
	case "controlProps":
		t.tool("controlEditor")
	case "tryControl":
		t.tool("simulateEvents")
	case "controlOrder":
		t.orderControl(v)
	default:
		return false
	}
	return true
}
