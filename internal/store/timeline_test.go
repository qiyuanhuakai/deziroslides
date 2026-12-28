package store

import (
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"slices"
	"strings"
	"testing"
)

func TestEditTimelineStopsAndRefs(t *testing.T) {
	d, s := motionFixture()
	a := With(cue("a", "path", "a"), O{"relativePath": true, "durationMs": 500., "path": []any{O{"x": 0., "y": 0.}, O{"x": 10., "y": 15.}}})
	s["steps"] = []any{O{"id": "end", "ops": []any{}, "note": "closing", "enter": true, "motion": []any{a}}}
	apply := func(c O) *Plan {
		t.Helper()
		cmd := With(c, O{"type": "edit_timeline", "scene_id": "s1"})
		_, err := executeBook(d, cmd, 0, nil, &Result{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Compile(d)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	apply(O{"step_id": "end", "operation": "split", "new_step_id": "first", "at_ms": 120.})
	p := apply(O{"step_id": "end", "operation": "split", "new_step_id": "second", "at_ms": 255.})
	if len(p.Steps) != 3 || p.Steps[0].Duration != 120 || p.Steps[1].Duration != 135 || p.Steps[2].Duration != 245 || p.Steps[0].Window.Ahead != 2 || p.Steps[2].Window.Offset != 255 || !p.Steps[0].Enter || p.Steps[2].Enter {
		t.Fatal(p.Steps)
	}
	req, _ := dzs.Features(d)
	if !slices.Contains(req, any(dzs.Sequence)) {
		t.Fatal(req)
	}
	Find(s, "steps", "second")["note"] = "middle"
	if err := editTimeline(d, s, O{"step_id": "second", "operation": "join"}); err == nil {
		t.Fatal("unconfirmed join")
	}
	p = apply(O{"step_id": "second", "operation": "join", "confirm": true, "hold_ms": 50.})
	if len(p.Steps) != 2 || p.Steps[1].Duration != 430 || p.Steps[1].Span[0].Hold != 50 {
		t.Fatal(p.Steps)
	}
	q, err := p.Playback(true)
	if err != nil {
		t.Fatal(err)
	}
	if n := Str(Obj(List(q.Doc["steps"])[1])["note"]); !strings.Contains(n, "middle") || !strings.Contains(n, "closing") {
		t.Fatal(n)
	}
	if len(apply(O{"step_id": "second", "operation": "unjoin"}).Steps) != 3 {
		t.Fatal("unjoin")
	}
	if _, err = PreviewBook(p, []any{O{"type": "edit_timeline", "scene_id": "s1", "step_id": "end", "operation": "patch", "action_id": "a", "patch": O{"durationMs": 42.}}}); err == nil {
		t.Fatal("invalid stop time")
	}
}
func TestTimelinePatchesPreserveOpsAndAnchors(t *testing.T) {
	d, s := motionFixture()
	a := With(cue("r", "fade", "a"), O{"durationMs": 900.})
	b := With(cue("p", "pulse", "b"), O{"at": 100., "durationMs": 50.})
	c := With(cue("e", "fadeOut", "c"), O{"at": "<+=30", "x-retain": true})
	op := O{"op_id": "o", "targetId": "b", "action": "hide", "anim": O{"type": "fade", "duration": 50.}}
	s["steps"] = []any{O{"id": "one", "ops": []any{op}, "motion": []any{a, b, c}}, O{"id": "two", "ops": []any{}}}
	update := func(opts O) *Plan {
		t.Helper()
		if err := editTimeline(d, s, With(opts, O{"step_id": "one"})); err != nil {
			t.Fatal(err)
		}
		p, err := Compile(d)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := update(O{"operation": "patch", "action_id": "p", "patch": O{"durationMs": 60.}})
	if p.Steps[0].Motion[2].Start != 190 {
		t.Fatal(p.Steps[0].Motion)
	}
	p = update(O{"operation": "remove", "op_id": "o"})
	if p.Steps[0].S.Elements["b"]["visible"] != false || Has(op, "anim") {
		t.Fatal(op)
	}
	update(O{"operation": "patch", "action_id": "e", "unset": []any{"at"}, "patch": O{"trigger": "with"}})
	p = update(O{"operation": "move", "action_id": "e", "to_step_id": "two"})
	if p.Steps[1].Motion[0].Spec["x-retain"] != true {
		t.Fatal(p.Steps[1])
	}
}
