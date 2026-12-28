package store

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

// Align a stop with the continuous clock of the original step. The actions,
// their trigger chain and easing functions remain single, editable records.
// Splitting through a spring, stagger, camera motion or legacy op must not
// approximate it by two different animations.
func resolveWindows(p *Plan) error {
	steps := List(p.Doc["steps"])
	for i := 0; i < len(steps); {
		if !Has(Obj(steps[i]), "x-stopBefore") {
			i++
			continue
		}
		j := i
		for j < len(steps) && Has(Obj(steps[j]), "x-stopBefore") {
			j++
		}
		fail := func(k int) error {
			return issue("MOTION_TIME", fmt.Sprintf("/steps/%d/stopBefore", k), Str(Obj(steps[k])["id"]))
		}
		if j == len(steps) {
			return fail(i)
		}
		total := p.Steps[j].Duration
		elapsed := 0
		for k := i; k <= j; k++ {
			end := total
			if k < j {
				def := Obj(steps[k])
				stop := Obj(def["x-stopBefore"])
				end = int(Num(stop["atMs"], 0))
				if end <= elapsed || end >= total || stop["stepId"] != Obj(steps[j])["id"] || len(List(def["ops"])) > 0 || len(List(def["x-motion"])) > 0 || p.Steps[k].Enter || Has(def, "x-minDurationMs") {
					return fail(k)
				}
			}
			st := &p.Steps[k]
			st.Window = &TimeWindow{Ahead: j - k, Offset: elapsed, Total: total}
			st.Duration = end - elapsed
			elapsed = end
		}
		if p.Steps[j].Enter {
			p.Steps[i].Enter = true
			p.Steps[j].Enter = false
		}
		i = j + 1
	}
	return nil
}

// MotionPosition shares the compiler's clock with drag previews. A nil
// predecessor is different from an explicit zero-length predecessor.
func MotionPosition(a O, prev *Track, end int) (int, bool) {
	at := a["at"]
	if at == nil && prev != nil {
		switch a["trigger"] {
		case "with":
			at = "<<"
		case "after":
			at = "<"
		}
	}
	ms, ok := position(at, prev, end)
	return ms + int(Num(a["delayMs"], 0)), ok
}

// edit_timeline is scoped to a single scene + step + action. It never
// rewrites unrelated steps, component overrides, notes or opaque fields.
func editTimeline(d, scene, c O) error {
	if scene == nil {
		return issue("NOT_FOUND", "/scene_id", Str(c["scene_id"]))
	}
	id := Str(c["step_id"])
	steps := List(scene["steps"])
	i := indexOf(steps, "id", id)
	if i < 0 {
		return issue("NOT_FOUND", "/step_id", id)
	}
	step := Obj(steps[i])
	op := Str(c["operation"])
	bad := func(field string) error { return issue("INVALID_COMMAND", "/edit_timeline/"+field, op, id) }
	switch op {
	case "delete_stop":
		if c["confirm"] != true {
			return bad("confirm")
		}
		if err := rebindStop(d, scene, step, Str(c["rebind"])); err != nil {
			return err
		}
		_, number := reservedStops(d, scene)
		scene["steps"] = slices.Delete(steps, i, i+1)
		number(List(scene["steps"]))
		return nil
	case "split":
		name := Str(c["new_step_id"])
		if name == "" || Find(scene, "steps", name) != nil {
			return bad("new_step_id")
		}
		target := id
		if next := Str(Obj(step["stopBefore"])["stepId"]); next != "" {
			target = next
		}
		mark := O{"id": name, "ops": []any{}, "stopBefore": O{"stepId": target, "atMs": c["at_ms"]}}
		if Has(c, "title") {
			mark["title"] = c["title"]
		}
		_, renumber := reservedStops(d, scene)
		scene["steps"] = slices.Insert(steps, i, any(mark))
		renumber(List(scene["steps"]))
		return nil
	case "join", "unjoin":
		if op == "unjoin" {
			if !Has(step, "joinNext") {
				return bad("joinNext")
			}
			delete(step, "joinNext")
			return nil
		}
		if i+1 >= len(steps) || c["confirm"] != true {
			return bad("confirm")
		}
		// Keep the referenced stop and all its notes and actions. Playback
		// coalesces it with its successor only on the uninterrupted main line.
		if to := Str(c["rebind"]); to != "" {
			if to != Str(Obj(steps[i+1])["id"]) {
				return bad("rebind")
			}
			if err := rebindStop(d, scene, step, to); err != nil {
				return err
			}
		} else if refs, _ := reservedStops(d, scene); refs[id] {
			return issue("DANGLING_REFERENCE", "/joinNext", id)
		}
		step["joinNext"] = c["hold_ms"]
		return nil
	case "duplicate":
		key := Str(c["new_step_id"])
		if key == "" || Find(scene, "steps", key) != nil || Has(step, "stopBefore") {
			return bad("new_step_id")
		}
		other := Copy(step)
		other["id"] = key
		for _, k := range []string{"stageId", "enter", "joinNext"} {
			delete(other, k)
		}
		for _, a := range List(other["motion"]) {
			Obj(a)["id"] = Unique("fx")
		}
		for _, u := range List(other["ops"]) {
			obj := Obj(u)
			// Duplicating lifetime operations would duplicate a stable identity.
			if obj["action"] == "create" || obj["action"] == "delete" {
				return bad("ops")
			}
			obj["op_id"] = Unique("op")
		}
		_, renumber := reservedStops(d, scene)
		scene["steps"] = slices.Insert(steps, i+1, any(other))
		renumber(List(scene["steps"]))
		return nil
	}
	field, key, name := "motion", "id", Str(c["action_id"])
	legacy := Has(c, "op_id")
	if legacy {
		field, key, name = "ops", "op_id", Str(c["op_id"])
		if Has(c, "action_id") {
			return bad("action_id")
		}
	}
	list := List(step[field])
	j := indexOf(list, key, name)
	if op == "insert" {
		record := Obj(c["action"])
		if legacy || Str(record["id"]) == "" {
			return bad("action")
		}
		step[field] = append(list, record)
		return nil
	}
	if name == "" || j < 0 {
		return issue("NOT_FOUND", "/"+field, id, name)
	}
	rec := Obj(list[j])
	if rec["locked"] == true && op != "unlock" {
		return issue("USER_LAYOUT_LOCKED", "/"+field, id, name)
	}
	switch op {
	case "patch_values":
		if !legacy || Has(c, "unset") || Has(c, "action") {
			return bad("op_id")
		}
		return patchOperationValues(rec, Obj(c["patch"]))
	case "insert_key", "patch_key", "remove_key":
		if legacy || rec["kind"] != "keyframes" {
			return bad("action_id")
		}
		return editPropertyKey(rec, c)
	case "unlock":
		if legacy {
			return bad("op_id")
		}
		delete(rec, "locked")
	case "remove":
		// A legacy operation also defines a state transition (possibly create).
		// Removing its visual effect must retain the definition.
		if legacy {
			delete(rec, "anim")
			return nil
		}
		list = slices.Delete(list, j, j+1)
		if len(list) > 0 {
			step[field] = list
		} else {
			delete(step, field)
		}
	case "move":
		dest := step
		if to := Str(c["to_step_id"]); to != "" && to != id {
			dest = Find(scene, "steps", to)
			if dest == nil || Has(dest, "stopBefore") {
				return bad("to_step_id")
			}
		}
		step[field] = slices.Delete(list, j, j+1)
		out := List(dest[field])
		at := int(Num(c["index"], float64(len(out))))
		if at < 0 || at > len(out) || Has(c, "index") && Num(c["index"], -1) != float64(at) {
			return bad("index")
		}
		dest[field] = slices.Insert(out, at, any(rec))
	case "replace":
		next := Obj(c["action"])
		if legacy || next[key] != name {
			return bad("action")
		}
		for k, v := range rec {
			if len(k) > 2 && k[:2] == "x-" && !Has(next, k) {
				next[k] = v
			}
		}
		list[j] = next
	case "patch":
		patch := Obj(c["patch"])
		valid := func(k string) bool {
			return k != "" && k != key && (!legacy || k == "at" || k == "anim" || k == "targetId")
		}
		if len(patch) == 0 && len(List(c["unset"])) == 0 {
			return bad("patch")
		}
		for k := range patch {
			if !valid(k) {
				return bad("patch/" + k)
			}
		}
		for _, v := range List(c["unset"]) {
			if !valid(Str(v)) {
				return bad("unset")
			}
			delete(rec, Str(v))
		}
		maps.Copy(rec, patch)
	default:
		return bad("operation")
	}
	return nil
}

// Use concrete reference fields only. Equal IDs in other scenes, captions,
// extensions and transcript text are independent.
func rebindStop(d, scene, step O, to string) error {
	id, sid := Str(step["id"]), Str(scene["id"])
	next := Find(scene, "steps", to)
	if to == id || to != "" && next == nil {
		return issue("NOT_FOUND", "/rebind", to)
	}
	blocked := func() error { return issue("DANGLING_REFERENCE", "/rebind", sid, id) }
	found := false
	point := func(o O, key string) {
		if o[key] == id {
			found = true
			if to != "" {
				o[key] = to
			}
		}
	}
	named := func(o O, key string) {
		ids := List(o[key])
		if !slices.Contains(ids, any(id)) {
			return
		}
		found = true
		if to == "" {
			return
		}
		if slices.Contains(ids, any(to)) {
			o[key] = slices.DeleteFunc(ids, func(q any) bool { return q == id })
			return
		}
		for i, x := range ids {
			if x == id {
				ids[i] = to
			}
		}
	}
	if note := Str(step["note"]); note != "" {
		if next == nil {
			return blocked()
		}
		if other := Str(next["note"]); other != "" {
			note += "\n\n" + other
		}
		next["note"] = note
		delete(step, "note")
	}
	refs, _ := reservedStops(d, scene)
	if refs[id] && to == "" {
		return blocked()
	}
	for _, r := range List(d["routes"]) {
		named(Obj(Obj(r)["stops"]), sid)
	}
	for _, b := range List(scene["beats"]) {
		named(Obj(b), "stepIds")
	}
	for _, v := range List(d["protections"]) {
		rule := Obj(v)
		if rule["sceneId"] == sid && rule["stepId"] == id {
			return blocked()
		}
	}
	for _, m := range List(scene["stages"]) {
		point(Obj(m), "stepId")
	}
	for _, sv := range List(d["scenes"]) {
		src := Obj(sv)
		for _, e := range List(src["events"]) {
			ev := Obj(e)
			if src["id"] == sid {
				point(Obj(ev["on"]), "stepId")
			}
			for _, a := range List(ev["actions"]) {
				act := Obj(a)
				if act["type"] == "jump" && (SlideScene(d, Str(act["slideId"])) == sid || !Has(act, "slideId") && src["id"] == sid) {
					point(act, "stepId")
				}
			}
		}
		for _, q := range List(src["views"]) {
			view := Obj(q)
			if view["sceneId"] != sid {
				continue
			}
			table := Obj(view["stages"])
			old := indexOf(List(scene["steps"]), "id", id) + 1
			for k, v := range table {
				if query := List(v); query != nil {
					for j, x := range query {
						if x == id || int(Num(x, -1)) == old {
							found = true
							query[j] = to
						}
					}
				} else if v == id || int(Num(v, -1)) == old {
					found = true
					table[k] = to
				}
			}
		}
	}
	for _, rec := range List(d["recordings"]) {
		for _, v := range List(Obj(rec)["visits"]) {
			visit := Obj(v)
			if visit["sceneId"] != sid {
				continue
			}
			point(visit, "stepId")
			for _, row := range List(visit["events"]) {
				point(Obj(row), "stepId")
			}
		}
	}
	if found && to == "" {
		return blocked()
	}
	return nil
}

// Address a key by the exact authored fraction, independent of any easing.
// Inserting, changing and removing have distinct conflict semantics.
func editPropertyKey(rec, c O) error {
	keys := List(rec["keys"])
	op := Str(c["operation"])
	at := Num(c["key_time"], -1)
	if !(at >= 0 && at <= 1) {
		return issue("INVALID_COMMAND", "/key_time")
	}
	i := slices.IndexFunc(keys, func(k any) bool { return Num(Obj(k)["t"], -1) >= at })
	exists := i >= 0 && Num(Obj(keys[i])["t"], -1) == at
	if (op == "insert_key") == exists || i < 0 {
		return issue("CONFLICT", "/key_time", Str(rec["id"]))
	}
	var row O
	if exists {
		row = Copy(Obj(keys[i]))
		if Has(c, "expected") && !reflect.DeepEqual(row["value"], c["expected"]) {
			return issue("CONFLICT", "/expected", Str(rec["id"]))
		}
	} else {
		row = O{"t": at}
	}
	patch := Obj(c["patch"])
	unset := List(c["unset"])
	if op == "remove_key" {
		if i == 0 || i == len(keys)-1 {
			return issue("MOTION_KEY_TIME", "/key_time")
		}
		if len(patch) > 0 || len(unset) > 0 {
			return issue("INVALID_COMMAND", "/patch")
		}
		rec["keys"] = slices.Delete(keys, i, i+1)
	} else {
		if len(patch) == 0 && len(unset) == 0 || op == "insert_key" && (!Has(patch, "value") || Has(c, "expected")) {
			return issue("INVALID_COMMAND", "/patch")
		}
		for _, v := range unset {
			name := Str(v)
			if name == "" || name == "t" || name == "value" || Has(patch, name) {
				return issue("INVALID_COMMAND", "/unset")
			}
			delete(row, name)
		}
		if Has(patch, "t") && Num(patch["t"], -1) != at {
			return issue("INVALID_COMMAND", "/patch/t")
		}
		maps.Copy(row, patch)
		if exists {
			keys[i] = row
		} else {
			keys = slices.Insert(keys, i, any(row))
		}
		rec["keys"] = keys
	}
	delete(rec, "preset")
	return nil
}
