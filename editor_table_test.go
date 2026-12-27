package main

import (
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"strings"
	"testing"
)

func tableSample(shared bool) O {
	d := store.NewPresentation()
	data := O{"id": "sheet", "title": "Station results", "columns": []any{O{"id": "region", "title": "Region"}, O{"id": "last", "title": "2025"}, O{"id": "current", "title": "2026"}}, "rows": []any{O{"id": "a", "values": O{"region": "River", "last": 52., "current": 71.}}, O{"id": "b", "values": O{"region": "Hill", "last": 63., "current": 84.}}, O{"id": "c", "values": O{"region": "Coast", "last": 49., "current": 66.}}}}
	d["datasets"] = []any{data}
	elements := []any{O{"type": "table", "id": "samples", "datasetId": "sheet", "x": 139., "y": 128., "w": 799., "h": 370., "rotateZ": -5., "style": O{"fontSize": 23., "color": "#273550"}, "data": O{"widths": []any{40., 30., 30.}, "bandRows": true, "headerColor": "#d3eaff", "heights": []any{24., 27., 25., 24.}}}}
	if shared {
		elements = append(elements, O{"type": "chart", "id": "plot", "datasetId": "sheet", "x": 950., "y": 154., "w": 300., "h": 280., "data": O{"x": "region", "series": []any{"last", "current"}, "chartType": "bar"}})
	}
	store.Obj(store.Find(d, "scenes", "s1")["base"])["elements"] = elements
	return d
}
func TestGridDirectEdit(t *testing.T) {
	e, w := nativeEditorTest(t, tableSample(false), "zh", 1540, 956)
	e.choose([]string{"samples"})
	w.Frame()
	w.Frame()
	grid := func() stage.TableLayout { return stage.TableGrid(e.frame.ByID("samples")) }
	screen := func(x, y float32) ui.Point {
		n := e.frame.ByID("samples")
		u := e.tr().point(n.Point(x, y))
		b := e.plane.Bounds()
		return ui.Point{X: b.X + u.X, Y: b.Y + u.Y}
	}
	pt := func(r, c int) ui.Point {
		g := grid()
		box := g.Region(g.Span(r, c))
		return screen(box.X+box.W/2, box.Y+box.H/2)
	}
	w.ClickCount(pt(1, 1), 1)
	w.Frame()
	if e.activeCell() == nil || e.activeCell().anchor.row != "a" || e.activeCell().anchor.col != "last" {
		t.Fatal("no cell", e.hint.Peek(), e.selection)
	}
	w.Type("72")
	w.Frame()
	if e.text == nil || e.text.doc.Text().PlainText() != "72" {
		t.Fatal("no direct input", e.text, e.hint.Peek())
	}
	w.Key(0, ui.KeyEnter)
	w.Frame()
	w.Frame()
	if store.GridString(store.GridValue(grid().Node.Dataset, 1, 1)) != "72" || e.activeCell() == nil || e.activeCell().anchor.row != "b" {
		t.Fatal("no commit", e.hint.Peek(), grid().Node.Dataset, e.activeCell())
	}
	w.Key(ui.Shift, ui.KeyTab)
	w.Frame()
	if e.activeCell().anchor.col != "region" {
		t.Fatal("tab didn't move")
	}
	w.Key(0, ui.KeyF2)
	w.Frame()
	w.Key(ui.Alt, ui.KeyEnter)
	w.Type("east")
	w.Frame()
	if e.text == nil || !strings.Contains(e.text.doc.Text().PlainText(), "\n") {
		t.Fatal("no break")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if store.GridValue(grid().Node.Dataset, 2, 0) != "Hill" {
		t.Fatal("cancel")
	}
	w.Drag(pt(1, 1), pt(2, 2))
	w.Frame()
	w.Frame()
	if a, ok := e.activeCell().area(grid()); !ok || a.Count() != 4 {
		t.Fatal("range", a)
	}
	saveNativeUI(t, w, "table-range")
	e.targetTools().runTool("gridMerge")
	w.Frame()
	w.Frame()
	g := grid()
	if g.Span(1, 1).Count() != 4 || g.Label(1, 1).Raw != "72\n71\n63\n84" {
		t.Fatal("merge", g.Node.Data, g.Label(1, 1), e.hint.Peek())
	}
	e.targetTools().runTool("gridSplit")
	w.Frame()
	if len(grid().Merges) != 0 || store.GridValue(grid().Node.Dataset, 2, 2) != 84. {
		t.Fatal("split", grid().Merges)
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	g = grid()
	x, y := g.X[1], g.Y[1]+12
	w.Drag(screen(x, y), screen(x+50, y))
	w.Frame()
	w.Frame()
	if math.Abs(float64(grid().X[1]-x)-50) > 2 {
		t.Fatal("resize", grid().X, x, e.hint.Peek())
	}
	w.ClickCount(pt(2, 1), 2)
	w.Frame()
	w.Frame()
	if e.text == nil {
		t.Fatal("not editing")
	}
	saveNativeUI(t, w, "table-edit")
	w.Key(0, ui.KeyEscape)
	w.Frame()
	e.ctx.Clipboard().SetData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("15\t16\n25\t26")))))
	w.Key(ui.Ctrl, ui.KeyV)
	w.Frame()
	w.Frame()
	if store.GridValue(grid().Node.Dataset, 3, 2) != "26" {
		t.Fatal("paste", grid().Node.Dataset, e.hint.Peek())
	}
	e.do("undo", "")
	w.Frame()
	if store.GridValue(grid().Node.Dataset, 3, 2) != 66. || store.GridValue(grid().Node.Dataset, 2, 1) != 63. {
		t.Fatal("undo paste")
	}
}
func TestGridClipboardCompatible(t *testing.T) {
	data := store.Obj(store.List(tableSample(false)["datasets"])[0])
	txt := gridTSV(data, stage.CellRange{R: 1, C: 1, LastR: 2, LastC: 2})
	if txt != "52\t71\n63\t84" {
		t.Fatal(txt)
	}
	m, w, err := parseGridText("\"A\nB\"\tc\r\n21\t23\n")
	if err != nil || len(m) != 2 || w != 2 || store.List(m[0])[0] != "A\nB" {
		t.Fatal(m, w, err)
	}
	cfg := pasteGridFormat([]byte(`<table><tr><td style="background-color:#abcdef;font-weight:bold;font-size:12pt;position:absolute">X</td></tr></table>`), O{}, data, 1, 0, 1, 1)
	st := store.GridStyle(cfg, "a", "region")
	if st["bg"] != "#abcdef" || st["fontWeight"] != 700 || st["fontSize"] != 16. || len(st) != 3 {
		t.Fatal(st)
	}
}
func TestGridSharedConfirmation(t *testing.T) {
	e, w := nativeEditorTest(t, tableSample(true), "en", 1580, 948)
	e.choose([]string{"samples"})
	w.Frame()
	node := func(id string) *stage.Node { return e.frame.ByID(id) }
	e.selectCell(stage.TableGrid(node("samples")), 1, 2, "cell")
	w.Frame()
	w.Type("104")
	w.Frame()
	w.Key(0, ui.KeyEnter)
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.kind != "gridReview" || !d.active() || e.text == nil || store.GridValue(node("plot").Dataset, 1, 2) != 71. {
		t.Fatal("missing sharing choice", d, e.hint.Peek())
	}
	saveNativeUI(t, w, "table-shared")
	d.submit()
	w.Frame()
	w.Frame()
	if e.text != nil || node("plot").Dataset["id"] != "sheet" || node("samples").Dataset["id"] == "sheet" || store.GridValue(node("samples").Dataset, 1, 2) != "104" {
		t.Fatal(d.err.Peek(), node("samples").Dataset, e.hint.Peek())
	}
	e.do("undo", "")
	w.Frame()
	if node("samples").Dataset["id"] != "sheet" || len(store.List(e.h.doc.Read().Doc["datasets"])) != 1 {
		t.Fatal("copy not reversible")
	}
}
