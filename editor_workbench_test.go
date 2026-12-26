package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSectionMenuButton(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), lang, 1090, 670)
			p := e.h.prefs
			title := e.cv.Navigator.Sections[0].Title
			if title == "" {
				title = p.T("sectionName")
			}
			saveNativeUI(t, w, "workbench-"+lang)
			label := p.T("sectionActions") + " · " + title
			r, ok := w.Find(label)
			if !ok || r.W < 22 || r.H < 22 {
				t.Fatal("section action button", label, r)
			}
			w.MoveTo(r.Center())
			w.Frame()
			if err := w.Click(label); err != nil {
				t.Fatal(err)
			}
			checkMenu(t, w, p.T("sectionRename"))
			saveNativeUI(t, w, "section-"+lang)
			if err := w.Click(p.T("sectionDuplicate")); err != nil {
				t.Fatal(err)
			}
			w.Advance(280 * time.Millisecond)
			w.Frame()
			if len(e.cv.Navigator.Sections) != 2 {
				t.Fatal("section menu action failed")
			}
			w.Key(ui.Cmd, ui.KeyZ)
			w.Frame()
			if len(e.cv.Navigator.Sections) != 1 {
				t.Fatal("undo section action")
			}
		})
	}
}
