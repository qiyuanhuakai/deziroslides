package store

import "maps"

func validateSpace(scene O, plan *Plan, path string) error {
	edges := map[string][]string{}
	var roots []string
	for _, o := range allObjects(scene) {
		id := Str(o["id"])
		if z := Obj(o["semanticZoom"]); z != nil && Num(z["labelAt"], 60) >= Num(z["detailAt"], 160) {
			return issue("INVALID_ZOOM_LEVEL", path+"/semanticZoom", id)
		}
		if anchor := Obj(o["anchor"]); anchor != nil {
			target := Str(anchor["targetId"])
			if o["type"] == "edge" && target == "" {
				continue
			}
			ref := Definition(plan.Doc, target)
			if ref == nil || ref["type"] == "edge" || ref["type"] == "group" || o["type"] == "edge" || o["type"] == "group" {
				return issue("DANGLING_ANCHOR", path+"/anchor/targetId", id, target)
			}
			roots = append(roots, id)
			edges[id] = []string{target}
		}
	}
	return cycles(edges, roots, "ANCHOR_CYCLE", path+"/anchor/targetId")
}

// assignPlane changes the frame of reference, not the visible pose. Newly
// authored steps remain local to that plane. A keyframed change of parent
// is still expressed by a reparent operation at its exact time.
func assignPlane(doc O, scene string, ids []any, plane string) error {
	src := Find(doc, "scenes", scene)
	if src == nil {
		return issue("NOT_FOUND", "/scene_id", scene)
	}
	if plane != "" && Find(src, "planes", plane) == nil {
		return issue("DANGLING_PLANE", "/plane_id", plane)
	}
	p, err := Compile(doc)
	if err != nil {
		return err
	}
	local := p.Book.Scenes[scene]
	picked := map[string]bool{}
	for _, v := range ids {
		id := Str(v)
		if picked[id] {
			return issue("DUPLICATE_ID", "/element_ids", id)
		}
		picked[id] = true
	}
	for _, v := range ids {
		id := Str(v)
		before := local.Base
		if before.Elements[id] == nil {
			for _, s := range local.Steps {
				if s.P.Elements[id] != nil {
					before = s.P
					break
				}
			}
		}
		item := before.Elements[id]
		raw := Definition(src, id)
		if raw == nil || item == nil {
			return issue("NOT_FOUND", "/element_ids", id)
		}
		if item["x-locked"] == true {
			return issue("USER_LAYOUT_LOCKED", "/element_ids", id)
		}
		if item["type"] == "edge" || item["x-plane"] == true || Has(item, "x-master") || Has(item, "x-containerId") {
			return issue("INVALID_PLANE_MEMBER", "/element_ids", id)
		}
		nested := false
		for k := Str(item["parentId"]); k != ""; k = Str(before.Elements[k]["parentId"]) {
			if picked[k] {
				nested = true
				break
			}
		}
		if nested || Str(item["parentId"]) == plane {
			continue
		}
		// Use the definition's own pose for an object introduced in a step that
		// also updates it. Do not bake its final keyframe into the entrance.
		if local.Base.Elements[id] == nil {
			before.Elements = maps.Clone(before.Elements)
			o := Copy(raw)
			LowerObject(o)
			if parent := Str(o["parentId"]); parent != "" && before.Elements[parent] == nil {
				return issue("INVALID_TRANSFORM", "/plane_id", id, parent)
			}
			before.Elements[id] = o
		}
		patch, ok := before.reparent(id, plane)
		if !ok {
			return issue("INVALID_TRANSFORM", "/plane_id", id, plane)
		}
		delete(patch, "parentId")
		delete(raw, "parentId")
		delete(raw, "planeId")
		if plane != "" {
			raw["planeId"] = plane
		}
		Apply(raw, patch)
	}
	return nil
}
