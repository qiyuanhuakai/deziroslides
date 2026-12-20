package store

import (
	"crypto/sha256"
	"os"
	"reflect"
	"testing"
)

func sampleBook() O {
	d := NewPresentation()
	Obj(List(d["sections"])[0])["slideIds"] = []any{"p1", "p2", "p3"}
	d["slides"] = append(List(d["slides"]), O{"id": "p2", "sceneId": "s2", "transition": O{"type": "morph", "duration": 600}}, O{"id": "p3", "sceneId": "s3"})
	b := tile("A")
	b["continuityId"] = "same"
	a := tile("A")
	a["continuityId"] = "same"
	a["x"] = 222.
	Obj(List(d["scenes"])[0])["base"] = O{"elements": []any{a}}
	d["scenes"] = append(List(d["scenes"]), O{"id": "s2", "base": O{"elements": []any{b}}, "steps": []any{O{"id": "one", "ops": []any{}}, O{"id": "two", "ops": []any{}}}}, O{"id": "s3", "base": O{"elements": []any{}}, "steps": []any{}})
	return d
}

func TestStageDurationIsLocalAndReversible(t *testing.T) {
	d := sampleBook()
	host := Find(d, "scenes", "s2")
	host["views"] = []any{O{"id": "lane", "sceneId": "s3", "stages": O{"a": 0, "b": 0}}}
	host["stages"] = []any{O{"id": "a", "stepId": ""}, O{"id": "b", "stepId": "two", "durationMs": 1600.}}
	orig := Copy(d)
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	a := p.Book.Scenes["s2"]
	if !reflect.DeepEqual(d, orig) || a.At(1).Duration != 0 || a.At(2).Duration != 1600 {
		t.Fatal("source or mapping changed")
	}
	edit := Copy(d)
	Find(Find(edit, "scenes", "s2"), "stages", "b")["durationMs"] = 200.
	updated, err := recompile(edit, p)
	if err != nil {
		t.Fatal(err)
	}
	if a.At(2).Duration != 1600 || updated.Book.Scenes["s2"].At(2).Duration != 200 {
		t.Fatal("stage edits must invalidate only the new timeline")
	}
	Find(Find(edit, "scenes", "s2"), "stages", "b")["durationMs"] = -1.
	if _, err := Compile(edit); err == nil {
		t.Fatal("negative duration")
	}
}

func TestInMemoryMigration(t *testing.T) {
	file := "../../examples/traversal.deziro.json"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	before := sha256.Sum256(raw)
	src, _ := Parse(raw)
	src["x-extra"] = O{"mode": "demo"}
	p, err := Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Migrate(src)
	if err != nil {
		t.Fatal(err)
	}
	root, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	local, err := root.Local("", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(local.Base, p.Base) || !reflect.DeepEqual(local.Steps, p.Steps) || !reflect.DeepEqual(local.Doc["steps"], p.Doc["steps"]) {
		t.Fatal("legacy states, camera, timings or notes changed")
	}
	if !reflect.DeepEqual(d["x-extra"], src["x-extra"]) || src["schemaVersion"] != "1.0.0" {
		t.Fatal("data changed")
	}
	after, _ := os.ReadFile(file)
	if before != sha256.Sum256(after) {
		t.Fatal("migration modified source")
	}
	d["schemaVersion"] = "3.0.0"
	if _, e := Migrate(d); e == nil || e.(*Problem).Code != "READ_ONLY_VERSION" {
		t.Fatal(e)
	}
}

func TestBookRoute(t *testing.T) {
	d := sampleBook()
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	var route []string
	for i, s := range p.Stops {
		route = append(route, s.SlideID+"/"+s.StepID)
		if p.Index(p.ID(i)) != i {
			t.Fatal(p.ID(i))
		}
	}
	if !reflect.DeepEqual(route, []string{"p1/", "p2/", "p2/one", "p2/two", "p3/"}) || p.Locate("p3", 0) != 4 || p.Steps[0].Duration != 600 {
		t.Fatal(route)
	}
	if p.At(0).S.Elements["A"]["x"] != 222. || p.At(1).S.Elements["A"]["x"] != 10. {
		t.Fatal("scene leaked")
	}
	Find(d, "slides", "p2")["hidden"] = true
	d["routes"] = []any{O{"id": "custom", "slideIds": []any{"p2", "p3", "p2"}}}
	p, err = Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Stops) != 2 || p.Stops[1].Number != 3 {
		t.Fatal(p.Stops)
	}
	q, err := p.Route("custom", false)
	if err != nil || len(q.Stops) != 7 || q.Stops[0].SceneID != "s2" || q.Stops[4].Key == q.Stops[0].Key {
		t.Fatal(err, q.Stops)
	}
}

func TestBookDiagnostics(t *testing.T) {
	for code, change := range map[string]func(O){
		"SHARED_ROOT":          func(d O) { Find(d, "slides", "p2")["sceneId"] = "s1" },
		"DUPLICATE_MEMBERSHIP": func(d O) { Find(d, "sections", "sec1")["slideIds"] = []any{"p1", "p3", "p3"} },
		"UNASSIGNED_SLIDE":     func(d O) { Find(d, "sections", "sec1")["slideIds"] = []any{"p1", "p3"} },
		"DANGLING_SLIDE":       func(d O) { Find(d, "sections", "sec1")["slideIds"] = []any{"bad"} },
		"DUPLICATE_CONTINUITY": func(d O) {
			b := Obj(Find(d, "scenes", "s1")["base"])
			o := tile("C")
			o["continuityId"] = "same"
			b["elements"] = append(List(b["elements"]), o)
		},
		"SCENE_CYCLE": func(d O) {
			Find(d, "scenes", "s1")["events"] = []any{O{"id": "cycle", "on": O{"type": "activate", "elementId": "A"}, "actions": []any{O{"type": "openScene", "sceneId": "s1"}}}}
		},
		"BINDING_CYCLE": func(d O) {
			Find(d, "scenes", "s1")["bindings"] = []any{O{"targetId": "A", "property": "x", "expr": O{"ref": "A.y"}}, O{"targetId": "A", "property": "y", "expr": O{"ref": "A.x"}}}
		},
		"CORRUPT_ASSET": func(d O) {
			d["assets"] = []any{O{"id": "a", "mediaType": "image/png", "digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "data": "AA=="}}
		},
		"STAGE_CONFLICT": func(d O) {
			Find(d, "scenes", "s1")["views"] = []any{O{"id": "v", "sceneId": "s2", "stages": O{"missing": []any{0, 5}}}}
		},
	} {
		t.Run(code, func(t *testing.T) {
			d := sampleBook()
			change(d)
			_, err := Compile(d)
			if err == nil || err.(*Problem).Code != code {
				t.Fatalf("expected %s, got %v", code, err)
			}
		})
	}
}
