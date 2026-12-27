package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestPlaceTextGrowsAndKeepsUndo(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1420, 890)
	rev := e.cv.Revision
	r := e.plane.Bounds()
	a := ui.Point{X: r.X + 98, Y: r.Y + 180}
	e.do("placeText", "")
	w.Frame()
	w.ClickAt(a)
	w.Frame()
	if e.text == nil || e.text.pending == nil || e.cv.Revision != rev {
		t.Fatal("empty gesture must not create an object")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.cv.Revision != rev || e.text != nil {
		t.Fatal("empty box persisted")
	}
	e.do("placeText", "")
	w.Frame()
	w.ClickAt(a)
	w.Frame()
	w.Type("一二三四五六七八九 abc")
	w.Frame()
	if e.text == nil || e.text.node().Width < 200 {
		t.Fatal("no provisional growth")
	}
	id := e.text.id
	w.Key(ui.Ctrl, ui.KeyEnter)
	w.Frame()
	if e.text != nil || len(e.selection) != 1 || e.selection[0] != id || store.Num(e.stateAt().Elements[id]["w"], 0) < 200 {
		t.Fatal("cannot commit", e.hint.Peek())
	}
	e.do("undo", "")
	w.Frame()
	if e.stateAt().Elements[id] != nil {
		t.Fatal("creation and typing must be one undo")
	}
	e.do("placeText", "")
	w.Frame()
	w.Drag(a, ui.Point{X: a.X + 127, Y: a.Y + 36})
	w.Frame()
	if e.text == nil || e.text.style["boxMode"] != "wrap" {
		t.Fatal("dragged width")
	}
	init := e.text.node().Width
	w.Type(strings.Repeat("文字自动换行", 8))
	w.Frame()
	n := e.text.node()
	if n.Width != init || n.Height < 100 {
		t.Fatal("wrong wrap dimensions", init, n.Width, n.Height)
	}
	objects := e.h.shell.Model.Peek().Objects
	draft := objects[len(objects)-1]
	if draft["id"] != n.ID || draft["h"] != float64(n.Height) || draft["w"] != float64(n.Width) {
		t.Fatal("inspector dimensions lag behind", draft, n.Box)
	}
	saveNativeUI(t, w, "text-wrap")
	id = e.text.id
	if err := e.commitText(); err != nil {
		t.Fatal(err)
	}
	if final := e.frame.ByID(id); final.Width != n.Width || final.Height != n.Height {
		t.Fatal("commit jumped", final.Box, n.Box)
	}
}

func TestTextTransientLayoutLifetime(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1440, 920)
	e.editObject("A")
	w.Frame()
	x := e.text
	x.doc.SetSelection(2, 0)
	w.Frame()
	owner := e.targetTools()
	source := e.liveFrame()
	before := e.renderer.CacheBytes()["layouts"]
	rev := e.cv.Revision
	for i := 0; i < 192; i++ {
		owner.previewColor("color", fmt.Sprintf("#88%02x40", i))
		frame := e.liveFrame()
		if frame == source || frame.ByID("A") == source.ByID("A") {
			t.Fatal("no preview")
		}
		e.renderer.Metrics(frame.ByID("A"))
	}
	owner.endPreview()
	if e.liveFrame() != source || e.cv.Revision != rev || x.doc.Version() != x.initial {
		t.Fatal("swatch modified draft")
	}
	a, b := x.doc.Selection()
	if a != 2 || b != 0 {
		t.Fatal("changed direction")
	}
	for i := 0; i < 60; i++ {
		x.doc.InsertText("甲")
		n := x.node()
		e.renderer.Metrics(n)
		if x.node() != n {
			t.Fatal("same version reshaped")
		}
	}
	if cached := e.renderer.CacheBytes()["layouts"]; cached != before {
		t.Fatal("draft layouts retained", before, cached)
	}
	e.cancelText()
	w.Frame()
	if e.cv.Revision != rev || e.liveFrame() != e.frame || e.context.preview != nil {
		t.Fatal("cancel retained edits")
	}
}

func TestTextOptionsResizeAndDraft(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1440, 920)
	e.choose([]string{"A"})
	w.Frame()
	target := e.targetTools()
	target.runTool("boxMode=grow")
	w.Frame()
	n := e.frame.ByID("A")
	if n.Style["boxMode"] != "grow" {
		t.Fatal(n.Style, e.hint.Peek())
	}
	g := &editGesture{renderer: e.renderer, frame: e.frame, tr: e.tr(), mode: "size", dir: "e", state: e.stateAt(), ids: e.selection}
	p := g.patch("A", 80, 0, false)
	if store.Obj(p["style"])["boxMode"] != "wrap" {
		t.Fatal(p)
	}
	g.dir = "se"
	p = g.patch("A", 64, 40, false)
	if store.Obj(p["style"])["boxMode"] != "fixed" {
		t.Fatal(p)
	}
	e.editObject("A")
	w.Frame()
	e.text.doc.SetSelection(2, 0)
	w.Frame()
	raw := store.Str(e.stateAt().Elements["A"]["content"])
	rev := e.cv.Revision
	if err := e.targetTools().editBox(O{"paddingLeft": 19., "lineHeight": 1.8, "tabSize": 6.}); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.text.node().Style["paddingLeft"] != 19. || e.cv.Revision != rev {
		t.Fatal("draft leaked")
	}
	if err := e.commitText(); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if store.Str(e.stateAt().Elements["A"]["content"]) != raw || e.frame.ByID("A").Style["paddingLeft"] != 19. {
		t.Fatal("layout edit changed content")
	}
	e.targetTools().runTool("textOptions")
	w.Frame()
	w.Frame()
	if e.dialog.Peek() == nil {
		t.Fatal("no form")
	}
	saveNativeUI(t, w, "box-settings")
}
