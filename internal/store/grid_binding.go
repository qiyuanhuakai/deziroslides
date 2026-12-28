package store

import (
	"reflect"
	"slices"
)

// GridBinding is an authored assignment, not merely a consumer. A chart
// can return to the same dataset several times in a single step.
type GridBinding struct {
	DatasetUse
	StepID, OpID string
	update       bool
}

func GridBindings(doc O, id string) []GridBinding {
	var result []GridBinding
	if id == "" {
		return nil
	}
	add := func(sid, key string, row, step, op O) {
		if row["datasetId"] != id {
			return
		}
		locked := GridReadOnly(row) || GridReadOnly(step) || GridReadOnly(op) || row["x-locked"] == true
		result = append(result, GridBinding{DatasetUse{sid, key, locked}, Str(step["id"]), Str(op["op_id"]), op["action"] == "update"})
	}
	for _, raw := range List(doc["scenes"]) {
		scene := Obj(raw)
		sid := Str(scene["id"])
		for _, v := range List(Obj(scene["base"])["elements"]) {
			el := Obj(v)
			add(sid, Str(el["id"]), el, nil, nil)
		}
		for _, v := range List(scene["steps"]) {
			step := Obj(v)
			for _, rawOp := range List(step["ops"]) {
				op := Obj(rawOp)
				if el := Obj(op["element"]); el != nil {
					add(sid, Str(el["id"]), el, step, op)
				}
				add(sid, Str(op["targetId"]), Obj(op["set"]), step, op)
			}
		}
	}
	for _, collection := range []string{"masters", "components", "layouts"} {
		for _, v := range List(doc[collection]) {
			record := Obj(v)
			walkFields(record, func(o O, k, kind string) {
				if kind == "datasets" && Str(o[k]) == id {
					add(collection+"/"+Str(record["id"]), Str(o["id"]), O{"datasetId": id, "readOnly": true}, nil, nil)
				}
			})
		}
	}
	return result
}

func (ref GridBinding) matches(scene string, cmd O) bool {
	if ref.Scene != scene || ref.Element != cmd["element_id"] {
		return false
	}
	if !Has(cmd, "op_id") {
		return !ref.update
	}
	return ref.OpID == cmd["op_id"] && ref.StepID == cmd["step_id"]
}

// Resolve an explicit operation even when its dataset happens to equal
// the original one. A stale or partial address must not fall back to base.
func gridSourceRecord(scene, cmd, element O) (O, error) {
	if !Has(cmd, "step_id") && !Has(cmd, "op_id") {
		return element, nil
	}
	stepID, opID := Str(cmd["step_id"]), Str(cmd["op_id"])
	if stepID == "" || opID == "" {
		return nil, issue("INVALID_COMMAND", "/op_id")
	}
	step := Find(scene, "steps", stepID)
	for _, v := range List(step["ops"]) {
		op := Obj(v)
		if op["op_id"] != opID {
			continue
		}
		var row O
		switch op["action"] {
		case "create":
			if src := Obj(op["element"]); src["id"] == cmd["element_id"] {
				row = src
			}
		case "update":
			if op["targetId"] == cmd["element_id"] {
				row = Obj(op["set"])
			}
		}
		if row == nil {
			break
		}
		if GridReadOnly(op) || GridReadOnly(step) || GridReadOnly(row) || row["x-locked"] == true {
			return nil, issue("READ_ONLY_CELL", "/op_id", opID)
		}
		return row, nil
	}
	return nil, issue("NOT_FOUND", "/op_id", opID)
}

// A switch can share a table's dimensions or an indexed animation with
// another dataset. Never remap those indices for just one interval.
func gridStructureChanged(a, b O) bool {
	for _, k := range []string{"rows", "columns"} {
		if !slices.EqualFunc(List(a[k]), List(b[k]), func(a, b any) bool { return Obj(a)["id"] == Obj(b)["id"] }) {
			return true
		}
	}
	return false
}

func gridRemap(scene, source, before, after O, local bool) error {
	if !gridStructureChanged(before, after) {
		return nil
	}
	id := Str(source["id"])
	sharedLayout := source["datasetId"] != before["id"]
	for _, s := range List(scene["steps"]) {
		for _, v := range List(Obj(s)["ops"]) {
			o := Obj(v)
			set := Obj(o["set"])
			if o["targetId"] == id && (Has(set, "data") || Has(set, "datasetId") && (local || set["datasetId"] != before["id"])) {
				sharedLayout = true
			}
		}
	}
	if !sharedLayout {
		return remapGridMembers(scene, source, before, after)
	}
	scratch := Copy(scene)
	if err := remapGridMembers(scratch, Definition(scratch, id), before, after); err != nil {
		return err
	}
	if !reflect.DeepEqual(scratch, scene) {
		return issue("GRID_MEMBER_IN_USE", "/datasetId", id)
	}
	return nil
}

// ApplyGridEdit applies a validated grid edit to the caller's transaction.
// The editor may then patch a related label or cell style at the same time.
func ApplyGridEdit(d, cmd O) error {
	return editGridCommand(d, cmd, Str(cmd["scene_id"]), func(string) {})
}
