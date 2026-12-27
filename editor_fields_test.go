package main

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"strings"
	"testing"
	"time"
)

func TestTimeFieldOnCanvas(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1330, 850)
	d := openTestForm(t, w, e, "dateTime", nil)
	submitTestForm(t, w, d)
	if len(e.selection) != 1 || e.frame == nil {
		t.Fatal("no selected clock", e.problem)
	}
	id := e.selection[0]
	node := e.frame.ByID(id)
	if node == nil || !node.TimeFields || e.frame.ClockInterval() != time.Minute {
		t.Fatal("no live timer", node, e.frame.ClockInterval())
	}
	when := time.Date(2026, time.December, 31, 23, 1, 9, 0, time.Local)
	if store.FormatTimeFields("{datetime} {time:seconds}", when) != "2026-12-31 23:01 23:01:09" {
		t.Fatal("time formatting")
	}
	before := e.cv.Revision
	got, _, _ := e.renderer.MeasuredText(node)
	if strings.Contains(got, "{datetime}") || len(got) < 15 {
		t.Fatal("clock failed", got)
	}
	w.Advance(time.Second * 65)
	w.Frame()
	if e.cv.Revision != before || store.Str(e.stateAt().Elements[id]["content"]) != "{datetime}" {
		t.Fatal("clock dirtied document")
	}
	e.editObject(id)
	w.Frame()
	d = e.dialog.Peek()
	if d == nil || d.kind != "dateTime" {
		t.Fatal("no time field editor")
	}
	if err := w.Click(d.T("fieldUpdate")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	submitTestForm(t, w, d)
	if e.frame.ClockInterval() != 0 || e.frame.ByID(id).TimeFields || strings.Contains(store.Str(e.stateAt().Elements[id]["content"]), "{") {
		t.Fatal("clock did not freeze")
	}
}
func TestCustomNumberPreserved(t *testing.T) {
	doc := gestureFixture(t)
	master := O{"id": "notes", "title": "正文", "elements": []any{O{"id": "folio", "type": "text", "x": 1170, "y": 660, "w": 70, "h": 28, "content": "{page:02}", "style": O{"fontSize": 17}}}}
	doc["masters"] = []any{master}
	store.Obj(doc["meta"])["masterId"] = "notes"
	e, w := nativeEditorTest(t, doc, "zh", 1370, 935)
	d := openTestForm(t, w, e, "masters", nil)
	if !w.HasText(d.T("customNumberField")) || w.HasText(d.T("masterNumber")) {
		t.Fatal("duplicate number control", w.Texts())
	}
	saveNativeUI(t, w, "master-legacy")
	submitTestForm(t, w, d)
	if n := e.frame.ByID("m_notes_folio"); n == nil || n.Text != "01" || e.frame.ByID("m_notes_number") != nil {
		t.Fatal("changed custom folio", n)
	}
	if store.Str(store.FieldElements(store.Find(e.h.doc.Read().Doc, "masters", "notes"))[0]["content"]) != "{page:02}" {
		t.Fatal("template lost")
	}
}
