package store

import (
	"reflect"
	"strings"
	"testing"
)

func TestScopedFirstOverrideAndParameter(t *testing.T) {
	for _, tc := range []struct {
		key, prop string
		cmd       O
		want      any
	}{
		{"A", "text", patchNode("A", O{"text": "new"}), "new"},
		{"C", "w", patchNode("C", O{"w": 110.}), 110.},
		{"C", "w", O{"type": "set_parameter", "scene_id": "s1", "instance_id": "block", "parameter_id": "span", "value": 117.}, 117.},
	} {
		d := teachingBook()
		delete(Find(Find(d, "scenes", "s1"), "occurrences", "use"), "overrides")
		s, err := New(d, "")
		if err != nil {
			t.Fatal(err)
		}
		task := Task{Mode: "proposal", Scope: O{"element_ids": []any{tc.key}, "properties": []any{tc.prop}}}
		p, _, e := PrepareProposal(s.Read(), task, []ChangeGroup{{ID: "change", Operations: []any{tc.cmd}}})
		if e != nil {
			t.Errorf("first edit of inherited %s.%s: %v", tc.key, tc.prop, e)
			continue
		}
		v, e := p.Review(s.Read(), p.All(), nil)
		if e != nil || v.Plan == nil || v.Plan.Book.Scenes["s1"].Base.Elements[tc.key][tc.prop] != tc.want {
			t.Errorf("missing first override or parameter %s %v %v", tc.key, e, v)
		}
	}
}

func TestReviewFirstStyleFields(t *testing.T) {
	d := teachingBook()
	delete(Definition(Find(d, "scenes", "s1"), "B"), "style")
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	p, _, e := PrepareProposal(s.Read(), Task{Mode: "proposal"}, []ChangeGroup{{ID: "fore", Operations: []any{patchNode("B", O{"style": O{"color": "#113477"}})}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ManualCommands(s.Read().Revision, []any{patchNode("B", O{"style": O{"bg": "#ccdd22"}})}, false); e != nil {
		t.Fatal(e)
	}
	current := s.Read()
	v, e := p.Review(current, p.All(), nil)
	if e != nil || v.Plan == nil || len(v.Conflicts) > 0 {
		t.Fatal("disjoint style properties conflicted", e, v)
	}
	if _, e = s.CommitReview(p, current.Revision, p.All(), nil, v.Digest); e != nil {
		t.Fatal(e)
	}
	if !s.History(false) || !reflect.DeepEqual(s.Read().Doc, current.Doc) {
		t.Fatal("atomic undo")
	}
}

func TestPreventDependencyBypass(t *testing.T) {
	d := teachingBook()
	d["protections"] = []any{O{"id": "position", "sceneId": "s1", "elementId": "B", "property": "position", "level": "locked"}}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	before := s.Read()
	if _, err = s.Commands(before.Revision, []any{patchNode("A", O{"x": 13.})}, true, false); err == nil || !strings.Contains(err.Error(), "PROTECTED_FIELD") || s.Read() != before {
		t.Fatal(err)
	}
}

func TestConcurrentInheritedField(t *testing.T) {
	for _, value := range []float64{111, 123} {
		s, e := New(teachingBook(), "")
		if e != nil {
			t.Fatal(e)
		}
		p, _, e := PrepareProposal(s.Read(), Task{Mode: "proposal"}, []ChangeGroup{{ID: "size", Operations: []any{patchNode("C", O{"w": 111.})}}})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.ManualCommands(s.Read().Revision, []any{patchNode("C", O{"w": value})}, false); e != nil {
			t.Fatal(e)
		}
		v, e := p.Review(s.Read(), p.All(), nil)
		if e != nil {
			t.Fatal(e)
		}
		if value == 111 {
			if len(v.Changes) > 0 || len(v.Conflicts) > 0 {
				t.Fatal("same value is a no-op", v)
			}
			continue
		}
		if len(v.Conflicts) != 1 {
			t.Fatal("concurrent writes treated as independent", v)
		}
		path := Str(v.Conflicts[0]["path"])
		v, e = p.Review(s.Read(), p.All(), O{path: O{"use": "proposed"}})
		if e != nil || v.Plan == nil || v.Plan.Book.Scenes["s1"].Base.Elements["C"]["w"] != 111. || len(List(Find(v.Plan.Doc, "scenes", "s1")["overrides"])) != 1 {
			t.Fatal(e, v)
		}
	}
}
func TestParameterOrigins(t *testing.T) {
	s, _ := New(teachingBook(), "")
	_, e := s.ManualCommands(s.Read().Revision, []any{O{"type": "set_parameter", "scene_id": "s1", "instance_id": "block", "parameter_id": "span", "value": 121.}}, false)
	if e != nil {
		t.Fatal(e)
	}
	rows := s.Read().SemanticRows(O{"scene_id": "s1", "element_id": "C", "origin": "human"})
	if len(rows) != 1 || Obj(rows[0]["origins"])["w"] != "human" || Obj(rows[0]["inherited_from"])["w"] != "/scenes/@s1/instances/@block/values/span" {
		t.Fatal(rows)
	}
}

func TestCommandCannotForgeSource(t *testing.T) {
	s, e := New(teachingBook(), "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ManualCommands(s.Read().Revision, []any{patchNode("B", O{"x": 33.})}, false); e != nil {
		t.Fatal(e)
	}
	sc := Copy(Find(s.Read().Doc, "scenes", "s1"))
	sc["origins"] = O{"/base/elements/@B/x": "template", "/base/elements/@B/y": "human"}
	Definition(sc, "B")["y"] = 22.
	if _, e = s.Commands(s.Read().Revision, []any{O{"type": "upsert_record", "collection": "scenes", "record": sc}}, true, false); e != nil {
		t.Fatal(e)
	}
	r := s.Read()
	if SourceOf(r.Doc, "/scenes/@s1/base/elements/@B/x") != "human" || SourceOf(r.Doc, "/scenes/@s1/base/elements/@B/y") != "ai" {
		t.Fatal(Find(r.Doc, "scenes", "s1")["origins"])
	}
}
