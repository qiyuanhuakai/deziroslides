package main

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestUngroupNeverDeletesPlainSelection(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1390, 850)
	rev := e.cv.Revision
	for _, ids := range [][]string{{"A"}, {"A", "B"}, nil} {
		e.choose(ids)
		e.plane.Focus()
		w.Frame()
		w.Key(ui.Ctrl|ui.Shift, ui.KeyG)
		w.Frame()
		if e.h.act("ungroup", "") == nil || e.cv.Revision != rev || e.stateAt().Elements["A"] == nil {
			t.Fatal("non-group changed", ids)
		}
	}
}

func TestCanvasGroupGripsAndRelease(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 880)
	e.snap.Set(false)
	e.choose([]string{"A", "B"})
	if err := e.h.act("group", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	id := e.selection[0]
	rev := e.cv.Revision
	if _, ok := e.frame.GroupPivots[id]; !ok {
		t.Fatal("missing group origin", e.frame.GroupPivots)
	}
	grip := func(dir string) (ui.Point, ui.Rect) {
		t.Helper()
		r := e.plane.Bounds()
		b, grips := e.handles(e.tr())
		for _, g := range grips {
			if g.dir == dir {
				return ui.Point{X: r.X + g.X, Y: r.Y + g.Y}, b
			}
		}
		t.Fatal("missing group grip", dir, grips)
		return ui.Point{}, b
	}
	br, old := grip("se")
	w.Drag(br, ui.Point{X: br.X + old.W*.25, Y: br.Y + old.H*.25})
	w.Frame()
	_, box := grip("se")
	if e.cv.Revision != rev+1 || math.Abs(float64(box.W/old.W)-1.25) > .01 || math.Abs(float64(box.X-old.X)) > 1 || math.Abs(float64(box.Y-old.Y)) > 1 {
		t.Fatalf("group anchor moved %v -> %v err %s", old, box, e.hint.Peek())
	}
	top, b := grip("turn")
	cx, cy := top.X, top.Y+22+b.H/2
	w.Drag(top, ui.Point{X: cx + b.H/2 + 22, Y: cy})
	w.Frame()
	_, box = grip("se")
	if math.Abs(float64(box.X+box.W/2-b.X-b.W/2)) > 1 || math.Abs(float64(box.Y+box.H/2-b.Y-b.H/2)) > 1 || math.Abs(float64(box.W-b.H)) > 1 {
		t.Fatalf("rotated off centre %v -> %v %s", b, box, e.hint.Peek())
	}
	if !slices.ContainsFunc(e.canvasMenu(), func(item desktop.Command) bool { return item.Label == e.h.prefs.T("ungroup") && !item.Disabled }) {
		t.Fatal("ungroup is hidden")
	}
	if err := e.h.act("ungroup", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	released, _ := e.selectedBox(e.tr(), e.selection)
	if math.Abs(float64(released.X-box.X))+math.Abs(float64(released.Y-box.Y)) > 1 || len(e.selection) != 2 {
		t.Fatal("ungroup lost position", released, box)
	}
}

func TestDistinctTextMembers(t *testing.T) {
	d := store.NewPresentation()
	base := store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])
	store.Obj(store.List(d["slides"])[0])["background"] = "#101521"
	var ids []string
	for row, title := range []string{"核心假设与适用范围", "验证结果与后续计划"} {
		for i, label := range []string{fmt.Sprintf("%02d", row+1), title} {
			id := fmt.Sprintf("line%d-%d", row, i)
			ids = append(ids, id)
			base["elements"] = append(store.List(base["elements"]), O{"id": id, "type": "text", "x": 84. + float64(i)*76, "y": 270. + float64(row)*58, "w": []float64{58, 990}[i], "h": 48., "content": label, "style": O{"fontSize": 29., "color": []string{"#ff8959", "#f4f7ff"}[i], "bold": true}})
		}
	}
	e, w := nativeEditorTest(t, d, "zh", 1460, 850)
	e.h.shell.ToggleFocus()
	w.Frame()
	e.choose(ids[1:])
	w.Frame()
	e.hover = ids[0]
	e.repaint()
	w.Frame()
	saveNativeUI(t, w, "selected-members")
	e.plane.Focus()
	w.Frame()
	if !e.key(ui.KeyEvent{Key: ui.KeyTab}) || !slices.Equal(e.selection, ids[:1]) {
		t.Fatal("missing forward tab", e.selection)
	}
	if !e.key(ui.KeyEvent{Key: ui.KeyTab, Mods: ui.Shift}) || e.selection[0] != ids[3] {
		t.Fatal("missing back tab", e.selection)
	}
}

func TestTextHandlesOutsideInk(t *testing.T) {
	doc := shapeDoc(O{"id": "note", "type": "text", "content": "Left edge", "x": 115., "y": 180., "w": 250., "h": 80., "style": O{"fontSize": 30.}, "rotateZ": 32.})
	e, w := nativeEditorTest(t, doc, "en", 1280, 840)
	w.Frame()
	e.choose([]string{"note"})
	w.Frame()
	for _, k := range []float32{.63, 1, 1.38} {
		tr := e.tr()
		tr.k *= k
		b, g := e.handles(tr)
		n := e.frame.ByID("note")
		if b != tr.rect(n.Box) {
			t.Fatal("selection changed actual dimensions", b, n.Box)
		}
		for _, pt := range g {
			if pt.dir != "w" {
				continue
			}
			left := tr.point(n.Point(0, n.Height/2))
			gap := math.Hypot(float64(pt.X-left.X), float64(pt.Y-left.Y))
			if gap < 5 || gap > 8 {
				t.Fatal("handle overlaps characters or wrongly scaled", gap, tr)
			}
		}
	}
}
