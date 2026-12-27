package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestContextBarDensityAndScope(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, row := range []struct {
			width   float32
			density string
		}{{932, "compact"}, {1270, "standard"}, {1600, "touch"}} {
			t.Run(lang+row.density, func(t *testing.T) {
				e, w := nativeEditorTest(t, gestureFixture(t), lang, row.width, 817)
				e.h.prefs.Density = row.density
				e.h.refresh()
				w.Frame()
				e.choose([]string{"A"})
				w.Frame()
				box := e.plane.Bounds()
				toolbar := e.context.row.Bounds()
				if toolbar.W <= 30 || toolbar.X < box.X || toolbar.X+toolbar.W > box.X+box.W || toolbar.Y < box.Y || toolbar.Y+toolbar.H > box.Y+box.H {
					t.Fatal("toolbar clipped", toolbar, box)
				}
				if !w.HasText(e.h.prefs.T("more")) {
					t.Fatal("missing overflow", w.Texts())
				}
				saveNativeUI(t, w, "context-"+lang+"-"+row.density)
				rev := e.cv.Revision
				target := e.targetTools()
				target.runTool("pinContext")
				w.Frame()
				if !e.h.shell.LayoutSnapshot().Edit.ToolsPinned || e.cv.Revision != rev {
					t.Fatal("pin persisted to document")
				}
				target.runTool("hideContext")
				w.Frame()
				if !e.h.shell.ToolsOff.Peek() {
					t.Fatal("still visible")
				}
				w.Key(0, ui.KeyF8)
				w.Frame()
				if e.h.shell.ToolsOff.Peek() || e.context.row.Bounds().W <= 30 {
					t.Fatal("missing F8")
				}
				e.choose([]string{"A", "C"})
				w.Frame()
				e.targetTools().runTool("equalWidth")
				w.Frame()
				if store.Num(e.stateAt().Elements["C"]["w"], 0) != store.Num(e.stateAt().Elements["A"]["w"], 0) {
					t.Fatal("quick alignment")
				}
			})
		}
	}
}
func TestContextFormattingAndCaret(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1450, 900)
	e.editObject("A")
	w.Frame()
	x := e.text
	x.doc.SetSelection(2, 0)
	w.Frame()
	if f := e.h.shell.Model.Peek().InlineText; f == nil || !f.MixedSize || !f.MixedColor {
		t.Fatal("mixed style", f)
	}
	e.targetTools().runTool("fontUp")
	w.Frame()
	a, b := x.doc.Selection()
	if a != 2 || b != 0 || !e.h.shell.Model.Peek().InlineText.MixedSize {
		t.Fatal(a, b)
	}
	v := fmt.Sprint(x.patch()["content"])
	if !strings.Contains(v, "28px") || !strings.Contains(v, "22px") {
		t.Fatal(v)
	}
	e.targetTools().runTool("highlight=#ffae36")
	w.Frame()
	e.targetTools().runTool("superscript")
	w.Frame()
	e.targetTools().runTool("apply")
	w.Frame()
	content := store.Str(e.stateAt().Elements["A"]["content"])
	if !strings.Contains(content, "<sup>") || !strings.Contains(content, "background") {
		t.Fatal(content)
	}
	e.do("undo", "")
	w.Frame()
	if strings.Contains(store.Str(e.stateAt().Elements["A"]["content"]), "<sup>") {
		t.Fatal("undo not grouped")
	}
}
func TestContextGroupsKeepIdentity(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1350, 830)
	e.choose([]string{"A", "C"})
	w.Frame()
	e.targetTools().runTool("group")
	w.Frame()
	if !w.HasText("取消组合") || e.targetTools().kind != "group" {
		t.Fatal("missing ungroup")
	}
	e.targetTools().runTool("ungroup")
	w.Frame()
	if len(e.selection) != 2 || e.stateAt().Elements["C"]["parentId"] != nil {
		t.Fatal(e.selection)
	}
}

func TestKeyboardGuide(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		e, w := nativeEditorTest(t, gestureFixture(t), lang, 1100, 720)
		e.choose([]string{"A"})
		w.Frame()
		r := e.cv.Revision
		w.Key(0, ui.KeyF1)
		w.Frame()
		w.Frame()
		if !w.HasText("Ctrl+Shift+H") {
			t.Fatal("keyboard help missing", w.Texts())
		}
		w.Type("ctrl + shift + h")
		w.Frame()
		w.Frame()
		if !w.HasText(e.h.prefs.T("kbDoc7")) || w.HasText("F8") {
			t.Fatal("shortcut filtering", w.Texts())
		}
		w.Key(0, ui.KeyEscape)
		w.Frame()
		w.Frame()
		if e.dialogOpen.Peek() || len(e.selection) != 1 || e.selection[0] != "A" || r != e.cv.Revision {
			t.Fatal("guide changed selection or revision", e.selection)
		}
	}
}
