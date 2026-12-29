package store

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// The operation dispatcher is also used for dry runs. Definitions use
// immutable version keys; migrating a selection never rewrites old instances.
func authorCommand(d O, sid string, c O) error {
	sc := Find(d, "scenes", sid)
	kind := Str(c["type"])
	switch kind {
	case "set_brief":
		if Obj(c["brief"]) == nil {
			return issue("INVALID_COMMAND", "/brief")
		}
		d["brief"] = Copy(Obj(c["brief"]))
		return nil
	case "set_outline":
		if List(c["outline"]) == nil {
			return issue("INVALID_COMMAND", "/outline")
		}
		if _, e := indexCollection(List(c["outline"]), "/outline"); e != nil {
			return e
		}
		d["outline"] = clone(c["outline"])
		return nil
	}
	if sc == nil {
		return issue("NOT_FOUND", "/scene_id", sid)
	}
	switch kind {
	case "sync_members":
		return syncMembers(sc, c)
	case "replace_object":
		id := Str(c["element_id"])
		el := Definition(sc, id)
		replacement := Obj(c["element"])
		if el == nil || replacement == nil || Str(replacement["type"]) == "" {
			return issue("INVALID_COMMAND", "/element", id)
		}
		if el["type"] != replacement["type"] && (el["type"] == "group" || el["type"] == "edge" || replacement["type"] == "group" || replacement["type"] == "edge") {
			return issue("PORT_MAPPING_REQUIRED", "/element", id)
		}
		for _, k := range []string{"assetId", "datasetId", "source", "shape", "content", "text", "data", "crop", "fit", "mask", "caption", "referenceKey", "citationIds", "codeLines", "language", "alt"} {
			delete(el, k)
		}
		maps.Copy(el, Copy(replacement))
		el["id"] = id
		for _, v := range List(sc["steps"]) {
			for _, raw := range List(Obj(v)["ops"]) {
				op := Obj(raw)
				if op["targetId"] == id {
					for k := range Obj(op["set"]) {
						if !Editable(Str(el["type"]), k) && !slices.Contains(extendedFields, k) {
							return issue("ACTION_REMAP_REQUIRED", "/steps", id, Str(op["op_id"]), k)
						}
					}
				}
			}
		}
	case "split_entity":
		o := Find(sc, "occurrences", Str(c["occurrence_id"]))
		id := Str(c["new_entity_id"])
		ent := Find(d, "entities", Str(o["entityId"]))
		if ent == nil || id == "" || Find(d, "entities", id) != nil {
			return issue("INVALID_ID", "/new_entity_id", id)
		}
		next := Copy(ent)
		next["id"] = id
		next["name"] = cmp.Or(Str(c["name"]), Str(ent["name"]))
		o["entityId"] = id
		return putRecord(d, "entities", next)
	case "duplicate_instance":
		ins := Find(sc, "instances", Str(c["instance_id"]))
		if ins == nil {
			return issue("NOT_FOUND", "/instance_id", sid)
		}
		p, e := Compile(d)
		if e != nil {
			return e
		}
		local := p.Book.Scenes[sid]
		index := local.Index(Str(c["step_id"]))
		if index < 0 {
			return issue("NOT_FOUND", "/step_id")
		}
		ids := []string{}
		for _, key := range slices.Sorted(maps.Keys(Obj(ins["slots"]))) {
			id := Str(Obj(ins["slots"])[key])
			if local.At(index).S.Elements[id] == nil {
				return issue("INCOMPLETE_SELECTION", "/slots", id)
			}
			ids = append(ids, id)
		}
		clip, e := CopyObjects(p, sid, index, ids)
		if e != nil {
			return e
		}
		if c["copy_data"] == true {
			m := map[string]string{}
			for _, x := range List(clip["datasets"]) {
				o := Obj(x)
				id := Str(o["id"])
				m[id] = Unique("data")
				o["id"] = m[id]
				delete(o, "origins")
			}
			walkFields(clip, func(o O, key, kind string) {
				if kind == "datasets" && m[Str(o[key])] != "" {
					o[key] = m[Str(o[key])]
				}
			})
			for _, x := range List(clip["scenes"]) {
				for _, a := range List(Obj(x)["instances"]) {
					i := Obj(a)
					def := Find(d, "components", Str(i["componentId"]))
					for _, b := range List(def["parameters"]) {
						param := Obj(b)
						k := Str(param["id"])
						if param["type"] == "table" {
							if id := m[cmp.Or(Str(Obj(i["values"])[k]), Str(param["default"]))]; id != "" {
								Ensure(i, "values")[k] = id
							}
						}
					}
				}
			}
		}
		_, e = PasteObjects(d, p, sid, index, "global", clip, true)
		return e
	case "set_parameter", "detach_instance":
		key := Str(c["instance_id"])
		ins := Find(sc, "instances", key)
		if ins == nil {
			return issue("NOT_FOUND", "/instance_id", sid, key)
		}
		def := Find(d, "components", Str(ins["componentId"]))
		if kind == "set_parameter" {
			if pinned, ok := c["pinned"].(bool); ok {
				ins["pinned"] = pinned
				if !Has(c, "parameter_id") {
					return nil
				}
			}
			name := Str(c["parameter_id"])
			param := Find(def, "parameters", name)
			if param == nil {
				return issue("NOT_FOUND", "/parameter_id", key, name)
			}
			if c["reset"] == true {
				delete(Obj(ins["values"]), name)
				return nil
			}
			if !parameterValue(param, c["value"]) {
				return issue("PARAMETER_TYPE", "/value", key, name)
			}
			Ensure(ins, "values")[name] = clone(c["value"])
			return nil
		}
		plan, err := Compile(d)
		if err != nil {
			return err
		}
		for _, v := range List(def["parameters"]) {
			param := Obj(v)
			current, ok := Obj(ins["values"])[Str(param["id"])]
			if !ok {
				current = param["default"]
			}
			if name := Str(param["variableId"]); name != "" {
				if variable := Find(sc, "variables", name); variable != nil {
					variable["initial"] = current
				}
			}
			for _, a := range List(param["bindings"]) {
				field := Str(Obj(a)["property"])
				id := Str(Obj(ins["slots"])[Str(Obj(a)["slot"])])
				if motionBinding(Obj(a)) {
					if err := applyMotionParameter(sc, Obj(a), id, mapParameter(current, Obj(a))); err != nil {
						return err
					}
					continue
				}
				display := Definition(plan.Book.Scenes[sid].Doc, id)
				value := fieldValue(display, field)
				if value == nil {
					value = fieldValue(display, "x-"+field)
				}
				if err := setField(Definition(sc, id), field, value); err != nil {
					return err
				}
			}
		}
		return removeRecord(sc, "instances", key)
	case "upgrade_instances":
		id := Str(c["component_id"])
		next := Find(d, "components", id)
		if next == nil || len(List(c["instance_ids"])) == 0 {
			return issue("NOT_FOUND", "/component_id", id)
		}
		for _, raw := range List(c["instance_ids"]) {
			key := Str(raw)
			ins := Find(sc, "instances", key)
			if ins == nil {
				return issue("NOT_FOUND", "/instance_ids", key)
			}
			if ins["pinned"] == true {
				return issue("PINNED_INSTANCE", "/instances", sid, key)
			}
			prev := Find(d, "components", Str(ins["componentId"]))
			if cmp.Or(Str(prev["family"]), Str(prev["name"])) != cmp.Or(Str(next["family"]), Str(next["name"])) {
				return issue("PARAMETER_MIGRATION_REQUIRED", "/family", key)
			}
			overrides := O{}
			for _, v := range List(prev["parameters"]) {
				p := Obj(v)
				k := Str(p["id"])
				to := cmp.Or(Str(Obj(c["mapping"])[k]), k)
				param := Find(next, "parameters", to)
				if param == nil || param["type"] != p["type"] && !Has(Obj(c["mapping"]), k) {
					return issue("PARAMETER_MIGRATION_REQUIRED", "/mapping", key, k)
				}
				if value, ok := Obj(ins["values"])[k]; ok {
					if Has(overrides, to) || !parameterValue(param, value) {
						return issue("PARAMETER_MIGRATION_REQUIRED", "/mapping", key, k)
					}
					overrides[to] = value
				}
			}
			ins["componentId"], ins["values"] = id, overrides
		}
	default:
		return issue("INVALID_COMMAND", "/type", kind)
	}
	return nil
}
func fieldValue(o O, key string) any {
	if a, b, ok := strings.Cut(key, "."); ok {
		return Obj(o[a])[b]
	}
	return o[key]
}

// A local edit of inherited content should be immediately visible and
// independently resettable. Keep the authored fallback and its identity.
// LocalOverrideID shares an address between inline edits and the
// instance-field dialog, including the first write to an inherited field.
func LocalOverrideID(doc O, id, property string) string {
	key := "ov_" + Digest([]string{id, "global", property})[:20]
	if Find(doc, "overrides", key) != nil {
		return Unique("ov")
	}
	return key
}

func localOverride(doc O, id string, patch O) O {
	if len(List(doc["occurrences"]))+len(List(doc["instances"]))+len(List(doc["overrides"])) == 0 {
		return patch
	}
	patch = Copy(patch)
	var ref, defaults O
	for _, v := range List(doc["occurrences"]) {
		if Obj(v)["elementId"] == id {
			ref = Obj(v)
			defaults = Obj(Find(doc, "entities", Str(ref["entityId"]))["defaults"])
			break
		}
	}
	bound := map[string]bool{}
	for _, v := range List(doc["instances"]) {
		ins := Obj(v)
		for _, param := range List(Find(doc, "components", Str(ins["componentId"]))["parameters"]) {
			for _, binding := range List(Obj(param)["bindings"]) {
				b := Obj(binding)
				if Obj(ins["slots"])[Str(b["slot"])] == id {
					bound[Str(b["property"])] = true
				}
			}
		}
	}
	update := func(k string, v any) bool {
		for _, x := range List(doc["overrides"]) {
			r := Obj(x)
			if r["targetId"] == id && r["property"] == k && (r["scope"] == "global" || Str(r["stepId"]) == "") {
				r["value"] = v
				return true
			}
		}
		if bound[k] {
			// Concurrent first edits to an inherited field must meet at
			// the same override, even before either edit has been saved.
			key := LocalOverrideID(doc, id, k)
			doc["overrides"] = append(List(doc["overrides"]), O{"id": key, "scope": "global", "targetId": id, "property": k, "value": v})
			return true
		}
		if ref != nil && (fieldValue(defaults, k) != nil || fieldValue(Obj(ref["overrides"]), k) != nil) {
			return setField(Ensure(ref, "overrides"), k, v) == nil
		}
		return false
	}
	for k, v := range patch {
		if k == "style" || k == "data" {
			for sub, value := range Obj(v) {
				if update(k+"."+sub, value) {
					delete(Obj(v), sub)
				}
			}
			if Obj(v) != nil && len(Obj(v)) == 0 {
				delete(patch, k)
			}
		} else if update(k, v) {
			delete(patch, k)
		}
	}
	return patch
}
