package mcp

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func publicEditor(t *testing.T) (*Service, O) {
	t.Helper()
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	store.Obj(sc["base"])["elements"] = []any{O{"id": "heading", "type": "text", "x": 10., "y": 10., "w": 200., "h": 50., "content": "The title"}}
	sc["steps"] = []any{O{"id": "one", "ops": []any{}, "note": "SECRET-PRESENTER-NOTE"}, O{"id": "two", "ops": []any{}}}
	d["entities"] = []any{O{"id": "idea", "name": "A claim", "role": "conclusion"}}
	sc["occurrences"] = []any{O{"id": "use", "entityId": "idea", "elementId": "heading"}}
	d["routes"] = []any{O{"id": "full", "slideIds": []any{"p1"}}}
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	return &Service{Store: s, Reviews: &store.ReviewCache{Dir: t.TempDir()}}, O{"document_id": s.Read().DocumentID(), "expected_revision": float64(s.Read().Revision)}
}
func editorCall(t *testing.T, s *Service, name string, a O) O {
	t.Helper()
	out, e := s.Call(t.Context(), name, a)
	if e != nil {
		t.Fatal(name, e)
	}
	return out
}
func TestDirectPreflightAndReceipts(t *testing.T) {
	s, base := publicEditor(t)
	title := func() any {
		return store.Definition(store.Find(s.Store.Read().Doc, "scenes", "s1"), "heading")["content"]
	}
	p := maps.Clone(base)
	p["operations"] = []any{O{"kind": "update_base_element", "element_id": "heading", "scene_id": "s1", "patch": O{"content": "Now", "x": 50.}}}
	p["scope"] = O{"scene_ids": []any{"s1"}, "properties": []any{"text"}}
	pre := editorCall(t, s, "preflight_changes", p)
	if pre["mode"] != "direct" || title() != "The title" || pre["skipped"] != 1 {
		t.Fatal(pre)
	}
	req := maps.Clone(base)
	req["preflight_id"] = pre["preflight_id"]
	req["request_id"] = "make-change"
	out := editorCall(t, s, "apply_changes", req)
	rev := s.Store.Read().Revision
	if title() != "Now" || out["revision"] != rev {
		t.Fatal(out)
	}
	if replay := editorCall(t, s, "apply_changes", req); replay["replayed"] != true || s.Store.Read().Revision != rev {
		t.Fatal(replay)
	}
	second := &Service{Store: s.Store, Reviews: s.Reviews}
	status := editorCall(t, second, "get_change_status", O{"document_id": base["document_id"], "request_id": req["request_id"]})
	if status["matches_current"] != true || status["status"] != "committed" {
		t.Fatal(status)
	}
	if replay := editorCall(t, second, "apply_changes", req); replay["replayed"] != true || s.Store.Read().Revision != rev {
		t.Fatal(replay)
	}
	req["preflight_id"] = "different"
	if _, e := s.Call(t.Context(), "apply_changes", req); e == nil || !strings.Contains(e.Error(), "REQUEST_ID_REUSED") {
		t.Fatal(e)
	}
	if !s.Store.History(false) || title() != "The title" || s.Store.Read().Undo {
		t.Fatal("wrong undo")
	}
}
func TestAgentTaskBoundaryAndContext(t *testing.T) {
	s, base := publicEditor(t)
	v := editorCall(t, s, "get_authoring_context", O{"role": "conclusion"})
	if v["total"] != 1 || strings.Contains(fmt.Sprint(v), "SECRET-PRESENTER-NOTE") {
		t.Fatal(v)
	}
	if out := editorCall(t, s, "trace_dependencies", O{"collection": "entities", "id": "idea"}); out["total"] != 1 {
		t.Fatal(out)
	}
	plan := editorCall(t, s, "plan_narrative", O{"outline": []any{O{"id": "intro", "title": "Observation"}}})
	if len(plan["gaps"].([]O)) != 5 || s.Store.Read().Undo {
		t.Fatal(plan)
	}
	p := maps.Clone(base)
	p["mode"] = "suggest"
	p["operations"] = plan["operations"]
	ticket := editorCall(t, s, "preflight_changes", p)
	req := maps.Clone(base)
	req["commands"] = p["operations"]
	req["request_id"] = "try"
	req["preflight_id"] = ticket["preflight_id"]
	for _, name := range []string{"mutate_scene", "apply_changes", "create_proposal", "apply_motion", "history", "insert_scene"} {
		if _, e := s.Call(t.Context(), name, req); e == nil || !strings.Contains(e.Error(), "READ_ONLY_TASK") {
			t.Fatalf("%s %v", name, e)
		}
	}
	if s.Store.Read().Undo || len(s.cache().List(s.Store.Read().DocumentID())) > 0 {
		t.Fatal("suggest wrote state")
	}
	req["task_id"] = ticket["task_id"]
	editorCall(t, s, "end_task", req)
}
func TestProposalGUIApprovalAndIsolatedCapture(t *testing.T) {
	s, base := publicEditor(t)
	p := maps.Clone(base)
	p["mode"] = "proposal"
	p["scope"] = O{"scene_ids": []any{"s1"}, "create_routes": true}
	p["task_constraints"] = O{"preserve_routes": []any{"full"}}
	p["operations"] = []any{O{"kind": "derive_route", "source_route": "full", "target_route": "brief", "scene_id": "s1", "stops": []any{"two"}, "preserve_source": true}}
	pre := editorCall(t, s, "preflight_changes", p)
	req := maps.Clone(base)
	req["request_id"] = "init"
	req["preflight_id"] = pre["preflight_id"]
	out := editorCall(t, s, "create_proposal", req)
	if out["pending_review"] != true || s.Store.Read().Undo {
		t.Fatal(out)
	}
	next := &Service{Store: s.Store, Reviews: s.Reviews, CheckLayout: func(ctx context.Context, r store.Snapshot, a O) (O, error) {
		if r.Book.Get("routes", "brief") == nil || s.Store.Read().Book.Get("routes", "brief") != nil {
			t.Fatal("candidate isolation")
		}
		return O{"ok": true}, nil
	}}
	args := maps.Clone(base)
	args["proposal_id"] = out["proposal_id"]
	args["route"] = "brief"
	if editorCall(t, next, "inspect_visuals", args)["ok"] != true {
		t.Fatal(args)
	}
	delete(args, "route")
	q := editorCall(t, next, "get_proposal", args)
	args["digest"] = q["digest"]
	args["request_id"] = "decide"
	args["action"] = "accept"
	if v := editorCall(t, next, "resolve_proposal", args); v["pending_review"] != true || s.Store.Read().Undo {
		t.Fatal(v)
	}
	if _, e := s.Call(t.Context(), "mutate_scene", O{"commands": p["operations"]}); e == nil || !strings.Contains(e.Error(), "PROPOSAL_REQUIRED") {
		t.Fatal(e)
	}
}

func TestLocalTaskCannotTransferToAnotherBook(t *testing.T) {
	s, base := publicEditor(t)
	local := store.Task{ID: "typed-by-author", Mode: "direct", Owner: base["document_id"].(string), Scope: O{"scene_ids": []any{"s1"}, "properties": []any{"text"}}}
	s.AuthorPolicy = func() store.Task { return local }
	// The author switches documents before the client sends the first message.
	if err := s.Store.Load(store.NewPresentation(), ""); err != nil {
		t.Fatal(err)
	}
	snap := s.Store.Read()
	params := O{"document_id": snap.DocumentID(), "expected_revision": float64(snap.Revision), "mode": "direct", "operations": []any{O{"type": "update_slide", "slide_id": "p1", "patch": O{"title": "old task"}}}}
	if _, err := s.Call(t.Context(), "preflight_changes", params); err == nil || !strings.Contains(err.Error(), "TASK_MISMATCH") {
		t.Fatal(err)
	}
	if _, err := s.Call(t.Context(), "mutate_scene", O{"commands": params["operations"]}); err == nil || !strings.Contains(err.Error(), "READ_ONLY_TASK") {
		t.Fatal(err)
	}
	if s.Store.Read() != snap {
		t.Fatal("a grant crossed document identities")
	}
}

func TestRepeatPreflightKeepsOriginalBaseline(t *testing.T) {
	for _, tc := range []struct {
		field     string
		value     any
		conflicts bool
		count     int
	}{{"content", "manual", true, 0}, {"x", 123., false, 1}, {"content", "requested", false, 0}} {
		service, a := publicEditor(t)
		command := func(k string, v any) O {
			return O{"type": "update_base_element", "scene_id": "s1", "element_id": "heading", "patch": O{k: v}}
		}
		request := maps.Clone(a)
		request["operations"] = []any{command("content", "requested")}
		first := editorCall(t, service, "preflight_changes", request)
		if _, e := service.Store.ManualCommands(service.Store.Read().Revision, []any{command(tc.field, tc.value)}, false); e != nil {
			t.Fatal(e)
		}
		current := service.Store.Read()
		request["expected_revision"] = float64(current.Revision)
		request["task_id"] = first["task_id"]
		next, e := service.Call(t.Context(), "preflight_changes", request)
		if tc.conflicts {
			if e == nil || !strings.Contains(e.Error(), "EDIT_CONFLICT") || service.Store.Read().Plan != current.Plan {
				t.Fatal(e)
			}
			request["operations"] = []any{command("y", 44.)}
			next = editorCall(t, service, "preflight_changes", request)
			if next["ready"] != true {
				t.Fatal(next)
			}
			continue
		}
		if e != nil || next["ready"] != true {
			t.Fatal(e, next)
		}
		a["expected_revision"] = request["expected_revision"]
		a["request_id"] = "apply-latest"
		a["preflight_id"] = next["preflight_id"]
		reply := editorCall(t, service, "apply_changes", a)
		if reply["changed_fields"] != tc.count || service.author.baseline != nil {
			t.Fatal(reply)
		}
		el := store.Definition(service.Store.Read().Book.Get("scenes", "s1"), "heading")
		if el["content"] != "requested" || el[tc.field] != tc.value {
			t.Fatal(el)
		}
	}
}
func TestExpiredTaskNeedsCurrentContext(t *testing.T) {
	s, base := publicEditor(t)
	req := maps.Clone(base)
	req["operations"] = []any{O{"type": "update_base_element", "scene_id": "s1", "element_id": "heading", "patch": O{"content": "draft"}}}
	first := editorCall(t, s, "preflight_changes", req)
	s.author.expires = time.Now().Add(-time.Hour)
	if _, e := s.Call(t.Context(), "preflight_changes", req); e == nil || !strings.Contains(e.Error(), "PREFLIGHT_EXPIRED") || s.author.baseline != nil {
		t.Fatal(e)
	}
	base["task_id"] = first["task_id"]
	base["request_id"] = "expired-end"
	editorCall(t, s, "end_task", base)
	editorCall(t, s, "preflight_changes", req)
}

func TestNarrativeMaterialLinksAreExplicitAndBounded(t *testing.T) {
	s, _ := publicEditor(t)
	args := O{
		"materials": []any{O{"id": "ex", "citation": "Synthetic example", "bytes": "DO-NOT-COPY"}},
		"outline":   []any{O{"id": "opening", "title": "Transit", "materialId": "ex", "slideId": "p1", "question": "Where?", "conclusion": "Here", "visual": "Map", "durationMs": 4000.0}},
		"beats":     []any{O{"id": "compare", "scene_id": "s1", "title": "Decide", "requiresSource": true, "stepIds": []any{"one"}, "materialId": "ex"}}}
	report := editorCall(t, s, "plan_narrative", args)
	if len(report["gaps"].([]O)) != 0 || report["pages"].([]O)[0]["source"] != "Synthetic example" || store.Obj(report["beats"].([]O)[0]["record"])["source"] != "Synthetic example" || strings.Contains(fmt.Sprint(report), "DO-NOT-COPY") {
		t.Fatal(report)
	}
	if o := store.Obj(store.List(args["outline"])[0]); o["source"] != nil {
		t.Fatal("changed caller input")
	}
	delete(args, "materials")
	report = editorCall(t, s, "plan_narrative", args)
	if len(report["gaps"].([]O)) != 4 || report["persisted"] != false || s.Store.Read().Undo {
		t.Fatal(report)
	}
}
