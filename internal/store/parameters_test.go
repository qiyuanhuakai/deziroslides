package store

import (
	"strings"
	"testing"
)

func TestLiveParameterLimits(t *testing.T) {
	d, err := NewExample("waves", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		key   string
		patch O
		code  string
	}{
		{"density", O{"max": 23000.}, "INVALID_RANGE"},
		{"density", O{"step": .25}, "INVALID_RANGE"},
		{"trail", O{"min": -1.}, "INVALID_RANGE"},
		{"rate", O{"min": 9., "max": 7.}, "INVALID_RANGE"},
		{"tint", O{"presenter": true}, "PARAMETER_TYPE"},
	} {
		variant := Copy(d)
		param := Find(Obj(List(variant["components"])[0]), "parameters", f.key)
		if param == nil {
			t.Fatal(f.key)
		}
		Apply(param, f.patch)
		if _, err := Compile(variant); err == nil || !strings.Contains(err.Error(), f.code) {
			t.Fatal(f.key, err)
		}
	}
}
func TestIndependentEmitterInstance(t *testing.T) {
	doc, err := NewExample("waves", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	original := Digest(db.Read().Doc)
	_, err = db.ManualCommands(db.Read().Revision, []any{O{"type": "duplicate_instance", "scene_id": "scene", "instance_id": "model"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	instances := ComponentParameters(db.Read().Doc, "scene", "")
	if len(instances) != 2 {
		t.Fatal(len(instances))
	}
	copyID := Str(Obj(instances[1])["instance_id"])
	_, err = db.ManualCommands(db.Read().Revision, []any{O{"type": "set_parameter", "scene_id": "scene", "instance_id": copyID, "parameter_id": "rate", "value": 3.}}, false)
	if err != nil {
		t.Fatal(err)
	}
	r := db.Read()
	ids := map[string]bool{}
	plan, err := r.Plan.InspectScene("scene")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range ComponentParameters(r.Doc, "scene", "") {
		ins := Obj(v)
		rate := Find(ins, "parameters", "rate")
		expected := 1.4
		if ins["instance_id"] == copyID {
			expected = 3.
		}
		if rate["value"] != expected || len(List(rate["sources"])) != 12 {
			t.Fatal("incomplete links", rate)
		}
		for _, item := range List(rate["sources"]) {
			ref := Obj(item)
			id := Str(ref["actionId"])
			action := Find(Obj(List(plan.Doc["steps"])[0]), "x-motion", id)
			if ids[id] || action["rate"] != expected || List(action["targets"])[0] != ref["elementId"] {
				t.Fatal("misdirected action", id, ref, action)
			}
			ids[id] = true
		}
	}
	if len(ids) != 24 {
		t.Fatal("lost action identity", len(ids))
	}
	if original == Digest(db.Read().Doc) {
		t.Fatal("lost changes")
	}
}

func TestPasteLiveComponentToBlankDeck(t *testing.T) {
	d, err := NewExample("waves", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, id := range Obj(Find(Find(d, "scenes", "scene"), "instances", "model")["slots"]) {
		ids = append(ids, Str(id))
	}
	clip, err := CopyObjects(p, "scene", 0, ids)
	if err != nil {
		t.Fatal(err)
	}
	other := NewPresentation()
	target := Str(Obj(List(other["scenes"])[0])["id"])
	q, err := Compile(other)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := PasteObjects(other, q, target, 0, "global", clip, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 12 {
		t.Fatal("lost selection", selected)
	}
	q, err = Compile(other)
	if err != nil {
		t.Fatal(err)
	}
	public, err := q.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	info := Obj(Obj(Obj(public.Doc["meta"])["x-scenes"])[target])
	if len(List(info["controls"])) != 3 || len(List(info["motionControls"])) != 36 || len(public.Steps) != 1 {
		t.Fatal("lost destinations", len(List(info["controls"])), len(List(info["motionControls"])), len(public.Steps))
	}
	for _, v := range List(info["motionControls"]) {
		link := Obj(v)
		if Definition(Find(d, "scenes", "scene"), Str(link["targetId"])) != nil {
			t.Fatal("retained source ID", link)
		}
		if link["actionId"] == nil || link["variableId"] == nil {
			t.Fatal("incomplete", link)
		}
	}
	for _, tr := range public.At(1).Motion {
		path := List(tr.Spec["path"])
		if len(path) < 2 || Num(Obj(path[0])["x"], 0) != 96 {
			t.Fatal("path did not follow pasted object", tr.Spec["id"])
		}
	}
}
