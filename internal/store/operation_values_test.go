package store

import "testing"

func TestOperationValues(t *testing.T) {
	doc, scene := motionFixture()
	op := O{"op_id": "earlier", "action": "update", "targetId": "a", "at": 200., "set": O{"x": 18., "style": O{"bg": "#349df0", "strokeWidth": 2.}}, "anim": O{"type": "morph", "duration": 0.}, "x-custom": "kept"}
	later := O{"op_id": "later", "action": "update", "targetId": "a", "at": "<<", "set": O{"x": 58.}, "anim": O{"type": "morph", "duration": 0.}}
	scene["steps"] = []any{O{"id": "s", "ops": []any{op, later}}}
	change := func(patch O) error {
		return editTimeline(doc, scene, O{"step_id": "s", "operation": "patch_values", "op_id": "earlier", "patch": patch})
	}
	prev := Digest(scene)
	for _, p := range []O{nil, {}, {"op_id": "other"}, {"style": O{}}, {"style.bg": "#123456"}, {"x": "42"}, {"x": 32., "style": O{"bad": true}}, {"style": O{"strokeWidth": nil}}, {"y": 400.}, {"targetId": "b"}, {"at": 8.}} {
		if change(p) == nil || Digest(scene) != prev {
			t.Fatal("invalid value changed source", p)
		}
	}
	op["locked"] = true
	if change(O{"x": 42.}) == nil {
		t.Fatal("changed locked operation")
	}
	delete(op, "locked")
	if err := change(O{"x": 42., "style": O{"bg": "#153fa8"}}); err != nil {
		t.Fatal(err)
	}
	next, err := Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	values := OperationValues(op)
	if values["x"] != 42. || values["style.strokeWidth"] != 2. || values["style.bg"] != "#153fa8" || op["x-custom"] != "kept" || later["at"] != "<<" || next.Steps[0].S.Elements["a"]["x"] != 58. || next.Steps[0].Tracks[1].Start != 200 {
		t.Fatal(values, op, later)
	}
}
func TestOperationValuesKinds(t *testing.T) {
	for _, tt := range []struct {
		op, patch O
		key       string
		want      any
	}{
		{O{"action": "create", "element": O{"id": "b", "content": "Title", "style": O{"fontSize": 23.}}}, O{"content": "New"}, "content", "New"},
		{O{"action": "camera", "to": O{"zoom": 1.}}, O{"zoom": 2.}, "zoom", 2.},
		{O{"action": "hide"}, O{"visible": true}, "visible", true},
		{O{"action": "show"}, O{"visible": false}, "visible", false},
	} {
		if err := patchOperationValues(tt.op, tt.patch); err != nil || OperationValues(tt.op)[tt.key] != tt.want {
			t.Fatal(err, tt)
		}
	}
}
