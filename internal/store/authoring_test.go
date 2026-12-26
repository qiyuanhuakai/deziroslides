package store

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func teachingBook() O {
	d := sampleBook()
	d["entities"] = []any{O{"id": "node", "role": "subject", "name": "Node", "defaults": O{"text": "common"}}}
	sc := Find(d, "scenes", "s1")
	sc["occurrences"] = []any{O{"id": "use", "entityId": "node", "elementId": "A", "overrides": O{"text": "local"}}}
	Obj(sc["base"])["elements"] = append(List(Obj(sc["base"])["elements"]), tile("B"), tile("C"))
	sc["relations"] = []any{O{"id": "move", "type": "follow", "sourceId": "A", "targetId": "B", "params": O{"dx": 20.}}}
	d["components"] = []any{O{"id": "first", "name": "Block", "version": 1., "slots": []any{"body"}, "parameters": []any{O{"id": "span", "type": "number", "min": 10., "max": 200., "default": 90., "bindings": []any{O{"slot": "body", "property": "w"}}}}}}
	sc["instances"] = []any{O{"id": "block", "componentId": "first", "slots": O{"body": "C"}}}
	return d
}
func patchNode(id string, patch O) O {
	return O{"type": "update_base_element", "element_id": id, "scene_id": "s1", "patch": patch}
}
func TestSemanticCompile(t *testing.T) {
	d := teachingBook()
	orig := Copy(d)
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	local := p.Book.Scenes["s1"].Base
	if local.Elements["A"]["text"] != "local" || local.Elements["C"]["w"] != 90. || !reflect.DeepEqual(d, orig) {
		t.Fatal(local)
	}
	if got := p.Book.Semantics.Trace("/entities/@node", false); len(got) != 2 {
		t.Fatal(got)
	}
	req, _ := dzs.Features(d)
	if !slices.Contains(req, any(dzs.Semantics)) || !slices.Contains(req, any(dzs.Components)) {
		t.Fatal(req)
	}
	sc := Find(d, "scenes", "s1")
	sc["relations"] = append(List(sc["relations"]), O{"id": "loop", "type": "align", "sourceId": "B", "targetId": "A"})
	if _, e = Compile(d); e == nil || !strings.Contains(e.Error(), "CONSTRAINT_CYCLE") {
		t.Fatal(e)
	}
	sc["relations"] = append(List(sc["relations"])[:1], O{"id": "other", "type": "align", "sourceId": "C", "targetId": "B"})
	if _, e = Compile(d); e == nil || !strings.Contains(e.Error(), "CONSTRAINT_CONFLICT") {
		t.Fatal(e)
	}
	Obj(List(sc["relations"])[1])["strength"] = "soft"
	if p, e = Compile(d); e != nil || len(p.Book.Warnings) != 1 {
		t.Fatal(e)
	}
}
func TestSemanticDataKeys(t *testing.T) {
	d := teachingBook()
	row := O{"id": "zero", "values": O{"val": 0.}}
	set := O{"id": "set", "rows": []any{O{"id": "other", "values": O{"val": 25.}}, row}, "columns": []any{O{"id": "val", "title": "Units"}}}
	d["datasets"] = []any{set}
	sc := Find(d, "scenes", "s1")
	params := O{"datasetId": "set", "rowId": "zero", "columnId": "val", "property": "text", "format": "text", "suffix": " units", "null": "empty", "missing": "fallback", "fallback": "?"}
	sc["relations"] = []any{O{"id": "cell", "type": "data", "targetId": "B", "params": params}}
	check := func(want string) {
		t.Helper()
		p, e := Compile(d)
		if e != nil {
			t.Fatal(e)
		}
		if got := p.Book.Scenes["s1"].Base.Elements["B"]["text"]; got != want {
			t.Fatal(got, want)
		}
	}
	check("0 units")
	slices.Reverse(List(set["rows"]))
	check("0 units")
	Obj(row["values"])["val"] = nil
	check("")
	delete(Obj(row["values"]), "val")
	check("?")
	set["rows"] = append(List(set["rows"]), row)
	if _, e := Compile(d); e == nil {
		t.Fatal("duplicate row")
	}
}
func TestProtectionEffectiveAndOrigin(t *testing.T) {
	d := teachingBook()
	d["protections"] = []any{O{"id": "protect", "sceneId": "s1", "elementId": "C", "property": "layout", "level": "locked"}, O{"id": "preference", "sceneId": "s1", "elementId": "B", "property": "style", "level": "prefer"}}
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	before := s.Read()
	_, e = s.Commands(before.Revision, []any{O{"type": "set_parameter", "scene_id": "s1", "instance_id": "block", "parameter_id": "span", "value": 112.}}, false, false)
	if e == nil || !strings.Contains(e.Error(), "PROTECTED_FIELD") || s.Read() != before {
		t.Fatal("indirect change", e)
	}
	res, e := s.Commands(before.Revision, []any{patchNode("C", O{"x": 33., "text": "ok"}), patchNode("B", O{"style": O{"bg": "#123456"}})}, false, false)
	if e != nil || len(res.Skipped) != 1 || res.Applied != 2 || len(res.Preferred) == 0 {
		t.Fatal(e, res)
	}
	if SourceOf(s.Read().Doc, "/scenes/@s1/base/elements/@C/text") != "ai" {
		t.Fatal(s.Read().Doc)
	}
	if !s.History(false) || !reflect.DeepEqual(s.Read().Doc, before.Doc) {
		t.Fatal("origins not restored")
	}
	_, e = s.ManualCommands(s.Read().Revision, []any{patchNode("B", O{"y": 23.})}, false)
	if e != nil || SourceOf(s.Read().Doc, "/scenes/@s1/base/elements/@B/y") != "human" {
		t.Fatal(e)
	}
	res, e = s.Commands(s.Read().Revision, []any{patchNode("B", O{"y": 27.})}, true, false)
	if e != nil || len(res.Skipped) != 0 {
		t.Fatal("manual edit locked", e)
	}
}
func TestProposalConcurrentReview(t *testing.T) {
	s, e := New(teachingBook(), "")
	if e != nil {
		t.Fatal(e)
	}
	start := s.Read()
	groups := []ChangeGroup{{ID: "a", Operations: []any{patchNode("B", O{"x": 20.})}}, {ID: "b", Requires: []string{"a"}, Operations: []any{patchNode("B", O{"y": 30.})}}}
	p, _, e := PrepareProposal(start, Task{Mode: "proposal", Scope: O{"scene_ids": []any{"s1"}, "element_ids": []any{"B"}, "properties": []any{"layout"}}}, groups)
	if e != nil || s.Read() != start {
		t.Fatal(e)
	}
	cache := ReviewCache{t.TempDir()}
	if e = cache.Save(t.Context(), p); e != nil {
		t.Fatal(e)
	}
	p, e = cache.Load(start.DocumentID(), p.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Review(start, []string{"b"}, nil); e == nil {
		t.Fatal("missing prerequisite")
	}
	_, e = s.ManualCommands(start.Revision, []any{patchNode("B", O{"text": "human"})}, false)
	if e != nil {
		t.Fatal(e)
	}
	current := s.Read()
	test, e := p.Review(current, []string{"a"}, nil)
	if e != nil || test.Plan == nil || len(test.Conflicts) != 0 {
		t.Fatal(e, test)
	}
	if _, e = s.CommitReview(p, current.Revision, []string{"a"}, nil, "obsolete"); e == nil {
		t.Fatal("stale review")
	}
	if _, e = s.CommitReview(p, current.Revision, []string{"a"}, nil, test.Digest); e != nil {
		t.Fatal(e)
	}
	if e = cache.Finish(t.Context(), p, []string{"a"}, true); e != nil {
		t.Fatal(e)
	}
	if len(p.Groups) != 1 || len(p.Groups[0].Requires) != 0 {
		t.Fatal(p.Groups)
	}
	obj := Definition(Find(s.Read().Doc, "scenes", "s1"), "B")
	if obj["text"] != "human" || obj["x"] != 20. || obj["y"] == 30. {
		t.Fatal(obj)
	}
	_, e = s.ManualCommands(s.Read().Revision, []any{patchNode("B", O{"y": 50.})}, false)
	if e != nil {
		t.Fatal(e)
	}
	test, e = p.Review(s.Read(), p.All(), nil)
	if e != nil || len(test.Conflicts) != 1 {
		t.Fatal(e, test)
	}
	path := Str(test.Conflicts[0]["path"])
	decision := O{path: O{"use": "manual", "value": 42.}}
	test, e = p.Review(s.Read(), p.All(), decision)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitReview(p, s.Read().Revision, p.All(), decision, test.Digest); e != nil {
		t.Fatal(e)
	}
	if SourceOf(s.Read().Doc, path) != "human" {
		t.Fatal("manual resolution was not credited")
	}
	if e = cache.Finish(t.Context(), p, p.All(), true); e != nil || len(cache.List(start.DocumentID())) != 0 {
		t.Fatal(e)
	}
}
func TestCondensedRoute(t *testing.T) {
	d := sampleBook()
	sc := Find(d, "scenes", "s2")
	Obj(List(sc["steps"])[0])["ops"] = []any{O{"op_id": "move", "action": "update", "targetId": "A", "set": O{"x": 80.}, "anim": O{"type": "morph", "duration": 222.}}}
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	start := s.Read()
	c := O{"kind": "derive_route", "scene_id": "s2", "target_route": "brief", "stops": []any{"two"}}
	p, next, e := PrepareProposal(start, Task{Mode: "proposal", Scope: O{"scene_ids": []any{"s2"}, "create_routes": true}}, []ChangeGroup{{ID: "brief", Operations: []any{c}}})
	if e != nil || p == nil {
		t.Fatal(e)
	}
	short, e := next.Route("brief", false)
	if e != nil || len(short.Stops) != len(start.Stops)-1 || short.At(2).S.Elements["A"]["x"] != 80. || len(short.At(2).Span) != 2 || s.Read() != start {
		t.Fatal(e)
	}
	if _, e = p.Review(start, p.All(), nil); e != nil {
		t.Fatal(e)
	}
}

func TestSemanticPasteKeepsIndependentBindings(t *testing.T) {
	d := teachingBook()
	d["protections"] = []any{O{"id": "manual", "sceneId": "s1", "elementId": "B", "level": "prefer", "property": "style"}}
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	clip, e := CopyObjects(p, "s1", 0, []string{"A", "B", "C"})
	if e != nil {
		t.Fatal(e)
	}
	output := Copy(d)
	ids, e := PasteObjects(output, p, "s1", 0, "global", clip, true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Compile(output); e != nil {
		t.Fatal(e)
	}
	scene := Find(output, "scenes", "s1")
	for _, key := range []string{"relations", "occurrences", "instances"} {
		items := List(scene[key])
		if len(items) != 2 || Obj(items[0])["id"] == Obj(items[1])["id"] {
			t.Fatalf("%s %+v", key, items)
		}
	}
	rel := Obj(List(scene["relations"])[1])
	if !slices.Contains(ids, Str(rel["sourceId"])) || !slices.Contains(ids, Str(rel["targetId"])) || len(List(output["protections"])) != 2 {
		t.Fatal(rel, ids, output["protections"])
	}
}
func TestInheritedLocalEdits(t *testing.T) {
	s, e := New(teachingBook(), "")
	if e != nil {
		t.Fatal(e)
	}
	rev := s.Read().Revision
	if _, e = s.ManualCommands(rev, []any{patchNode("A", O{"text": "my label"}), patchNode("C", O{"w": 123.})}, false); e != nil {
		t.Fatal(e)
	}
	r := s.Read()
	sc := Find(r.Doc, "scenes", "s1")
	if r.Book.Scenes["s1"].Base.Elements["A"]["text"] != "my label" || r.Book.Scenes["s1"].Base.Elements["C"]["w"] != 123. || len(List(sc["overrides"])) != 1 {
		t.Fatal(sc)
	}
	if Obj(Find(r.Doc, "entities", "node")["defaults"])["text"] != "common" {
		t.Fatal("global change")
	}
	next := Copy(Find(r.Doc, "components", "first"))
	next["name"] = "other"
	if _, e = s.ManualCommands(r.Revision, []any{O{"type": "upsert_record", "collection": "components", "record": next}}, false); e == nil {
		t.Fatal("overwrote an embedded version")
	}
}

func TestSharedEntityLocalOverrideAndOffsetGuard(t *testing.T) {
	d := teachingBook()
	sc := Find(d, "scenes", "s1")
	sc["occurrences"] = append(List(sc["occurrences"]), O{"id": "shared", "elementId": "B", "entityId": "node"})
	d["protections"] = []any{O{"id": "tag", "sceneId": "s1", "elementId": "B", "property": "offset", "level": "locked"}}
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	ent := Copy(Find(d, "entities", "node"))
	Obj(ent["defaults"])["text"] = "new default"
	if _, e = s.ManualCommands(s.Read().Revision, []any{O{"type": "upsert_record", "collection": "entities", "record": ent}}, false); e != nil {
		t.Fatal(e)
	}
	elements := s.Read().Book.Scenes["s1"].Base.Elements
	if elements["A"]["text"] != "local" || elements["B"]["text"] != "new default" {
		t.Fatal(elements)
	}
	if _, e = s.Commands(s.Read().Revision, []any{patchNode("A", O{"x": 80.})}, true, false); e != nil {
		t.Fatalf("offset locked, source move permitted: %v", e)
	}
	rel := Copy(Find(sc, "relations", "move"))
	Obj(rel["params"])["dx"] = 42.
	_, e = s.Commands(s.Read().Revision, []any{O{"type": "upsert_scene_item", "scene_id": "s1", "collection": "relations", "record": rel}}, true, false)
	if e == nil || !strings.Contains(e.Error(), "PROTECTED_FIELD") {
		t.Fatal(e)
	}
	if _, e = s.ManualCommands(s.Read().Revision, []any{O{"type": "edit_protections", "protections": []any{}}}, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Commands(s.Read().Revision, []any{O{"type": "edit_protections", "protections": []any{}}}, false, false); e == nil {
		t.Fatal("agent touched author-only command")
	}
}

func TestDuplicateSharedOrIndependentDataset(t *testing.T) {
	for _, isolated := range []bool{false, true} {
		d := teachingBook()
		d["datasets"] = []any{O{"id": "numbers", "columns": []any{O{"id": "x", "title": "X"}}, "rows": []any{O{"id": "j", "values": O{"x": 36.}}}}}
		sc := Find(d, "scenes", "s1")
		sc["relations"] = append(List(sc["relations"]), O{"id": "label", "targetId": "C", "type": "data", "params": O{"datasetId": "numbers", "columnId": "x", "rowId": "j", "property": "text", "format": "text"}})
		s, e := New(d, "")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.ManualCommands(s.Read().Revision, []any{O{"type": "duplicate_instance", "scene_id": "s1", "instance_id": "block", "copy_data": isolated}}, false); e != nil {
			t.Fatal(e)
		}
		d = s.Read().Doc
		sc = Find(d, "scenes", "s1")
		ins := List(sc["instances"])
		if len(ins) != 2 || len(List(sc["relations"])) != 3 {
			t.Fatal(sc)
		}
		copyID := Str(Obj(Obj(ins[1])["slots"])["body"])
		rel := Obj(List(sc["relations"])[2])
		if copyID == "C" || rel["targetId"] != copyID || (Obj(rel["params"])["datasetId"] != "numbers") != isolated {
			t.Fatal(rel, ins)
		}
		if !s.History(false) || len(List(s.Read().Doc["datasets"])) != 1 {
			t.Fatal("copy undo")
		}
	}
}

func TestVisualIntentInvalidatedAndHumanOnly(t *testing.T) {
	s, err := New(teachingBook(), "")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	sig := IntentSignature(r.Plan, "s1", "A", "B", 0)
	if sig == "" {
		t.Fatal("missing signature")
	}
	intent := O{"type": "visual_intent", "code": "TEXT_OVERLAP", "scene_id": "s1", "element_id": "A", "step": 0, "other": "B", "signature": sig}
	if _, e := s.Commands(r.Revision, []any{intent}, true, false); e == nil {
		t.Fatal("agent ignored a finding")
	}
	if _, e := s.ManualCommands(r.Revision, []any{intent}, false); e != nil {
		t.Fatal(e)
	}
	if len(List(s.Read().Doc["x-visualIntent"])) != 1 {
		t.Fatal("missing intent")
	}
	if _, e := s.ManualCommands(s.Read().Revision, []any{patchNode("B", O{"y": 127.})}, false); e != nil {
		t.Fatal(e)
	}
	if IntentSignature(s.Read().Plan, "s1", "A", "B", 0) == sig {
		t.Fatal("old signature")
	}
	if _, e := s.ManualCommands(s.Read().Revision, []any{intent}, false); e == nil {
		t.Fatal("stale intent")
	}
}
