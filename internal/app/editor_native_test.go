package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func nativeEditorTest(t *testing.T, d O, lang string, width, height float32) (*nativeEditor, *ui.Tester) {
	t.Helper()
	db, err := store.New(d, filepath.Join(t.TempDir(), "native.deziro.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := &host{doc: db, prefs: desktop.Prefs{Language: lang, Material: "flat", Dark: lang == "en"}, scope: "global", workspace: workspace{token: "test"}, actions: map[string]func() error{}}
	h.shell = desktop.New(h.model(), func(k, v string) {
		if err := h.act(k, v); err != nil {
			t.Error(k, err)
		}
	})
	h.editor = newNativeEditor(h)
	h.shell.Content = h.editor.content
	h.shell.Logo, _ = ui.DecodeBitmap(icon)
	a := ui.NewTester(h.shell.View, width, height)
	t.Cleanup(func() { h.editor.close(); a.Close() })
	a.SetLocale(h.prefs.Locale())
	a.SetSystemMenus(true)
	a.Frame()
	return h.editor, a
}
func checkMenu(t *testing.T, w *ui.Tester, label string) {
	t.Helper()
	w.Frame()
	w.Advance(250 * time.Millisecond)
	w.Frame()
	if w.SystemMenu() != nil || !w.HasText(label) {
		t.Fatalf("expected localized menu %q, got %v", label, w.Texts())
	}
}
func TestNativeEditorCanvasMenu(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), lang, 1390, 874)
			p := e.h.prefs
			r := e.plane.Bounds()
			if r.W < 300 || r.H < 300 {
				t.Fatal("missing canvas", r)
			}
			w.RightClickAt(ui.Point{X: r.X + 52, Y: r.Y + 144})
			checkMenu(t, w, p.T("playStart"))
			saveNativeUI(t, w, "edit-blank-menu-"+lang)
			w.Key(0, ui.KeyEscape)
			w.Frame()
			if err := e.h.act("text", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.problem != "" {
				t.Fatal(e.problem)
			}
			id := e.selection[0]
			bounds, handles := e.handles(e.tr())
			if len(handles) < 4 || bounds.W < 10 {
				t.Fatal("grips", bounds, handles, e.problem)
			}
			var se ui.Point
			for _, handle := range handles {
				if handle.dir == "se" {
					se = handle.Point
				}
			}
			r = e.plane.Bounds()
			a := ui.Point{X: r.X + se.X, Y: r.Y + se.Y}
			b := ui.Point{X: a.X + 50, Y: a.Y + 30}
			w.Drag(a, b)
			w.Frame()
			obj := e.stateAt().Elements[id]
			if store.Num(obj["w"], 0) <= 240 || store.Num(obj["h"], 0) <= 90 {
				t.Fatal("resize lost or moved object", obj, e.hint.Peek())
			}
			rect, _ := e.selectedBox(e.tr(), []string{id})
			w.RightClickAt(ui.Point{X: r.X + rect.X + rect.W/2, Y: r.Y + rect.Y + rect.H/2})
			checkMenu(t, w, p.T("cutPage"))
			saveNativeUI(t, w, "edit-object-menu-"+lang)
			if err := w.Click(p.T("editContent")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.text == nil {
				t.Fatal("no inline editor")
			}
			bnd := e.text.element.Bounds()
			w.RightClickAt(ui.Point{X: bnd.X + 17, Y: bnd.Y + 15})
			checkMenu(t, w, p.T("cutPage"))
			all := "全选"
			if lang == "en" {
				all = "Select All"
			}
			saveNativeUI(t, w, "edit-rich-menu-"+lang)
			if err := w.Click(all); err != nil {
				t.Fatal(err, w.Texts())
			}
			w.Frame()
			x, y := e.text.doc.Selection()
			if x == y {
				t.Fatal("all didn't select")
			}
			w.Type("New text")
			w.Frame()
			if e.text.doc.Text().String() != "New text" {
				t.Fatal(e.text.doc.Text().String())
			}
			if err := e.h.act("save", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.text != nil || !strings.Contains(store.Str(e.stateAt().Elements[id]["content"]), "New text") {
				t.Fatal(e.stateAt().Elements[id])
			}
			saveNativeUI(t, w, "editor-"+lang)
		})
	}
}
func TestNativeSlideAndSectionMenus(t *testing.T) {
	d, _ := store.NewExample("comparison", "zh", "")
	e, w := nativeEditorTest(t, d, "zh", 1290, 770)
	name := fmt.Sprintf("1  %s", e.pages()[0].Title)
	if err := w.RightClick(name); err != nil {
		t.Fatal(name, err, w.Texts())
	}
	checkMenu(t, w, "复制并延续对象")
	saveNativeUI(t, w, "page-menu")
	if err := w.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if !e.dialogOpen.Peek() {
		t.Fatal("rename dialog missing")
	}
	w.Key(ui.Cmd, ui.KeyA)
	w.Type("新标题")
	w.Frame()
	if err := w.Click("应用"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if e.pages()[0].Title != "新标题" {
		t.Fatal(e.pages()[0].Title)
	}
	if err := e.h.act("page.add", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if len(e.pages()) != 2 {
		t.Fatal(e.pages())
	}
	e.collapsed.Set(true)
	w.Frame()
	saveNativeUI(t, w, "collapsed")
	if err := w.RightClick("1  新标题"); err != nil {
		t.Fatal(err, w.Texts())
	}
	checkMenu(t, w, "复制并延续对象")
	w.Key(0, ui.KeyEscape)
	w.Frame()
	e.sort.Set(true)
	w.Frame()
	saveNativeUI(t, w, "sorter")
	if err := w.RightClick("1  新标题"); err != nil {
		t.Fatal(err)
	}
	checkMenu(t, w, "复制并延续对象")
	w.Key(0, ui.KeyEscape)
	w.Frame()
	ch := e.cv.Navigator.Sections[0]
	title := ch.Title
	if title == "" {
		title = e.h.prefs.T("sectionName")
	}
	if err := w.RightClick(title); err != nil {
		t.Fatal(err, w.Texts())
	}
	checkMenu(t, w, "重命名章节")
	if slices.Contains(w.Texts(), "Copy") {
		t.Fatal("native copy in Chinese menu")
	}
}

func TestNativeMenuLanguageChangesWithoutThemeChange(t *testing.T) {
	doc, _ := store.NewExample("flow", "zh", "")
	e, w := nativeEditorTest(t, doc, "zh", 1390, 874)
	for _, code := range []string{"zh", "en", "zh"} {
		e.h.prefs.Language = code
		p := e.h.prefs
		w.SetLocale(p.Locale())
		e.h.refresh()
		w.Frame()
		if _, ok := w.Find(p.T("normalView")); !ok {
			t.Fatalf("stale toolbar %s %v", code, w.Texts())
		}
		// The toolbar has a different menu owner from the canvas.
		if err := w.RightClick(p.T("normalView")); err != nil {
			t.Fatal(err)
		}
		checkMenu(t, w, p.T("playStart"))
		w.Key(0, ui.KeyEscape)
		w.Frame()
		r := e.plane.Bounds()
		w.RightClickAt(ui.Point{X: r.X + 11, Y: r.Y + 115})
		checkMenu(t, w, p.T("playStart"))
		w.Key(0, ui.KeyEscape)
		w.Frame()
		page := e.pages()[0]
		if err := w.RightClick("1  " + page.Title); err != nil {
			t.Fatal(err)
		}
		checkMenu(t, w, p.T("newSlide"))
		w.Key(0, ui.KeyEscape)
		w.Frame()
		e.editObject("part1")
		w.Frame()
		field := e.text.element.Bounds()
		w.RightClickAt(ui.Point{X: field.X + 18, Y: field.Y + 14})
		selectAll := "全选"
		if code == "en" {
			selectAll = "Select All"
		}
		checkMenu(t, w, selectAll)
		if err := w.Click(selectAll); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		a, b := e.text.doc.Selection()
		if a == b {
			t.Fatal("command did not reach live text editor")
		}
		e.cancelText()
		w.Frame()
	}
}

func TestPageSwitchKeepsThumbnailEntries(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1250, 785)
	if err := e.h.act("page.add", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	first := e.pages()[0].ID
	generation := e.thumbs.generation.Load()
	e.pickPage(first, false, 0)
	w.Frame()
	if e.cv.Navigator.Current != first || e.thumbs.generation.Load() != generation {
		t.Fatal("changing page invalidated all thumbnails")
	}
	if err := e.h.act("text", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.thumbs.generation.Load() == generation {
		t.Fatal("edit did not invalidate thumbnails")
	}
}

func TestNativeCanvasContextHoverAtEdges(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), lang, 1090, 670)
			for _, skin := range []string{"flat", "glass", "scifi", "cove", "folio"} {
				e.h.prefs.Material = skin
				e.h.refresh()
				w.Frame()
				p := e.h.prefs
				menuPoint := func(key string) ui.Point {
					t.Helper()
					var area ui.Rect
					for _, el := range w.AccessAll() {
						if el.Bounds.Y > 88 && el.Name == p.T(key) && el.Bounds.H > 8 && el.Bounds.W > area.W {
							area = el.Bounds
						}
					}
					if area.W == 0 {
						t.Fatalf("missing %s/%s: %v", skin, key, w.Texts())
					}
					return area.Center()
				}
				r := e.plane.Bounds()
				w.RightClickAt(ui.Point{X: r.X + r.W - 10, Y: r.Y + r.H - 74})
				checkMenu(t, w, p.T("playStart"))
				root := menuPoint("insertMenu")
				w.MoveTo(root)
				w.Advance(400 * time.Millisecond)
				w.Frame()
				last := menuPoint("figure")
				if last.X <= 0 || last.X >= 1090 || last.Y <= 0 || last.Y >= 670 || w.SystemMenu() != nil {
					t.Fatal("inaccessible flyout", skin, last)
				}
				w.MoveTo(ui.Point{X: last.X, Y: root.Y})
				w.MoveTo(last)
				w.Advance(350 * time.Millisecond)
				w.Frame()
				saveNativeUI(t, w, "flyout-"+lang+"-"+skin)
				w.ClickAt(last)
				w.Frame()
				if !e.dialogOpen.Peek() || e.dialog.Peek().kind != "figure" {
					t.Fatalf("%s: cannot select last child %v %v %v", skin, root, last, w.Texts())
				}
				e.dialog.Peek().dismiss()
				w.Frame()
				w.Advance(285 * time.Millisecond)
			}
		})
	}
}
