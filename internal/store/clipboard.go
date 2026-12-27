package store

// SelectionObjects includes descendants of selected groups, and connectors
// whose endpoints are both copied. Parents must precede children when the
// paste becomes a sequence of create operations in the current step.
func (s State) SelectionObjects(ids []string) []O {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	added := make(map[string]bool)
	var result []O
	var include func(string) bool
	include = func(id string) bool {
		if id == "" {
			return false
		}
		if added[id] {
			return true
		}
		o := s.Elements[id]
		if o == nil {
			return false
		}
		parent := Str(o["parentId"])
		if !include(parent) && !selected[id] {
			return false
		}
		added[id] = true
		result = append(result, o)
		return true
	}
	for _, id := range s.Order {
		if s.Elements[id]["type"] != "edge" {
			include(id)
		}
	}
	for _, id := range s.Order {
		o := s.Elements[id]
		if o["type"] == "edge" && (selected[id] || added[Str(o["from"])] && added[Str(o["to"])]) {
			result = append(result, o)
		}
	}
	return result
}

// Paste remaps references within the copied subgraph. Offset only its roots,
// keeping the local coordinates of grouped objects and their connectors.
func (e Edit) Paste(objects []O) ([]string, error) {
	return e.paste(objects, "", "")
}

func (e Edit) paste(objects []O, source, destination string) ([]string, error) {
	return e.pasteMapped(objects, source, destination, false)
}
func (e Edit) pasteMapped(objects []O, source, destination string, isolated bool, mapping ...map[string]string) ([]string, error) {
	return e.pasteAt(objects, source, destination, isolated, nil, mapping...)
}
func (e Edit) pasteAt(objects []O, source, destination string, isolated bool, positions map[string]O, mapping ...map[string]string) ([]string, error) {
	names := make(map[string]string, len(objects))
	if len(mapping) > 0 {
		names = mapping[0]
	}
	for _, o := range objects {
		id := Str(o["id"])
		if id == "" || names[id] != "" {
			return nil, issue("DUPLICATE_ID", "/clipboard", id)
		}
		names[id] = Unique(Str(o["type"]))
	}
	var roots, edges []string
	for _, src := range objects {
		o := Copy(src)
		// A clipboard selection is self-contained. A copied plane becomes
		// an ordinary independent group, not a second virtual plane.
		delete(o, "x-plane")
		delete(o, "x-planeId")
		delete(o, "x-styleSources")
		if !isolated {
			delete(o, "x-continuityId")
			delete(o, "continuityId")
		}
		id := names[Str(o["id"])]
		o["id"] = id
		if key := Obj(o["referenceKey"]); key != nil && Str(key["sceneId"]) == source {
			if target := names[Str(key["elementId"])]; target != "" {
				key["sceneId"], key["elementId"] = destination, target
			}
		}
		if anchor := Obj(o["anchor"]); anchor != nil {
			if target := names[Str(anchor["targetId"])]; target != "" {
				anchor["targetId"] = target
			}
		}
		if o["type"] == "edge" {
			edges = append(edges, id)
			for _, k := range []string{"from", "to"} {
				if endpoint := names[Str(o[k])]; endpoint != "" {
					o[k] = endpoint
				} else if Str(o[k]) == "" && !isolated {
					a := Obj(o["anchor"])
					if a == nil {
						a = Obj(o["x-anchor"])
					}
					if q := Obj(a[k]); q != nil {
						q["x"] = Num(q["x"], 0) + 24
						q["y"] = Num(q["y"], 0) + 24
					}
				}
			}
		} else if parent := names[Str(o["parentId"])]; parent != "" {
			o["parentId"] = parent
		} else {
			if at := positions[Str(src["id"])]; at != nil {
				o["x"], o["y"] = at["x"], at["y"]
			} else {
				o["x"] = Num(o["x"], 0) + 24
				o["y"] = Num(o["y"], 0) + 24
			}
			roots = append(roots, id)
		}
		e.Add(o)
	}
	if len(roots) > 0 {
		return roots, nil
	}
	return edges, nil
}
