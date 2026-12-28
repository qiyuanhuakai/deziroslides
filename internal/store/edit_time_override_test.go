package store

import (
	"strings"
	"testing"
)

func TestTimedOverrideIdentity(t *testing.T) {
	row := O{"id": "left", "scope": "step-only", "targetId": "A", "property": "style.color", "value": "#330000", "stepId": "s"}
	step := O{"id": "s"}
	sc := O{"overrides": []any{row}, "steps": []any{step}}
	src := TimedField{OpID: "override_left", StepID: "s", Scope: "step-only", Kind: "update"}
	if TimedOverride(sc, src, "A", "style.color") == nil || TimedOverride(sc, src, "B", "style.color") != nil || TimedOverride(sc, src, "A", "w") != nil {
		t.Fatal("owner")
	}
	step["ops"] = []any{O{"op_id": "override_left", "action": "update", "targetId": "A"}}
	if TimedOverride(sc, src, "A", "style.color") != nil {
		t.Fatal("handwritten")
	}
	delete(step, "ops")
	src.Scope = "from-step"
	if TimedOverride(sc, src, "A", "style.color") != nil {
		t.Fatal("scope")
	}
}
func TestTimedOverrideInsertion(t *testing.T) {
	d := teachingBook()
	s := Find(d, "scenes", "s1")
	s["steps"] = []any{O{"id": "main", "ops": []any{O{"op_id": "later", "action": "update", "targetId": "C", "set": O{"x": 55.}, "at": 550.}}, "minDurationMs": 1200.}}
	s["overrides"] = []any{O{"id": "width", "targetId": "C", "stepId": "main", "scope": "step-only", "property": "w", "value": 137.}}
	plan, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	local, err := plan.Local("", "s1")
	if err != nil {
		t.Fatal(err)
	}
	put := func(ms int) error {
		return EditLocal(d, "", "s1", func(doc O) error {
			return (Edit{I: 1, Doc: doc, Plan: local, Scope: "from-step"}).PatchSource(ms, "C", O{"y": 82.}, "timeFrom")
		})
	}
	h := Digest(d)
	if err := put(800); err == nil || !strings.Contains(err.Error(), "TIME_DRIFT") || Digest(d) != h {
		t.Fatal("would shift implicit override", err)
	}
	if err := put(250); err != nil {
		t.Fatal("unrelated edit should be allowed", err)
	}
	plan, err = Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	local, err = plan.Local("", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if f := local.SourceAt(1, 900, "C", "w"); f.Start != 550 || f.OpID != "override_width" || len(List(Find(s, "steps", "main")["ops"])) != 2 {
		t.Fatal(f)
	}
}
