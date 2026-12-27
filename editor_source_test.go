package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func openSourceTest(t *testing.T, e *nativeEditor, w *ui.Tester, k string) *sourceStrip {
	t.Helper()
	if err := e.h.author(k, nil); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Advance(100 * time.Millisecond)
	w.Frame()
	bar := e.editingSource()
	if bar == nil || bar.shown == nil || bar.area == nil || bar.problem != nil {
		if bar != nil {
			t.Fatal("invalid source", k, bar.problem)
		}
		t.Fatal("missing source bar", k)
	}
	return bar
}

func waitSource(t *testing.T, w *ui.Tester, d *sourceStrip) {
	t.Helper()
	end := time.Now().Add(4 * time.Second)
	for d.last != d.values() && time.Now().Before(end) {
		w.Frame()
		time.Sleep(time.Millisecond)
	}
	w.Frame()
	if d.last != d.values() {
		t.Fatal("latest source was not displayed", d.last)
	}
}
func TestSourceEditors(t *testing.T) {
	for _, k := range []string{"equation", "markdown", "code"} {
		t.Run(k, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1378, 880)
			before := store.Digest(e.h.doc.Read().Doc)
			d := openSourceTest(t, e, w, k)
			saveNativeUI(t, w, "form-"+k)
			bounds := d.area.Bounds()
			if bounds.W < 120 || bounds.H < 32 {
				t.Fatal("clipped source", bounds)
			}
			if k == "code" {
				w.RightClickAt(ui.Point{X: bounds.X + 18, Y: bounds.Y + 12})
				checkMenu(t, w, "全选")
				if err := w.Click("全选"); err != nil {
					t.Fatal(err)
				}
				w.Type("print(45)")
				d.theme.Set("dark")
				d.nowrap.Set(true)
				w.Frame()
				w.Advance(120 * time.Millisecond)
				w.Frame()
				if d.input.Peek() != "print(45)" || d.shown.Text != "print(45)" {
					t.Fatal(d.input.Peek(), d.shown.Text)
				}
			}
			if k == "equation" {
				first := d.shown
				d.input.Set(`\frac{a}{`)
				w.Frame()
				w.Advance(100 * time.Millisecond)
				w.Frame()
				waitSource(t, w, d)
				if d.problem == nil || d.shown != first || d.offset < 0 || !strings.Contains(d.status.Peek(), d.T("sourceLast")) || d.confirm(true) == nil {
					t.Fatal(d.status.Peek(), d.problem)
				}
				saveNativeUI(t, w, "formula-invalid")
				for _, entry := range sourceTemplates {
					d.input.Set(entry[1])
					d.refreshSource()
					if d.problem != nil {
						t.Fatal(entry[0], d.problem)
					}
				}
				d.input.Set(`\int_0^\infty \frac{\sin x}{x}\,dx = \frac{\pi}{2}`)
				d.number.Set("2a")
				w.Frame()
				w.Advance(110 * time.Millisecond)
				w.Frame()
				waitSource(t, w, d)
				if d.shown.Equation == nil || d.shown.Data["number"] != "2a" || d.problem != nil {
					t.Fatal(d.problem)
				}
			}
			area := d.area
			area.SetTextSelection(1, 3)
			d.docked.Set(true)
			d.enlarged.Set(true)
			w.Frame()
			w.Frame()
			if d.area != area || e.liveFrame() != d.preview || e.frame == d.preview || store.Digest(e.h.doc.Read().Doc) != before {
				t.Fatal("source preview escaped")
			}
			saveNativeUI(t, w, "preview-"+k)
			d.enlarged.Set(false)
			w.Frame()
			w.Frame()
			if a, b := area.TextSelection(); a != 1 || b != 3 {
				t.Fatal("lost selection", a, b)
			}
			d.area.Focus()
			w.Key(ui.Ctrl, ui.KeyEnter)
			w.Frame()
			w.Advance(100 * time.Millisecond)
			w.Frame()
			if e.editingSource() != nil || len(e.selection) != 1 {
				t.Fatal("not committed", d.status.Peek(), e.selection)
			}
			elem := store.Definition(d.local(), e.selection[0])
			if elem["type"] != k || elem["source"] != d.input.Peek() {
				t.Fatalf("commit: %v", elem)
			}
			if k == "code" {
				st := store.Obj(elem["style"])
				if st["codeTheme"] != "dark" || st["noWrap"] != true || st["bg"] != "#101c2e" {
					t.Fatal(st)
				}
			}
			if k == "equation" && len(e.sourceRecent) != 1 {
				t.Fatal("missing recent")
			}
			after := store.Digest(e.h.doc.Read().Doc)
			e.editObject(e.selection[0])
			w.Frame()
			w.Advance(110 * time.Millisecond)
			w.Frame()
			edit := e.editingSource()
			if edit == nil || !edit.editing || edit.input.Peek() != d.input.Peek() {
				t.Fatal("edit did not restore source")
			}
			edit.input.Set("changed")
			w.Frame()
			w.Key(0, ui.KeyEscape)
			w.Frame()
			w.Advance(100 * time.Millisecond)
			w.Frame()
			if e.editingSource() != nil || after != store.Digest(e.h.doc.Read().Doc) {
				t.Fatal("cancel changed document")
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
				t.Fatal("undo", err)
			}
		})
	}
}
