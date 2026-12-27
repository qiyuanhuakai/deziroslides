package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestLaserReplacesCursorOnSlide(t *testing.T) {
	for _, speaker := range []bool{false, true} {
		a := nativeSurface(t, "flow", "en")
		view := a.view
		if speaker {
			view = a.speakerView
		}
		w := ui.NewTester(view, 1280, 720)
		w.Frame()
		el := a.plane
		if speaker {
			el = a.monitor
		}
		check := func(cursor s.CursorShape, active bool) {
			t.Helper()
			w.Frame()
			if got := w.Cursor(); got != cursor || a.ink.Laser.Active != active {
				t.Fatalf("speaker %t tool %q cursor %v expected %v dot %v expected %v", speaker, a.ink.Tool, got, cursor, a.ink.Laser.Active, active)
			}
		}
		point := el.Bounds().Center()
		a.command("laser")
		w.MoveTo(point)
		check(s.CursorNone, true)
		if !speaker {
			pix := w.Image().RGBAAt(int(point.X), int(point.Y))
			if pix.R < 210 || pix.G > 95 || pix.B > 120 {
				t.Fatalf("no laser at cursor %v", pix)
			}
		}
		a.command("pen")
		check(s.CursorCrosshair, false)
		w.Press(point, ui.Ctrl)
		check(s.CursorNone, true)
		w.Release(point)
		check(s.CursorCrosshair, false)
		a.command("laser")
		point.X += 17
		w.MoveTo(point)
		check(s.CursorNone, true)
		w.MoveTo(ui.Point{X: 3, Y: 3})
		w.Frame()
		if speaker && (w.Cursor() == s.CursorNone || a.ink.Laser.Active) {
			t.Fatal("pointer hidden over speaker controls")
		}
		w.Close()
	}
}
