package ui

import (
	"fmt"
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestToolbarChevron(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			p := Prefs{Material: "flat", Language: "en"}
			picked := ""
			v := ui.NewTester(func() {
				p.NativeRoot().Style(s.Padding(16)).Children(func() {
					p.ToolDropdown("", []Choice{{ID: "one", Label: "First"}}, func(id string) { picked = id }).
						Label("Options").Style(s.Width(30), s.Height(30), s.Padding(0))
				})
			}, 320, 220)
			defer v.Close()
			v.SetScale(scale)
			v.Frame()
			r, ok := v.Find("Options")
			if !ok {
				t.Fatal("missing labelled menu button")
			}
			img := v.Image()
			z := float64(img.Bounds().Dx()) / 320
			x, y := float64(r.X+r.W/2)*z, float64(r.Y+r.H/2)*z
			radius := int(10 * z)
			var ink image.Rectangle
			for j := int(y) - radius; j < int(y)+radius; j++ {
				for i := int(x) - radius; i < int(x)+radius; i++ {
					c := img.RGBAAt(i, j)
					if c.A > 180 && c.R < 150 && c.G < 150 && c.B < 150 {
						ink = ink.Union(image.Rect(i, j, i+1, j+1))
					}
				}
			}
			if float64(ink.Dx()) < 7*z || float64(ink.Dy()) < 4*z || math.Abs(float64(ink.Min.X+ink.Max.X)/2-x) > 1.5*z || math.Abs(float64(ink.Min.Y+ink.Max.Y)/2-y) > 1.5*z {
				t.Fatalf("chevron %v at scale %v, expected center %.1f %.1f", ink, z, x, y)
			}
			v.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			v.Frame()
			if err := v.Click("First"); err != nil || picked != "one" {
				t.Fatal("menu trigger", picked, err)
			}
		})
	}
}
