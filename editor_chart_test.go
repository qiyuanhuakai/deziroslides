package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"strings"
	"testing"
)

func chartSample() O {
	d := tableSample(true)
	base := store.Obj(store.Find(d, "scenes", "s1")["base"])
	n := store.Obj(store.List(base["elements"])[1])
	n["x"] = 130.
	n["w"] = 910.
	n["y"] = 85.
	n["h"] = 532.
	n["style"] = O{"fontSize": 22., "color": "#1e314f"}
	store.Apply(store.Obj(n["data"]), O{"title": "Station scores", "yTitle": "Score", "values": true, "source": "Sample only", "palette": []any{"#1678c1", "#17a88e"}})
	base["elements"] = []any{n}
	return d
}
func TestChartCanvasPickAndText(t *testing.T) {
	e, w := nativeEditorTest(t, chartSample(), "zh", 1580, 970)
	e.choose([]string{"plot"})
	w.Frame()
	w.Frame()
	node := func() *stage.Node { return e.frame.ByID("plot") }
	pick := func(kind, series, row string) *stage.ChartPart {
		t.Helper()
		view := e.chartScene(node())
		for i := range view.Parts {
			v := &view.Parts[i]
			if v.Kind == kind && v.Series == series && v.Row == row {
				return v
			}
		}
		t.Fatalf("no part for %s %s %s", kind, series, row)
		return nil
	}
	center := func(b ui.Rect) ui.Point {
		v := e.tr().point(node().Point(b.X+b.W*.5, b.Y+b.H*.5))
		bounds := e.plane.Bounds()
		return ui.Point{X: v.X + bounds.X, Y: v.Y + bounds.Y}
	}
	point := pick("point", "last", "b")
	at := center(point.Bounds(node()))
	w.ClickCount(at, 1)
	w.Frame()
	if e.part == nil || e.chartPart(node()).Kind != "series" {
		t.Fatal("select series", e.part, e.hint.Peek())
	}
	stale := e.targetTools()
	e.h.shell.ToolsOff.Set(true)
	w.ClickCount(at, 1)
	w.Frame()
	if e.part == nil || e.part.key != point.Key {
		t.Fatal("select point", e.part, e.hint.Peek())
	}
	w.Frame()
	if stale.valid() || !strings.Contains(strings.Join(w.Texts(), " "), "源单元格 B3 · 63") {
		t.Fatal("sidebar missed the selected data point", w.Texts())
	}
	e.targetTools().runTool("bg=#ed6234")
	w.Frame()
	w.Frame()
	if !strings.Contains(node().Chart, "#ed6234") || pick("point", "last", "a").Style["bg"] == "#ed6234" {
		t.Fatal("point style", e.hint.Peek())
	}
	if !strings.Contains(strings.Join(w.Texts(), " "), "单独设置了样式") {
		t.Fatal("not showing override", w.Texts())
	}
	e.h.shell.ToolsOff.Set(false)
	w.Frame()
	saveNativeUI(t, w, "chart-point")
	revision := e.cv.Revision
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.part == nil || e.chartPart(node()).Kind != "series" {
		t.Fatal("Esc should return to series")
	}
	e.targetTools().runTool("partBack")
	w.Frame()
	if e.part != nil || len(e.selection) != 1 || e.selection[0] != "plot" || e.cv.Revision != revision {
		t.Fatal("leaving the part changed object")
	}
	val := pick("value", "last", "b")
	w.ClickCount(center(val.Bounds(node())), 2)
	w.Frame()
	w.Frame()
	if e.text == nil || e.text.partKey != val.Key {
		t.Fatal("double-click", e.part, e.hint.Peek())
	}
	e.text.doc.SetSelection(0, e.text.doc.Text().Len())
	w.Type("Local note")
	w.Frame()
	w.Frame()
	if e.liveFrame().ByID("plot").ChartEdit == nil {
		t.Fatal("lost artwork")
	}
	if b := e.text.chartLabel.Box; e.renderer.Metrics(e.text.node()).Width > b.W+1 {
		t.Fatal("typing clipped by the original value width", b)
	}
	saveNativeUI(t, w, "chart-typing")
	w.Key(ui.Ctrl, ui.KeyEnter)
	w.Frame()
	w.Frame()
	if pick("value", "last", "b").Text != "Local note" || store.GridValue(node().Dataset, 2, 1) != 63. {
		t.Fatal("display label changed data", node().Data, e.hint.Peek())
	}
	e.targetTools().runTool("chartAuto")
	w.Frame()
	w.Frame()
	if pick("value", "last", "b").Text != "63" {
		t.Fatal("auto label")
	}
	label := pick("chartTitle", "", "")
	start := center(label.Bounds(node()))
	w.Drag(start, ui.Point{X: start.X + 55, Y: start.Y + 6})
	w.Frame()
	w.Frame()
	if pick("chartTitle", "", "").Box[0] < label.Box[0]+40 {
		t.Fatal("drag", node().Data)
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	w.ClickCount(center(chartAddBox(node(), gridScale(node(), e.tr()))), 1)
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.kind != "chartElements" {
		t.Fatal("hidden add control")
	}
	saveNativeUI(t, w, "chart-elements")
	d.dismiss()
	w.Frame()
	e.targetTools().runTool("chartSwitch=pie")
	w.Frame()
	w.Frame()
	d = e.dialog.Peek()
	if d == nil || d.kind != "chartSwitch" {
		t.Fatal("no preview")
	}
	if node().Data["chartType"] != "bar" || e.liveFrame().ByID("plot").ChartEdit == nil {
		t.Fatal("preview committed early")
	}
	d.submit()
	w.Frame()
	w.Frame()
	if pick("point", "last", "b").Shape != "arc" || pick("point", "last", "b").Style["bg"] != "#ed6234" {
		t.Fatal("type switch lost style")
	}
	saveNativeUI(t, w, "chart-pie")
}

func TestGridDataPanel(t *testing.T) {
	e, w := nativeEditorTest(t, chartSample(), "zh", 1550, 924)
	e.choose([]string{"plot"})
	w.Frame()
	w.Frame()
	e.targetTools().runTool("gridData")
	w.Frame()
	w.Frame()
	d := e.sheet.Peek()
	if d == nil || d.body.Bounds().H < 50 {
		t.Fatal("missing data panel", e.hint.Peek())
	}
	d.selectIndex(1, 1, false)
	w.Frame()
	d.input.Set("36")
	d.preview()
	w.Frame()
	if e.liveFrame().ByID("plot").ChartEdit == nil {
		t.Fatal("no preview")
	}
	d.input.Set("36x")
	d.preview()
	w.Frame()
	if !d.bad.Peek() || e.liveFrame().ByID("plot").ChartEdit == nil || store.GridValue(e.frame.ByID("plot").Dataset, 1, 1) != 52. {
		t.Fatal("invalid value clobbered chart", d.status.Peek())
	}
	saveNativeUI(t, w, "chart-data")
	d.input.Set("34")
	d.run("commit")
	w.Frame()
	w.Frame()
	if store.GridString(store.GridValue(e.frame.ByID("plot").Dataset, 1, 1)) != "34" || d.r != 2 {
		t.Fatal("no update", d.r, d.status.Peek(), e.hint.Peek())
	}
	d.selectIndex(1, 0, false)
	d.selectIndex(2, 1, true)
	d.run("gridRange")
	w.Frame()
	w.Frame()
	n := e.frame.ByID("plot")
	if len(store.List(n.Data["filter"])) != 2 || len(store.List(n.Data["series"])) != 1 {
		t.Fatal("range", n.Data, e.hint.Peek())
	}
	d.run("close")
	w.Frame()
	if e.sheet.Peek() != nil || e.liveFrame().ByID("plot").ChartEdit != nil {
		t.Fatal("abandoned texture")
	}
	e.do("undo", "")
	w.Frame()
	if e.frame.ByID("plot").Data["filter"] != nil {
		t.Fatal("undo")
	}
}
