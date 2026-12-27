package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestNativePaneSwitch(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			a := nativeSurface(t, "explore", lang)
			a.jump(3, false)
			panes := a.panes()
			if len(panes) != 4 {
				t.Fatal(panes)
			}
			w := ui.NewTester(a.view, 1280, 720)
			defer w.Close()
			w.SetLocale(a.prefs.Locale())
			w.SetSystemMenus(true)
			sample := func() {
				t.Helper()
				a.layoutFrom = nil
				job := a.prepare(a.ink)
				f, err := a.eval.Sample(job.key.index, job.key.ms, job.options)
				if err != nil {
					t.Fatal(err)
				}
				a.current = &stage.Delta{Frame: *f}
				a.repaint()
				a.show.emit()
				w.Frame()
			}
			sample()
			// Click the real header through MyGo's pointer routing, leaving the
			// body available for interactive elements.
			f := a.current
			if len(f.Panes) != 4 {
				t.Fatalf("panes %d mode %v", len(f.Panes), a.local()["mode"])
			}
			r := screenRect(a.plane.Bounds(), f.Width, f.Height)
			box := f.Panes[2].Box
			at := ui.Point{X: r.X + (box[0]+box[2]*.5)*r.W/f.Width, Y: r.Y + (box[1]+9)*r.H/f.Height}
			_, hit := a.coords(a.plane.Bounds(), at.X, at.Y)
			if !hit.Head {
				t.Fatal("header unavailable", box, at)
			}
			_, body := a.coords(a.plane.Bounds(), at.X, r.Y+(box[1]+box[3]*.6)*r.H/f.Height)
			if body.Head {
				t.Fatal("body was treated as a header")
			}
			w.ClickAt(at)
			w.Frame()
			if a.local()["mode"] != "single" || store.List(a.local()["active"])[0] != hit.View() {
				t.Fatal("focus", a.local()["mode"], a.local()["active"])
			}
			a.command("backGroup")
			sample()
			click := func(text string) {
				t.Helper()
				if err := w.Click(text); err != nil {
					t.Fatalf("%q: %v %v", text, err, w.Texts())
				}
				w.Frame()
			}
			click(a.prefs.T("compare_" + store.Str(a.local()["mode"])))
			click(a.prefs.T("compare_pair"))
			sample()
			index, phase := a.index(), a.local()["stageId"]
			check := func(i, j int) {
				t.Helper()
				l := a.local()
				ids := store.List(l["active"])
				if l["mode"] != "pair" || len(ids) != 2 || ids[0] != panes[i].ID || ids[1] != panes[j].ID || index != a.index() || phase != l["stageId"] {
					t.Fatal(l["mode"], ids, a.index(), l["stageId"])
				}
				sample()
				visible := map[string]float32{}
				for _, pane := range a.current.Panes {
					if pane.Opacity > .5 {
						visible[pane.ID] = pane.Box[0]
					}
				}
				left, lok := visible[panes[i].ID]
				right, rok := visible[panes[j].ID]
				if len(visible) != 2 || !lok || !rok || left >= right {
					t.Fatalf("rendered pair %v, expected %s left, %s right", visible, panes[i].ID, panes[j].ID)
				}
				slots := a.slots()
				if !slots[0].Children[i].Selected || !slots[1].Children[j].Selected {
					t.Fatal(slots)
				}
			}
			check(0, 1)
			click(a.prefs.T("showFirstSlot") + " 1")
			a.wakeTime = time.Now().Add(-time.Minute)
			a.hovered = false
			a.show.emit()
			w.Advance(3 * time.Second)
			w.Frame()
			if !a.slotOpen[0].Peek() || !a.awake.Peek() || w.SystemMenu() != nil {
				t.Fatal("lost native popup")
			}
			saveNativeUI(t, w, "switch-pane-"+lang)
			click(fmt.Sprintf("3 · %s", panes[2].Label))
			sample()
			check(2, 1)
			click(a.prefs.T("showSecondSlot") + " 2")
			click(fmt.Sprintf("3 · %s", panes[2].Label))
			sample()
			check(1, 2)
			a.privateCommand("slot1:" + panes[3].ID)
			sample()
			check(1, 3)
			a.choose("slot0:stale")
			check(1, 3)
			a.choose("mode:overview")
			a.choose("slot1:" + panes[0].ID)
			if a.local()["mode"] != "overview" {
				t.Fatal("stale menu changed the layout")
			}
			a.focusView(panes[3].ID, true)
			a.focusView(panes[0].ID, true)
			check(3, 0)
		})
	}
}
