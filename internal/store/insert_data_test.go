package store

import (
	"path/filepath"
	"testing"
)

// One package combines the dependency classes that are easy to miss when
// pasting an interactive scene into another book that already has its IDs.
func TestInsertLinkedSceneTwice(t *testing.T) {
	demo, err := OpenProject(filepath.Join("..", "..", "examples", "explore.deziro.json"), true)
	if err != nil {
		t.Fatal(err)
	}
	d := Copy(demo.Doc)
	d["datasets"] = []any{O{"id": "measure", "columns": []any{O{"id": "amount", "title": "Value"}}, "rows": []any{O{"id": "first", "values": O{"amount": 5.}}}}}
	d["variables"] = []any{O{"id": "threshold", "type": "number", "initial": 7.}}
	root := Find(d, "scenes", "root")
	base := Obj(root["base"])
	a, b := tile("a"), tile("b")
	a["parentId"] = "group"
	b["parentId"] = "group"
	b["x"] = 220.
	a["continuityId"] = "peer"
	base["elements"] = append(List(base["elements"]),
		O{"id": "group", "type": "group", "x": 140., "y": 70.}, a, b,
		O{"type": "edge", "id": "join", "from": "a", "to": "b"},
		O{"id": "bars", "type": "chart", "x": 5., "y": 15., "w": 250., "h": 95., "datasetId": "measure", "data": O{"chartType": "bar", "emphasis": []any{"first"}, "itemOpacity": O{"first": .6}}})
	root["bindings"] = append(List(root["bindings"]),
		O{"targetId": "camera", "property": "target", "expr": "dot"},
		O{"targetId": "bars", "property": "data", "rowId": "first", "columnId": "amount", "expr": O{"var": "threshold"}},
		O{"targetId": "tag", "property": "text", "expr": O{"datasetId": "measure", "rowId": "first", "columnId": "amount"}})
	plan, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := Extract(plan, Selection{SceneID: "root"})
	if e != nil {
		t.Fatal(e)
	}
	pkg := saveBundle(t, bundle)
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	start := s.Read()
	opt := InsertOptions{Mode: "page"}
	if _, e := s.InsertPackage(start.Revision, true, pkg, opt); e != nil || s.Read() != start {
		t.Fatal("preview changed target", e)
	}
	prior := start
	seen := map[string]bool{}
	distinct := func(id string) {
		t.Helper()
		if id == "" || seen[id] {
			t.Fatalf("reused or missing id %q", id)
		}
		seen[id] = true
	}
	for i := range 2 {
		saved := s.Read()
		result, e := s.InsertPackage(saved.Revision, false, pkg, opt)
		if e != nil {
			t.Fatal(e)
		}
		now := s.Read()
		page := now.Book.Get("scenes", result.SceneID)
		distinct(result.SceneID)
		distinct(result.SlideID)
		var chart, edge O
		for _, el := range allObjects(page) {
			distinct(Str(el["id"]))
			if el["type"] == "edge" {
				edge = el
			}
			if el["type"] == "chart" {
				chart = el
			}
		}
		x := Definition(page, Str(edge["from"]))
		y := Definition(page, Str(edge["to"]))
		if Str(x["parentId"]) == "" || x["parentId"] != y["parentId"] || Definition(page, Str(x["parentId"]))["type"] != "group" {
			t.Fatal("broken connector")
		}
		distinct(Str(x["continuityId"]))
		id := Str(chart["datasetId"])
		distinct(id)
		row := Str(Obj(List(Find(now.Doc, "datasets", id)["rows"])[0])["id"])
		distinct(row)
		cfg := Obj(chart["data"])
		if List(cfg["emphasis"])[0] != row || Obj(cfg["itemOpacity"])[row] != .6 {
			t.Fatal("item appearance lost")
		}
		bindings := List(page["bindings"])
		camera := Str(Obj(bindings[1])["expr"])
		op := Obj(List(Obj(List(page["steps"])[0])["ops"])[0])
		if camera == "" || op["targetId"] != camera || Definition(page, camera) == nil {
			t.Fatal("camera and animation targets diverged")
		}
		global := Str(Obj(Obj(bindings[2])["expr"])["var"])
		distinct(global)
		if Find(now.Doc, "variables", global) == nil || Obj(bindings[2])["rowId"] != row || Obj(Obj(bindings[3])["expr"])["rowId"] != row {
			t.Fatal("broken variable or dataset binding")
		}
		ev := Obj(List(page["events"])[0])
		local := Str(Obj(ev["when"])["var"])
		distinct(local)
		if Find(page, "variables", local) == nil {
			t.Fatal("missing local variable")
		}
		target := Str(Obj(List(ev["actions"])[0])["sceneId"])
		distinct(target)
		if Find(now.Doc, "scenes", target) == nil {
			t.Fatal("missing child")
		}
		if _, e := now.Plan.Playback(false); e != nil {
			t.Fatal(e)
		}
		if i == 1 && (!s.History(false) || s.Read().Plan != prior.Plan) {
			t.Fatal("undo changed the first instance")
		}
		prior = now
	}
}
