package store

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func tile(id string) O {
	return O{"type": "shape", "id": id, "shape": "rect", "x": 10., "y": 10., "w": 80., "h": 64.}
}

func TestInvalidReferencesRollback(t *testing.T) {
	d := Blank()
	kid := tile("a")
	kid["parentId"] = "root"
	Obj(d["base"])["elements"] = []any{O{"type": "group", "id": "root", "x": 0., "y": 0.}, kid}
	d["steps"] = []any{
		O{"id": "nodes", "ops": []any{O{"op_id": "new", "action": "create", "element": tile("b")}}},
		O{"id": "edges", "ops": []any{O{"op_id": "link", "action": "create", "element": O{"id": "wire", "type": "edge", "from": "a", "to": "b"}}}},
	}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	first := s.Read()
	for name, mutate := range map[string]func(O){
		"edge before endpoint": func(d O) {
			steps := List(d["steps"])
			Obj(steps[0])["ops"] = append(List(Obj(steps[1])["ops"]), List(Obj(steps[0])["ops"])...)
			d["steps"] = steps[:1]
		},
		"group with children": func(d O) {
			Obj(List(d["steps"])[0])["ops"] = []any{O{"op_id": "erase", "action": "delete", "targetId": "root"}}
		},
		"bad reorder": func(d O) { steps := List(d["steps"]); steps[0], steps[1] = steps[1], steps[0] },
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.Change(first.Revision, false, func(doc O, _ *Plan) error { mutate(doc); return nil })
			var p *Problem
			if !errors.As(err, &p) || p.Code != "DANGLING_REFERENCE" || p.Path == "" || len(p.IDs) < 2 {
				t.Fatal(err)
			}
			if got := s.Read(); got != first {
				t.Fatal("failed edit changed document or history")
			}
		})
	}
}
func TestEditLateEntranceAndFlip(t *testing.T) {
	d := Blank()
	el := tile("card")
	el["rotateX"] = 22.
	d["steps"] = []any{O{"id": "late", "ops": []any{O{"op_id": "enter", "action": "create", "at": 200., "element": el, "anim": O{"type": "fade"}}}}}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	edit := func(scope string, fn func(Edit) error) {
		_, err := s.Change(s.Read().Revision, false, func(doc O, p *Plan) error {
			return fn(Edit{Doc: doc, Plan: p, I: 1, Scope: scope, IDs: []string{"card"}})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	edit("from-step", func(e Edit) error { return e.Patch("card", O{"x": 81.}, true) })
	r := s.Read()
	if len(r.At(1).Tracks) != 1 || r.At(1).P.Elements["card"]["x"] != 81. || Obj(Definition(r.Doc, "card")["meta"])["lockedLayout"] != true {
		t.Fatal("editing newly inserted node")
	}
	edit("step-only", func(e Edit) error { return e.Patch("card", O{"opacity": 0.4}, false) })
	if st := s.Read().At(1); st.Tracks[1].Start != 200 || Has(st.P.Elements["card"], "opacity") || st.S.Elements["card"]["opacity"] != 0.4 {
		t.Fatal("temporary entrance edit")
	}
	edit("from-step", func(e Edit) error { e.Effect("flip3d"); return nil })
	edit("from-step", func(e Edit) error { return e.EditOp(2, "axis", "X") })
	got := s.Read().At(1).S.Elements["card"]
	if got["rotateX"] != 202. || Has(got, "rotateY") {
		t.Fatal(got)
	}
	if !s.History(false) || s.Read().At(1).S.Elements["card"]["rotateY"] != 180. {
		t.Fatal("undo axis")
	}
}
func TestSavedProject(t *testing.T) {
	d, e := Parse(read(t, "../../examples/traversal.deziro.json"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Change(s.Read().Revision, false, func(d O, _ *Plan) error {
		Obj(d["meta"])["x-author"] = "测试 / Ω"
		Obj(List(d["steps"])[0])["note"] = "**A** ➜ B"
		return nil
	})
	if e != nil || !s.Read().Dirty {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "示例.deziro.json")
	if e = s.Save(path); e != nil {
		t.Fatal(e)
	}
	saved := s.Read()
	if saved.Dirty || saved.Path != path {
		t.Fatal("save marker")
	}
	doc, e := Parse(read(t, path))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Load(doc, path); e != nil {
		t.Fatal(e)
	}
	r := s.Read()
	if !reflect.DeepEqual(saved.Plan, r.Plan) || r.Revision <= saved.Revision || r.Undo || r.Redo {
		t.Fatal("round trip lost state")
	}
}
