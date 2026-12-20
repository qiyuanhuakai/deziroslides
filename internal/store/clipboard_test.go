package store

import "testing"

func TestDuplicateGroup(t *testing.T) {
	d := Blank()
	a, b := tile("a"), tile("b")
	a["parentId"], b["parentId"] = "grp", "grp"
	Obj(d["base"])["elements"] = []any{a, O{"id": "edge", "type": "edge", "from": "a", "to": "b"}, b, O{"type": "group", "id": "grp", "x": 9., "y": 14.}}
	d["steps"] = []any{O{"id": "s", "ops": []any{}}}
	for _, scope := range []string{"global", "from-step"} {
		s, err := New(d, "")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		_, err = s.Change(s.Read().Revision, false, func(doc O, p *Plan) error {
			var e error
			ids, e = Edit{Doc: doc, Plan: p, I: 1, Scope: scope}.Paste(p.Base.SelectionObjects([]string{"grp", "a"}))
			return e
		})
		if err != nil || len(ids) != 1 {
			t.Fatal(scope, err, ids)
		}
		st := s.Read().At(1).S
		if len(st.Elements) != 8 || st.Elements[ids[0]]["x"] != 33. {
			t.Fatal(st)
		}
		for _, o := range st.Elements {
			if o["type"] == "edge" && o["id"] != "edge" {
				for _, key := range []string{"from", "to"} {
					node := st.Elements[Str(o[key])]
					if node["parentId"] != ids[0] || node["x"] != 10. {
						t.Fatal(node)
					}
				}
			}
		}
		s.History(false)
		if len(s.Read().At(1).S.Elements) != 4 {
			t.Fatal("copy was not atomic")
		}
	}
}
