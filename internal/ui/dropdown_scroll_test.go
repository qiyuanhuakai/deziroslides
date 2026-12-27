package ui

import (
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func longChoices(prefix string, count int) []Choice {
	out := make([]Choice, count)
	for i := range out {
		id := fmt.Sprintf("%s %02d", prefix, i+1)
		out[i] = Choice{ID: id, Label: id}
	}
	return out
}

func TestNestedDropdownScrolling(t *testing.T) {
	for _, density := range []string{"compact", "standard", "touch"} {
		t.Run(density, func(t *testing.T) {
			p := Prefs{Material: "flat", Dark: true, Density: density, Language: "en"}
			items := longChoices("Action", 30)
			items[29].Children = longChoices("Sub", 28)
			items[29].Children[27].Disabled = true
			items[27].Children = []Choice{}
			var picked []string
			const width, height = 540, 330
			w := ui.NewTester(func() {
				p.NativeRoot().Style(s.Padding(12), s.Align(s.Start), s.Justify(s.End)).Children(func() {
					p.ToolMenu("More", items, func(id string) { picked = append(picked, id) })
				})
			}, width, height)
			defer w.Close()
			w.SetSystemMenus(true)
			w.Frame()
			click := func(label string) {
				t.Helper()
				if err := w.Click(label); err != nil {
					t.Fatal(err)
				}
				w.Frame()
			}
			visible := func(label string) ui.Rect {
				t.Helper()
				r, ok := w.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > width || r.Y+r.H > height {
					t.Fatalf("missing %q or past viewport %+v", label, r)
				}
				return r
			}
			click("More")
			if w.SystemMenu() != nil {
				t.Fatal("system menu")
			}
			top := visible("Action 01")
			// The thumb must receive drags instead of choosing a row underneath.
			thumb := ui.Point{X: top.X + top.W + 1, Y: top.Y + 6}
			w.MoveTo(thumb)
			w.Drag(thumb, ui.Point{X: thumb.X, Y: height - 36})
			w.Frame()
			visible("Action 30")
			if len(picked) > 0 {
				t.Fatal("scrollbar selected an action", picked)
			}
			w.Key(0, ui.KeyHome)
			w.Frame()
			visible("Action 01")
			for range 12 {
				w.Scroll(top.Center(), 0, 164)
				w.Frame()
			}
			leaf := visible("Action 30")
			w.MoveTo(leaf.Center())
			w.Advance(600 * time.Millisecond)
			w.Frame()
			child := visible("Sub 01")
			if child.X < leaf.X+leaf.W {
				t.Fatal("submenu covers parent", leaf, child)
			}
			for range 12 {
				w.Scroll(child.Center(), 0, 154)
				w.Frame()
			}
			visible("Sub 27")
			visible("Action 30")
			click("Sub 27")
			if len(picked) != 1 || picked[0] != "Sub 27" {
				t.Fatalf("picked %v", picked)
			}
			click("More")
			w.Key(0, ui.KeyEnd)
			w.Frame()
			visible("Action 30")
			w.Key(0, ui.KeyRight)
			w.Frame()
			w.Key(0, ui.KeyEnd)
			w.Frame()
			visible("Sub 27")
			w.Key(0, ui.KeyEnter)
			w.Frame()
			if len(picked) != 2 || picked[1] != "Sub 27" {
				t.Fatalf("keyboard picked %v", picked)
			}
		})
	}
}

func TestShortWindowSelectScrolling(t *testing.T) {
	p := Prefs{Language: "en", Material: "glass", Density: "touch"}
	selected := ""
	w := ui.NewTester(func() {
		p.NativeRoot().Style(s.Padding(8), s.Align(s.End)).Children(func() {
			p.Select("Options", "Row 20", longChoices("Row", 21), func(id string) { selected = id }).Style(s.Width(145))
		})
	}, 320, 240)
	defer w.Close()
	w.Frame()
	if err := w.Click("Options"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Key(0, ui.KeyHome)
	w.Frame()
	r, ok := w.Find("Row 01")
	if !ok || r.Y < 0 || r.X < 0 || r.X+r.W > 320 || r.Y+r.H > 240 {
		t.Fatalf("first option outside window %+v", r)
	}
	w.Key(0, ui.KeyEnd)
	w.Frame()
	if err := w.Click("Row 21"); err != nil || selected != "Row 21" {
		t.Fatal(err, selected)
	}
}
