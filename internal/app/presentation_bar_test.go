package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Use an actual stage, since a transparent toolbar looks fine on the
// editor background and loses its hovered glyph only over a contrary slide.
func TestPresentationHoverContrast(t *testing.T) {
	for _, skin := range []string{"flat", "glass", "scifi", "cove", "folio"} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dark=%t", skin, dark), func(t *testing.T) {
				a := nativeSurface(t, "matrix", "zh")
				a.prefs.Material, a.prefs.Dark = skin, dark
				bg := "#0b0e11"
				if dark {
					bg = "#f9f9fb"
				}
				a.current = &stage.Delta{Frame: stage.Frame{Scene: "test", Width: 1280, Height: 720, Background: bg}}
				w := ui.NewTester(a.view, 1366, 760)
				defer w.Close()
				w.SetLocale(a.prefs.Locale())
				w.SetDark(dark)
				w.Frame()
				button, ok := w.AccessNamed(a.label("speaker"))
				if !ok {
					t.Fatal("missing presenter tool")
				}
				r := button.Bounds
				a.awake.Set(false)
				w.Frame()
				w.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				w.Frame()
				w.Advance(260 * time.Millisecond)
				w.Frame()
				if !a.hovered {
					t.Fatal("a hovered child did not keep the toolbar active")
				}
				img := w.Image()
				lo, hi := 255, 0
				for y := int(r.Y) + 5; y < int(r.Y+r.H)-5; y++ {
					for x := int(r.X) + 5; x < int(r.X+r.W)-5; x++ {
						c := img.RGBAAt(x, y)
						light := (int(c.R)*21 + int(c.G)*72 + int(c.B)*7) / 100
						lo, hi = min(lo, light), max(hi, light)
					}
				}
				if hi-lo < 80 {
					t.Fatalf("hover glyph vanished into slide (brightness range %d..%d)", lo, hi)
				}
				a.wakeTime = time.Now().Add(-time.Minute)
				a.show.emit()
				if !a.awake.Peek() {
					t.Fatal("hovered controls slept")
				}
				w.MoveTo(ui.Point{X: 210, Y: 110})
				w.Frame()
				a.wakeTime = time.Now().Add(-time.Minute)
				w.MoveTo(ui.Point{X: 220, Y: 110})
				a.show.emit()
				w.Frame()
				if a.awake.Peek() {
					t.Fatal("unrelated slide motion kept controls visible")
				}
				w.MoveTo(ui.Point{X: 640, Y: 758})
				w.Frame()
				if !a.awake.Peek() {
					t.Fatal("bottom edge did not reveal controls")
				}
			})
		}
	}
}

func TestPresentationBarPopupAndPin(t *testing.T) {
	a := nativeSurface(t, "flow", "en")
	w := ui.NewTester(a.view, 1300, 700)
	defer w.Close()
	w.SetLocale(a.prefs.Locale())
	w.Frame()
	button, ok := w.AccessNamed(a.label("pin"))
	if !ok {
		t.Fatal("missing pin")
	}
	pt := ui.Point{X: button.Bounds.X + 12, Y: button.Bounds.Y + 12}
	idle := func() {
		w.MoveTo(ui.Point{X: 30, Y: 90})
		w.Frame()
		a.wakeTime = time.Now().Add(-time.Minute)
		a.show.emit()
		w.Frame()
	}
	w.RightClickAt(pt)
	w.Frame()
	idle()
	if !a.awake.Peek() || !a.barMenu.Peek() || a.menu.Peek() {
		t.Fatal("toolbar context popup lost its owner")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	for _, want := range []bool{true, false} {
		w.ClickAt(pt)
		w.Frame()
		idle()
		if a.awake.Peek() != want || a.pinned.Peek() != want {
			t.Fatalf("after toggle, want pinned=%t, awake=%v pinned=%v", want, a.awake.Peek(), a.pinned.Peek())
		}
	}
	w.Resize(500, 360)
	w.Frame()
	w.MoveTo(ui.Point{X: 248, Y: 358})
	w.Frame()
	for _, id := range []string{"prev", "next", "exit", "pin"} {
		v, ok := w.AccessNamed(a.label(id))
		if !ok || v.Bounds.W < 24 || v.Bounds.X < 0 || v.Bounds.X+v.Bounds.W > 500 {
			t.Errorf("tool %q not reachable at minimum width", id)
		}
	}
	for _, id := range desktop.PlaybackBar.Ink {
		if _, ok := w.AccessNamed(a.label(id)); ok {
			t.Errorf("%q should be in More on a small window", id)
		}
	}
}
