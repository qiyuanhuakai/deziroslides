package store

import (
	"strings"
	"testing"
)

func returningGrid() (O, O) {
	d := gridBook()
	s := Find(d, "scenes", "s2")
	second := With(gridFixture(), O{"id": "forecast"})
	d["datasets"] = append(List(d["datasets"]), second)
	step := Find(s, "steps", "one")
	change := func(op, source string, at int) O {
		return O{"op_id": op, "action": "update", "targetId": "display", "at": at, "set": O{"datasetId": source}, "anim": O{"type": "morph", "duration": 0}}
	}
	step["ops"] = []any{change("early", "forecast", 50), change("original", "sheet", 300), change("late", "forecast", 500)}
	cmd := O{"type": "edit_grid", "scene_id": "s2", "element_id": "display", "step_id": "one", "op_id": "late", "dataset_id": "forecast", "edits": []any{O{"kind": "set", "row_id": "r1", "column_id": "amount", "value": 9., "expected": 3.}}}
	return d, cmd
}

func TestTimedGridAssignment(t *testing.T) {
	d, cmd := returningGrid()
	if len(DatasetUses(d, "forecast")) != 1 || len(GridBindings(d, "forecast")) != 2 {
		t.Fatal("must count assignments separately")
	}
	db, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	r := db.Read()
	apply := func(c O) error { _, e := db.Commands(r.Revision, []any{c}, true, false); return e }
	for _, bad := range []struct {
		patch O
		want  string
	}{
		{O{}, "SHARED_DATASET"},
		{O{"op_id": "", "mode": "shared"}, "INVALID_COMMAND"},
		{O{"step_id": "two", "mode": "local"}, "NOT_FOUND"},
		{O{"op_id": "original", "mode": "local"}, "NOT_FOUND"},
		{O{"scene_id": "s1", "mode": "local"}, "NOT_FOUND"},
		{O{"element_id": "no", "mode": "local"}, "NOT_FOUND"},
		{O{"mode": "local", "new_dataset_id": "sheet"}, "INVALID_ID"},
		{O{"mode": "shared", "edits": []any{O{"kind": "set", "row_id": "r1", "column_id": "amount", "value": "bad"}}}, "INVALID_CELL"},
	} {
		if e = apply(With(cmd, bad.patch)); e == nil || !strings.Contains(e.Error(), bad.want) || db.Read().Revision != r.Revision {
			t.Fatal("wrong guard", bad.want, e)
		}
	}
	if err := apply(With(cmd, O{"mode": "local", "new_dataset_id": "onlyHere"})); err != nil {
		t.Fatal(err)
	}
	out := db.Read().Doc
	s := Find(out, "scenes", "s2")
	if Definition(s, "display")["datasetId"] != "sheet" || GridValue(Find(out, "datasets", "forecast"), 1, 1) != 3. || GridValue(Find(out, "datasets", "onlyHere"), 1, 1) != 9. {
		t.Fatal("wrong local source")
	}
	if uses := GridBindings(out, "onlyHere"); len(uses) != 1 || uses[0].OpID != "late" {
		t.Fatal(uses)
	}
	if uses := GridBindings(out, "forecast"); len(uses) != 1 || uses[0].OpID != "early" {
		t.Fatal(uses)
	}
	if _, e = db.ManualHistory(false); e != nil || Digest(db.Read().Doc) != Digest(r.Doc) {
		t.Fatal("undo", e)
	}
	if _, e = db.Commands(db.Read().Revision, []any{With(cmd, O{"mode": "shared"})}, true, false); e != nil {
		t.Fatal(e)
	}
	out = db.Read().Doc
	if len(GridBindings(out, "forecast")) != 2 || GridValue(Find(out, "datasets", "forecast"), 1, 1) != 9. {
		t.Fatal("expected a shared edit")
	}
}
func TestTimedGridGuards(t *testing.T) {
	d, cmd := returningGrid()
	ops := List(Find(Find(d, "scenes", "s2"), "steps", "one")["ops"])
	Obj(ops[0])["locked"] = true
	blocked := func(input O, want string) {
		t.Helper()
		if e := ApplyGridEdit(Copy(d), input); e == nil || !strings.Contains(e.Error(), want) {
			t.Fatal(want, e)
		}
	}
	blocked(With(cmd, O{"mode": "shared"}), "READ_ONLY_CELL")
	blocked(With(cmd, O{"mode": "local", "op_id": "early"}), "READ_ONLY_CELL")
	if e := ApplyGridEdit(Copy(d), With(cmd, O{"mode": "local"})); e != nil {
		t.Fatal("local copy should preserve the locked binding", e)
	}
	delete(Obj(ops[0]), "locked")
	// The default X column would be pinned on the original chart and
	// affect intervals using a different source.
	blocked(With(cmd, O{"mode": "local", "edits": []any{O{"kind": "move_column", "column_id": "amount", "to_id": "name"}}}), "GRID_MEMBER_IN_USE")
}
