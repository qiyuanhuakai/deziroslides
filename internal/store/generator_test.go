package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGeneratorFamiliesAndBounds(t *testing.T) {
	for _, kind := range []string{"bars", "repeat", "grid", "graph", "field", "curve"} {
		t.Run(kind, func(t *testing.T) {
			rule := O{"kind": kind, "series": O{"count": 24., "start": -1., "step": .1}, "params": O{"s": 2.}, "map": "s*x", "filter": "y>=0", "copies": 2., "columns": 6., "groupBy": "y>1"}
			if kind == "graph" {
				delete(rule, "series")
				rule["input"] = []any{O{"id": "child", "parent": "root", "value": 3.}, O{"id": "root", "value": 1.}}
			}
			if kind == "curve" {
				rule["exprX"] = "cosRad(t)"
				rule["exprY"] = "sinRad(t)"
			}
			db, err := New(NewPresentation(), "")
			if err != nil {
				t.Fatal(err)
			}
			request := O{"type": "rebuild_generator", "generator_id": "demo", "rule": rule, "scene_id": "s1"}
			old := db.Read()
			_, summary, err := PreviewGenerator(old.Plan, request)
			if err != nil {
				t.Fatal(err)
			}
			want := 28
			if kind == "graph" {
				want = 4
			}
			if summary["count"] != want || db.Read().Revision != old.Revision {
				t.Fatal("preview", summary["count"])
			}
			if _, err := db.Commands(old.Revision, []any{request}, true, false); err != nil {
				t.Fatal(err)
			}
			if len(GeneratorSummaries(db.Read().Doc)) != 1 {
				t.Fatal("missing rule")
			}
		})
	}
	for _, r := range []O{
		{"series": O{"count": 2049.}}, {"series": O{"count": 64.}, "copies": 64.},
		{"series": O{"count": 1.}, "filter": "eval(3)"}, {"series": O{"count": 2.}, "map": "1/x"},
		{"series": O{"count": 2.}, "map": strings.Repeat("abs(", 30) + "x" + strings.Repeat(")", 30)},
		{"input": []any{O{"id": "a", "value": 1.}, O{"id": "a", "value": 2.}}},
		{"kind": "graph", "input": []any{O{"id": "a", "value": 0., "parent": "b"}, O{"id": "b", "value": 2., "parent": "a"}}},
	} {
		if !Has(r, "kind") {
			r["kind"] = "grid"
		}
		if _, err := generate("demo", r, time.Time{}); err == nil {
			t.Fatalf("unsafe rule accepted %v", r)
		}
	}
	if _, err := generate("demo", O{"kind": "grid", "series": O{"count": 10.}}, time.Now().Add(-time.Second)); err == nil {
		t.Fatal("expired budget")
	}
}

func TestRuleRefreshKeepsIdentityAndFreeze(t *testing.T) {
	d := NewPresentation()
	sc := Find(d, "scenes", "s1")
	base := Obj(sc["base"])
	label := O{"type": "text", "id": "free", "x": 2., "y": 2., "w": 50., "h": 32., "content": "B"}
	base["elements"] = []any{label}
	row := func(id string, value float64) O { return O{"id": id, "value": value} }
	rule := O{"kind": "grid", "input": []any{row("a", 1), row("b", 3), row("c", 3)}, "columns": 3., "template": O{"text": "{{id}}"}}
	req := O{"type": "rebuild_generator", "scene_id": "s1", "generator_id": "table", "rule": rule, "animate": false}
	if err := applyGenerator(sc, req); err != nil {
		t.Fatal(err)
	}
	key := generatorID("table", "b")
	b := Definition(sc, key)
	b["x"] = Num(b["x"], 0) + 19
	Obj(b["style"])["bg"] = "#ABCDEF"
	sc["relations"] = []any{O{"id": "tag", "type": "follow", "sourceId": key, "targetId": "free", "params": O{"offsetY": -31.}}}
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	original := db.Read()
	req = With(req, O{"rule": With(rule, O{"input": []any{row("b", 4), row("c", 3), row("d", 8)}}), "animate": true})
	_, info, err := PreviewGenerator(original.Plan, req)
	if err != nil {
		t.Fatal(err)
	}
	if info["requires_review"] == true || len(List(info["events"])) != 4 {
		t.Fatal(info)
	}
	if _, err := db.Commands(original.Revision, []any{req}, true, false); err != nil {
		t.Fatal(err)
	}
	latest := db.Read()
	scene := Find(latest.Doc, "scenes", "s1")
	if Obj(Definition(scene, key)["style"])["bg"] != "#ABCDEF" || Find(scene, "relations", "tag")["sourceId"] != key {
		t.Fatal("override or relation lost")
	}
	local, err := latest.Plan.InspectScene("s1")
	if err != nil {
		t.Fatal(err)
	}
	at := local.At(1).S.Elements
	if Num(at[key]["x"], 0) != Num(Definition(sc, generatorID("table", "a"))["x"], 0)+19 || at[generatorID("table", "a")]["visible"] != false || at[generatorID("table", "d")]["visible"] != true {
		t.Fatal("bad transition", at[key])
	}
	out := filepath.Join(t.TempDir(), "generated.dzs")
	if err := db.SaveProject(t.Context(), out, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	copy, err := OpenProject(out, true)
	if err != nil || len(GeneratorSummaries(copy.Doc)) != 1 {
		t.Fatal(err)
	}
	rev := db.Read().Revision
	bad := With(req, O{"rule": O{"kind": "grid", "series": O{"count": 1e7}}})
	if _, err := db.Commands(rev, []any{bad}, true, false); err == nil || db.Read().Revision != rev {
		t.Fatal("invalidated old result")
	}
	freeze := O{"type": "rebuild_generator", "scene_id": "s1", "generator_id": "table", "freeze": true}
	_, preview, err := PreviewGenerator(db.Read().Plan, freeze)
	if err != nil || preview["releases"] != 3 {
		t.Fatal(preview, err)
	}
	if _, err := db.ManualCommands(rev, []any{freeze}, false); err != nil {
		t.Fatal(err)
	}
	result := Find(db.Read().Doc, "scenes", "s1")
	if Has(result, "generators") || !equalJSON(scene["base"], result["base"]) || !equalJSON(scene["steps"], result["steps"]) {
		t.Fatal("freeze changed drawing")
	}
	if !db.History(false) || len(GeneratorSummaries(db.Read().Doc)) == 0 {
		t.Fatal("cannot undo")
	}
}

func TestGeneratorEditedEndFollowsIdentity(t *testing.T) {
	sc := Find(NewPresentation(), "scenes", "s1")
	makeRule := func(keys string) O {
		input := []any{}
		for _, k := range keys {
			input = append(input, O{"id": string(k), "value": 1.})
		}
		return O{"kind": "grid", "input": input, "columns": 3.}
	}
	apply := func(keys string, animate bool) {
		t.Helper()
		if err := applyGenerator(sc, O{"generator_id": "points", "rule": makeRule(keys), "animate": animate}); err != nil {
			t.Fatal(keys, err)
		}
	}
	apply("abc", false)
	id := generatorID("points", "a")
	original := Num(Definition(sc, id)["x"], 0)
	apply("bac", true)
	endpoint := func() O { return Obj(recordMap(List(Find(sc, "steps", "rule_points")["ops"]), "targetId")[id]["set"]) }
	endpoint()["x"] = Num(endpoint()["x"], 0) + 17
	start := Num(endpoint()["x"], 0)
	apply("abc", true)
	if got := Num(Definition(sc, id)["x"], 0); got != start {
		t.Fatal("start", got, start)
	}
	if got := Num(endpoint()["x"], 0); got != original+17 {
		t.Fatal("end", got, original+17)
	}
	apply("abc", true)
	if got := Num(endpoint()["x"], 0); got != original+17 {
		t.Fatal("repeated rebuild drifted", got)
	}
}
func TestGeneratorDetachedEffectsRequireReview(t *testing.T) {
	sc := Find(NewPresentation(), "scenes", "s1")
	req := func(n float64) O {
		return O{"generator_id": "series", "rule": O{"kind": "grid", "series": O{"count": n}}, "animate": false}
	}
	if err := applyGenerator(sc, req(3)); err != nil {
		t.Fatal(err)
	}
	nodes := List(Obj(sc["base"])["elements"])
	id := func(i int) any { return Obj(nodes[i])["id"] }
	sc["composites"] = []any{O{"id": "rim", "version": 1., "targets": []any{id(0), id(2)}, "effects": []any{O{"kind": "glow"}}}}
	sc["simulations"] = []any{O{"id": "orbit", "version": 1., "kind": "field", "targetId": id(2)}}
	before := Digest(sc)
	candidate, _, err := RebuildGenerator(sc, req(2))
	if err != nil || len(candidate.Review) != 2 {
		t.Fatal(err, candidate.Review)
	}
	if err = applyGenerator(sc, req(2)); err == nil || Digest(sc) != before {
		t.Fatal("detached dependencies were not reviewed")
	}
	if err = applyGenerator(sc, With(req(2), O{"accept_candidate": candidate.Digest})); err != nil {
		t.Fatal(err)
	}
	if len(List(sc["simulations"])) != 0 || len(List(Find(sc, "composites", "rim")["targets"])) != 1 {
		t.Fatal("references not repaired")
	}
}
