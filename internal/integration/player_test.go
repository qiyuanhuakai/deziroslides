package integration

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInstalledPlayer(t *testing.T) {
	s := start(t, "examples/traversal.deziro.json")
	cap := s.call("get_capabilities")
	same(t, len(list(get(cap, "command_schema", "oneOf"))), len(list(cap["command_names"])))
	check(t, slices.Contains(list(cap["command_names"]), any("insert_slide")), "command missing")
	doc := s.call("get_document")
	same(t, get(doc, "document", "schemaVersion"), "2.0.0")
	args := obj{"expected_revision": doc["revision"], "filename": "out.html"}
	s.call("export_document", args)
	s.request("export_document", args, "OUTPUT_EXISTS")
	s.request("export_document", update(args, obj{"filename": "../out.html"}), "INVALID_OUTPUT_NAME")
	s.call("export_document", update(args, obj{"filename": "edit.deziro.json"}))
	same(t, parse(t, readFile(t, filepath.Join(s.out, "edit.deziro.json"))), doc["document"])
	p := s.frame(obj{"step_index": 2})
	same(t, p["revision"], doc["revision"])
	same(t, p["step_id"], "step_2")
	check(t, len(list(get(p, "bounds", "A"))) == 4 && number(p["width"]) >= 1000 && number(p["height"]) >= 600, "bad capture")
	summary := s.call("get_scene_summary")
	same(t, summary["step_index"], 0.)
	args = obj{"step_index": 2}
	if id := summary["slide_id"]; id != nil {
		args["slide_id"] = id
	}
	same(t, s.call("get_step_state", args)["step_id"], "step_2")
	for _, algo := range []string{"dagre", "force"} {
		out := s.call("auto_layout_graph", obj{"step_index": 1, "node_ids": []string{"A", "B", "C"}, "edge_ids": []string{"arcAB", "arcAC"}, "algo": algo})
		same(t, len(list(out["positions"])), 3)
	}
}
func TestInstalledBook(t *testing.T) {
	s := start(t, "")
	fixtureData := parse(t, readFile(t, fixture("scripts/testdata/book.json")))
	rev := s.call("get_capabilities", obj{"detail": "summary"})["revision"]
	commit := func(changes any) obj {
		t.Helper()
		req := obj{"expected_revision": rev, "commands": changes}
		same(t, s.call("validate_commands", req)["revision"], rev)
		result := s.call("mutate_scene", req)
		same(t, int(number(result["applied"])), len(list(changes)))
		rev = result["revision"]
		return result
	}
	undo := func() { rev = s.call("history", obj{"expected_revision": rev, "direction": "undo"})["revision"] }
	state := func(name string) obj {
		return get(s.call("get_step_state", obj{"slide_id": "qa" + name, "step_index": 0}), "S", "elements").(obj)
	}
	snap := func() any { return s.frame(obj{"slide_id": "qaSouth", "expected_revision": rev})["content_digest"] }
	commit(fixtureData["initial"])
	triples := state("Layout")
	changed := commit([]any{obj{"type": "apply_layout", "slide_id": "qaLayout", "layout_id": "compare"}})
	check(t, strings.Contains(raw(changed["warnings"]), "UNPLACED_CONTENT"), "missing placement warning")
	count := 0
	halves := state("Layout")
	for id, v := range triples {
		if get(halves, id, "visible") == false && get(v, "visible") != false {
			count++
		}
	}
	same(t, count, 2)
	undo()
	same(t, state("Layout"), triples)
	old, image := state("South"), snap()
	same(t, get(old, "ref", "content"), "Plot 1")
	same(t, get(old, "label", "style", "fontFamily"), "sans-serif")
	same(t, get(old, "label", "style", "color"), "#7847ae")
	commit(fixtureData["edits"])
	edit := state("South")
	same(t, get(edit, "label", "style", "fontFamily"), "monospace")
	same(t, get(edit, "label", "style", "color"), "#146850")
	same(t, get(edit, "local", "style", "fontFamily"), "serif")
	same(t, get(edit, "local", "style", "color"), "#336699")
	for _, k := range []string{"plot", "sheet"} {
		same(t, get(edit, k, "x-dataset", "rows", 0, "values", "y"), 23.)
	}
	check(t, image != snap(), "image did not refresh")
	same(t, get(edit, "ref", "content"), "Plot 1")
	commit(fixtureData["order"])
	toc := get(state("Agenda"), "contents", "content").(string)
	check(t, !strings.Contains(toc, "QA Layout") && strings.Index(toc, "QA North") > strings.Index(toc, "QA South") && strings.Contains(toc, "QA South"), "incorrect order")
	same(t, get(state("South"), "ref", "content"), "Plot 2")
	for _, ext := range []string{"html", "png", "pdf"} {
		result := s.call("export_document", obj{"filename": "qa." + ext, "expected_revision": rev, "route": "qaShort"})
		same(t, result["pages"], 3.)
		files := list(result["files"])
		n := 1
		if ext == "png" {
			n = 3
		}
		same(t, len(files), n)
		for _, name := range files {
			b := readFile(t, filepath.Join(s.out, name.(string)))
			check(t, len(b) > 1000 && !bytes.Contains(b, []byte("PRIVATE_NOTES_SENTINEL")) && !(ext == "html" && bytes.Contains(b, []byte("QA Layout"))), "unsafe export")
		}
	}
	undo()
	same(t, state("South"), edit)
	undo()
	same(t, state("South"), old)
	undo()
	s.request("get_step_state", obj{"slide_id": "qaLayout", "step_index": 0}, "NOT_FOUND")
}
func TestInstalledExplore(t *testing.T) {
	s := start(t, "examples/explore.deziro.json")
	doc := s.call("get_document")
	base := obj{"scene_id": "root", "step_index": 1, "position_ms": 430}
	pose := []obj{{"type": "activate", "elementId": "info"}, {"type": "fan", "spacing": 90}, {"type": "camera", "camera": obj{"tiltX": 12, "tiltY": 8}}}
	deep := append(slices.Clone(pose), obj{"type": "activate", "elementId": "tick1"}, obj{"type": "activate", "elementId": "middle"})
	a := s.frame(update(base, obj{"interactions": pose}))
	b := s.frame(update(base, obj{"interactions": deep}))
	same(t, get(b, "state", "stack"), []any{"root", "origin"})
	same(t, get(b, "state", "scene_id"), "zoom")
	check(t, get(b, "bounds", "center") != nil, "missing nested content")
	again := s.frame(update(base, obj{"interactions": append(deep, obj{"type": "return"}, obj{"type": "return"})}))
	same(t, get(again, "state", "camera"), get(a, "state", "camera"))
	same(t, again["bounds"], a["bounds"])
	actions := []obj{{"type": "activate", "elementId": "dot", "viewId": "view1"}, {"type": "track", "locked": true}}
	target := obj{"scene_id": "matrix", "stage": "motion", "progress": .58, "interactions": actions}
	shot := s.frame(target)
	same(t, get(shot, "state", "columns", "view2", "missing"), true)
	same(t, get(shot, "state", "columns", "view1", "step"), 2.)
	ms := number(get(shot, "state", "columns", "view1", "ms"))
	check(t, ms > 103.9999 && ms < 104.0001, "wrong local clock", ms)
	same(t, len(list(get(shot, "state", "highlights"))), 4)
	same(t, get(shot, "state", "tracking"), true)
	check(t, get(shot, "bounds", "view0/dot") != nil && get(shot, "bounds", "view2/dot") == nil, "wrong view filter")
	pair := s.frame(update(target, obj{"mode": "pair", "view_ids": []string{"view0", "view1"}, "interactions": append(slices.Clone(actions), obj{"type": "compare", "mode": "single", "ids": []string{"view1"}}, obj{"type": "columnStep", "viewId": "view1", "step": 3})}))
	same(t, get(pair, "state", "columns", "view1", "step"), 3.)
	same(t, get(pair, "state", "columns", "view3"), get(shot, "state", "columns", "view3"))
	same(t, len(pair["views"].(obj)), 2)
	s.request("wait_for_render_settle", obj{"scene_id": "matrix", "stage": "oops", "step_index": 0, "progress": .58}, "STAGE_CONFLICT")
	result := s.call("export_document", update(target, obj{"expected_revision": doc["revision"], "filename": "compare.png", "width": 1280}))
	same(t, result["pages"], 1.)
	check(t, len(readFile(t, filepath.Join(s.out, "compare.png"))) > 12000, "empty export")
	same(t, s.call("get_document"), doc)
}
