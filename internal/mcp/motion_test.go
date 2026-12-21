package mcp

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"reflect"
	"testing"
)

func TestMotionBatch(t *testing.T) {
	d := store.NewPresentation()
	s := store.Find(d, "scenes", "s1")
	store.Obj(s["base"])["elements"] = []any{O{"id": "title", "type": "text", "content": "Example", "x": 150., "y": 40., "w": 160., "h": 80.}}
	db, err := store.New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	svc := Service{Store: db, Edited: func() { n++ }}
	rev := db.Read().Revision
	actions := []any{O{"kind": "float", "targets": []any{"title"}}, O{"kind": "camera.focus", "targets": []any{"title"}, "durationMs": 900., "at": "<<"}}
	payload := O{"expected_revision": float64(rev), "request_id": "once", "plan": O{"version": 1, "style": "Technical", "sceneId": "s1", "steps": []any{O{"id": "reveal", "actions": actions}}}}
	call := func(name string) (O, error) { return svc.Call(t.Context(), name, payload) }
	info, err := call("preflight_motion")
	if err != nil || info["durationMs"] != 900 || db.Read().Revision != rev || db.Read().Undo {
		t.Fatalf("preflight %v %v", info, err)
	}
	store.Obj(actions[1])["targets"] = []any{"missing"}
	if _, err = call("apply_motion"); err == nil || db.Read().Revision != rev || db.Read().Undo {
		t.Fatal("target failure wrote a partial revision", err)
	}
	store.Obj(actions[1])["targets"] = []any{"title"}
	res, err := call("apply_motion")
	if err != nil || n != 1 {
		t.Fatal(err)
	}
	retry, err := call("apply_motion")
	if err != nil || retry["replayed"] != true || retry["revision"] != res["revision"] || n != 1 || len(db.Read().Steps) != 1 {
		t.Fatal(retry, err)
	}
	payload["request_id"] = "different"
	if _, err = call("apply_motion"); err == nil {
		t.Error("stale revision accepted")
	}
	if _, err := db.HistoryAt(db.Read().Revision, false); err != nil || db.Read().Undo || !reflect.DeepEqual(db.Read().Doc, d) {
		t.Fatal("not one undo", err)
	}
}
