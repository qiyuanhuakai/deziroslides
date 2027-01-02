package integration

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestInstalledLua(t *testing.T) {
	if os.Getenv("DZS_TEST_GUI") == "1" {
		t.Skip("private headless draft")
	}
	s := start(t, "", "--allow-lua", "--lua-source", "figure="+fixture("examples/lua/figure.lua"))
	cap := s.call("get_capabilities", obj{"detail": "summary"})
	check(t, cap["command_schema"] == nil && get(cap, "lua", "lua.authoring.v1", "authorized") == true, "expected summary and grant")
	base := obj{"document_id": cap["document_id"], "expected_revision": cap["revision"]}
	preview := update(base, obj{"new_document": true, "language": "lua", "mode": "direct", "source_ref": "figure", "repair": "safe", "checks": []string{"layout", "visibility", "animation", "data_binding"}})
	s.request("preview_lua", update(preview, obj{"source_ref": "../extra.lua"}), "SOURCE_NOT_GRANTED")
	s.request("preview_lua", update(preview, obj{"language": "js"}), "unsupported_script_language")
	p := s.call("preview_lua", preview)
	check(t, p["ready"] == true && len(list(p["sampled_frames"])) == 3 && p["source_digest"] != nil, "no checked candidate", p["code"])
	frames := []obj{}
	for _, ms := range []int{0, 1200, 2400} {
		frames = append(frames, obj{"step_index": 1, "position_ms": ms})
	}
	proof := s.call("inspect_visuals", obj{"preflight_id": p["preflight_id"], "scene_id": "harmonics", "frames": frames})
	same(t, proof["checked_samples"], 3.)
	for i, shot := range list(proof["frames"]) {
		s.release(shot.(obj))
		if i > 0 {
			same(t, get(shot, "diff", "image_changed"), true)
		}
	}
	req := update(base, obj{"preflight_id": p["preflight_id"], "request_id": "local-curve"})
	result := s.call("apply_changes", req)
	same(t, s.call("apply_changes", req)["replayed"], true)
	same(t, s.call("get_change_status", obj{"request_id": "local-curve", "document_id": base["document_id"]})["matches_current"], true)
	rev := result["revision"]
	ctx := s.call("get_authoring_context", obj{"since_revision": cap["revision"]})
	check(t, strings.Contains(raw(ctx["changes"]), "harmonics"), "unreported change")
	for _, doc := range []obj{ctx, s.call("get_document"), s.call("get_scene", obj{"scene_id": "harmonics"})} {
		check(t, !strings.Contains(raw(doc), "math.cos"), "unauthorized source disclosure")
	}
	s.request("get_lua_source", obj{"document_id": base["document_id"], "expected_revision": rev, "scene_id": "harmonics", "binding_id": p["binding_id"]}, "SOURCE_NOT_GRANTED")
	s.call("save_as", obj{"expected_revision": rev, "filename": "curve.dzs"})
	file := filepath.Join(s.out, "curve.dzs")
	saved := parse(t, s.run("", false, "validate", file, "--json", "--full", "--visual"))
	check(t, saved["ok"] == true, "saved curve failed validation", saved["code"])
	rebuilt := start(t, file, "--allow-lua", "--read-lua", "harmonics/"+p["binding_id"].(string))
	info := rebuilt.call("get_capabilities", obj{"detail": "summary"})
	q := obj{"document_id": info["document_id"], "expected_revision": info["revision"], "scene_id": "harmonics", "binding_id": p["binding_id"]}
	src := rebuilt.call("get_lua_source", q)
	same(t, src["source_digest"], p["source_digest"])
	patch := update(q, obj{"source": src["source"], "source_digest": src["source_digest"], "language": "lua", "mode": "proposal", "parameters": obj{"amplitude": .5}})
	other := rebuilt.call("preview_lua", patch)
	w := obj{"request_id": "proposal", "document_id": q["document_id"], "expected_revision": q["expected_revision"], "preflight_id": other["preflight_id"]}
	rebuilt.request("apply_changes", w, "PROPOSAL_REQUIRED")
	w["request_id"] = "review"
	draft := rebuilt.call("create_proposal", w)
	check(t, draft["proposal_id"] != nil, "proposal missing")
	status := rebuilt.call("resolve_proposal", obj{"document_id": q["document_id"], "expected_revision": q["expected_revision"], "request_id": "review-only", "proposal_id": draft["proposal_id"], "digest": draft["digest"], "action": "accept"})
	same(t, status["approval"], "local_author_only")
}
func TestInstalledGuide(t *testing.T) {
	// The examples in the protocol reference are executable fixtures.
	blocks := regexp.MustCompile("(?s)"+regexp.QuoteMeta("```json")+"\r?\n(.*?)```").FindAllSubmatch(readFile(t, fixture("docs/mcp.md")), -1)
	check(t, len(blocks) >= 6, "guide must provide full examples")
	req := func(i int, revision any) obj {
		return update(parse(t, blocks[i][1]), obj{"expected_revision": revision})
	}
	s := start(t, "examples/geometry.deziro.json")
	before := s.call("get_document")
	rev := before["revision"]
	draft := req(0, rev)
	same(t, s.call("validate_commands", draft)["revision"], rev)
	same(t, s.call("get_document")["revision"], rev)
	saved := s.call("mutate_scene", draft)
	same(t, saved["applied"], 2.)
	s.request("mutate_scene", draft, "CONFLICT")
	proof := s.call("wait_for_render_settle", req(1, saved["revision"]))
	check(t, get(proof, "bounds", "title") != nil, "missing title")
	s.release(proof)
	files := s.call("export_document", req(2, saved["revision"]))
	same(t, files["pages"], 3.)
	same(t, get(files, "files", 0), "summary.html")
	b := readFile(t, filepath.Join(s.out, "summary.html"))
	check(t, len(b) > 4096, "missing output")
	for _, row := range list(get(before, "document", "slides")) {
		if note, _ := get(row, "note").(string); note != "" {
			check(t, !bytes.Contains(b, []byte(note)), "leaked notes")
		}
	}
	s.call("history", req(3, saved["revision"]))
	same(t, s.call("get_document")["document"], before["document"])
	p := start(t, "examples/dzs/geometry.dzs", "--package", fixture("examples/dzs/minimal.dzss"), "--package", fixture("examples/dzs/minimal.dzst"))
	index := p.call("get_document_index")
	args := req(4, index["revision"])
	check(t, get(p.call("preflight_insert_scene", args), "review", "issues") == nil, "invalid insertion")
	add := p.call("insert_scene", args)
	save := p.call("save_as", req(5, add["revision"]))
	reopened := p.call("get_document_index", obj{"package_id": save["package_id"]})
	same(t, reopened["document_id"], save["document_id"])
	same(t, len(list(reopened["slides"])), len(list(index["slides"]))+1)
}
func TestInstalledDZS(t *testing.T) {
	s := start(t, "examples/dzs/geometry.dzs")
	idx := s.call("get_document_index")
	revision := idx["revision"]
	scene, slide := get(idx, "slides", 0, "scene_id"), get(idx, "slides", 0, "slide_id")
	same(t, get(s.call("get_slide", obj{"slide_id": slide}), "slide", "sceneId"), scene)
	items := list(s.call("list_assets")["assets"])
	if len(items) > 0 {
		for _, row := range items {
			same(t, get(row, "data"), nil)
		}
		chunk := s.call("read_asset_chunk", obj{"asset_id": get(items, 0, "id"), "expected_revision": revision, "offset": 0, "length": 7})
		b, e := base64.StdEncoding.DecodeString(chunk["data"].(string))
		check(t, e == nil && len(b) == 7, "wrong chunk")
	}
	args := obj{"expected_revision": revision, "no_previews": true}
	s.request("save_as", update(args, obj{"filename": "../escape.dzs"}), "INVALID")
	s.call("save_as", update(args, obj{"filename": "working.dzs"}))
	s.call("create_template", update(args, obj{"filename": "lab.dzst"}))
	newFile := s.call("instantiate_template", update(args, obj{"package_id": "lab.dzst", "filename": "new.dzs"}))
	check(t, newFile["document_id"] != idx["document_id"], "template reused identity")
	s.call("extract_scene", update(args, obj{"filename": "sample.dzss", "scene_id": scene, "resolve": "detach"}))
	in := obj{"expected_revision": revision, "package_id": "sample.dzss", "slide_id": slide, "mode": "page"}
	same(t, get(s.call("preflight_insert_scene", in), "review", "issues"), nil)
	same(t, s.call("get_document_index")["revision"], revision)
	done := s.call("insert_scene", in)
	s.request("insert_scene", in, "CONFLICT")
	s.frame(obj{"slide_id": done["slide_id"]})
	s.call("save_document", obj{"no_previews": true, "expected_revision": done["revision"]})
	same(t, s.call("validate_package", obj{"package_id": "sample.dzss"})["valid"], true)
	reopened := s.call("get_document_index", obj{"package_id": "working.dzs"})
	same(t, len(list(reopened["slides"])), len(list(idx["slides"]))+1)
}
