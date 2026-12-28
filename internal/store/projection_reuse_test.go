package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

// A geometry patch should not thaw or replace tracks. Check an independent
// cold compile too; cached scene projections must reproduce semantic links.
func TestPropertyChangeSharesCurvesAndReplaysDependencies(t *testing.T) {
	d, _ := denseDoc(256)
	sc := Find(d, "scenes", "s2")
	el := Definition(sc, "A")
	el["parentId"] = "g"
	Obj(sc["base"])["elements"] = []any{O{"type": "group", "id": "g", "x": 50., "y": 7.}, el}
	compactPaths(d, "")
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	path := denseCue(r.Book.Get("scenes", "s1"))["path"]
	key := semanticKey("s2", "A")
	if len(r.Book.Semantics.Upstream[key]) != 1 {
		t.Fatal("missing fixture dependency")
	}
	pristine, err := json.Marshal(r.Doc)
	if err != nil {
		t.Fatal(err)
	}
	for j := range 4 {
		rev, err := s.ChangeProperties(s.Read().Revision, "s1", func(local O, plan *Plan) error {
			if denseCue(local)["path"] != path {
				t.Fatal("thawed coordinates for a property edit")
			}
			return (Edit{Doc: local, Plan: plan, Scope: "global"}).Patch("A", O{"x": 200. + float64(j)}, false)
		})
		cur := s.Read()
		if err != nil || rev != cur.Revision || cur.Book.Scenes["s2"] != r.Book.Scenes["s2"] || denseCue(cur.Book.Get("scenes", "s1"))["path"] != path {
			t.Fatal("unexpected recompile", j, rev, err)
		}
		cold, err := Compile(Copy(cur.Doc))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(cur.Book.Semantics, cold.Book.Semantics) || !reflect.DeepEqual(cur.Book.Warnings, cold.Book.Warnings) {
			t.Fatal("lost links or diagnostics")
		}
		for id, v := range cur.Book.Scenes {
			if !sameJSON(v.Doc, cold.Book.Scenes[id].Doc) {
				t.Fatalf("stale projection %s", id)
			}
		}
	}
	after := s.Read()
	stop := errors.New("abort")
	_, err = s.ChangeProperties(after.Revision, "s1", func(local O, plan *Plan) error {
		Definition(local, "A")["x"] = 999.
		denseCue(local)["id"] = "changed"
		return stop
	})
	if err != stop || after != s.Read() || Definition(after.Book.Get("scenes", "s1"), "A")["x"] != 203. || denseCue(after.Book.Get("scenes", "s1"))["id"] != "go" {
		t.Fatal("failed patch mutated a committed record", err)
	}
	if !s.History(false) || !s.History(true) {
		t.Fatal("undo/redo")
	}
	if b, _ := json.Marshal(r.Doc); !bytes.Equal(pristine, b) {
		t.Fatal("mutated first snapshot")
	}
	file := filepath.Join(t.TempDir(), "motion.dzs")
	if err = s.Save(file); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenProject(file, true)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(reopened.Plan.Book.Get("scenes", "s1"))
	want, _ := json.Marshal(s.Read().Book.Get("scenes", "s1"))
	if !bytes.Equal(got, want) {
		t.Fatal("packed path lost on save")
	}
}

// These edits change projections of records which share their original map.
func TestProjectionHeaderAndPanelInvalidation(t *testing.T) {
	d := sampleBook()
	fig := item("figure", "fig", O{"data": O{"items": []any{O{"id": "left", "assetId": "x"}, O{"id": "right", "assetId": "y"}}}, "caption": "Fig {n}"})
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{fig}
	ref := item("reference", "ref", O{"referenceKey": O{"sceneId": "s1", "elementId": "fig", "itemId": "left"}, "data": O{"prefix": "Fig. "}})
	Obj(Find(d, "scenes", "s2")["base"])["elements"] = []any{ref}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	orig := s.Read()
	_, err = s.ChangeScene(orig.Revision, "s1", func(local O, _ *Plan) error {
		items := List(Obj(Definition(local, "fig")["data"])["items"])
		items[0], items[1] = items[1], items[0]
		return nil
	})
	cur := s.Read()
	if err != nil || !sameMap(orig.Book.Get("scenes", "s2"), cur.Book.Get("scenes", "s2")) || cur.Book.Scenes["s2"].Base.Elements["ref"]["content"] != "Fig. 1B" {
		t.Fatal("stale cross-scene reference", err)
	}
	if len(cur.Book.Warnings) != len(orig.Book.Warnings) {
		t.Fatal("missing warnings")
	}
	_, err = s.ChangeScene(cur.Revision, "s1", func(local O, _ *Plan) error { Obj(local["meta"])["title"] = "Revised"; return nil })
	if err != nil || Obj(s.Read().Book.Scenes["s2"].Doc["meta"])["title"] != "Revised" {
		t.Fatal("missed global metadata edit", err)
	}
}
