package store

import "slices"

var semanticLists = []string{"occurrences", "relations", "instances", "overrides"}

// Clip only complete bindings. An incomplete instance can be expanded in
// Extract, or copied as its already-evaluated, still editable elements.
func subsetSemantics(source, target O, selected map[string]bool, static bool) {
	for _, kind := range semanticLists {
		var rows []any
		for _, v := range List(source[kind]) {
			r := Obj(v)
			include := true
			for _, key := range []string{"elementId", "targetId", "sourceId"} {
				if id := Str(r[key]); id != "" && !selected[id] {
					include = false
				}
			}
			for _, id := range List(r["sourceIds"]) {
				if !selected[Str(id)] {
					include = false
				}
			}
			for _, id := range Obj(r["slots"]) {
				if !selected[Str(id)] {
					include = false
				}
			}
			if static && (Has(r, "stepId") || Has(r, "fromStep") || Has(r, "toStep")) {
				include = false
			}
			if include {
				rows = append(rows, Copy(r))
			}
		}
		if len(rows) > 0 {
			target[kind] = rows
		} else {
			delete(target, kind)
		}
	}
}
func remapSemantics(sc O, names map[string]string) {
	for _, v := range List(sc["instances"]) {
		slots := Obj(Obj(v)["slots"])
		for key, raw := range slots {
			if k := names[Str(raw)]; k != "" {
				slots[key] = k
			}
		}
	}
	for _, v := range List(sc["relations"]) {
		a := List(Obj(v)["sourceIds"])
		for i, x := range a {
			if k := names[Str(x)]; k != "" {
				a[i] = k
			}
		}
	}
}
func pasteSemantics(d, clip, target, src O, names map[string]string) {
	if target == nil {
		return
	}
	batch := O{}
	for _, kind := range semanticLists {
		for _, v := range List(src[kind]) {
			r := Copy(Obj(v))
			r["id"] = Unique(kind)
			for _, key := range []string{"elementId", "targetId", "sourceId"} {
				if k := names[Str(r[key])]; k != "" {
					r[key] = k
				}
			}
			batch[kind] = append(List(batch[kind]), r)
			target[kind] = append(List(target[kind]), r)
		}
	}
	remapSemantics(batch, names)
	for _, v := range List(batch["instances"]) {
		ins := Obj(v)
		def := Find(d, "components", Str(ins["componentId"]))
		for _, x := range List(def["parameters"]) {
			param := Obj(x)
			if param["type"] != "reference" {
				continue
			}
			key := Str(param["id"])
			value := Str(Obj(ins["values"])[key])
			if value == "" {
				value = Str(param["default"])
			}
			if id := names[value]; id != "" {
				Ensure(ins, "values")[key] = id
			}
		}
	}
	for _, item := range List(clip["protections"]) {
		r := Copy(Obj(item))
		if id := names[Str(r["elementId"])]; id != "" {
			r["id"], r["sceneId"], r["elementId"] = Unique("guard"), target["id"], id
			delete(r, "slideId")
			delete(r, "stepId")
			d["protections"] = append(List(d["protections"]), r)
		}
	}
}
func copyRules(d, clip O) {
	for _, v := range List(d["protections"]) {
		r := Obj(v)
		sid, slide := Str(r["sceneId"]), Str(r["slideId"])
		if sid == "" {
			sid = SlideScene(d, slide)
		}
		sc := Find(clip, "scenes", sid)
		if sc == nil || slide != "" && Find(clip, "slides", slide) == nil && Str(r["elementId"]) == "" {
			continue
		}
		if id := Str(r["elementId"]); id != "" && Definition(sc, id) == nil {
			continue
		}
		if id := Str(r["stepId"]); id != "" && Find(sc, "steps", id) == nil {
			continue
		}
		clip["protections"] = append(List(clip["protections"]), Copy(r))
	}
}

func discardClipRoutes(clip O) {
	for _, v := range List(clip["scenes"]) {
		sc := Obj(v)
		for _, a := range List(sc["beats"]) {
			delete(Obj(a), "routeId")
		}
	}
}
func copyParameters(p *Plan, clip O) {
	for _, raw := range List(clip["scenes"]) {
		sc := Obj(raw)
		for _, v := range List(sc["instances"]) {
			ins := Obj(v)
			def := p.Book.Get("components", Str(ins["componentId"]))
			for _, q := range List(def["parameters"]) {
				param := Obj(q)
				k := ""
				switch param["type"] {
				case "image":
					k = "assets"
				case "table":
					k = "datasets"
				}
				if k != "" {
					for _, item := range []any{param["default"], Obj(ins["values"])[Str(param["id"])]} {
						id := Str(item)
						if found := p.Book.Get(k, id); found != nil && Find(clip, k, id) == nil {
							clip[k] = append(List(clip[k]), Copy(found))
						}
					}
				}
			}
		}
	}
}
func remapParameters(clip O, rename map[string]map[string]string) {
	for _, v := range List(clip["components"]) {
		def := Obj(v)
		for _, q := range List(def["parameters"]) {
			p := Obj(q)
			k := map[string]string{"image": "assets", "table": "datasets"}[Str(p["type"])]
			if k == "" {
				continue
			}
			if id := rename[k][Str(p["default"])]; id != "" {
				p["default"] = id
			}
			for _, s := range List(clip["scenes"]) {
				for _, r := range List(Obj(s)["instances"]) {
					ins := Obj(r)
					if ins["componentId"] == def["id"] {
						values := Obj(ins["values"])
						key := Str(p["id"])
						if id := rename[k][Str(values[key])]; id != "" {
							values[key] = id
						}
					}
				}
			}
		}
	}
}
func remapRuleIDs(d, clip O, rename map[string]map[string]string) {
	for _, v := range List(clip["protections"]) {
		r := Obj(v)
		if !slices.Contains([]string{"", "scenes", "slides"}, Str(r["collection"])) {
			continue
		}
		r["id"] = Unique("guard")
		if id := rename[Str(r["collection"])][Str(r["recordId"])]; id != "" {
			r["recordId"] = id
		}
		d["protections"] = append(List(d["protections"]), r)
	}
}
