package store

import (
	"cmp"
	"slices"
	"strings"
)

// SemanticRows is shared by the structure panel and paginated agent queries.
// Do not copy media payloads, presenter notes or the editing journal.
func (p *Plan) SemanticRows(filter O) []O {
	rows := []O{}
	if p.Book == nil {
		return rows
	}
	q := strings.ToLower(strings.TrimSpace(Str(filter["query"])))
	route := p.Book.Get("routes", Str(filter["route"]))
	within := func(k, v string) bool {
		return !Has(filter, k) || filter[k] == v
	}
	for _, item := range List(p.Doc["scenes"]) {
		sc := Obj(item)
		sid := Str(sc["id"])
		page := p.Book.Roots[sid]
		slide := Str(page["id"])
		if !within("scene_id", sid) || !within("slide_id", slide) || route != nil && !slices.Contains(List(route["slideIds"]), any(slide)) {
			continue
		}
		local := p.Book.Scenes[sid]
		definitions := map[string]string{}
		occ, instance, overrides, links, steps, guards := map[string]O{}, map[string]O{}, map[string][]string{}, map[string][]string{}, map[string][]string{}, map[string][]string{}
		for _, r := range List(sc["occurrences"]) {
			o := Obj(r)
			occ[Str(o["elementId"])] = o
		}
		for _, r := range List(sc["instances"]) {
			o := Obj(r)
			for _, v := range Obj(o["slots"]) {
				instance[Str(v)] = o
			}
		}
		for _, r := range List(sc["overrides"]) {
			o := Obj(r)
			id := Str(o["targetId"])
			overrides[id] = append(overrides[id], Str(o["property"]))
		}
		datasets := map[string][]string{}
		for _, r := range List(sc["relations"]) {
			o := Obj(r)
			id := Str(o["targetId"])
			links[id] = append(links[id], Str(o["id"]))
			if dataset := Str(Obj(o["params"])["datasetId"]); dataset != "" && !slices.Contains(datasets[id], dataset) {
				datasets[id] = append(datasets[id], dataset)
			}
		}
		for _, v := range List(sc["steps"]) {
			st := Obj(v)
			include := func(id string) {
				if id != "" && !slices.Contains(steps[id], Str(st["id"])) {
					steps[id] = append(steps[id], Str(st["id"]))
				}
			}
			for _, action := range List(st["ops"]) {
				if element := Obj(Obj(action)["element"]); element != nil {
					definitions[Str(element["id"])] = "/steps/@" + pointer(Str(st["id"])) + "/ops/@" + pointer(Str(Obj(action)["op_id"])) + "/element"
				}
				include(cmp.Or(Str(Obj(action)["targetId"]), Str(Obj(Obj(action)["element"])["id"])))
			}
			for _, cue := range List(st["motion"]) {
				for _, v := range List(Obj(cue)["targets"]) {
					include(Str(v))
				}
			}
		}
		roots := "/scenes/@" + pointer(sid)
		for _, raw := range allObjects(sc) {
			id := Str(raw["id"])
			ref := occ[id]
			ins := instance[id]
			entityID := Str(ref["entityId"])
			cid := Str(ins["componentId"])
			entity := p.Book.Get("entities", entityID)
			if !within("element_id", id) || !within("entity_id", entityID) || !within("component_id", cid) || !within("role", Str(entity["role"])) || !within("source", Str(entity["source"])) {
				continue
			}
			if x := Str(filter["step_id"]); x != "" && !slices.Contains(steps[id], x) {
				i := local.Index(x)
				if i < 0 || local.At(i).S.Elements[id] == nil {
					continue
				}
			}
			if x := Str(filter["binding"]); x != "" && !slices.Contains(links[id], x) && raw["datasetId"] != x && !slices.Contains(datasets[id], x) {
				continue
			}
			path := semanticKey(sid, id)
			name := cmp.Or(Str(entity["name"]), Str(raw["name"]), Str(Obj(raw["meta"])["name"]), Str(raw["label"]), Str(raw["alt"]), Str(raw["text"]), id)
			if n := []rune(name); len(n) > 120 {
				name = string(n[:120])
			}
			def := p.Book.Get("components", cid)
			fields := O{}
			prefix := cmp.Or(definitions[id], "/base/elements/@"+pointer(id))
			inherited := O{}
			for _, field := range []string{"text", "content", "style", "x", "y", "w", "h", "assetId", "datasetId", "parentId", "shape", "visible", "opacity"} {
				if Has(raw, field) {
					fields[field] = SourceOf(p.Doc, roots+prefix+"/"+field)
				}
			}
			for key, source := range Obj(sc["origins"]) {
				if suffix, ok := strings.CutPrefix(key, prefix+"/"); ok {
					fields[suffix] = source
				}
			}
			for key := range Obj(entity["defaults"]) {
				origin := recordKey("entities", entityID) + "/defaults/" + pointer(key)
				fields[key] = SourceOf(p.Doc, origin)
				inherited[key] = origin
			}
			for key := range Obj(ref["overrides"]) {
				fields[key] = SourceOf(p.Doc, roots+"/occurrences/@"+pointer(Str(ref["id"]))+"/overrides/"+pointer(key))
				overrides[id] = append(overrides[id], key)
			}
			for _, raw := range List(def["parameters"]) {
				param := Obj(raw)
				key := Str(param["id"])
				origin := recordKey("components", cid) + "/parameters/@" + pointer(key) + "/default"
				if Has(Obj(ins["values"]), key) {
					origin = roots + "/instances/@" + pointer(Str(ins["id"])) + "/values/" + pointer(key)
				}
				for _, raw := range List(param["bindings"]) {
					bind := Obj(raw)
					if Obj(ins["slots"])[Str(bind["slot"])] != id {
						continue
					}
					prop := Str(bind["property"])
					fields[prop] = SourceOf(p.Doc, origin)
					inherited[prop] = origin
				}
			}
			for _, r := range List(sc["overrides"]) {
				o := Obj(r)
				if o["targetId"] == id {
					if k := Str(o["stepId"]); k != "" && o["scope"] != "global" && filter["step_id"] != k {
						continue
					}
					fields[Str(o["property"])] = SourceOf(p.Doc, roots+"/overrides/@"+pointer(Str(o["id"]))+"/value")
				}
			}
			sourceMatched := !Has(filter, "origin")
			for _, v := range fields {
				if v == filter["origin"] {
					sourceMatched = true
				}
			}
			if !sourceMatched {
				continue
			}
			locked := raw["locked"] == true || raw["x-locked"] == true || Obj(raw["meta"])["lockedLayout"] == true
			target := changeTarget{scene: sid, slide: slide, element: id, collection: "scenes", record: sid}
			for _, v := range List(p.Doc["protections"]) {
				rule := Obj(v)
				if ruleMatches(p, rule, target) {
					guards[id] = append(guards[id], Str(rule["id"]))
					locked = locked || rule["level"] == "locked"
				}
			}
			if Has(filter, "locked") && filter["locked"] != locked {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(strings.Join([]string{id, name, Str(entity["role"]), Str(entity["source"]), Str(def["name"]), Str(raw["type"]), strings.Join(steps[id], " ")}, " ")), q) {
				continue
			}
			slices.Sort(overrides[id])
			row := O{"path": path, "scene_id": sid, "slide_id": slide, "element_id": id, "name": name, "type": raw["type"], "entity_id": entityID, "occurrence_id": ref["id"], "role": entity["role"], "inferred": entity["inferred"] == true, "source": entity["source"], "component_id": cid, "component_name": def["name"], "instance_id": ins["id"], "overrides": overrides[id], "bindings": links[id], "datasets": datasets[id], "origins": fields, "inherited_from": inherited, "locked": locked, "protections": guards[id], "steps": steps[id], "upstream": p.Book.Semantics.Upstream[path], "downstream": p.Book.Semantics.Downstream[path]}
			rows = append(rows, row)
		}
	}
	return rows
}

func (p *Plan) Dependencies(query O) ([]string, error) {
	if p.Book == nil {
		return nil, issue("PRESENTATION_REQUIRED", "/document")
	}
	key := Str(query["path"])
	if key == "" {
		if sid, id := Str(query["scene_id"]), Str(query["element_id"]); sid != "" && id != "" {
			if Definition(p.Book.Get("scenes", sid), id) == nil {
				return nil, issue("NOT_FOUND", "/element_id", sid, id)
			}
			key = semanticKey(sid, id)
		} else {
			coll, id := Str(query["collection"]), Str(query["id"])
			if p.Book.Get(coll, id) == nil {
				return nil, issue("NOT_FOUND", "/id", coll, id)
			}
			key = recordKey(coll, id)
		}
	}
	if query["direction"] == "upstream" {
		return p.Book.Semantics.Trace(key, true), nil
	}
	return p.Book.Semantics.Trace(key, false), nil
}
