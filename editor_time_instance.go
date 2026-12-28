package main

import (
	"cmp"
	"fmt"
	"reflect"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type instanceSource struct {
	owner, def, param, ref, entity, row O
	object, field                       string
}
type instanceSources struct {
	scene  O
	fields map[string]instanceSource
}

// Index only the selected element. Resolution follows the same order as
// Book.resolveSemantics (occurrence, instance parameter, override). Never
// keep references into a previous revision's records.
func (e *nativeEditor) instanceSources(id string) *instanceSources {
	c := &e.clock
	if c.inherited == nil {
		c.inherited = map[string]*instanceSources{}
	}
	if s := c.inherited[id]; s != nil {
		return s
	}
	root := e.h.doc.Read().Doc
	sc := store.Find(root, "scenes", e.cv.Navigator.Scene)
	fields := map[string]instanceSource{}
	result := &instanceSources{scene: sc, fields: fields}
	c.inherited[id] = result
	for _, v := range store.List(sc["occurrences"]) {
		ref := store.Obj(v)
		if ref["elementId"] != id {
			continue
		}
		ent := store.Find(root, "entities", store.Str(ref["entityId"]))
		for _, o := range []O{store.Obj(ent["defaults"]), store.Obj(ref["overrides"])} {
			for k, v := range o {
				item := instanceSource{ref: ref, entity: ent}
				if k == "style" || k == "data" {
					for sub := range store.Obj(v) {
						fields[k+"."+sub] = item
					}
				} else {
					fields[k] = item
				}
			}
		}
	}
	for _, v := range store.List(sc["instances"]) {
		inst := store.Obj(v)
		def := store.Find(root, "components", store.Str(inst["componentId"]))
		for _, w := range store.List(def["parameters"]) {
			param := store.Obj(w)
			for _, p := range store.List(param["bindings"]) {
				b := store.Obj(p)
				if store.Obj(inst["slots"])[store.Str(b["slot"])] == id {
					fields[store.Str(b["property"])] = instanceSource{owner: inst, def: def, param: param}
				}
			}
		}
	}
	for _, v := range store.List(sc["overrides"]) {
		r := store.Obj(v)
		if r["targetId"] != id || r["scope"] != "global" && store.Str(r["stepId"]) != "" {
			continue
		}
		key := store.Str(r["property"])
		src := fields[key]
		src.row = r
		fields[key] = src
	}
	return result
}
func (e *nativeEditor) instanceField(id, key string, f store.TimedField) (instanceSource, bool) {
	if !e.inTime() || id == "" || f.Interpolating || e.h.doc == nil {
		return instanceSource{}, false
	}
	idx := e.instanceSources(id)
	link, ok := idx.fields[key]
	if row := store.TimedOverride(idx.scene, f, id, key); row != nil {
		link.row = row
		ok = true
	} else if f.Kind != "base" && f.Kind != "create" {
		return instanceSource{}, false
	}
	link.object = id
	link.field = key
	return link, ok
}
func (s instanceSource) scoped() bool {
	return s.row != nil && s.row["scope"] != "global" && store.Str(s.row["stepId"]) != ""
}
func (s instanceSource) title(t func(string) string) string {
	if s.scoped() {
		return t("timeInstanceOverride") + " · " + t(cmp.Or(store.Str(s.row["scope"]), "step-only"))
	}
	if s.row != nil {
		return t("timeInstanceOverride") + " · " + recID(s.row)
	}
	if s.owner != nil {
		return t("instanceParams") + " · " + recID(s.owner) + " · " + recID(s.param)
	}
	return t("timeOccurrence") + " · " + componentName(s.entity)
}
func (s instanceSource) paramValue() any {
	v, ok := store.Obj(s.owner["values"])[recID(s.param)]
	if !ok {
		return s.param["default"]
	}
	return v
}
func (s instanceSource) localRef() (O, string) {
	fields := store.Obj(s.ref["overrides"])
	if first, key, sub := strings.Cut(s.field, "."); sub {
		return store.Obj(fields[first]), key
	}
	return fields, s.field
}
func (s instanceSource) commands(scene, mode string, sc O, v any) []any {
	inherit := mode == "semInherited"
	if mode == "timeChangeParam" || mode == "timeChangeParamDrop" {
		cmds := []any{}
		if s.row != nil && mode == "timeChangeParamDrop" {
			cmds = append(cmds, removeRecord(scene, "overrides", recID(s.row)))
		}
		if !reflect.DeepEqual(v, s.paramValue()) {
			cmds = append(cmds, O{"type": "set_parameter", "scene_id": scene, "instance_id": recID(s.owner), "parameter_id": recID(s.param), "value": v})
		}
		return cmds
	}
	if s.row != nil {
		if inherit {
			return []any{removeRecord(scene, "overrides", recID(s.row))}
		}
		if reflect.DeepEqual(s.row["value"], v) {
			return nil
		}
		return []any{sceneRecord(scene, "overrides", store.With(s.row, O{"value": v}))}
	}
	if s.ref != nil {
		ref := store.Copy(s.ref)
		o := store.Ensure(ref, "overrides")
		parent := o
		first, key, sub := strings.Cut(s.field, ".")
		if sub {
			o = store.Ensure(o, first)
		} else {
			key = s.field
		}
		if inherit {
			delete(o, key)
			if sub && len(o) == 0 {
				delete(parent, first)
			}
			if len(parent) == 0 {
				delete(ref, "overrides")
			}
		} else {
			o[key] = v
		}
		return []any{sceneRecord(scene, "occurrences", ref)}
	}
	return []any{sceneRecord(scene, "overrides", O{"id": store.LocalOverrideID(sc, s.object, s.field), "scope": "global", "targetId": s.object, "property": s.field, "value": v})}
}

func (e *nativeEditor) showInstanceField(src instanceSource) {
	d := e.newDialog("timeInstanceField", 525)
	head := e.clock.ms
	d.previewMS = &head
	field := src.field
	now := e.stateAt().Elements[src.object]
	val := now[field]
	if top, k, sub := strings.Cut(field, "."); sub {
		val = store.Obj(now[top])[k]
	}
	if src.row != nil {
		val = src.row["value"]
	}
	d.build = func() {
		d.header(timeFieldName(field))
		d.hint(fmt.Sprintf("%s · %s · %s s", src.object, src.title(d.T), clockText(head)))
		if src.owner != nil {
			d.hint(fmt.Sprintf("%s · %s", componentName(src.def), (&contextTarget{Prefs: d.Prefs}).paramTitle(src.param)))
			d.hint(fmt.Sprintf(d.T("timeParamCount"), len(store.List(src.param["bindings"]))))
		}
		if src.row != nil {
			d.hint(d.T("timeInstanceOverride") + " · " + recID(src.row))
			if src.scoped() {
				d.hint(d.T("step") + " · " + store.Str(src.row["stepId"]) + " · " + d.T(cmp.Or(store.Str(src.row["scope"]), "step-only")))
			}
		}
		if d.cv.ReadOnly || now["x-locked"] == true || src.row["locked"] == true {
			d.hint(d.T("readonly"))
			return
		}
		options := []string{"timeLocalField"}
		if src.param != nil && !src.scoped() {
			if src.row == nil {
				options = append(options, "timeChangeParam")
			} else {
				options = append(options, "timeChangeParamDrop")
			}
		}
		group, name := src.localRef()
		if src.row != nil || store.Has(group, name) {
			options = append(options, "semInherited")
		}
		mode := ui.NewSignal(options[0])
		if len(options) > 1 {
			mode = d.pick("timeInstanceTarget", options[0], d.choices(options...))
		}
		paramMode := func() bool { return mode.Get() == "timeChangeParam" || mode.Get() == "timeChangeParamDrop" }
		var read, readParam readField
		showWhen(func() bool { return mode.Get() == "timeLocalField" }, func() {
			if !src.scoped() {
				d.hint(d.T("timeLocalFieldHelp"))
			}
			spec := O{}
			switch val.(type) {
			case float64, int:
				spec["type"] = "number"
			case bool:
				spec["type"] = "boolean"
			case string:
				if field == "content" {
					spec["type"] = "richText"
					d.hint(d.T("seqValueMarkup"))
				}
			default:
				d.hint(d.T("TIME_DERIVED"))
				return
			}
			read = d.typedValue("timeSourceValue", spec, val)
		})
		if src.param != nil && !src.scoped() {
			showWhen(paramMode, func() {
				d.hint(d.T("timeChangeParamHelp"))
				readParam = d.typedValue("timeInstanceParam", src.param, src.paramValue())
			})
		}
		showWhen(func() bool { return mode.Get() == "semInherited" }, func() { d.hint(d.T("timeInheritanceHelp")) })
		d.transaction(func() ([]any, O, error) {
			selected := mode.Peek()
			var value any
			if selected != "semInherited" {
				use := read
				if selected != "timeLocalField" {
					use = readParam
				}
				if use == nil {
					return nil, nil, outputProblem("TIME_DERIVED")
				}
				var err error
				value, err = use()
				if err != nil {
					return nil, nil, err
				}
				if selected == "timeLocalField" && reflect.DeepEqual(val, value) {
					return nil, nil, nil
				}
			}
			return src.commands(d.scene, selected, d.local(), value), nil, nil
		})
	}
	d.show()
}
