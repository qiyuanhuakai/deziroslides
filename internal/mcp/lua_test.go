package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func newAuthor(t *testing.T, fresh bool) (*Service, O, *int) {
	t.Helper()
	t.Setenv("DZS_PACKAGE_DIR", t.TempDir())
	s, _ := publicEditor(t)
	src, err := os.ReadFile("../../examples/lua/figure.lua")
	if err != nil {
		t.Fatal(err)
	}
	if fresh {
		s.Store, err = store.New(store.NewPresentation(), "")
		if err != nil {
			t.Fatal(err)
		}
	} else {
		src = []byte(strings.Replace(string(src), "harmonics", "s1", 1))
	}
	r := s.Store.Read()
	calls := 0
	s.Lua = LuaAccess{Document: r.DocumentID(), Enabled: true, Sources: map[string]string{"curve": string(src)}, Runner: func(ctx context.Context, q luahost.Request) (luahost.Result, error) {
		calls++
		return luahost.Run(ctx, q)
	}}
	a := O{"document_id": r.DocumentID(), "expected_revision": float64(r.Revision), "language": "lua", "source_ref": "curve", "mode": "direct"}
	if fresh {
		a["new_document"] = true
	} else {
		a["scope"] = O{"scene_id": "s1"}
	}
	return s, a, &calls
}
func expectAuthorError(t *testing.T, s *Service, op string, args O, code string) {
	t.Helper()
	if _, err := s.Call(t.Context(), op, args); err == nil || !strings.Contains(err.Error(), code) {
		t.Fatalf("%s: expected %s got %v", op, code, err)
	}
}
func TestLuaTicket(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		t.Run(fmt.Sprint(fresh), func(t *testing.T) {
			s, a, calls := newAuthor(t, fresh)
			base := keys(a, "document_id expected_revision")
			editorCall(t, s, "get_authoring_context", O{})
			cap := editorCall(t, s, "get_capabilities", O{"detail": "summary"})
			if cap["motion_schema"] != nil || store.Obj(cap["authoring"])["schemas"] != nil {
				t.Fatal("schema bundled in summary")
			}
			if store.Obj(store.Obj(cap["lua"])[luaauthor.Capability])["authorized"] != true {
				t.Fatal("missing grant")
			}
			h := s.Store.Read()
			ticket := editorCall(t, s, "preview_lua", a)
			if ticket["ready"] != true || ticket["source_digest"] == nil || s.Store.Read().Undo || h.Revision != s.Store.Read().Revision || *calls != 1 {
				t.Fatal(ticket)
			}
			sid := "s1"
			if fresh {
				sid = "harmonics"
			}
			captures := 0
			s.Preview = func(_ context.Context, r store.Snapshot, i int, opts O) (O, error) {
				if store.Definition(store.Find(r.Doc, "scenes", sid), "orbit") == nil || store.Definition(store.Find(s.Store.Read().Doc, "scenes", sid), "orbit") != nil {
					t.Fatal("wrong capture root")
				}
				captures++
				return O{"preview_id": fmt.Sprint(captures), "width": 640., "height": 360.}, nil
			}
			steps := s.author.checked.Book.Scenes[sid].Steps
			index := 0.
			for i, step := range steps {
				if step.Duration >= 2400 {
					index = float64(i + 1)
				}
			}
			positions := []any{O{"step_index": index, "position_ms": 0.}, O{"step_index": index, "position_ms": 1200.}, O{"step_index": index, "position_ms": 2400.}}
			got := editorCall(t, s, "inspect_visuals", O{"preflight_id": ticket["preflight_id"], "scene_id": sid, "frames": positions})
			if captures != 3 || got["checked_samples"] != 3 || *calls != 1 {
				t.Fatal(got)
			}
			commit := store.With(base, O{"preflight_id": ticket["preflight_id"], "request_id": "save"})
			for range 2 {
				editorCall(t, s, "apply_changes", commit)
			}
			r := s.Store.Read()
			if *calls != 1 || !r.Undo || r.Revision <= h.Revision || len(r.Book.Pages) != 1 {
				t.Fatal("replayed script or inconsistent candidate", *calls, r.Undo, r.Revision, h.Revision, len(r.Book.Pages))
			}
			diff := store.Obj(editorCall(t, s, "get_authoring_context", O{"since_revision": float64(h.Revision)})["changes"])
			if diff["history_available"] != true || !strings.Contains(fmt.Sprint(diff["scenes"]), sid) {
				t.Fatal(diff)
			}
			if got := editorCall(t, s, "get_change_status", O{"document_id": r.DocumentID(), "request_id": "save"}); got["matches_current"] != true {
				t.Fatal(got)
			}
			if scene := editorCall(t, s, "get_scene", O{"scene_id": sid}); store.Has(store.Obj(scene["scene"]), compose.Bindings) {
				t.Fatal("leaked source through get_scene")
			}
			for _, op := range []string{"get_document", "get_authoring_context", "get_capabilities"} {
				b, _ := json.Marshal(editorCall(t, s, op, O{}))
				if strings.Contains(string(b), "math.cos") {
					t.Fatal(op, "leaks source")
				}
			}
			binding := store.Str(ticket["binding_id"])
			q := O{"document_id": r.DocumentID(), "expected_revision": float64(r.Revision), "scene_id": sid, "binding_id": binding}
			expectAuthorError(t, s, "get_lua_source", q, "SOURCE_NOT_GRANTED")
			s.Lua.Read = map[string]bool{sid + "/" + binding: true}
			src := editorCall(t, s, "get_lua_source", q)
			if src["source"] != s.Lua.Sources["curve"] || src["source_digest"] != ticket["source_digest"] {
				t.Fatal(src)
			}
			line := strings.Split(store.Str(src["source"]), "\n")[8]
			next := store.With(q, O{"language": "lua", "source_digest": src["source_digest"], "replace_lines": O{"first": 9., "last": 9., "text": strings.ReplaceAll(line, "#61DAFB", "#261AA7")}, "parameters": O{"amplitude": .5}, "mode": "proposal"})
			second := editorCall(t, s, "preview_lua", next)
			request := store.With(keys(q, "document_id expected_revision"), O{"preflight_id": second["preflight_id"], "request_id": "proposal"})
			editorCall(t, s, "create_proposal", request)
			b, err := compose.Read(store.Find(s.Store.Read().Doc, "scenes", sid), binding)
			if err != nil || *calls != 2 || len(s.cache().List(r.DocumentID())) != 1 || b.Source != src["source"] || s.Store.Read().Revision != r.Revision {
				t.Fatal("preview changed original", err)
			}
			if !s.Store.History(false) || s.Store.Read().Undo || store.Digest(s.Store.Read().Doc) != store.Digest(h.Doc) {
				t.Fatal("undo failed")
			}
		})
	}
}
func TestLuaRejectedAndStale(t *testing.T) {
	s, a, n := newAuthor(t, false)
	s.Lua.Enabled = false
	expectAuthorError(t, s, "preview_lua", a, "AUTHORING_NOT_GRANTED")
	s.Lua.Enabled = true
	expectAuthorError(t, s, "preview_lua", store.With(a, O{"source_ref": "../local.lua"}), "SOURCE_NOT_GRANTED")
	expectAuthorError(t, s, "preview_lua", store.With(a, O{"file": "unsafe.lua"}), "INVALID_ARGUMENT")
	expectAuthorError(t, s, "preview_lua", store.With(a, O{"language": "js"}), "unsupported_script_language")
	expectAuthorError(t, s, "preview_lua", store.With(a, O{"new_document": true}), "NEW_DOCUMENT_REQUIRED")
	if *n != 0 {
		t.Fatal("executed invalid requests")
	}
	ticket := editorCall(t, s, "preview_lua", a)
	commit := store.With(keys(a, "document_id expected_revision"), O{"preflight_id": ticket["preflight_id"], "request_id": "changed"})
	s.Lua.Enabled = false
	expectAuthorError(t, s, "apply_changes", commit, "PREFLIGHT_EXPIRED")
	s.Lua.Enabled = true
	h := s.Store.Read()
	if _, err := s.Store.CommandsFor(h.Revision, []any{O{"type": "update_base_element", "scene_id": "s1", "element_id": "heading", "patch": O{"content": "human"}}}, true, false, store.Task{}); err != nil {
		t.Fatal(err)
	}
	commit["request_id"] = "new"
	commit["expected_revision"] = float64(s.Store.Read().Revision)
	expectAuthorError(t, s, "apply_changes", commit, "CONFLICT")
	if *n != 1 || store.Definition(store.Find(s.Store.Read().Doc, "scenes", "s1"), "orbit") != nil {
		t.Fatal("mutated on reject")
	}
}
