package mcp

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSafeLabelChecks(t *testing.T) {
	s, a, n := newAuthor(t, true)
	delete(a, "source_ref")
	a["source"] = `local s=dzs.scene("poster")
s:text{id="fixed",text="Reference",x=300,y=200,w=240,h=40,role="label"}
s:text{id="movable",text="Annotation",x=300,y=200,w=240,h=40,role="label",movable=true}
s:text{id="conclusion",text="Conclusion",x=120,y=640,w=180,h=40,role="conclusion",movable=true}`
	a["repair"] = "safe"
	a["checks"] = []any{"layout", "visibility", "animation"}
	checks := 0
	s.Preview = func(_ context.Context, r store.Snapshot, i int, opts O) (O, error) {
		if opts["measure_only"] != true {
			t.Fatal("unrequested image")
		}
		checks++
		sc := store.Find(r.Doc, "scenes", "poster")
		bounds := O{}
		for _, it := range store.List(store.Obj(sc["base"])["elements"]) {
			v := store.Obj(it)
			bounds[store.Str(v["id"])] = []any{v["x"], v["y"], v["w"], v["h"]}
		}
		return O{"bounds": bounds}, nil
	}
	s.CheckLayout = func(_ context.Context, r store.Snapshot, opts O) (O, error) { return O{"ok": true}, nil }
	ticket := editorCall(t, s, "preview_lua", a)
	if *n != 1 || checks < 2 || store.Obj(ticket["repair_summary"])["attempts"] != 1 {
		t.Fatal("expected a measured repair", ticket["repair_summary"], checks)
	}
	editorCall(t, s, "apply_changes", store.With(keys(a, "document_id expected_revision"), O{"preflight_id": ticket["preflight_id"], "request_id": "accept"}))
	sc := store.Find(s.Store.Read().Doc, "scenes", "poster")
	if original := store.Definition(sc, "fixed"); original["y"] != 200. || store.Definition(sc, "movable")["y"] == 200. || store.Definition(sc, "conclusion")["y"] != 640. {
		t.Fatal("incorrect repair")
	}
	if !s.Store.History(false) || s.Store.Read().Undo {
		t.Fatal("not atomic")
	}
}
func TestInspectionDiffAndRelease(t *testing.T) {
	a := O{"content_digest": "a", "bounds": O{"clip": []any{1.}, "gone": []any{2.}, "on": []any{5.}}}
	b := O{"content_digest": "b", "bounds": O{"clip": []any{1.}, "new": []any{2.}, "on": []any{6.}}}
	diff := compareImages(a, b)
	if diff["appeared_count"] != 1 || diff["disappeared_count"] != 1 || diff["image_changed"] != true || diff["bounds_changed_count"] != 1 {
		t.Fatal(diff)
	}
	s, _ := publicEditor(t)
	var released []string
	s.Preview = func(_ context.Context, r store.Snapshot, i int, opts O) (O, error) {
		return O{"preview_id": fmt.Sprint(i)}, nil
	}
	s.Release = func(id string) { released = append(released, id) }
	expectAuthorError(t, s, "inspect_visuals", O{"scene_id": "s1", "frames": []any{O{"step_index": 1.}, O{"step_index": 2.}, O{"step_index": 3.}}}, "NOT_FOUND")
	if !slices.Equal(released, []string{"1", "2"}) {
		t.Fatal(released)
	}
}
func TestRawBindingDenied(t *testing.T) {
	s, a, _ := newAuthor(t, false)
	req := keys(a, "document_id expected_revision")
	req["operations"] = []any{O{"type": "set_scene", "scene_id": "s1", "patch": O{"x-authoring": []any{O{"source": "staged"}}}}}
	expectAuthorError(t, s, "preflight_changes", req, "PROTECTED_FIELD")
}
