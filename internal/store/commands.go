package store

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

type Skip struct {
	Path     string   `json:"path,omitempty"`
	Rule     string   `json:"rule_id,omitempty"`
	Affected []string `json:"impact_chain,omitempty"`
	Command  int      `json:"command_index"`
	ID       string   `json:"element_id"`
	Fields   []string `json:"fields"`
	Reason   string   `json:"reason"`
}
type Result struct {
	Revision  uint64       `json:"revision"`
	Applied   int          `json:"applied"`
	Skipped   []Skip       `json:"skipped"`
	Affected  []string     `json:"affected,omitempty"`
	Preferred []Difference `json:"preferred,omitempty"`
	Warnings  []Problem    `json:"warnings,omitempty"`
}

// PreviewCommands compiles a candidate revision without touching the store,
// undo stack, current selection or page positions.
func PreviewCommands(source *Plan, scene string, commands []any) (*Plan, error) {
	p, err := PreviewBook(source, commands)
	if err != nil {
		return nil, err
	}
	return p.InspectScene(scene)
}

// PreviewBook keeps page transitions and route-dependent associations for
// previewing adjacent slides without changing the active document.
func PreviewBook(source *Plan, commands []any) (*Plan, error) {
	d := Copy(source.Doc)
	for i, cmd := range commands {
		if _, err := executeBook(d, Copy(Obj(cmd)), i, nil, &Result{}, source); err != nil {
			return nil, err
		}
	}
	return recompile(d, source)
}

func (s *Store) Commands(expected uint64, commands []any, respect, check bool) (Result, error) {
	return s.CommandsFor(expected, commands, respect, check, Task{})
}
func (s *Store) CommandsFor(expected uint64, commands []any, respect, check bool, task Task) (Result, error) {
	return s.runCommands(expected, commands, respect, check, "ai", task)
}
func (s *Store) ManualCommands(rev uint64, commands []any, preview bool) (Result, error) {
	return s.runCommands(rev, commands, false, preview, "human", Task{})
}
func (s *Store) runCommands(expected uint64, commands []any, respect, check bool, source string, task Task) (Result, error) {
	result := Result{Skipped: []Skip{}}
	if e := ValidateTask(task); e != nil {
		return result, e
	}
	index := 0
	guards := map[string]map[string]bool{}
	revision, err := s.changeAs(expected, check, source, func(d O, p *Plan) error {
		if len(commands) == 0 {
			return issue("INVALID_COMMAND", "/commands")
		}
		if respect {
			if p.Book == nil {
				guards[""] = locked(p)
			} else {
				for id, local := range p.Book.Scenes {
					guards[id] = locked(local)
				}
			}
		}
		skippedIndices := map[int]bool{}
		for i, x := range commands {
			index = i
			cmd := Copy(Obj(x))
			if source == "ai" {
				// Only the author can accept a lossy rebuild in the review dialog.
				// Previewing a candidate does not confer permission to apply it.
				if (cmd["type"] == "rebuild_algorithm" || cmd["type"] == "rebuild_generator") && Has(cmd, "accept_candidate") {
					return issue("AUTHOR_ONLY", "/accept_candidate")
				}
				if cmd["type"] == "edit_protections" || cmd["type"] == "visual_intent" {
					return issue("AUTHOR_ONLY", "/protections")
				}
				if cmd["type"] == "derive_route" && Has(task.Scope, "scene_ids") && !slices.Contains(List(task.Scope["scene_ids"]), cmd["scene_id"]) {
					return issue("OUT_OF_SCOPE", "/scene_id")
				}
				if task.Scope["create_routes"] == true && cmd["collection"] == "routes" && Has(task.Scope, "scene_ids") {
					return issue("OUT_OF_SCOPE", "/routes")
				}
				if Has(cmd, "required") {
					if _, ok := cmd["required"].(bool); !ok {
						return issue("INVALID_COMMAND", fmt.Sprintf("/commands/%d/required", i))
					}
				}
				if Has(cmd, "depends_on") && List(cmd["depends_on"]) == nil {
					return issue("INVALID_COMMAND", fmt.Sprintf("/commands/%d/depends_on", i))
				}
				for _, dep := range List(cmd["depends_on"]) {
					j := int(Num(dep, -1))
					if Num(dep, -1) != float64(j) || j < 0 || j >= i || skippedIndices[j] {
						return issue("DEPENDENCY_SKIPPED", fmt.Sprintf("/commands/%d/depends_on", i))
					}
				}
				before := len(result.Skipped)
				skip, err := limitPatch(p, cmd, i, task, &result)
				if err != nil {
					return err
				}
				if len(result.Skipped) > before {
					skippedIndices[i] = true
				}
				if skip {
					continue
				}
			}
			var applied bool
			var e error
			if p.Book != nil {
				applied, e = executeBook(d, cmd, i, guards, &result, p)
			} else {
				applied, e = execute(d, cmd, i, guards[""], &result)
			}
			if e != nil {
				return e
			}
			if len(result.Skipped) > 0 && result.Skipped[len(result.Skipped)-1].Command == i {
				skippedIndices[i] = true
				if cmd["required"] == true {
					return issue("DEPENDENCY_SKIPPED", fmt.Sprintf("/commands/%d", i))
				}
			}
			if applied {
				result.Applied++
			}
		}
		return nil
	}, func(p, next *Plan) error {
		if next.Book != nil {
			result.Warnings = next.Book.Warnings
		}
		for id, guard := range guards {
			if len(guard) == 0 {
				continue
			}
			before, after := p, next
			if p.Book != nil {
				before, after = p.Book.Scenes[id], next.Book.Scenes[id]
				if after == nil {
					return issue("USER_LAYOUT_LOCKED", "/scenes", id)
				}
			}
			if err := protect(before, after, guard); err != nil {
				return err
			}
		}
		if source == "ai" {
			if err := enforceFields(p, next, Differences(p.Doc, next.Doc), task, &result); err != nil {
				return err
			}
		}
		return nil
	})
	result.Revision = revision
	if err != nil {
		result.Applied = 0
		if e, ok := err.(*Problem); ok && e.Code != "CONFLICT" {
			for i := len(commands) - 1; i >= 0; i-- {
				if relates(Obj(commands[i]), e.IDs) {
					index = i
					break
				}
			}
			e.Index = &index
		}
	}
	return result, err
}
func relates(o O, ids []string) bool {
	for _, k := range []string{"op_id", "step_id", "element_id", "id", "targetId"} {
		if v := Str(o[k]); v != "" && slices.Contains(ids, v) {
			return true
		}
	}
	for _, k := range []string{"op", "step", "element"} {
		if child := Obj(o[k]); child != nil && relates(child, ids) {
			return true
		}
	}
	return false
}
func locked(p *Plan) map[string]bool {
	ids := map[string]bool{}
	for i := 0; i <= len(p.Steps); i++ {
		s := p.At(i).S
		for id, e := range s.Elements {
			if (Obj(e["meta"])["lockedLayout"] == true || e["x-locked"] == true) && !Has(e, "x-master") {
				for k := id; k != ""; k = Str(s.Elements[k]["parentId"]) {
					ids[k] = true
				}
			}
		}
	}
	return ids
}
func protect(old, next *Plan, guards map[string]bool) error {
	for id := range guards {
		if Definition(next.Doc, id) == nil {
			return issue("USER_LAYOUT_LOCKED", "/elements", id)
		}
		for i := 0; i <= len(old.Steps); i++ {
			j := next.Index(old.ID(i))
			if j < 0 {
				continue
			}
			a, b := old.At(i), next.At(j)
			for _, pair := range [][2]O{{a.P.get(id), b.P.get(id)}, {a.S.get(id), b.S.get(id)}} {
				if (pair[0] == nil) != (pair[1] == nil) {
					return issue("USER_LAYOUT_LOCKED", "/steps", id, old.ID(i))
				}
				for _, k := range append(slices.Clone(Geometry), "parentId") {
					if !reflect.DeepEqual(pair[0][k], pair[1][k]) {
						return issue("USER_LAYOUT_LOCKED", "/steps", id, old.ID(i), k)
					}
				}
			}
		}
	}
	return nil
}
func deepMerge(a, b O) {
	for k, v := range b {
		if child, ok := v.(O); ok {
			deepMerge(Ensure(a, k), child)
		} else {
			a[k] = v
		}
	}
}
func indexOf(a []any, key string, id any) int {
	return slices.IndexFunc(a, func(v any) bool { return id != nil && Obj(v)[key] == id })
}
func execute(d, c O, i int, guard map[string]bool, result *Result) (bool, error) {
	name := Str(c["type"])
	base := Obj(d["base"])
	els := List(base["elements"])
	steps := List(d["steps"])
	id, stepID, opID := Str(c["element_id"]), Str(c["step_id"]), Str(c["op_id"])
	patch := Obj(c["patch"])
	stepAt := indexOf(steps, "id", stepID)
	var step O
	if stepAt >= 0 {
		step = Obj(steps[stepAt])
	}
	path := fmt.Sprintf("/commands/%d", i)
	bad := func(key string) (bool, error) { return false, issue("INVALID_COMMAND", path+"/"+key, name) }
	missing := func(key, s string) (bool, error) { return false, issue("NOT_FOUND", path+"/"+key, s) }
	deny := func(id string) (bool, error) { return false, issue("USER_LAYOUT_LOCKED", path, id) }
	strip := func(id string, o O) {
		if !guard[id] {
			return
		}
		var keys []string
		for _, k := range Geometry {
			if Has(o, k) {
				keys = append(keys, k)
				delete(o, k)
			}
		}
		if len(keys) > 0 {
			result.Skipped = append(result.Skipped, Skip{Command: i, ID: id, Fields: keys, Reason: "USER_LAYOUT_LOCKED", Path: path, Affected: []string{id, "meta.lockedLayout"}})
		}
	}
	anchor := func(array []any, k, field string) (int, error) {
		if !Has(c, field) {
			return 0, issue("INVALID_COMMAND", path+"/"+field)
		}
		if c[field] == nil {
			return 0, nil
		}
		j := indexOf(array, k, c[field])
		if j < 0 {
			return 0, issue("NOT_FOUND", path+"/"+field, Str(c[field]))
		}
		return j + 1, nil
	}
	if name == "set_camera" {
		if c["target"] == "base" {
			if len(patch) == 0 {
				return bad("patch")
			}
			Apply(Ensure(base, "camera"), patch)
			return true, nil
		}
		if c["target"] != "step" || Obj(c["op"])["action"] != "camera" {
			return bad("target")
		}
		name = "insert_op"
	}
	switch name {
	case "create_base_element":
		if Obj(c["element"]) == nil {
			return bad("element")
		}
		base["elements"] = append(els, c["element"])
	case "delete_base_element", "update_base_element":
		j := indexOf(els, "id", id)
		if j < 0 {
			return missing("element_id", id)
		}
		if name == "delete_base_element" {
			if guard[id] {
				return deny(id)
			}
			base["elements"] = slices.Delete(els, j, j+1)
			break
		}
		if len(patch) == 0 {
			return bad("patch")
		}
		node := Obj(els[j])
		for k := range patch {
			if !Editable(Str(node["type"]), k) || k == "style" && len(Obj(patch[k])) == 0 {
				return bad("patch/" + k)
			}
		}
		strip(id, patch)
		if len(patch) == 0 {
			return false, nil
		}
		Apply(node, localOverride(d, id, patch))
	case "insert_step":
		j, e := anchor(steps, "id", "after_step_id")
		if e != nil {
			return false, e
		}
		s := Obj(c["step"])
		if s == nil {
			return bad("step")
		}
		ops := List(s["ops"])
		var clean []any
		for _, v := range ops {
			o := Obj(v)
			target := Str(o["targetId"])
			if guard[target] && (o["action"] == "delete" || o["action"] == "reparent") {
				return deny(target)
			}
			if set := Obj(o["set"]); len(set) > 0 {
				strip(target, set)
				if len(set) == 0 {
					continue
				}
			}
			clean = append(clean, v)
		}
		if len(clean) < len(ops) {
			s["ops"] = append([]any{}, clean...)
		}
		d["steps"] = slices.Insert(steps, j, any(s))
	case "delete_step", "update_step_meta":
		if step == nil {
			return missing("step_id", stepID)
		}
		if name == "delete_step" {
			for _, v := range List(step["ops"]) {
				o := Obj(v)
				id := Str(o["targetId"])
				if guard[id] && geometryOp(o) {
					return deny(id)
				}
			}
			d["steps"] = slices.Delete(steps, stepAt, stepAt+1)
			break
		}
		if len(patch) == 0 {
			return bad("patch")
		}
		for k, v := range patch {
			if k != "title" && k != "note" && k != "advanceMs" {
				return bad("patch/" + k)
			}
			if k == "advanceMs" && v == nil {
				delete(step, k)
				continue
			}
			step[k] = v
		}
	case "reorder_steps":
		ids := List(c["step_ids"])
		if len(ids) != len(steps) || !Has(c, "step_ids") {
			return bad("step_ids")
		}
		order := []any{}
		seen := map[string]bool{}
		for _, v := range ids {
			key := Str(v)
			j := indexOf(steps, "id", key)
			if j < 0 {
				return missing("step_ids", key)
			}
			if seen[key] {
				return bad("step_ids")
			}
			order = append(order, steps[j])
			seen[key] = true
		}
		d["steps"] = order
	case "insert_op", "update_op", "delete_op":
		if step == nil {
			return missing("step_id", stepID)
		}
		ops := List(step["ops"])
		if name == "insert_op" {
			j, e := anchor(ops, "op_id", "after_op_id")
			if e != nil {
				return false, e
			}
			op := Obj(c["op"])
			if op == nil {
				return bad("op")
			}
			target := Str(op["targetId"])
			if guard[target] && (op["action"] == "delete" || op["action"] == "reparent") {
				return deny(target)
			}
			if set := Obj(op["set"]); len(set) > 0 {
				strip(target, set)
				if len(set) == 0 {
					return false, nil
				}
			}
			step["ops"] = slices.Insert(ops, j, any(op))
			break
		}
		j := indexOf(ops, "op_id", opID)
		if j < 0 {
			return missing("op_id", opID)
		}
		op := Obj(ops[j])
		target := Str(op["targetId"])
		if op["action"] == "create" {
			target = Str(Obj(op["element"])["id"])
		}
		if name == "delete_op" {
			if guard[target] && geometryOp(op) {
				return deny(target)
			}
			step["ops"] = slices.Delete(ops, j, j+1)
			break
		}
		if len(patch) == 0 || Has(patch, "op_id") {
			return bad("patch")
		}
		if to := Str(patch["targetId"]); to != "" && to != target && (guard[target] || guard[to]) {
			return deny(target)
		}
		for _, key := range []string{"element", "set"} {
			if sub := Obj(patch[key]); len(sub) > 0 {
				strip(target, sub)
				if len(sub) == 0 {
					delete(patch, key)
				}
			}
		}
		if len(patch) == 0 {
			return false, nil
		}
		deepMerge(op, patch)
	default:
		return bad("type")
	}
	return true, nil
}
func geometryOp(o O) bool {
	if slices.Contains(strings.Fields("create delete reparent"), Str(o["action"])) {
		return true
	}
	for k := range Obj(o["set"]) {
		if Geometric(k) {
			return true
		}
	}
	return false
}
