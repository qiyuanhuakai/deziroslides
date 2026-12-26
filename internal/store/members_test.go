package store

import (
	"reflect"
	"strings"
	"testing"
)

func memberFixture() O {
	d := sampleBook()
	sc := Find(d, "scenes", "s1")
	Obj(sc["base"])["elements"] = []any{tile("A"), tile("B"), tile("C"), tile("label")}
	sc["steps"] = []any{O{"id": "show", "ops": []any{}}}
	sc["relations"] = []any{O{"id": "follows", "type": "follow", "sourceId": "B", "targetId": "label", "params": O{"dy": 15.}}}
	return d
}
func TestMemberReflow(t *testing.T) {
	s, e := New(memberFixture(), "")
	if e != nil {
		t.Fatal(e)
	}
	cmd := O{"type": "sync_members", "scene_id": "s1", "members": []any{O{"id": "A"}, O{"id": "B"}, O{"id": "C"}, O{"id": "D", "copy_from": "C"}}, "step_id": "show", "stagger_ms": 50., "columns": 2., "gap": 10.}
	edit := func() {
		t.Helper()
		if _, e = s.ManualCommands(s.Read().Revision, []any{cmd}, false); e != nil {
			t.Fatal(e)
		}
	}
	edit()
	before := s.Read()
	cmd["anchor_id"] = "A"
	cmd["members"] = []any{O{"id": "B"}, O{"id": "D"}, O{"id": "A"}, O{"id": "C"}, O{"id": "E", "copy_from": "D"}}
	cmd["columns"] = 3.
	delete(cmd, "step_id")
	edit()
	sc := Find(s.Read().Doc, "scenes", "s1")
	r := List(sc["relations"])
	if len(r) != 5 || Find(sc, "relations", "follows")["sourceId"] != "B" || Definition(sc, "B")["x"] != 10. {
		t.Fatal(r)
	}
	for _, rr := range r {
		a := Obj(rr)
		if a["targetId"] == "E" && (a["sourceId"] != "B" || Obj(a["params"])["index"] != 4. || Obj(a["params"])["columns"] != 3.) {
			t.Fatal(rr)
		}
	}
	anim := Obj(List(Find(sc, "steps", "show")["motion"])[0])
	if !reflect.DeepEqual(anim["targets"], []any{"B", "D", "A", "C", "E"}) || anim["durationMs"] != 480. {
		t.Fatal(anim)
	}
	if !s.History(false) || s.Read().Plan != before.Plan || !s.History(true) {
		t.Fatal("bad history")
	}
	cmd["anchor_id"] = "B"
	cmd["members"] = []any{O{"id": "B"}, O{"id": "A"}, O{"id": "C"}}
	cmd["remove_ids"] = []any{"D"}
	edit()
	sc = Find(s.Read().Doc, "scenes", "s1")
	if Definition(sc, "D") != nil || Definition(sc, "E")["x"] != 100. || Definition(sc, "E")["y"] != 84. {
		t.Fatal(sc)
	}
	cmd["members"] = []any{O{"id": "C"}, O{"id": "A"}}
	cmd["remove_ids"] = []any{"B"}
	before = s.Read()
	if _, e = s.ManualCommands(before.Revision, []any{cmd}, false); e == nil || !strings.Contains(e.Error(), "DANGLING_RELATION") || s.Read().Plan != before.Plan {
		t.Fatal("silent deletion", e)
	}
}
func TestMemberProtection(t *testing.T) {
	d := memberFixture()
	d["protections"] = []any{O{"id": "protected", "sceneId": "s1", "elementId": "label", "property": "layout", "level": "locked"}}
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	before := s.Read()
	c := O{"type": "sync_members", "scene_id": "s1", "members": []any{O{"id": "A"}, O{"id": "B"}}}
	if _, e = s.Commands(before.Revision, []any{c}, false, false); e == nil || !strings.Contains(e.Error(), "PROTECTED_FIELD") || s.Read().Plan != before.Plan {
		t.Fatal(e)
	}
}
