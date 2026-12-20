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

func TestCopyChildAndAssetsAtStop(t *testing.T) {
	d := sampleBook()
	svg, e := Resource("box.svg", "image/svg+xml", "box", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="1" y="1" width="20" height="20" fill="#ffaa00"/></svg>`))
	if e != nil {
		t.Fatal(e)
	}
	d["assets"] = []any{svg}
	sc := Find(d, "scenes", "s1")
	Obj(sc["base"])["elements"] = []any{
		O{"id": "group", "type": "group", "x": 200., "y": 230., "rotateZ": 15., "scale": 1.25},
		O{"id": "eq", "type": "equation", "source": "a^2+b^2", "parentId": "group", "x": 80., "y": 190., "w": 210., "h": 95.},
		O{"id": "vector", "type": "svg", "assetId": svg["id"], "x": 470., "y": 80., "w": 130., "h": 130.},
	}
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	clip, e := CopyObjects(p, "s1", 0, []string{"eq", "vector"})
	if e != nil {
		t.Fatal(e)
	}
	if len(List(clip["assets"])) != 1 {
		t.Fatal("lost image bytes")
	}
	target := sampleBook()
	old, e := Compile(target)
	if e != nil {
		t.Fatal(e)
	}
	ids, e := PasteObjects(target, old, "s2", 1, "from-step", clip, false)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := Compile(target)
	if e != nil {
		t.Fatal(e)
	}
	now := plan.Book.Scenes["s2"].At(1).S
	first := Definition(Find(target, "scenes", "s2"), ids[0])
	if first["source"] != "a^2+b^2" || first["type"] != "equation" || Has(first, "parentId") {
		t.Fatal("lost editable equation or kept unrelated group")
	}
	if Definition(Find(target, "scenes", "s2"), ids[1])["type"] != "svg" || len(plan.Book.Warnings) > 0 {
		t.Fatal("vector missing")
	}
	pose := p.Book.Scenes["s1"].Base.World("eq")
	pose[3] += 24
	pose[7] += 24
	for j, v := range now.World(ids[0]) {
		if diff := pose[j] - v; diff > 1e-4 || diff < -1e-4 {
			t.Fatal("world transform changed", j, diff)
		}
	}
	if plan.Book.Scenes["s2"].Base.Elements[ids[0]] != nil {
		t.Fatal("appears before insertion")
	}
}
