package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTextBrushShortcut(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			d := gestureFixture(t)
			target := store.Obj(store.List(store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])["elements"])[2])
			target["content"] = `W<a href="https://example.org/">ide</a>n`
			target["style"] = O{"fontSize": 20., "bg": "#ddeeff", "fontWeight": 700.}
			e, w := nativeEditorTest(t, d, lang, 1430, 930)
			tr := e.h.prefs.T
			e.choose([]string{"A"})
			w.Frame()
			checkVisible := func() {
				t.Helper()
				_, _, row, _ := e.targetTools().fit(310)
				for _, slot := range row {
					if slot.k == "styleBrush" {
						return
					}
				}
				t.Fatal("format painter overflow", row)
			}
			checkVisible()
			e.editObject("A")
			w.Frame()
			e.text.doc.SetSelection(2, 0)
			w.Frame()
			checkVisible()
			if err := w.Click(tr("styleBrush")); err != nil {
				t.Fatal(err)
			}
			checkMenu(t, w, tr("brushOnce"))
			if err := w.Click(tr("brushOnce")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.text != nil || e.brush == nil || e.brush.sample == nil || e.brush.sample.Size != 26 {
				t.Fatalf("missing style brush %v %v", e.brush, e.text)
			}
			pos := func(id string, i int) ui.Point {
				obj := e.stateAt().Elements[id]
				x := e.textOnNode(e.frame.ByID(id), obj, "content")
				n := x.node()
				r := x.shape.Caret(i)
				pt := e.tr().point(n.Point(r.X, r.Y+r.H/2))
				win := e.plane.Bounds()
				return ui.Point{X: pt.X + win.X, Y: pt.Y + win.Y}
			}
			w.Drag(pos("C", 4), pos("C", 1))
			w.Frame()
			o := e.stateAt().Elements["C"]
			raw := store.Str(o["content"])
			style := store.Obj(o["style"])
			doc := inlineContent(raw, style)
			if e.brush != nil || doc.String() != "Widen" || style["bg"] != "#ddeeff" || e.text != nil {
				t.Fatal(raw, style, e.hint.Peek(), e.brush)
			}
			for i := 0; i < 5; i++ {
				a := doc.AttributesAt(i)
				if i > 0 && i < 4 {
					if a.Size != 26 || hexColorTool(a.Color) != "#336699" || a.Bold() || a.Link != "https://example.org/" {
						t.Fatal(i, a, raw)
					}
				} else if !a.Bold() || a.Size == 26 {
					t.Fatal(i, a, raw)
				}
			}
			e.do("undo", "")
			w.Frame()
			if e.stateAt().Elements["C"]["content"] != target["content"] {
				t.Fatal("one undo", e.stateAt().Elements["C"])
			}
			e.editObject("A")
			w.Frame()
			e.text.doc.SetSelection(1, 2)
			e.targetTools().runTool("styleBrush=many")
			w.Frame()
			if e.brush == nil || e.brush.sample == nil || e.brush.sample.Size != 20 {
				t.Fatal(e.brush)
			}
			w.Drag(pos("A", 0), pos("A", 1))
			w.Frame()
			if strings.Contains(store.Str(e.stateAt().Elements["A"]["content"]), "#336699") {
				t.Fatal("same textbox", e.stateAt().Elements["A"])
			}
			p := pos("C", 1)
			w.Drag(p, p)
			w.Frame()
			if e.brush == nil || !strings.Contains(store.Str(e.stateAt().Elements["C"]["content"]), "#559933") {
				t.Fatal("sticky", e.stateAt().Elements["C"])
			}
			w.Key(0, ui.KeyEscape)
			w.Frame()
			if e.brush != nil {
				t.Fatal("Escape")
			}
		})
	}
}

func TestTextBrushCancelAndLock(t *testing.T) {
	d := gestureFixture(t)
	first := store.Obj(store.List(store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])["elements"])[0])
	first["style"] = O{"fontFamily": "Arial", "fontSize": 24.0, "color": "#123456", "italic": true}
	first["content"] = "abc"
	e, w := nativeEditorTest(t, d, "zh", 1430, 930)
	e.editObject("A")
	w.Frame()
	e.text.doc.SetSelection(1, 1)
	e.targetTools().runTool("styleBrush=once")
	w.Frame()
	b := e.brush
	if b == nil || b.sample == nil || b.sample.Font != "Arial" || b.sample.Size != 24 || hexColorTool(b.sample.Color) != "#123456" || !b.sample.Italic {
		t.Fatal("caret did not inherit text style", b)
	}
	if err := e.pressBrush("B", ui.Point{}); err == nil || b.rangeDraft != nil {
		t.Fatal("image accepted")
	}
	if err := e.pressBrush("C", ui.Point{}); err != nil {
		t.Fatal(err)
	}
	before := e.cv.Revision
	if err := e.dragBrush(ui.PointerEvent{Kind: ui.PointerCancel}); err != nil || b.rangeDraft != nil || e.cv.Revision != before || e.brush != b {
		t.Fatal(err, "cancel mutated document")
	}
	e.choose([]string{"C"})
	e.do("lockObject", "")
	w.Frame()
	if err := e.pressBrush("C", ui.Point{}); err == nil || b.rangeDraft != nil {
		t.Fatal("locked target accepted")
	}
	if err := e.pressBrush("A", ui.Point{}); err != nil {
		t.Fatal(err)
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.brush != nil || e.stateAt().Elements["A"]["content"] != "abc" {
		t.Fatal("Esc while dragging")
	}
}
