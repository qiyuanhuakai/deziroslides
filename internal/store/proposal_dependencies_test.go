package store

import (
	"slices"
	"strings"
	"testing"
)

func TestProposalRequiresScopedReferences(t *testing.T) {
	d := memberFixture()
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	linked := func(src string) O {
		return O{"type": "upsert_scene_item", "collection": "relations", "scene_id": "s1", "record": O{"id": "linked", "type": "follow", "sourceId": src, "targetId": "C"}}
	}
	groups := []ChangeGroup{{ID: "add", Operations: []any{O{"type": "create_base_element", "scene_id": "s1", "element": tile("D")}}}, {ID: "bind", Operations: []any{linked("D")}}, {ID: "style", Operations: []any{patchNode("A", O{"text": "label"})}}}
	p, _, e := PrepareProposal(s.Read(), Task{Mode: "proposal"}, groups)
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(p.Groups[1].Requires, []string{"add"}) || len(p.Groups[2].Requires) != 0 {
		t.Fatalf("wrong dependencies: %v", p.Groups)
	}
	if _, e = p.Review(s.Read(), []string{"bind"}, nil); e == nil || !strings.Contains(e.Error(), "MISSING_PREREQUISITE") {
		t.Fatal(e)
	}
	c := ReviewCache{Dir: t.TempDir()}
	if e = c.Save(t.Context(), p); e != nil {
		t.Fatal(e)
	}
	if e = c.Finish(t.Context(), p, []string{"add"}, false); e != nil {
		t.Fatal(e)
	}
	old, e := c.Load(s.Read().DocumentID(), p.ID)
	if e != nil || !slices.Equal(old.Reviewable(), []string{"style"}) {
		t.Fatal(e, old)
	}
	next, plan, e := old.Amend(s.Read(), []ChangeGroup{{ID: "bind", Operations: []any{linked("A")}}})
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(next.Reviewable(), []string{"bind", "style"}) || Find(Find(plan.Doc, "scenes", "s1"), "relations", "linked")["sourceId"] != "A" {
		t.Fatal(next)
	}
	if e = c.Replace(t.Context(), old, next); e != nil || next.Digest == old.Digest {
		t.Fatal(e)
	}
	if Definition(Find(s.Read().Doc, "scenes", "s1"), "D") != nil || s.Read().Dirty {
		t.Fatal("candidate leaked")
	}
}
func TestProposalReportsAllIndependentConflicts(t *testing.T) {
	s, e := New(memberFixture(), "")
	if e != nil {
		t.Fatal(e)
	}
	p, _, e := PrepareProposal(s.Read(), Task{Mode: "proposal"}, []ChangeGroup{{ID: "one", Operations: []any{patchNode("A", O{"text": "proposed A"})}}, {ID: "two", Operations: []any{patchNode("B", O{"text": "proposed B"})}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ManualCommands(s.Read().Revision, []any{patchNode("A", O{"text": "real A"}), patchNode("B", O{"text": "real B"})}, false); e != nil {
		t.Fatal(e)
	}
	v, e := p.Review(s.Read(), p.All(), nil)
	if e != nil || len(v.Conflicts) != 2 || v.Plan != nil {
		t.Fatal(e, v)
	}
}

func TestRebindAndSplitGroupsLocally(t *testing.T) {
	s, e := New(memberFixture(), "")
	if e != nil {
		t.Fatal(e)
	}
	p, _, e := PrepareProposal(s.Read(), Task{Mode: "proposal"}, []ChangeGroup{
		{ID: "add", Operations: []any{O{"type": "create_base_element", "scene_id": "s1", "element": tile("E")}}},
		{ID: "bind", Operations: []any{O{"type": "upsert_scene_item", "collection": "relations", "scene_id": "s1", "record": O{"id": "linked", "type": "follow", "sourceId": "E", "targetId": "C"}}, patchNode("A", O{"text": "new"})}},
	})
	if e != nil {
		t.Fatal(e)
	}
	p.Groups = p.Groups[1:]
	targets, e := p.RepairTargets(s.Read(), "bind")
	if e != nil {
		t.Fatal(e)
	}
	change := O{}
	for _, obj := range targets {
		if obj["missing"] == true {
			change[Str(obj["id"])] = "A"
		}
	}
	if len(change) != 1 {
		t.Fatal(targets)
	}
	updated, e := p.EditGroup(s.Read(), "bind", change, true)
	if e != nil {
		t.Fatal(e)
	}
	ids := updated.Reviewable()
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	for _, id := range ids {
		v, e := updated.Review(s.Read(), []string{id}, nil)
		if e != nil || v.Plan == nil {
			t.Fatal(e, v)
		}
	}
	if Obj(Obj(p.Groups[0].Operations[0])["record"])["sourceId"] != "E" || s.Read().Dirty {
		t.Fatal("editing the proposal mutated the original")
	}
}
