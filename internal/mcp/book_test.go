package mcp

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"slices"
	"testing"
)

func TestBookSelectorsAndUndo(t *testing.T) {
	raw, e := os.ReadFile("../../examples/route.deziro.json")
	if e != nil {
		t.Fatal(e)
	}
	doc, e := store.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	db, e := store.New(doc, "")
	if e != nil {
		t.Fatal(e)
	}
	svc := Service{Store: db}
	rev := db.Read().Revision
	res, e := svc.Call(t.Context(), "get_step_state", O{"stop": O{"slideId": "B", "stepId": "move1", "routeIndex": 1.}})
	if e != nil || res["scene_id"] != "sceneB" || res["step_id"] != "move1" {
		t.Fatal(res, e)
	}
	cmds := []any{O{"type": "update_content", "element_id": "title", "patch": O{"content": "Revised"}}}
	req := O{"commands": cmds, "expected_revision": float64(rev)}
	if _, e = svc.Call(t.Context(), "mutate_scene", req); e == nil || e.(*store.Problem).Code != "AMBIGUOUS_TARGET" {
		t.Fatal("ambiguous", e)
	}
	req["slide_id"] = "B"
	res, e = svc.Call(t.Context(), "validate_commands", req)
	if e != nil || !slices.Contains(res["affected"].([]string), "title") || db.Read().Revision != rev {
		t.Fatal(res, e)
	}
	res, e = svc.Call(t.Context(), "mutate_scene", req)
	if e != nil || db.Read().Book.Scenes["sceneB"].Base.Elements["title"]["content"] != "Revised" {
		t.Fatal(res, e)
	}
	undo := O{"direction": "undo", "expected_revision": float64(db.Read().Revision)}
	if _, e = svc.Call(t.Context(), "history", undo); e != nil || db.Read().Undo || db.Read().Book.Scenes["sceneB"].Base.Elements["title"]["content"] != "Motion" {
		t.Fatal(e)
	}
	if _, e = svc.Call(t.Context(), "history", undo); e == nil || e.(*store.Problem).Code != "CONFLICT" {
		t.Fatal("stale undo", e)
	}
	for _, name := range store.CommandNames() {
		if arguments[name] == "" {
			t.Fatal("no command schema", name)
		}
	}
}
