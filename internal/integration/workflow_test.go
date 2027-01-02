package integration

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInstalledWorkflow(t *testing.T) {
	if os.Getenv("DZS_TEST_GUI") == "1" {
		t.Skip("test independent headless author sessions")
	}
	home := t.TempDir()
	file := filepath.Join(home, "intro.dzs")
	c := session{cli: bin(t), t: t}
	t.Setenv("DZS_PACKAGE_DIR", filepath.Join(home, "packages"))
	c.run("", true, "new", file, "--example", "flow", "--language", "en")
	packageFile := filepath.Join(home, "academic.dzsp")
	c.run("", false, "package", "pack", fixture("examples/extensions/academic"), "--out", packageFile)
	c.run("", false, "package", "install", packageFile)
	c.run("", false, "new", file, "--example", "flow", "--language", "en")
	c.run("", false, "package", "remove", "org.deziro.academic")
	s := startAt(t, home, file)
	info := s.call("get_capabilities", obj{"detail": "summary", "file_protocol": "dzs/1.0"})
	same(t, get(info, "authoring", "approval"), "local_author_only")
	same(t, get(info, "authoring", "selection"), false)
	ref := obj{"document_id": info["document_id"], "expected_revision": info["revision"]}
	ctx := s.call("get_authoring_context", update(ref, obj{"limit": 1}))
	same(t, ctx["next_offset"], 1.)
	scene, slide := get(ctx, "pages", 0, "scene_id"), get(ctx, "pages", 0, "slide_id")
	heading := get(s.call("query_semantics", obj{"scene_id": scene, "role": "title"}), "items", 0)
	deps := s.call("trace_dependencies", obj{"path": get(heading, "path"), "direction": "upstream"})
	check(t, strings.Contains(raw(deps), get(heading, "entity_id").(string)), "missing dependencies")
	plan := s.call("plan_narrative", obj{"outline": []obj{{"id": "point", "title": "One idea", "slideId": slide}}})
	check(t, plan["persisted"] == false && strings.Contains(raw(plan["gaps"]), "source"), "missing plan gaps")
	op := obj{"type": "update_base_element", "scene_id": scene, "element_id": "footer", "patch": obj{"x": 88, "content": "One change, one decision."}}
	pre := update(ref, obj{"operations": []obj{op}})
	suggestion := s.call("preflight_changes", update(pre, obj{"mode": "suggest"}))
	s.request("apply_changes", update(ref, obj{"request_id": "declined", "preflight_id": suggestion["preflight_id"]}), "READ_ONLY_TASK")
	s.request("mutate_scene", obj{"expected_revision": info["revision"], "commands": []obj{op}}, "READ_ONLY_TASK")
	s.call("end_task", update(ref, obj{"request_id": "end", "task_id": suggestion["task_id"]}))
	ticket := s.call("preflight_changes", update(pre, obj{"scope": obj{"scene_ids": []any{scene}, "properties": []string{"text"}}}))
	same(t, ticket["mode"], "direct")
	skipped := get(ticket, "groups", 0, "skipped", 0)
	same(t, get(skipped, "command_index"), 0.)
	check(t, slices.Contains(list(get(skipped, "impact_chain")), get(skipped, "path")), "missing impact")
	s.request("preflight_changes", update(pre, obj{"scope": obj{}}), "TASK_MISMATCH")
	same(t, s.call("validate_commands", obj{"expected_revision": ref["expected_revision"], "commands": []obj{op}})["skipped"], get(ticket, "groups", 0, "skipped"))
	sample := update(ref, obj{"preflight_id": ticket["preflight_id"], "scene_id": scene, "step_index": 0, "capture": true, "target": "native"})
	report := s.call("inspect_visuals", sample)
	same(t, report["candidate"], true)
	same(t, get(report, "layout", "renderer"), "mygo.offscreen")
	s.release(report["preview"].(obj))
	if os.Getenv("DZS_TEST_WEB") == "1" {
		web := s.call("inspect_visuals", update(sample, obj{"target": "html", "step_index": 1, "position_ms": 20, "width": 640, "height": 360}))
		same(t, get(web, "layout", "renderer"), "chromium.headless")
		same(t, get(web, "preview", "capture_source"), "chromium.headless")
		same(t, get(web, "layout", "statesChecked"), 1.)
		same(t, get(web, "preview", "state", "position_ms"), 20.)
		same(t, get(web, "layout", "viewport"), []any{640., 360.})
		s.release(web["preview"].(obj))
	}
	write := update(ref, obj{"preflight_id": ticket["preflight_id"], "request_id": "first-save"})
	saved := s.call("apply_changes", write)
	same(t, saved["applied"], 1.)
	same(t, s.call("apply_changes", write)["replayed"], true)
	s.request("apply_changes", update(write, obj{"preflight_id": "stale"}), "REQUEST_ID_REUSED")
	s.call("export_document", obj{"expected_revision": saved["revision"], "filename": "review.html"})
	undo := s.call("history", obj{"expected_revision": saved["revision"], "direction": "undo"})
	check(t, !strings.Contains(raw(s.call("get_document")), "One change, one decision."), "undo failed")
	next := update(ref, obj{"expected_revision": undo["revision"]})
	groups := []obj{{"id": "first", "operations": []obj{op}}, {"id": "other", "requires": []string{"first"}, "operations": []obj{{"type": "set_parameter", "scene_id": scene, "instance_id": get(heading, "instance_id"), "parameter_id": "heading", "value": "Five observations"}}}}
	change := s.call("preflight_changes", update(next, obj{"groups": groups}))
	same(t, change["mode"], "proposal")
	pending := s.call("create_proposal", update(next, obj{"request_id": "review", "preflight_id": change["preflight_id"]}))
	restarted := startAt(t, home, file)
	base := restarted.call("get_capabilities", obj{"detail": "summary"})
	status := restarted.call("get_change_status", obj{"document_id": base["document_id"], "request_id": "first-save"})
	same(t, status["status"], "committed")
	restarted.request("apply_changes", write, "REQUEST_STATUS_REQUIRED")
	p := restarted.call("get_proposal", obj{"proposal_id": pending["proposal_id"]})
	same(t, p["digest"], pending["digest"])
	decision := restarted.call("resolve_proposal", obj{"request_id": "ask", "document_id": base["document_id"], "expected_revision": base["revision"], "proposal_id": p["proposal_id"], "digest": p["digest"], "action": "accept"})
	same(t, decision["status"], "pending_review")
	same(t, decision["approval"], "local_author_only")
	same(t, restarted.call("get_capabilities", obj{"detail": "summary"})["revision"], base["revision"])
}
