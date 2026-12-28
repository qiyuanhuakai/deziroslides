package store

import (
	"strings"
	"testing"
)

func timedContentCase() (O, O) {
	d, s := motionFixture()
	change := func(id string, at float64, set O) O {
		return O{"action": "update", "op_id": id, "at": at, "targetId": "a", "set": set, "anim": O{"type": "morph", "duration": 0.}}
	}
	move := change("move", 100, O{"x": 340.})
	move["anim"] = O{"type": "morph", "duration": 700.}
	s["steps"] = []any{O{"id": "words", "minDurationMs": 1500., "ops": []any{
		change("last", 850, O{"content": "Last"}),
		move,
		change("first", 120, O{"content": "First"}),
		O{"action": "create", "op_id": "make", "at": 150., "element": O{"id": "note", "type": "text", "x": 0., "y": 0., "w": 400., "h": 88., "content": "Old"}, "anim": O{"type": "fade", "duration": 200.}},
		O{"action": "delete", "op_id": "remove", "at": 700., "targetId": "note", "anim": O{"type": "fade", "duration": 150.}},
	}}}
	return d, O{"type": "update_content", "scene_id": "s1", "step_id": "words", "at_ms": 500., "element_id": "a", "patch": O{"content": "Preview"}}
}
func TestTimeFormCommands(t *testing.T) {
	doc, c := timedContentCase()
	db, err := New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	r := db.Read()
	stamp := db.HistoryStamp()
	for _, tc := range []struct {
		v    O
		code string
	}{
		{O{"step_id": "missing"}, "NOT_FOUND"},
		{O{"at_ms": -1.}, "INVALID_COMMAND"},
		{O{"at_ms": 12.4}, "INVALID_COMMAND"},
		{O{"at_ms": 1501.}, "INVALID_COMMAND"},
		{O{"time_target": "bogus"}, "INVALID_COMMAND"},
		{O{"time_target": "from-time"}, "TIME_SCOPE"},
		{O{"time_target": "source", "scope": "step-only"}, "TIME_SCOPE"},
		{O{"time_target": "start"}, "TIME_INTERPOLATION"},
		{O{"element_id": "note", "at_ms": 149.}, "NOT_FOUND"},
		{O{"element_id": "note", "at_ms": 850.}, "NOT_FOUND"},
		{O{"unset": []any{"content"}}, "INVALID_COMMAND"},
		{O{"patch": O{"x-source": "raw"}}, "INVALID_PROPERTY"},
		{O{"patch": O{"type": "image"}}, "INVALID_PROPERTY"},
		{O{"patch": O{"x": 22.}}, "TIME_INTERPOLATION"},
	} {
		if _, err = db.Commands(r.Revision, []any{With(c, tc.v)}, true, false); err == nil || !strings.Contains(err.Error(), tc.code) || db.HistoryStamp() != stamp {
			t.Fatal(tc, err)
		}
	}
	// Resolve the second operation after the new assignment inserted by the first.
	list := []any{With(c, O{"at_ms": 360., "time_target": "from-time", "scope": "from-step"}), With(c, O{"patch": O{"content": "Final"}}), With(c, O{"element_id": "note", "patch": O{"content": "While visible"}}), With(c, O{"time_target": "end", "patch": O{"x": 382.}})}
	prev, err := PreviewCommands(r.Plan, "s1", list)
	if err != nil || db.HistoryStamp() != stamp {
		t.Fatal("preview", err)
	}
	if _, err = db.Commands(r.Revision, list, true, true); err != nil || db.HistoryStamp() != stamp {
		t.Fatal("preflight", err)
	}
	if _, err = db.Commands(r.Revision, list, true, false); err != nil {
		t.Fatal(err)
	}
	for _, plan := range []*Plan{prev, db.Read().Book.Scenes["s1"]} {
		src := plan.ObjectSources(1, "a")
		for at, want := range map[int]string{0: "a", 359: "First", 360: "Final", 849: "Final", 850: "Last"} {
			if got, _ := src.SourceValue(src.At(at, "content"), "content"); got != want {
				t.Fatal(at, got, want)
			}
		}
		if v, _ := src.SourceValue(src.At(880, "x"), "x"); v != 382. {
			t.Fatal("end", v)
		}
		other := plan.ObjectSources(1, "note")
		if v, _ := other.SourceValue(other.At(600, "content"), "content"); v != "While visible" {
			t.Fatal(v)
		}
	}
	if _, err = db.ManualHistory(false); err != nil || Digest(db.Read().Doc) != Digest(r.Doc) {
		t.Fatal("undo", err)
	}
}
func TestTimeFormRejectsKeyedField(t *testing.T) {
	doc := keyFixture(keyMotion("slide", "x", 100., 450.))
	db, err := New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	c := O{"type": "update_content", "scene_id": "s1", "step_id": "point", "at_ms": 500., "element_id": "a", "patch": O{"x": 99.}}
	if _, err = db.Commands(db.Read().Revision, []any{c}, true, false); err == nil || !strings.Contains(err.Error(), "TIME_DERIVED") {
		t.Fatal("overwrote channel", err)
	}
}
