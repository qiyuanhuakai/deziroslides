package store

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

func TestNumericProjectionSharesOnlyImmutableUpdates(t *testing.T) {
	pos := O{"action": "update", "set": O{"x": 12, "opacity": .2}}
	image := O{"action": "create", "element": O{"type": "image", "x-assetId": "cover"}}
	patch := O{"action": "update", "set": O{"x-planeId": "world", "style": O{"fill": "red"}}}
	input := []any{pos, image, patch}
	out := List(projectOps(input))
	if !sameMap(Obj(input[0]), Obj(out[0])) {
		t.Fatal("copied numeric update")
	}
	LowerObject(Obj(Obj(out[1])["element"]))
	outPatch := Obj(Obj(out[2])["set"])
	LowerObject(outPatch)
	Obj(outPatch["style"])["fill"] = "blue"
	out[0] = nil
	if Obj(input[0]) == nil || Obj(image["element"])["type"] != "image" || Obj(patch["set"])["parentId"] != nil || Obj(Obj(patch["set"])["style"])["fill"] != "red" {
		t.Fatal("projection mutated source")
	}
}

func TestPermanentPoseDoesNotAliasTransientOverride(t *testing.T) {
	obj := O{"id": "x", "x": 1, "y": 2, "style": O{"fill": "red"}}
	base := State{Order: []string{"x"}, Elements: map[string]O{"x": obj}}
	step := Step{P: base.fork(), S: base.fork()}
	edit := func(patch O, temp bool) {
		t.Helper()
		if err := step.finish(&Track{ID: "x", Action: "update", Patch: patch, Temp: temp}); err != nil {
			t.Fatal(err)
		}
	}
	edit(O{"x": 3}, false)
	if !sameMap(step.S.get("x"), step.P.get("x")) || obj["x"] != 1 {
		t.Fatal("permanent edit did not share its new snapshot")
	}
	edit(O{"y": 9, "style": O{"fill": "green"}}, true)
	edit(O{"x": 4}, false)
	a, b := step.P.get("x"), step.S.get("x")
	if sameMap(a, b) || a["x"] != 4 || b["x"] != 4 || a["y"] != 2 || b["y"] != 9 || Obj(a["style"])["fill"] != "red" || Obj(b["style"])["fill"] != "green" {
		t.Fatal(a, b)
	}
}

func TestPlaybackStartFiltersCompilerSnapshots(t *testing.T) {
	style := O{"fill": "red", "x-internal": "editing", "token": "private"}
	s := State{Camera: O{"zoom": 1, "x-local": "hidden"}, Order: []string{"a"}, Elements: map[string]O{"a": {"style": style, "comment": "private"}}}
	plan := Plan{Steps: []Step{{S: s}}}
	next := plan.PlaybackStart(1)
	a := next.Elements["a"]
	if next.Camera["x-local"] != nil || a["comment"] != nil || len(Obj(a["style"])) != 1 || Obj(a["style"])["fill"] != "red" {
		t.Fatal("editor metadata leaked", next)
	}
	if len(style) != 3 || s.Camera["x-local"] != "hidden" {
		t.Fatal("modified authoring snapshots")
	}
}

func TestLocalEditPreservesDependencyOrderAndChecksExternalViews(t *testing.T) {
	doc := sampleBook()
	src := Find(doc, "scenes", "s1")
	src["views"] = []any{O{"id": "lane", "sceneId": "s2", "stages": O{"a": "two"}}}
	src["stages"] = []any{O{"id": "a", "stepId": ""}}
	other := Find(doc, "scenes", "s3")
	other["views"] = []any{O{"id": "lane", "sceneId": "s2"}}
	prev, err := Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	// Reorder the raw records. Both untouched scenes point at s2.
	next := maps.Clone(doc)
	changed := Copy(Find(doc, "scenes", "s2"))
	Obj(List(Obj(changed["base"])["elements"])[0])["x"] = 39.
	next["scenes"] = []any{other, changed, src}
	a, err := recompile(next, prev)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compile(next)
	if err != nil || !reflect.DeepEqual(a.Book.reverse, b.Book.reverse) {
		t.Fatal(err, "stale reverse graph", a.Book.reverse)
	}
	if !reflect.DeepEqual(prev.Book.reverse, dependencyGraph(doc, nil)) {
		t.Fatal("overwrote prior graph")
	}
	if a.Book.Scenes["s1"] != prev.Book.Scenes["s1"] {
		t.Fatal("test did not reuse view host")
	}

	// Removing a step named by an unchanged host must still fail.
	missing := Copy(changed)
	missing["steps"] = List(missing["steps"])[:1]
	next["scenes"] = []any{other, missing, src}
	if _, err = recompile(next, prev); err == nil {
		t.Fatal("accepted dangling view stage")
	}
	// The old edge cannot survive a change in a view's target.
	moved := Copy(other)
	Obj(List(moved["views"])[0])["sceneId"] = "s1"
	next["scenes"] = []any{moved, changed, src}
	a, err = recompile(next, prev)
	if err != nil || !reflect.DeepEqual(a.Book.reverse, dependencyGraph(next, nil)) {
		t.Fatal("changed dependency not reindexed", err)
	}
}

func TestLocalEditRechecksExternalBindingInputs(t *testing.T) {
	d := sampleBook()
	d["variables"] = []any{O{"id": "width", "type": "number", "initial": 6}}
	d["datasets"] = []any{O{"id": "grid", "columns": []any{O{"id": "x"}, O{"id": "y"}}, "rows": []any{O{"id": "r", "values": O{"x": 2., "y": 4.}}}}}
	scene := Find(d, "scenes", "s1")
	scene["bindings"] = []any{
		O{"targetId": "A", "property": "text", "expr": O{"datasetId": "grid", "rowId": "r", "columnId": "x"}},
		O{"targetId": "A", "property": "w", "expr": O{"var": "width"}},
	}
	prev, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	// Editing another scene can keep all of s1, including its inputs.
	next := maps.Clone(d)
	changed := Copy(Find(d, "scenes", "s2"))
	Obj(List(Obj(changed["base"])["elements"])[0])["x"] = 37.
	next["scenes"] = []any{scene, changed, Find(d, "scenes", "s3")}
	n, err := recompile(next, prev)
	if err != nil || n.Book.Scenes["s1"] != prev.Book.Scenes["s1"] {
		t.Fatal("expected unchanged binding host", err)
	}
	check := func(field, code string, items []any) {
		t.Helper()
		q := maps.Clone(next)
		q[field] = items
		_, err := recompile(q, n)
		if err == nil || !strings.Contains(err.Error(), code) {
			t.Fatalf("%s accepted changed binding inputs, want %s, got %v", field, code, err)
		}
	}
	check("variables", "DANGLING_VARIABLE", []any{})
	check("datasets", "DANGLING_DATASET", []any{})
	check("datasets", "DANGLING_FIELD", []any{O{"id": "grid", "columns": []any{O{"id": "y"}}, "rows": []any{O{"id": "r", "values": O{"y": 4.}}}}})
	bad := Copy(scene)
	Obj(List(bad["bindings"])[1])["expr"] = O{"var": "other"}
	check("scenes", "DANGLING_VARIABLE", []any{bad, changed, Find(d, "scenes", "s3")})
}
