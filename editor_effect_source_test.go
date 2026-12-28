package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestEditEffectSource(t *testing.T) {
	d := seqFixture()
	step := recAt(store.List(store.Find(d, "scenes", "s1")["steps"]), 0)
	step["motion"] = []any{O{"id": "fireflies", "kind": "particles", "targets": []any{"panel"}, "version": 1., "at": 0., "durationMs": 1500., "count": 30., "amount": 8., "seed": 3., "path": []any{O{"x": 764., "y": 310.}, O{"x": 775., "y": 310.}}}}
	e, w := nativeEditorTest(t, d, "zh", 1450, 935)
	if !e.seekMoment(750) {
		t.Fatal("seek")
	}
	w.Frame()
	w.Frame()
	hash := store.Digest(e.h.doc.Read().Doc)
	rev := e.cv.Revision
	if hit := e.frame.PickEffect(769, 310, 1); hit.Object != "panel" || hit.Action != "fireflies" {
		t.Fatal(hit, e.frame.ByID("panel").Motion)
	}
	if e.effectLane(stage.EffectHit{Object: "title", Action: "fireflies", Kind: "particles"}) != "" {
		t.Fatal("wrong owner")
	}
	pt := func(x, y float32) ui.Point {
		a := e.tr().point(x, y)
		b := e.plane.Bounds()
		return ui.Point{X: a.X + b.X, Y: a.Y + b.Y}
	}
	w.ClickAt(pt(769, 310))
	w.Frame()
	if e.seq.current() == nil || e.seq.current().id != "fireflies" || !slices.Equal(e.selection, []string{"panel"}) || e.clock.ms != 750 || e.cv.Revision != rev || store.Digest(e.h.doc.Read().Doc) != hash {
		t.Fatal("did not locate emitter", e.selection, e.seq.selected, e.clock.ms, e.hint.Peek())
	}
	saveNativeUI(t, w, "effect-source-zh")
	if !e.seekMoment(1500) || e.frame.PickEffect(769, 310, 1).Action != "" {
		t.Fatal("stale particle")
	}
}

func TestEditEffectSourceOverObject(t *testing.T) {
	d := seqFixture()
	step := recAt(store.List(store.Find(d, "scenes", "s1")["steps"]), 0)
	step["motion"] = []any{
		O{"id": "crossing", "kind": "particles", "targets": []any{"panel"}, "version": 1., "at": 0., "durationMs": 1500., "count": 30., "amount": 8., "seed": 3., "path": []any{O{"x": 145., "y": 140.}, O{"x": 155., "y": 140.}}},
		O{"id": "outer", "kind": "particles", "targets": []any{"title"}, "version": 1., "at": 0., "durationMs": 1500., "count": 30., "amount": 8., "seed": 3., "path": []any{O{"x": 764., "y": 310.}, O{"x": 775., "y": 310.}}},
	}
	e, w := nativeEditorTest(t, d, "en", 1450, 935)
	if !e.seekMoment(750) {
		t.Fatal("seek")
	}
	w.Frame()
	w.Frame()
	pt := func(x, y float32) ui.Point {
		a := e.tr().point(x, y)
		b := e.plane.Bounds()
		return ui.Point{X: a.X + b.X, Y: a.Y + b.Y}
	}
	rev := e.cv.Revision
	w.Drag(pt(769, 310), pt(618, 236))
	w.Frame()
	if len(e.selection) > 0 || e.seq.current() != nil && e.seq.current().id == "outer" {
		t.Fatal("drag must remain a marquee", e.selection)
	}
	w.ClickCount(pt(150, 140), 1)
	w.Frame()
	if !slices.Equal(e.selection, []string{"title"}) {
		t.Fatal("ordinary click", e.selection)
	}
	a := e.tr().point(150, 140)
	e.pointer(ui.PointerEvent{X: a.X, Y: a.Y, Kind: ui.PointerPress, Mods: ui.Alt, Clicks: 1})
	e.pointer(ui.PointerEvent{X: a.X, Y: a.Y, Kind: ui.PointerRelease, Mods: ui.Alt, Clicks: 1})
	w.Frame()
	if e.seq.current() == nil || e.seq.current().id != "crossing" || !slices.Equal(e.selection, []string{"panel"}) || e.clock.ms != 750 || e.cv.Revision != rev {
		t.Fatal("alt-click did not locate the correct effect", e.selection, e.seq.selected, e.hint.Peek())
	}
}
