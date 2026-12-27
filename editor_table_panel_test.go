package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"testing"
	"time"
)

func TestGridPropertyPanel(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, tableSample(false), lang, 1420, 960)
			e.h.shell.ToolsOff.Set(true)
			e.choose([]string{"samples"})
			grid := func() stage.TableLayout { return stage.TableGrid(e.frame.ByID("samples")) }
			tr := e.h.prefs.T
			draw := func() { w.Frame(); w.Advance(240 * time.Millisecond); w.Frame() }
			click := func(k string) {
				t.Helper()
				if err := w.Click(tr(k)); err != nil {
					t.Fatal(k, err, w.Texts())
				}
				draw()
			}
			set := func(k, value string) {
				t.Helper()
				if k == "gridColWidth" {
					// The visible caption and its input share an accessible name.
					label, found := w.Find(tr(k))
					if !found {
						t.Fatal(k, "missing caption")
					}
					w.ClickAt(ui.Point{X: label.X + 24, Y: label.Y + label.H + 14})
				} else if err := w.Focus(tr(k)); err != nil {
					t.Fatal(k, err)
				}
				w.Key(ui.Ctrl, ui.KeyA)
				w.Type(value)
				w.Key(0, ui.KeyEnter)
				draw()
			}
			draw()
			if !w.HasText(tr("gridStyle")) || !w.HasText(tr("gridProperties")) {
				t.Fatal("missing table design")
			}
			click("threeLine")
			if grid().Node.Data["threeLine"] != true || grid().Node.Data["bandRows"] != false {
				t.Fatal("preset", grid().Node.Data)
			}
			click("gridShowHeader")
			if grid().First != 1 {
				t.Fatal("hidden header")
			}
			click("gridShowHeader")
			e.selectCell(grid(), 1, 1, "cell")
			draw()
			if !w.HasText(tr("gridNumber")) || !w.HasText(tr("gridCellScope")) {
				t.Fatal("missing cell panel", w.Texts())
			}
			set("gridValue", "81")
			if store.GridString(store.GridValue(grid().Node.Dataset, 1, 1)) != "81" {
				t.Fatal("edit", e.hint.Peek(), grid().Node.Dataset)
			}
			click("gridPercent")
			if grid().Style(1, 1)["percent"] != true || grid().Style(2, 1)["percent"] != nil {
				t.Fatal("scope", grid().Style(1, 1))
			}
			e.targetTools().runTool("paragraphAlign=right")
			draw()
			if grid().Label(1, 1).Style["textAlign"] != "right" {
				t.Fatal("align", grid().Style(1, 1))
			}
			click("gridLayout")
			set("gridColWidth", "175")
			if g := grid(); math.Abs(float64(g.X[2]-g.X[1])-175) > .02 {
				t.Fatal("width", g.X, e.hint.Peek())
			}
			click("gridBorderApply")
			if len(store.Obj(grid().Style(1, 1)["edges"])) != 4 {
				t.Fatal("borders", grid().Style(1, 1))
			}
			sel := e.activeCell()
			sel.tail = anchorAt(grid(), 2, 2)
			e.toolsChanged()
			draw()
			click("gridMerge")
			if grid().Span(1, 1).Count() != 4 {
				t.Fatal("merge", grid().Merges)
			}
			click("gridSplit")
			if len(grid().Merges) != 0 {
				t.Fatal("split")
			}
			e.do("undo", "")
			draw()
			if grid().Span(1, 1).Count() != 4 {
				t.Fatal("undo")
			}
		})
	}
}

func TestTableInspectorProportions(t *testing.T) {
	g := stage.TableLayout{Node: &stage.Node{Width: 100, Height: 60, Data: O{"fixed": true}}, X: []float32{0, 40, 60, 100}, Y: []float32{0, 0, 30, 60}, First: 1}
	if _, ok := tableSizePatch(g, "widths", 0, 2, 39); ok {
		t.Fatal("no columns to redistribute")
	}
	if _, ok := tableSizePatch(g, "heights", 1, 1, 61); ok {
		t.Fatal("negative remainder")
	}
	patch, ok := tableSizePatch(g, "widths", 1, 1, 40)
	if !ok || patch["w"] != nil {
		t.Fatal(patch)
	}
	stops := stage.TableStops(0, 100, 3, 0, store.List(store.Obj(patch["data"])["widths"]))
	if stops[1] != 30 || stops[2] != 70 {
		t.Fatal(stops)
	}
	g.Node.Data = O{}
	patch, ok = tableSizePatch(g, "heights", 1, 2, 15)
	if !ok || patch["h"] != 30. || g.Y[2] != 30 {
		t.Fatal("hidden header", patch, g.Y)
	}
}

func TestGridInspectorStaleRange(t *testing.T) {
	e, w := nativeEditorTest(t, tableSample(true), "zh", 1240, 780)
	e.choose([]string{"samples"})
	w.Frame()
	g := stage.TableGrid(e.frame.ByID("samples"))
	e.selectCell(g, 1, 1, "cell")
	w.Frame()
	sel := *e.activeCell()
	a, _ := sel.area(g)
	p := tableInspector{contextTarget: e.targetTools(), g: g, area: a, sel: &sel}
	if !p.current() {
		t.Fatal("no active selection")
	}
	rev := e.h.doc.Read().Revision
	e.activeCell().tail = anchorAt(g, 2, 2)
	p.format(O{"bg": "#223355"})
	if p.current() || rev != e.h.doc.Read().Revision {
		t.Fatal("applied stale field to extended selection")
	}
	e.clearPart()
	w.Frame()
	e.do("lockObject", "")
	w.Frame()
	if w.HasText(e.h.prefs.T("gridShowHeader")) {
		t.Fatal("editable locked object")
	}
}
