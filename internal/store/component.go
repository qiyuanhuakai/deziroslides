package store

import (
	"math"
	"slices"
)

// A component is collected from the definitions, never from the flattened
// renderer. The evaluated frame is used to measure it and to resolve timing
// and layout only. All edits happen on a detached copy.
func component(p *Plan, sid string, local *Plan, opt Selection) (O, O, []Problem, error) {
	if opt.Step < 0 || opt.Step > len(local.Steps) {
		return nil, nil, nil, issue("NOT_FOUND", "/step_index")
	}
	scene := Copy(p.Book.Get("scenes", sid))
	base := Obj(scene["base"])
	defs := map[string]O{}
	children := map[string][]string{}
	objects := allObjects(scene)
	for _, el := range objects {
		id := Str(el["id"])
		defs[id] = el
		if parent := Str(el["parentId"]); parent != "" {
			children[parent] = append(children[parent], id)
		}
	}
	containers := map[string]O{}
	owner := map[string]string{}
	for _, raw := range List(scene["containers"]) {
		c := Obj(raw)
		id := Str(c["id"])
		containers[id] = c
		for _, v := range List(c["children"]) {
			owner[Str(v)] = id
		}
	}
	frame := local.At(opt.Step).S
	var problems []Problem
	selected := map[string]bool{}
	inside := map[string]bool{}
	var include func(string, bool)
	include = func(id string, descend bool) {
		if id == "" || inside[id] || selected[id] && !descend {
			return
		}
		if defs[id] == nil && containers[id] == nil {
			return
		}
		selected[id] = true
		if descend {
			inside[id] = true
			for _, kid := range children[id] {
				include(kid, true)
			}
			for _, kid := range List(containers[id]["children"]) {
				include(Str(kid), true)
			}
		}
		include(Str(defs[id]["parentId"]), false)
		include(owner[id], false)
	}
	for _, id := range opt.IDs {
		if defs[id] == nil {
			return nil, nil, nil, issue("NOT_FOUND", "/elements", sid, id)
		}
		include(id, true)
	}
	dep := func(o O, key string) string {
		id := Str(o[key])
		if to := opt.Rebind[id]; id != "" && !selected[id] && to != "" && selected[to] {
			o[key] = to
			return to
		}
		return id
	}
	// Iterate to a fixed point. Adding a connector endpoint may itself require
	// a transformed parent, a previously unselected container or another anchor.
	for {
		n := len(selected)
		for _, el := range objects {
			id := Str(el["id"])
			if el["type"] == "edge" && selected[Str(el["from"])] && selected[Str(el["to"])] {
				include(id, true)
			}
			if !selected[id] {
				continue
			}
			if opt.Resolve == "expand" {
				for _, k := range []string{"from", "to"} {
					include(dep(el, k), true)
				}
				include(dep(Obj(el["anchor"]), "targetId"), true)
				if ref := Obj(el["referenceKey"]); ref["sceneId"] == sid {
					include(dep(ref, "elementId"), true)
				}
			}
		}
		for _, it := range List(scene["steps"]) {
			for _, x := range List(Obj(it)["ops"]) {
				op := Obj(x)
				if selected[Str(op["targetId"])] && op["action"] == "reparent" {
					include(Str(op["parentId"]), false)
				}
			}
		}
		if opt.Resolve == "expand" {
			for _, it := range List(scene["bindings"]) {
				b := Obj(it)
				if b["targetId"] == "camera" && b["property"] == "target" {
					include(dep(b, "expr"), true)
				}
			}
			for _, item := range List(scene["relations"]) {
				rel := Obj(item)
				if selected[Str(rel["targetId"])] {
					for _, src := range relationSources(rel) {
						include(src, true)
					}
				}
			}
			for _, item := range List(scene["instances"]) {
				slots := Obj(Obj(item)["slots"])
				for _, val := range slots {
					if selected[Str(val)] {
						for _, src := range slots {
							include(Str(src), true)
						}
						break
					}
				}
			}
			for id := range containers {
				if selected[id] {
					include(id, true)
				}
			}
			for _, raw := range List(scene["events"]) {
				ev := Obj(raw)
				eid := Str(Obj(ev["on"])["elementId"])
				if eid != "" && !selected[eid] {
					continue
				}
				for _, v := range List(ev["actions"]) {
					a := Obj(v)
					include(dep(a, "elementId"), true)
					for _, x := range List(a["ids"]) {
						include(Str(x), true)
					}
				}
			}
		}
		if len(selected) == n {
			break
		}
	}
	detach := opt.Resolve == "detach"
	missing := func(id, key, target string) bool {
		if target == "" || selected[target] {
			return false
		}
		if !detach {
			problems = append(problems, dependencyIssue("/"+key, sid, id, target))
		}
		return true
	}
	planes, layers := map[string]bool{}, map[string]bool{}
	for _, el := range objects {
		id := Str(el["id"])
		if !selected[id] {
			continue
		}
		planes[Str(el["planeId"])] = true
		layers[Str(el["layerId"])] = true
		if el["type"] == "edge" {
			for _, key := range []string{"from", "to"} {
				if missing(id, key, dep(el, key)) && detach {
					delete(selected, id)
				}
			}
		}
		if a := Obj(el["anchor"]); a != nil && missing(id, "anchor", dep(a, "targetId")) && detach {
			delete(el, "anchor")
			if actual := frame.Elements[id]; actual != nil {
				el["x"] = actual["x"]
				el["y"] = actual["y"]
			}
		}
		if key := Obj(el["referenceKey"]); key["sceneId"] == sid && missing(id, "referenceKey", dep(key, "elementId")) && detach {
			el["type"] = "text"
			el["content"] = Str(Definition(local.Doc, id)["content"])
			delete(el, "referenceKey")
		}
	}
	filter := func(o O, k string, keep func(O) bool) {
		if Has(o, k) {
			o[k] = slices.DeleteFunc(List(o[k]), func(v any) bool { return !keep(Obj(v)) })
		}
	}
	filter(base, "elements", func(el O) bool { return selected[Str(el["id"])] })
	filter(scene, "bindings", func(a O) bool {
		if a["targetId"] == "camera" {
			if a["property"] == "target" && missing("camera", "bindings", dep(a, "expr")) && detach {
				return false
			}
			return true
		}
		return selected[Str(a["targetId"])]
	})
	filter(scene, "containers", func(c O) bool {
		id := Str(c["id"])
		if !selected[id] {
			return false
		}
		c["children"] = slices.DeleteFunc(List(c["children"]), func(k any) bool { return missing(id, "containers", Str(k)) })
		if detach && len(List(c["children"])) != len(List(Find(p.Book.Get("scenes", sid), "containers", id)["children"])) {
			// Resolve managed coordinates before explicitly detaching a flow.
			for _, v := range List(c["children"]) {
				child := Str(v)
				if el, actual := defs[child], frame.Elements[child]; el != nil && actual != nil {
					for _, k := range []string{"x", "y", "w", "h"} {
						if Has(actual, k) {
							el[k] = actual[k]
						}
					}
				}
			}
			return false
		}
		return true
	})
	filter(scene, "events", func(ev O) bool {
		id := Str(Obj(ev["on"])["elementId"])
		if id != "" && !selected[id] {
			return false
		}
		filter(ev, "actions", func(a O) bool {
			layers[Str(a["layerId"])] = true
			if missing(Str(ev["id"]), "events", dep(a, "elementId")) {
				return !detach
			}
			ids := List(a["ids"])
			for i, v := range ids {
				if t := opt.Rebind[Str(v)]; selected[t] {
					ids[i] = t
				}
			}
			if len(ids) > 0 {
				a["ids"] = slices.DeleteFunc(ids, func(v any) bool { return missing(Str(ev["id"]), "events", Str(v)) })
				if len(List(a["ids"])) == 0 {
					return false
				}
			}
			return true
		})
		return len(List(ev["actions"])) > 0
	})
	subsetSemantics(scene, scene, selected, false)
	delete(scene, "beats")
	filter(scene, "controls", func(v O) bool {
		return selected[Str(v["elementId"])] && (!Has(v, "eventId") || Find(scene, "events", Str(v["eventId"])) != nil)
	})
	filter(scene, "planes", func(o O) bool { return planes[Str(o["id"])] })
	filter(scene, "layers", func(o O) bool { return layers[Str(o["id"])] })
	hasCamera := len(Obj(base["camera"])) > 0
	for _, binding := range List(scene["bindings"]) {
		hasCamera = hasCamera || Obj(binding)["targetId"] == "camera"
	}
	active := len(List(scene["events"])) > 0 || len(List(scene["views"])) > 0 || len(List(scene["stages"])) > 0
	for i, raw := range List(scene["steps"]) {
		step := Obj(raw)
		start := map[string]int{}
		if i < len(local.Steps) {
			for _, track := range local.Steps[i].Tracks {
				start[track.OpID] = track.Start
			}
		}
		filter(step, "ops", func(op O) bool {
			if op["action"] == "camera" {
				hasCamera = true
			} else if !selected[Str(op["targetId"])] && !selected[Str(Obj(op["element"])["id"])] {
				return false
			}
			// Relative timing may refer to a removed operation.
			if v, ok := start[Str(op["op_id"])]; ok {
				op["at"] = v
			}
			active = true
			return true
		})
		delete(step, "note")
	}
	if !active {
		scene["steps"] = []any{}
	}
	variable := map[string]bool{}
	walkFields(scene, func(o O, key, kind string) {
		if kind == "variables" {
			variable[Str(o[key])] = true
		}
	})
	filter(scene, "variables", func(v O) bool { return variable[Str(v["id"])] })
	w, h := Viewport(p.Doc)
	left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for id := range inside {
		if !selected[id] || frame.Elements[id] == nil {
			continue
		}
		b := frame.Bounds(id, w, h)
		left, top = min(left, b[0]), min(top, b[1])
		right, bottom = max(right, b[0]+b[2]), max(bottom, b[1]+b[3])
	}
	if math.IsInf(left, 0) || math.IsNaN(left) {
		return nil, nil, nil, issue("NO_VISIBLE_SELECTION", "/element_ids")
	}
	ax, ay := (right+left)/2, (bottom+top)/2
	if !hasCamera && len(List(scene["views"])) == 0 && len(List(scene["stages"])) == 0 {
		// Projected bounds include parent transforms. Translate only the roots
		// and absolute keyframes. Local child and edge coordinates stay intact.
		translate := func(o O, defaults bool) {
			if o == nil {
				return
			}
			if defaults || Has(o, "x") {
				o["x"] = Num(o["x"], 0) - left
			}
			if defaults || Has(o, "y") {
				o["y"] = Num(o["y"], 0) - top
			}
		}
		managed := map[string]bool{}
		for _, v := range List(scene["containers"]) {
			for _, child := range List(Obj(v)["children"]) {
				managed[Str(child)] = true
			}
		}
		for _, v := range List(scene["containers"]) {
			if !managed[Str(Obj(v)["id"])] {
				translate(Obj(v), true)
			}
		}
		for _, v := range List(scene["planes"]) {
			translate(Obj(v), true)
		}
		root := map[string]bool{}
		for _, o := range allObjects(scene) {
			id := Str(o["id"])
			if !managed[id] && o["type"] != "edge" && Str(o["planeId"]) == "" && Str(o["parentId"]) == "" {
				translate(o, true)
				root[id] = true
			}
		}
		for _, v := range List(scene["steps"]) {
			for _, raw := range List(Obj(v)["ops"]) {
				op := Obj(raw)
				target := Str(op["targetId"])
				if op["action"] == "reparent" {
					root[target] = Str(op["parentId"]) == ""
				}
				if root[target] {
					translate(Obj(op["set"]), false)
				}
			}
		}
		scene["x-componentSize"] = O{"width": max(1, right-left), "height": max(1, bottom-top)}
		ax -= left
		ay -= top
	}
	return scene, O{"x": ax, "y": ay}, problems, nil
}
