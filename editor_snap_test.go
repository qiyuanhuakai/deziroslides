package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSnapHysteresisAndPriority(t *testing.T) {
	for _, scale := range []float32{.25, 1, 2.5} {
		a := snapAxis{goals: []snapGoal{{delta: 10, kind: snapObject}, {delta: 10, kind: snapManual}}}
		hit := func(x float32) float32 { return a.solve(x, scale, 5, 0, 0, 2, 22) }
		if hit(10+6/scale) == 10 || hit(10+4.9/scale) != 10 || a.held.kind != snapManual {
			t.Fatalf("enter %v %#v", scale, a)
		}
		if hit(10+8.9/scale) != 10 || hit(10+9.1/scale) == 10 || a.active {
			t.Fatalf("exit %v %#v", scale, a)
		}
		a.goals = append(a.goals, snapGoal{delta: 10 + 6/scale, kind: snapPage})
		hit(10)
		if hit(10+3.5/scale) != 10 || hit(10+5.8/scale) == 10 {
			t.Fatal("jitter or failed switch")
		}
	}
}

func TestSnapPreviewAndFinalPosition(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 874)
	e.choose([]string{"A"})
	w.Frame()
	tr := e.tr()
	b, g := e.handles(tr)
	start := ui.Point{X: b.X + b.W*.4, Y: b.Y + b.H*.6}
	rev := e.cv.Revision
	event := func(kind ui.PointerEventKind, dx, dy float32, mods ui.Modifiers) {
		e.pointer(ui.PointerEvent{Kind: kind, X: start.X + dx*tr.k, Y: start.Y + dy*tr.k, Mods: mods})
	}
	event(ui.PointerPress, 0, 0, 0)
	event(ui.PointerMove, 143, 63, 0)
	d := e.drag
	if d == nil || d.snaps == nil || !d.snaps.axes[0].active || store.Num(d.patches["A"]["x"], 0) != 345 {
		t.Fatalf("missing snap %+v", d)
	}
	event(ui.PointerMove, 143, 63, ui.Alt)
	if d.snaps.axes[0].active || store.Num(d.patches["A"]["x"], 0) != 343 {
		t.Fatal("latched after alt", d.patches)
	}
	event(ui.PointerMove, 143, 63, ui.Shift)
	if store.Num(d.patches["A"]["y"], 0) != 200 || d.snaps.axes[1].active {
		t.Fatal("axis lock", d.patches)
	}
	event(ui.PointerRelease, 146, 62, 0)
	w.Frame()
	o := e.stateAt().Elements["A"]
	if e.cv.Revision != rev+1 || store.Num(o["x"], 0) != 345 || store.Num(o["y"], 0) != 265 || d.pending != nil || d.watch != nil {
		t.Fatal("final snap", o, e.hint.Peek())
	}
	_, g = e.handles(tr)
	for _, q := range g {
		if q.dir == "e" {
			start = q.Point
		}
	}
	event(ui.PointerPress, 0, 0, 0)
	event(ui.PointerMove, 42, 0, 0)
	event(ui.PointerRelease, 80, 0, ui.Alt)
	w.Frame()
	o = e.stateAt().Elements["A"]
	if store.Num(o["x"], 0) != 345 || store.Num(o["w"], 0) != 295 {
		t.Fatal("resize final coordinates", o)
	}
	rev = e.cv.Revision
	b, _ = e.handles(tr)
	start = ui.Point{X: b.X + 20, Y: b.Y + 20}
	event(ui.PointerPress, 0, 0, 0)
	event(ui.PointerMove, 66, 90, 0)
	event(ui.PointerCancel, 66, 90, 0)
	w.Frame()
	if e.cv.Revision != rev || e.drag != nil || e.frame.Edits != nil {
		t.Fatal("canceled drag leaked")
	}
}

func TestCtrlMoveCopiesAtPointerAndUndoesOnce(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1400, 910)
	e.choose([]string{"B"})
	w.Frame()
	tr := e.tr()
	b, _ := e.handles(tr)
	start := ui.Point{X: b.X + 22, Y: b.Y + 23}
	rev := e.cv.Revision
	event := func(kind ui.PointerEventKind, x, y float32) {
		e.pointer(ui.PointerEvent{Kind: kind, X: start.X + x*tr.k, Y: start.Y + y*tr.k, Mods: ui.Ctrl | ui.Alt})
	}
	event(ui.PointerPress, 0, 0)
	event(ui.PointerMove, 10, 10)
	event(ui.PointerMove, 52, 150)
	event(ui.PointerRelease, 62, 187)
	w.Frame()
	if e.cv.Revision != rev+1 || len(e.selection) != 1 || e.selection[0] == "B" {
		t.Fatal("failed drag copy", e.hint.Peek(), e.selection)
	}
	id := e.selection[0]
	src, copy := e.stateAt().Elements["B"], e.stateAt().Elements[id]
	if store.Num(src["x"], 0) != 560 || store.Num(copy["x"], 0) != 622 || store.Num(copy["y"], 0) != 452 || src["assetId"] != copy["assetId"] {
		t.Fatal(src, copy)
	}
	e.do("undo", "")
	w.Frame()
	if e.stateAt().Elements[id] != nil || e.stateAt().Elements["B"] == nil {
		t.Fatal("multi-commit")
	}
}

func TestLockAspectEdgeAndEqualSizeSnap(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1400, 910)
	e.choose([]string{"C"})
	w.Frame()
	tr := e.tr()
	b, grips := e.handles(tr)
	var start ui.Point
	for _, g := range grips {
		if g.dir == "e" {
			start = g.Point
		}
	}
	d := &editGesture{box: b, start: start, pt: start, mode: "size", dir: "e", ids: e.selection, state: e.stateAt(), frame: e.frame, tr: tr}
	dx, dy := e.snapDrag(d, 44*tr.k, 0, 0, false)
	u := d.patch("C", dx, dy, false)
	if u["w"] != float64(215) || u["x"] != float64(910) {
		t.Fatal("anchored edge", u, d.snaps.axes[0].held)
	}
	z := d.patch("C", dx, dy, true)
	if math.Abs(store.Num(z["w"], 0)/store.Num(z["h"], 0)-170./95) > .001 || math.Abs(store.Num(z["y"], 0)+store.Num(z["h"], 0)/2-444.5) > .002 {
		t.Fatal("ratio around center", z)
	}
}
