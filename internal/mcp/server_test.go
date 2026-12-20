package mcp

import (
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func TestAtomicBatch(t *testing.T) {
	d := store.Blank()
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	svc := Service{Store: s}
	revision := s.Read().Revision
	cmds := []any{}
	var last any
	for i := range 20 {
		id := fmt.Sprintf("s%d", i)
		cmds = append(cmds, O{"type": "insert_step", "after_step_id": last, "step": O{"id": id, "ops": []any{}}})
		last = id
	}
	args := O{"commands": cmds, "expected_revision": float64(revision)}
	call := func(name string) (O, error) { return svc.Call(t.Context(), name, args) }
	store.Obj(cmds[9])["after_step_id"] = "missing"
	_, e = call("mutate_scene")
	if e == nil || *e.(*store.Problem).Index != 9 || s.Read().Revision != revision || s.Read().Undo {
		t.Fatal(e)
	}
	store.Obj(cmds[9])["after_step_id"] = "s8"
	_, e = call("validate_commands")
	if e != nil || s.Read().Revision != revision {
		t.Fatal(e)
	}
	result, e := call("mutate_scene")
	if e != nil || result["applied"] != 20 || len(s.Read().Steps) != 20 {
		t.Fatal(result, e)
	}
	s.History(false)
	if len(s.Read().Steps) != 0 || s.Read().Undo || s.Read().Revision <= result["revision"].(uint64) {
		t.Fatal(s.Read())
	}
	_, e = call("mutate_scene")
	if e == nil || e.(*store.Problem).Code != "CONFLICT" {
		t.Fatal(e)
	}
}
func TestLayoutLock(t *testing.T) {
	d := store.Blank()
	store.Obj(d["base"])["elements"] = []any{O{"type": "group", "id": "g", "x": 0., "y": 0.}, O{"type": "text", "content": "hello", "id": "t", "parentId": "g", "x": 0., "y": 0., "w": 60., "h": 40., "meta": O{"lockedLayout": true}}}
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	cmds := []any{O{"type": "update_base_element", "element_id": "g", "patch": O{"x": 5.}}, O{"type": "update_base_element", "element_id": "t", "patch": O{"rotateY": 180., "content": "world"}}}
	r, e := s.Commands(s.Read().Revision, cmds, true, false)
	if e != nil || len(r.Skipped) != 2 || r.Applied != 1 || s.Read().Base.Elements["t"]["content"] != "world" || s.Read().Base.Elements["g"]["x"] != 0. {
		t.Fatal(e, r)
	}
	_, e = s.Commands(r.Revision, []any{O{"type": "delete_base_element", "element_id": "t"}}, true, false)
	if e == nil || e.(*store.Problem).Code != "USER_LAYOUT_LOCKED" {
		t.Fatal(e)
	}
	_, e = s.Commands(r.Revision, cmds, false, false)
	if e != nil || s.Read().Base.Elements["g"]["x"] != 5. {
		t.Fatal(e)
	}
}
