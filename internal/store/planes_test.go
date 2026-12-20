package store

import (
	"math"
	"reflect"
	"testing"
)

func TestPlanePoseAndTransactions(t *testing.T) {
	d := NewPresentation()
	s := Find(d, "scenes", "s1")
	body := tile("body")
	body["rotateY"] = 36.
	body["z"] = 18.
	Obj(s["base"])["elements"] = []any{body, tile("other")}
	s["planes"] = []any{O{"id": "front", "x": 42., "y": 14., "z": 55., "scale": 1.3, "rotateX": 23., "rotateZ": -47., "pivotX": 250., "pivotY": 211.}}
	db, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	start := db.Read()
	check := func(state State) {
		t.Helper()
		for _, key := range []string{"body", "other"} {
			old := start.Base.World(key)
			for k, v := range state.World(key) {
				if math.Abs(v-old[k]) > 1e-4 {
					t.Fatalf("pose %s [%d] %g != %g", key, k, old[k], v)
				}
			}
		}
	}
	command := O{"type": "assign_plane", "scene_id": "s1", "element_ids": []any{"body", "other"}, "plane_id": "front"}
	if _, err := db.Commands(start.Revision, []any{command}, true, false); err != nil {
		t.Fatal(err)
	}
	now := db.Read()
	check(now.Base)
	if now.Base.Elements["body"]["parentId"] != "front" {
		t.Fatal(now.Base)
	}
	candidate := Copy(now.Doc)
	err := EditLocal(candidate, "p1", "", func(local O) error {
		ed := Edit{Doc: local, Plan: now.Book.Scenes["s1"], IDs: []string{"body", "other"}}
		_, err := ed.Group(false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	after, e := Compile(candidate)
	if e != nil {
		t.Fatal(e)
	}
	check(after.Base)
	if after.Base.Elements[Str(after.Base.Elements["body"]["parentId"])]["parentId"] != "front" {
		t.Fatal("group no longer belongs to plane")
	}
	if err := EditLocal(candidate, "p1", "", func(local O) error {
		return (Edit{Doc: local, Plan: after.Book.Scenes["s1"]}).Patch("front", O{"x": 72.}, true)
	}); err != nil {
		t.Fatal(err)
	}
	moved, e := Compile(candidate)
	if e != nil {
		t.Fatal(e)
	}
	if math.Abs(moved.Base.World("body")[3]-start.Base.World("body")[3]-30) > 1e-4 {
		t.Fatal("plane did not move selection")
	}
	delete(command, "plane_id")
	if _, err := db.Commands(now.Revision, []any{command}, true, false); err != nil {
		t.Fatal(err)
	}
	check(db.Read().Base)
	if !db.History(false) || !db.History(false) || !reflect.DeepEqual(db.Read().Doc, d) {
		t.Fatal("plane undo")
	}
}
