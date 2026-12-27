package main

import (
	"strings"
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTypstEquationSource(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		e, w := nativeEditorTest(t, store.NewPresentation(), lang, 1500, 970)
		before := store.Digest(e.h.doc.Read().Doc)
		d := openSourceTest(t, e, w, "equation")
		if d.language.Peek() != "latex" {
			t.Fatal("existing default")
		}
		if err := w.Click(d.T("mathSyntax")); err != nil {
			if err = w.Click("LaTeX"); err != nil {
				t.Fatal(err)
			}
		}
		w.Frame()
		if err := w.Click("Typst"); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		w.Advance(150 * time.Millisecond)
		waitSource(t, w, d)
		if d.problem != nil || d.shown == nil || d.shown.Data["syntax"] != "typst" || d.input.Peek() != typstExample {
			t.Fatal("switch", d.input.Peek(), d.problem)
		}
		for _, item := range typstTemplates {
			d.input.Set(item[1])
			d.refreshSource()
			if d.problem != nil {
				t.Fatal(item[0], d.problem)
			}
		}
		const expr = "sum_(i=1)^n i^2 = (n (n+1) (2n+1)) / 6"
		d.input.Set(expr)
		d.number.Set("7")
		d.refreshSource()
		w.Frame()
		if d.problem != nil {
			t.Fatal(d.problem)
		}
		saveNativeUI(t, w, "typst-form-"+lang)
		good := d.shown
		d.input.Set("sqrt(")
		d.refreshSource()
		if d.problem == nil || d.shown != good || d.confirm(true) == nil || before != store.Digest(e.h.doc.Read().Doc) {
			t.Fatal("lost good draft")
		}
		d.input.Set(expr)
		if err := d.confirm(true); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		id := e.selection[0]
		node := e.frame.ByID(id)
		if node.SourceText != expr || node.Data["syntax"] != "typst" || node.Data["number"] != "7" || len(e.typstRecent) != 1 || len(e.sourceRecent) != 0 {
			t.Fatal("stored", node.SourceText, node.Data)
		}
		e.editObject(id)
		w.Frame()
		d = e.editingSource()
		if d == nil || d.input.Peek() != expr || d.language.Peek() != "typst" {
			t.Fatal("lost syntax")
		}
		d.switchSyntax("latex")
		if d.input.Peek() != expr {
			t.Fatal("switch rewrote source")
		}
		d.finish()
		if err := e.h.act("undo", ""); err != nil || before != store.Digest(e.h.doc.Read().Doc) {
			t.Fatal(err)
		}
	}
}
func TestTypstInlineSelection(t *testing.T) {
	d := shapeDoc(O{"id": "sentence", "type": "text", "x": 62., "y": 245., "w": 1120., "h": 170., "content": `第一项 a / b，第二项 $x^2$。`, "style": O{"fontSize": 34.}})
	e, w := nativeEditorTest(t, d, "zh", 1430, 900)
	e.editObject("sentence")
	w.Frame()
	x := e.text
	x.doc.SetSelection(4, 9)
	w.Frame()
	e.targetTools().runTool("inlineEquation=typst")
	w.Frame()
	if !strings.Contains(x.doc.Text().String(), "$typst: a / b$") {
		t.Fatal(x.doc.Text().String())
	}
	a, b := x.span()
	if string([]rune(x.doc.Text().String())[a:b]) != "a / b" {
		t.Fatal(a, b)
	}
	if err := e.commitText(); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	node := e.frame.ByID("sentence")
	plain, m, _ := e.renderer.MeasuredText(node)
	if !m.InlineMath || strings.Contains(plain, "typst:") || !strings.Contains(node.Text, "$typst:") {
		t.Fatal(plain, m.InlineMath, node.Text)
	}
	saveNativeUI(t, w, "typst-inline")
	e.editObject("sentence")
	w.Frame()
	if !strings.Contains(e.text.doc.Text().String(), "$typst: a / b$") {
		t.Fatal(e.text.doc.Text().String())
	}
	e.cancelText()
	if err := e.h.act("undo", ""); err != nil || strings.Contains(e.frame.ByID("sentence").Text, "typst:") {
		t.Fatal("inline undo", err)
	}
}

func TestTypstInlineBoxDefault(t *testing.T) {
	d := shapeDoc(O{"id": "line", "type": "text", "x": 35., "y": 160., "w": 840., "h": 230., "content": `比值 $a / b$，分母 $sqrt(x^2 + y^2)$。`, "style": O{"fontSize": 32.}})
	e, w := nativeEditorTest(t, d, "en", 1400, 864)
	e.choose([]string{"line"})
	w.Frame()
	target := e.targetTools()
	if len(target.childTools("inlineEquation")) != 3 {
		t.Fatal("missing text syntax menu")
	}
	before := e.frame.ByID("line")
	raw := before.Text
	_, la, _ := e.renderer.MeasuredText(before)
	rev := e.cv.Revision
	target.runTool("inlineSyntax=typst")
	w.Frame()
	after := e.frame.ByID("line")
	_, ty, _ := e.renderer.MeasuredText(after)
	if e.cv.Revision != rev+1 || after.Style["mathSyntax"] != "typst" || raw != after.Text || !ty.InlineMath || ty.Width == la.Width {
		t.Fatal("not applied", e.hint.Peek(), after.Style, la.Width, ty.Width)
	}
	e.targetTools().runTool("inlineEquation=latex")
	w.Frame()
	if e.text == nil || !strings.Contains(e.text.doc.Text().String(), `$latex: \frac{a}{b}$`) {
		t.Fatal("inline override")
	}
	e.cancelText()
	if err := e.h.act("undo", ""); err != nil || e.frame.ByID("line").Style["mathSyntax"] != nil {
		t.Fatal("undo syntax", err)
	}
}
