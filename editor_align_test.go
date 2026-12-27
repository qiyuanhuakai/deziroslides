package main

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"testing"
)

func TestAlignReferenceLayoutAndUndo(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 874)
	e.choose([]string{"A", "B", "C"})
	w.Frame()
	e.setKey("B")
	rev := e.cv.Revision
	if err := e.arrangeNow("snapTop"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.cv.Revision != rev+1 {
		t.Fatal("not single history entry", e.hint.Peek())
	}
	val := func(id, k string) float64 { return store.Num(e.stateAt().Elements[id][k], 0) }
	for _, id := range []string{"A", "B", "C"} {
		if val(id, "y") != 265 {
			t.Error(id, val(id, "y"))
		}
	}
	e.do("undo", "")
	w.Frame()
	if val("A", "y") != 200 || val("C", "y") != 397 {
		t.Fatal("undo")
	}
	e.choose([]string{"A", "B", "C"})
	w.Frame()
	grid, err := e.arrangement("packRows", "relativeSelection", "", 15, 2)
	if err != nil || grid["B"]["x"] != float64(430) || grid["C"]["y"] != float64(335) {
		t.Fatal(grid, err)
	}
	gaps, err := e.arrangement("specifiedGapX", "relativeKey", "B", 10, 0)
	if err != nil || gaps["B"] != nil || gaps["A"]["x"] != float64(335) || gaps["C"]["x"] != float64(785) {
		t.Fatal(gaps, err)
	}
	if _, err = e.arrangement("specifiedGapY", "relativeSelection", "", 500, 0); err == nil {
		t.Fatal("overflow")
	}
	e.setKey("")
	e.choose([]string{"A", "B"})
	w.Frame()
	if err = e.arrangeNow("exchangeXY"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if math.Abs(val("A", "x")-560) > .01 || val("A", "y") != 270 || val("B", "y") != 195 {
		t.Fatal(val("A", "y"), val("B", "y"))
	}
}
func TestAlignHonorsLockedObjects(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1320, 890)
	e.choose([]string{"B"})
	w.Frame()
	e.do("lockObject", "")
	w.Frame()
	e.choose([]string{"A", "B", "C"})
	w.Frame()
	m, err := e.arrangement("snapLeft", "relativeSlide", "", 16, 2)
	if err != nil || m["B"] != nil || len(m) != 2 {
		t.Fatal(err, m, e.stateAt().Elements["B"])
	}
	e.choose([]string{"B", "C"})
	w.Frame()
	if _, err = e.arrangement("exchangeXY", "relativeSelection", "", 16, 2); err == nil {
		t.Fatal("locked object swapped")
	}
}

func TestCanvasHistoryRestoresSelectionAndViewport(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1390, 874)
	e.choose([]string{"A", "B"})
	w.Frame()
	e.setPan(editorZoom{x: 8, y: 12, scale: 2})
	e.setKey("B")
	e.do("group", "")
	w.Frame()
	id := e.selection[0]
	e.setPan(editorZoom{scale: 1})
	e.do("undo", "")
	w.Frame()
	if len(e.selection) != 2 || e.selection[0] != "A" || e.selection[1] != "B" || e.pan.scale != 2 || e.keyObject != "B" {
		t.Fatal("undo", e.selection, e.pan, e.keyObject)
	}
	e.do("redo", "")
	w.Frame()
	if len(e.selection) != 1 || e.selection[0] != id || e.pan.scale != 1 || e.keyObject != "" {
		t.Fatal("redo", e.selection, e.pan, e.keyObject)
	}
}
