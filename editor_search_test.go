package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"strings"
	"testing"
	"time"
)

func waitMatchUI(t *testing.T, w *ui.Tester, label string) {
	t.Helper()
	until := time.Now().Add(time.Second * 3)
	for time.Now().Before(until) {
		w.Frame()
		w.Advance(time.Millisecond * 150)
		w.Frame()
		if w.HasText(label) {
			return
		}
		time.Sleep(3 * time.Millisecond)
	}
	t.Fatalf("missing %s in %v", label, w.Texts())
}
func TestNativeFindSelectionAndReplace(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1380, 862)
	e.editObject("A")
	w.Frame()
	e.text.doc.SetSelection(0, 2)
	w.Frame()
	w.Key(ui.Ctrl, ui.KeyF)
	w.Frame()
	waitMatchUI(t, w, "转到")
	if e.text != nil || e.lastSearch.Find != "甲乙" {
		t.Fatal(e.lastSearch)
	}
	if err := w.Click("转到"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Advance(300 * time.Millisecond)
	w.Frame()
	if e.text == nil {
		t.Fatal("result failed to open")
	}
	if i, j := e.text.span(); i != 0 || j != 2 {
		t.Fatal(i, j)
	}
	e.lastSearch.Replacement = "丙丁"
	w.Key(ui.Ctrl, ui.KeyH)
	w.Frame()
	waitMatchUI(t, w, "全部替换")
	waitMatchUI(t, w, "转到")
	saveNativeUI(t, w, "find-replace")
	d := e.dialog.Peek()
	if err := w.Click("全部替换"); err != nil {
		t.Fatal(err)
	}
	waitForm(t, w, d)
	if d.active() || !strings.Contains(store.Str(e.stateAt().Elements["A"]["content"]), "丙") {
		t.Fatal("update failed", d.err.Peek())
	}
	if err := e.h.act("undo", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(store.Str(e.stateAt().Elements["A"]["content"]), "甲") {
		t.Fatal("undo failed")
	}
}
func TestNativeFontSearch(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1190, 762)
	e.plane.Focus()
	w.Frame()
	w.Key(ui.Ctrl|ui.Shift, ui.KeyH)
	w.Frame()
	waitMatchUI(t, w, "Replace all")
	waitMatchUI(t, w, "Previous")
	waitMatchUI(t, w, "system-ui")
	saveNativeUI(t, w, "font-replace")
	if !e.dialogOpen.Peek() {
		t.Fatal("no font editor")
	}
}
