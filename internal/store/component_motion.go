package store

import (
	"cmp"
	"slices"
)

// A normal object clipboard is a static snapshot. Only a complete component
// with parameters bound to effects needs those authored effects as well.
// Store each referenced action once even when it exposes several controls.
func copyComponentMotion(d, source, scene O, local *Plan) []any {
	needed := map[string]bool{}
	for _, v := range List(scene["instances"]) {
		ins := Obj(v)
		def := Find(d, "components", Str(ins["componentId"]))
		for _, it := range List(def["parameters"]) {
			for _, ref := range List(Obj(it)["bindings"]) {
				link := Obj(ref)
				if !motionBinding(link) {
					continue
				}
				target := Str(Obj(ins["slots"])[Str(link["slot"])])
				_, a, _, err := parameterAction(source, link, target)
				if err == nil {
					needed[Str(a["id"])] = true
				}
			}
		}
	}
	if len(needed) == 0 {
		return nil
	}
	starts := map[string]int{}
	for _, st := range local.Steps {
		for _, tr := range st.Motion {
			starts[Str(tr.Spec["id"])] = tr.Start
		}
	}
	var out []any
	for _, s := range List(source["steps"]) {
		step := Obj(s)
		for _, v := range List(step["motion"]) {
			a := Obj(v)
			if needed[Str(a["id"])] {
				out = append(out, O{"action": Copy(a), "step": step["id"], "start": starts[Str(a["id"])]})
			}
		}
	}
	return out
}

// Preserve a declaration's logical action key while assigning the clone its
// own physical ID. A relative external predecessor is frozen to the sampled
// start so inserting the copy cannot retime an unrelated animation.
func pasteComponentMotion(target, src O, names map[string]string, rows []any, index int, same bool) error {
	if len(rows) == 0 {
		return nil
	}
	if len(rows) > 10000 || len(List(src["instances"])) == 0 {
		return issue("INVALID_COMMAND", "/clipboard/componentMotion")
	}
	destinations := map[string]O{}
	for _, v := range rows {
		entry := Obj(v)
		a := Copy(Obj(entry["action"]))
		sid, aid := Str(entry["step"]), Str(a["id"])
		ids := List(a["targets"])
		if sid == "" || aid == "" || len(ids) == 0 {
			return issue("MOTION_TARGET", "/clipboard/componentMotion", aid)
		}
		var dx, dy float64
		for j, item := range ids {
			old := Str(item)
			id := names[old]
			if id == "" {
				return issue("INCOMPLETE_SELECTION", "/clipboard/componentMotion", old)
			}
			if j == 0 {
				from, to := Definition(src, old), Definition(target, id)
				dx = Num(to["x"], 0) - Num(from["x"], 0)
				dy = Num(to["y"], 0) - Num(from["y"], 0)
			}
			ids[j] = id
		}
		for j, val := range List(a["to"]) {
			id := names[Str(val)]
			if id == "" {
				return issue("INCOMPLETE_SELECTION", "/clipboard/componentMotion", Str(val))
			}
			List(a["to"])[j] = id
		}
		for _, field := range []string{"followId", "pathId", "targetId", "sourceId"} {
			if old := Str(a[field]); old != "" {
				if names[old] == "" {
					return issue("INCOMPLETE_SELECTION", "/clipboard/componentMotion", old)
				}
				a[field] = names[old]
			}
		}
		if a["relativePath"] != true {
			for _, point := range List(a["path"]) {
				pt := Obj(point)
				for _, key := range []string{"x", "inX", "outX"} {
					if Has(pt, key) {
						pt[key] = Num(pt[key], 0) + dx
					}
				}
				for _, key := range []string{"y", "inY", "outY"} {
					if Has(pt, key) {
						pt[key] = Num(pt[key], 0) + dy
					}
				}
			}
		}
		a["id"] = Unique("motion")
		a["x-componentAction"] = cmp.Or(Str(a["x-componentAction"]), aid)
		a["x-componentStep"] = cmp.Or(Str(a["x-componentStep"]), sid)
		a["at"] = entry["start"]
		delete(a, "delayMs")
		delete(a, "trigger")
		dest := destinations[sid]
		if dest == nil {
			steps := List(target["steps"])
			if same {
				dest = Find(target, "steps", sid)
			}
			if dest == nil {
				dest = O{"id": Unique("componentStep"), "ops": []any{}}
				target["steps"] = append(slices.Clip(steps), dest)
			} else if index > 0 && index <= len(steps) && indexOf(steps, "id", sid) < index-1 {
				dest = Obj(steps[index-1])
				if ref := Str(Obj(dest["stopBefore"])["stepId"]); ref != "" {
					dest = Find(target, "steps", ref)
				}
			}
			destinations[sid] = dest
		}
		if dest == nil {
			return issue("NOT_FOUND", "/clipboard/componentMotion", sid)
		}
		dest["motion"] = append(slices.Clip(List(dest["motion"])), a)
	}
	return nil
}
