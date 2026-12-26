package store

import (
	"cmp"
	"maps"
	"reflect"
	"slices"
	"strings"
)

type Task struct {
	// Bound locally before a GUI-selected task can be used by a caller.
	Owner       string `json:"-"`
	ID          string `json:"task_id,omitempty"`
	Mode        string `json:"mode,omitempty"`
	Scope       O      `json:"scope,omitempty"`
	Constraints O      `json:"task_constraints,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type changeTarget struct {
	collection, record, slide, scene, step, element, instance, field, category string
	derived                                                                    bool
}

func stripAt(s string) string { return strings.TrimPrefix(s, "@") }
func targetOf(p *Plan, d Difference) changeTarget {
	parts := d.segments()
	t := changeTarget{collection: parts[0], category: parts[0]}
	if len(parts) > 1 && strings.HasPrefix(parts[1], "@") {
		t.record = stripAt(parts[1])
	}
	switch t.collection {
	case "scenes":
		t.scene = t.record
	case "slides":
		t.slide = t.record
	case "datasets", "assets":
		t.category = "data"
	case "routes":
		t.category = "routes"
	}
	if p.Book != nil {
		if t.scene != "" {
			t.slide = Str(p.Book.Roots[t.scene]["id"])
		}
		if t.slide != "" {
			t.scene = Str(p.Book.Get("slides", t.slide)["sceneId"])
		}
	}
	field := 2
	for j, k := range parts {
		switch k {
		case "elements", "ops", "steps", "occurrences", "relations", "overrides", "instances", "motion", "bindings":
			if j+1 < len(parts) && strings.HasPrefix(parts[j+1], "@") {
				id := stripAt(parts[j+1])
				field = j + 2
				switch k {
				case "elements":
					t.element = id
				case "instances":
					t.instance = id
					if field+1 < len(parts) && parts[field] == "values" && p.Book != nil {
						instance := Find(p.Book.Get("scenes", t.scene), "instances", id)
						def := p.Book.Get("components", Str(instance["componentId"]))
						parameter := Find(def, "parameters", parts[field+1])
						bindings := List(parameter["bindings"])
						if len(bindings) > 0 {
							b := Obj(bindings[0])
							eid := Str(Obj(instance["slots"])[Str(b["slot"])])
							sub := targetOf(p, Difference{Path: recordKey("scenes", t.scene) + "/base/elements/@" + pointer(eid) + "/" + strings.ReplaceAll(Str(b["property"]), ".", "/")})
							sub.instance = id
							return sub
						}
					}
				case "steps":
					t.step = id
					t.category = "animation"
				case "motion":
					t.category = "animation"
				case "ops", "relations", "bindings", "occurrences", "overrides":
					row, _ := atField(p.Doc, parts[:field])
					item := Obj(row)
					t.element = cmp.Or(Str(item["targetId"]), Str(item["elementId"]), Str(Obj(item["element"])["id"]))
					if k == "overrides" && t.element != "" && (field == len(parts) || parts[field] == "value") {
						property := Str(item["property"])
						if property != "" {
							sub := targetOf(p, Difference{Path: recordKey("scenes", t.scene) + "/base/elements/@" + pointer(t.element) + "/" + strings.ReplaceAll(property, ".", "/")})
							sub.step = Str(item["stepId"])
							return sub
						}
					}
					if k == "ops" {
						t.category = "animation"
					}
					if k == "relations" && field+1 < len(parts) && parts[field] == "params" && (parts[field+1] == "dx" || parts[field+1] == "dy") {
						t.category = "offset"
					}
					if k == "occurrences" && field < len(parts) && parts[field] == "overrides" {
						field++
					}
					if field < len(parts) && (parts[field] == "set" || parts[field] == "element") {
						field++
					}
				}
			}
		case "camera":
			t.category = "camera"
		}
	}
	if field < len(parts) {
		t.field = strings.Join(parts[field:], ".")
		if t.category != "camera" {
			switch parts[field] {
			case "content", "text", "title", "label", "caption", "alt", "source", "backContent":
				t.category = "text"
			case "note", "notes":
				t.category = "notes"
			case "datasetId", "assetId", "data", "values":
				t.category = "data"
			case "style", "appearance", "opacity", "shape", "fill", "visible", "themeId":
				t.category = "style"
			case "parentId", "planeId", "layerId", "containerId", "anchor", "layout", "layoutId", "frame", "containers", "planes":
				t.category = "layout"
			case "transition", "ops", "steps", "motion", "minDurationMs", "advanceMs":
				t.category = "animation"
			default:
				if Geometric(parts[field]) {
					t.category = "layout"
				}
			}
		}
	}
	if t.instance == "" && t.element != "" && p.Book != nil {
		t.instance = elementInstance(p.Book.Get("scenes", t.scene), t.element)
	}
	return t
}
func elementInstance(sc O, id string) string {
	for _, item := range List(sc["instances"]) {
		for _, value := range Obj(Obj(item)["slots"]) {
			if value == id {
				return Str(Obj(item)["id"])
			}
		}
	}
	return ""
}
func matchesProperty(prop string, t changeTarget) bool {
	if prop == "" || prop == "*" || prop == "object" || prop == t.category || prop == t.field || strings.HasPrefix(t.field, prop+".") || t.field != "" && strings.HasPrefix(prop, t.field+".") {
		return true
	}
	if prop == "layout" && t.category == "offset" {
		return true
	}
	if prop == "position" && t.category == "layout" || prop == "animation" && t.step != "" {
		return true
	}
	return t.field == "" && t.element != ""
}
func includesProperty(values []any, t changeTarget) bool {
	for _, prop := range values {
		if matchesProperty(Str(prop), t) {
			return true
		}
	}
	return false
}
func checkTask(task Task, t changeTarget, d Difference) error {
	s, c := task.Scope, task.Constraints
	denied := func(field string) error { return issue("OUT_OF_SCOPE", d.Path, task.ID, field) }
	if t.collection == "routes" && (slices.Contains(List(c["preserve_routes"]), any(t.record)) || Has(c, "preserve_routes") && t.record == "" && d.Removed) {
		return denied("preserve_routes")
	}
	if t.collection == "routes" && s["create_routes"] == true && (d.Added || strings.HasSuffix(d.Path, "/#order")) {
		return nil
	}
	if Has(s, "dataset_ids") && !t.derived && (t.collection != "datasets" || !slices.Contains(List(s["dataset_ids"]), any(t.record))) {
		return denied("dataset_ids")
	}
	if Has(s, "instance_ids") && !slices.Contains(List(s["instance_ids"]), any(t.instance)) {
		return denied("instance_ids")
	}
	for _, field := range []struct{ name, value string }{
		{"scene_ids", t.scene}, {"slide_ids", t.slide}, {"element_ids", t.element}, {"step_ids", t.step},
	} {
		if Has(s, field.name) && !slices.Contains(List(s[field.name]), any(field.value)) {
			return denied(field.name)
		}
		key := "preserve_" + strings.TrimSuffix(field.name, "_ids") + "s"
		if slices.Contains(List(c[key]), any(field.value)) {
			return denied(key)
		}
	}
	for _, k := range []string{"properties", "allowed_properties"} {
		if !(t.derived && Has(s, "dataset_ids")) && Has(s, k) && (!includesProperty(List(s[k]), t) || t.field == "" && t.element != "" && !slices.Contains(List(s[k]), any("object"))) {
			return denied(k)
		}
	}
	if includesProperty(List(c["preserve_properties"]), t) || c["preserve_layout"] == true && matchesProperty("layout", t) {
		return denied("preserve_properties")
	}
	return nil
}
func inTree(sc O, element, root string) bool {
	seen := map[string]bool{}
	for id := element; id != "" && !seen[id]; {
		if id == root {
			return true
		}
		seen[id] = true
		el := Definition(sc, id)
		id = cmp.Or(Str(el["parentId"]), Str(el["planeId"]))
	}
	return false
}
func ruleMatches(p *Plan, r O, t changeTarget) bool {
	for k, val := range map[string]string{"recordId": t.record, "collection": t.collection, "sceneId": t.scene, "slideId": t.slide, "stepId": t.step} {
		if Has(r, k) && r[k] != val {
			return false
		}
	}
	if id := Str(r["elementId"]); id != "" && id != t.element {
		if r["subtree"] != true || p.Book == nil || !inTree(p.Book.Get("scenes", t.scene), t.element, id) {
			return false
		}
	}
	return matchesProperty(Str(r["property"]), t)
}
func ruleLevel(p *Plan, t changeTarget) (string, string) {
	level, rid := "", ""
	for _, raw := range List(p.Doc["protections"]) {
		r := Obj(raw)
		if ruleMatches(p, r, t) {
			level, rid = Str(r["level"]), Str(r["id"])
			if level == "locked" {
				return level, rid
			}
		}
	}
	return level, rid
}
func enforceFields(p, next *Plan, diffs []Difference, task Task, res *Result) error {
	if err := unchangedLocks(p, next); err != nil {
		return err
	}
	for i := range diffs {
		d := &diffs[i]
		who := p
		if d.Added {
			who = next
		}
		t := targetOf(who, *d)
		if t.collection == "protections" || t.collection == "origins" || t.collection == "recordings" {
			return issue("AUTHOR_ONLY", d.Path)
		}
		if err := checkTask(task, t, *d); err != nil {
			return err
		}
		level, key := ruleLevel(p, t)
		if level == "locked" {
			return issue("PROTECTED_FIELD", d.Path, key, t.scene, t.element)
		}
		if level == "prefer" {
			d.Protection = level
			d.Reason = cmp.Or(task.Reason, "requested_change")
			if res != nil {
				res.Preferred = append(res.Preferred, *d)
			}
		}
	}
	return enforceEffects(p, next, task, res)
}

func propertyView(s State, id, prop string, w, h float64) any {
	o := s.Elements[id]
	if o == nil {
		return nil
	}
	switch prop {
	case "position":
		return s.Bounds(id, w, h)
	case "layout":
		return []any{s.World(id), o["w"], o["h"], o["parentId"], o["visible"], o["opacity"], o["x-anchor"]}
	case "text":
		return []any{o["content"], o["text"], o["label"], o["x-source"], o["x-caption"], o["backContent"]}
	case "data":
		return []any{o["x-data"], o["x-assetId"], o["x-dataset"], o["x-datasetId"]}
	case "style":
		return []any{o["style"], o["x-appearance"], o["opacity"], o["visible"], o["shape"]}
	case "object", "*", "":
		return []any{o, s.World(id)}
	case "camera":
		return s.Camera
	}
	return fieldValue(o, prop)
}

// Protect the effective field after compilation too. A change to a shared
// definition, parent, layout, dataset or master must not bypass a local lock.
func enforceEffects(p, next *Plan, task Task, res *Result) error {
	if p.Book == nil || next.Book == nil {
		return nil
	}
	scoped := len(task.Scope) > 0 || len(task.Constraints) > 0
	w, h := Viewport(p.Doc)
	nw, nh := Viewport(next.Doc)
	for _, v := range List(p.Doc["scenes"]) {
		sc := Obj(v)
		sid := Str(sc["id"])
		a, b := p.Book.Scenes[sid], next.Book.Scenes[sid]
		if a == b {
			continue
		}
		slide := Str(p.Book.Roots[sid]["id"])
		ids := map[string]bool{}
		for _, raw := range allObjects(sc) {
			id := Str(raw["id"])
			if raw["locked"] == true || raw["x-locked"] == true || Obj(raw["meta"])["lockedLayout"] == true {
				ids[id] = true
			}
		}
		for _, raw := range List(p.Doc["protections"]) {
			r := Obj(raw)
			if Has(r, "sceneId") && r["sceneId"] != sid || Has(r, "slideId") && r["slideId"] != slide || Has(r, "collection") && r["collection"] != "scenes" {
				continue
			}
			id := Str(r["elementId"])
			if b == nil {
				return issue("PROTECTED_FIELD", recordKey("scenes", sid), Str(r["id"]), sid)
			}
			if id != "" {
				ids[id] = true
			}
			if id == "" || r["subtree"] == true {
				for _, o := range allObjects(sc) {
					k := Str(o["id"])
					if id == "" || inTree(sc, k, id) {
						ids[k] = true
					}
				}
			}
		}
		if scoped {
			for _, o := range allObjects(sc) {
				ids[Str(o["id"])] = true
			}
		}
		if len(ids) == 0 {
			continue
		}
		if b == nil {
			return issue("PROTECTED_FIELD", recordKey("scenes", sid), sid)
		}
		layouts := map[int][2]layoutIndex{}
		for _, id := range slices.Sorted(maps.Keys(ids)) {
			old := Definition(sc, id)
			now := Definition(next.Book.Get("scenes", sid), id)
			lockedObject := old["locked"] == true || old["x-locked"] == true
			lockedLayout := Obj(old["meta"])["lockedLayout"] == true
			if lockedObject && !reflect.DeepEqual(old, now) || lockedLayout && Obj(now["meta"])["lockedLayout"] != true {
				return issue("USER_LAYOUT_LOCKED", semanticKey(sid, id), sid, id)
			}
			t := changeTarget{collection: "scenes", record: sid, scene: sid, slide: slide, element: id, derived: true}
			if Has(task.Scope, "instance_ids") {
				t.instance = elementInstance(sc, id)
			}
			blocked := func(prop, rule string) error {
				return issue("PROTECTED_FIELD", semanticKey(sid, id)+"/"+prop, rule, sid, id, t.step)
			}
			if lockedObject || lockedLayout {
				if now == nil {
					return blocked("object", "locked")
				}
			}
			for i := 0; i <= len(a.Steps); i++ {
				t.step = a.ID(i)
				j := b.Index(t.step)
				if j < 0 && i > 0 && i <= len(b.Steps) && len(b.Steps) == len(a.Steps) {
					j = i
				}
				before := a.At(i).S
				after := State{}
				if j >= 0 {
					after = b.At(j).S
				}
				changed := func(prop string) bool {
					if !reflect.DeepEqual(propertyView(before, id, prop, w, h), propertyView(after, id, prop, nw, nh)) {
						return true
					}
					if j < 0 || !slices.Contains([]string{"layout", "position", "object", "", "*"}, prop) {
						return false
					}
					layout, found := layouts[i]
					if !found {
						layout = [2]layoutIndex{indexLayout(before, i), indexLayout(after, j)}
						layouts[i] = layout
					}
					return hasDependentChange(id, before, after, layout[0], layout[1])
				}
				if lockedObject && changed("object") || lockedLayout && changed("layout") {
					return blocked("layout", "locked")
				}
				if scoped && j >= 0 {
					for _, cat := range []string{"layout", "text", "style", "data"} {
						t.field, t.category = cat, cat
						path := Difference{Path: semanticKey(sid, id) + "/" + cat}
						if err := checkTask(task, t, path); err != nil && changed(cat) {
							// Specific sub-properties were already checked at their source.
							fields := append(slices.Clone(List(task.Scope["properties"])), List(task.Scope["allowed_properties"])...)
							if slices.Contains(err.(*Problem).IDs, "properties") || slices.Contains(err.(*Problem).IDs, "allowed_properties") {
								// Verify each projected leaf, including values changed by shared records.
								delta := Differences(before.Elements[id], after.Elements[id])
								for _, value := range delta {
									key := strings.Join(value.segments(), ".")
									tmp := changeTarget{field: key, category: cat}
									if !includesProperty(fields, tmp) {
										return err
									}
								}
							} else {
								return err
							}
						}
					}
				}
				for _, raw := range List(p.Doc["protections"]) {
					r := Obj(raw)
					prop := Str(r["property"])
					t.field = prop
					t.category = prop
					if !ruleMatches(p, r, t) || prop == "notes" {
						continue
					}
					indirect := changed(prop)
					if prop == "animation" || prop == "object" || prop == "*" || prop == "" {
						indirect = indirect || !reflect.DeepEqual(motionFor(a.At(i), id), motionFor(b.At(max(0, j)), id))
					}
					if indirect {
						if r["level"] == "locked" {
							return blocked(prop, Str(r["id"]))
						}
						if res != nil && i == 0 {
							res.Preferred = append(res.Preferred, Difference{Path: semanticKey(sid, id) + "/" + prop, Protection: "prefer", Reason: cmp.Or(task.Reason, "indirect_change")})
						}
					}
				}
			}
		}
	}
	return nil
}
func motionFor(st Step, id string) []any {
	var out []any
	for _, track := range st.Tracks {
		if track.ID == id {
			out = append(out, []any{track.Start, track.End, track.Action, track.Anim, track.Patch})
		}
	}
	for _, track := range st.Motion {
		if slices.Contains(List(track.Spec["targets"]), any(id)) {
			out = append(out, track)
		}
	}
	return out
}

// Keep only the active program. Its interval boundaries can change after
// inserting unrelated steps without moving any object.
type layoutIndex map[string][]O

func indexLayout(s State, step int) layoutIndex {
	var out layoutIndex
	for _, raw := range List(s.Camera["x-constraints"]) {
		r := Obj(raw)
		if int(Num(r["first"], 0)) > step || int(Num(r["last"], 0)) < step {
			continue
		}
		if r["type"] == "data" {
			k := Str(Obj(r["params"])["property"])
			if !Geometric(k) && k != "visible" && k != "opacity" {
				continue
			}
		}
		if out == nil {
			out = layoutIndex{}
		}
		k := Str(r["targetId"])
		out[k] = append(out[k], O{"type": r["type"], "sourceIds": r["sourceIds"], "params": r["params"]})
	}
	return out
}
func hasDependentChange(id string, before, after State, old, next layoutIndex) bool {
	if len(old)+len(next) == 0 {
		return false
	}
	seen := map[string]bool{}
	queue := []string{id}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		if seen[k] || k == "" {
			continue
		}
		seen[k] = true
		if !reflect.DeepEqual(old[k], next[k]) {
			return true
		}
		if k != id && !reflect.DeepEqual(propertyView(before, k, "layout", 0, 0), propertyView(after, k, "layout", 0, 0)) {
			return true
		}
		for _, r := range old[k] {
			queue = append(queue, relationSources(r)...)
		}
		o := before.Elements[k]
		if parent := Str(o["parentId"]); parent != "" {
			queue = append(queue, parent)
		}
		if o["type"] == "edge" {
			queue = append(queue, Str(o["from"]), Str(o["to"]))
		}
	}
	return false
}

// Fail closed when a caller misspells a scope or a preservation rule.
// Silently ignoring such keys would expand the task.
func ValidateTask(t Task) error {
	if t.Mode != "" && !slices.Contains(strings.Fields("direct proposal suggest"), t.Mode) {
		return issue("INVALID_MODE", "/mode")
	}
	for _, check := range []struct {
		data                O
		path, allowed, flag string
	}{
		{t.Scope, "/scope/", "scene_ids slide_ids step_ids element_ids dataset_ids instance_ids properties allowed_properties", "create_routes"},
		{t.Constraints, "/task_constraints/", "preserve_routes preserve_scenes preserve_slides preserve_steps preserve_elements preserve_properties", "preserve_layout"},
	} {
		for key, v := range check.data {
			if key == check.flag {
				if _, ok := v.(bool); ok {
					continue
				}
				return issue("INVALID_SCOPE", check.path+key)
			}
			if !slices.Contains(strings.Fields(check.allowed), key) || List(v) == nil {
				return issue("INVALID_SCOPE", check.path+key)
			}
			for _, x := range List(v) {
				if Str(x) == "" {
					return issue("INVALID_SCOPE", check.path+key)
				}
			}
		}
	}
	return nil
}
