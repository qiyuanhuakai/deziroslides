package app

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTypeOnCanvasFirstIMEAndLocalUndo(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 874)
	e.choose([]string{"A"})
	e.plane.Focus()
	w.Frame()
	rev := e.cv.Revision
	w.Compose("zhong", 5)
	w.Frame()
	if e.text == nil || e.text.ime != "zhong" || e.text.doc.Text().String() != "甲乙" || e.cv.Revision != rev {
		t.Fatal("lost composition")
	}
	b := w.TextInputState()
	if b.Caret.X <= 0 || b.Caret.H <= 0 {
		t.Fatal(b)
	}
	w.Compose("", 0)
	w.Type("中")
	w.Frame()
	if got := e.text.doc.Text().String(); got != "甲乙中" {
		t.Fatal(got)
	}
	w.Key(ui.Ctrl, ui.KeyZ)
	w.Frame()
	if e.text.doc.Text().String() != "甲乙" || e.cv.Revision != rev {
		t.Fatal("not local undo")
	}
	w.Key(ui.Ctrl, ui.KeyY)
	w.Frame()
	w.Key(ui.Ctrl, ui.KeyEnter)
	w.Frame()
	if e.text != nil || e.cv.Revision != rev+1 {
		t.Fatal("failed commit")
	}
	e.editObject("A")
	w.Frame()
	if e.text.doc.Text().String() != "甲乙中" {
		t.Fatal(e.text.doc.Text())
	}
	e.text.doc.SetSelection(1, 1)
	w.Frame()
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.text != nil {
		t.Fatal("escape")
	}
	e.plane.Focus()
	w.Key(0, ui.KeyF2)
	w.Frame()
	a, b0 := e.text.doc.Selection()
	if a != 1 || b0 != 1 {
		t.Fatal("caret did not return", a, b0)
	}
}
func TestTextGeometryKeepsRotatedGlyphs(t *testing.T) {
	d := gestureFixture(t)
	o := store.Obj(store.List(store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])["elements"])[0])
	o["w"], o["h"], o["rotateZ"] = 350., 170., 13.
	o["content"] = `甲<span style="font-size:36px;color:#bb4422">世界</span><br>hello 中文`
	o["style"] = O{"textAlign": "center", "verticalAlign": "bottom", "paddingLeft": 9, "paddingTop": 12, "fontSize": 27, "fontWeight": 600}
	e, w := nativeEditorTest(t, d, "zh", 1500, 980)
	e.setPan(editorZoom{scale: 1.173})
	w.Frame()
	before := e.frame.ByID("A")
	m := e.renderer.Metrics(before)
	g := e.renderer.TextGeometry(before, stage.ParseText(store.Str(o["content"]), 27).String())
	c := g.Caret(1)
	at := e.tr().point(before.Point(c.X, c.Y+c.H*.52))
	r := e.plane.Bounds()
	w.ClickCount(ui.Point{X: r.X + at.X, Y: r.Y + at.Y}, 2)
	w.Frame()
	w.Frame()
	if e.text == nil {
		t.Fatal("double click", at, r)
	}
	a, b := e.text.doc.Selection()
	if a != 1 || b != 1 {
		t.Fatal("bad double click", a, b, c)
	}
	after := e.liveFrame().ByID("A")
	edited := e.renderer.Metrics(after)
	if !reflect.DeepEqual(m, edited) || after.Box != before.Box {
		t.Fatal("text shifted", m, edited)
	}
	e.text.doc.SetSelection(8, 2)
	w.Frame()
	if e.text.doc.Text().String() != "甲世界\nhello 中文" || len(e.text.shape.Span(8, 2)) < 2 {
		t.Fatal("selection not on glyph lines", e.text.doc.Text().String())
	}
	want := e.tr().point(before.Point(e.text.shape.Caret(2).X, e.text.shape.Caret(2).Y))
	got := e.text.TextInputState().Caret
	if math.Abs(float64(got.Y-(r.Y+want.Y))) > 1 {
		t.Fatal("IME not transformed", want, got)
	}
	saveNativeUI(t, w, "text-selection-rotated")
	e.text.doc.SetSelection(0, 1)
	w.Frame()
	if err := e.h.act("style.color", "#007732"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.text.doc.Text().AttributesAt(1).Size != 36 {
		t.Fatal("overwrote adjacent run")
	}
}
func TestTextClientListAndScript(t *testing.T) {
	d := gestureFixture(t)
	o := store.Obj(store.List(store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])["elements"])[0])
	o["content"] = `<ul><li>A<sup>2</sup></li><li>CO<sub>2</sub></li></ul>`
	e, w := nativeEditorTest(t, d, "zh", 1390, 874)
	e.editObject("A")
	w.Frame()
	x := e.text
	x.node()
	for i := 0; i <= x.doc.Text().Len(); i++ {
		c := x.shape.Caret(i)
		if got := x.shape.At(c.X, c.Y+c.H/2); got != i {
			t.Fatal(i, got, c, x.doc.Text().String())
		}
	}
	x.doc.InsertText("!")
	out := store.Str(x.patch()["content"])
	if !strings.Contains(out, "<sup>") || !strings.Contains(out, "<sub>") {
		t.Fatal("lost vertical alignment", out)
	}
}

func TestInlineSelectionStopsAtFocus(t *testing.T) {
	d := gestureFixture(t)
	sc := store.Obj(store.List(d["scenes"])[0])
	o := store.Definition(sc, "A")
	o["w"], o["h"] = 720., 190.
	o["style"] = O{"fontSize": 32.}
	o["content"] = `A long sample<br>text with <span style="color:#bb4422;font-size:38px">color</span> 甲乙丙`
	store.Obj(sc["base"])["elements"] = []any{o}
	e, w := nativeEditorTest(t, d, "zh", 1500, 980)
	e.editObject("A")
	w.Frame()
	x := e.text
	x.node()
	g := x.shape
	if got := x.doc.Text().String(); got != "A long sample\ntext with color 甲乙丙" {
		t.Fatalf("%q", got)
	}
	for _, r := range [][2]int{{2, 3}, {6, 2}, {23, 27}, {31, 32}, {2, 18}, {18, 2}, {8, 8}} {
		x.doc.SetSelection(r[0], r[1])
		w.Frame()
		a, b := x.doc.Selection()
		rects := g.Span(a, b)
		if a == b {
			if len(rects) != 0 {
				t.Fatal("empty range was painted")
			}
			continue
		}
		end := g.Caret(max(a, b))
		var right float32 = -1
		for _, rect := range rects {
			if rect.Y > end.Y+.1 {
				t.Errorf("range %v spills onto a later line: %+v", r, rect)
				break
			}
			if abs32(rect.Y-end.Y) < .1 {
				right = max(right, rect.X+rect.W)
			}
		}
		if abs32(right-end.X) > .25 {
			t.Errorf("range %v ends at %v, highlight ends at %v", r, end.X, right)
		}
		if a == 2 && b == 18 {
			saveNativeUI(t, w, "selection-through-two-lines")
		}
	}
}
