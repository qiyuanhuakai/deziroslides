//go:build e2e && windows

package stage

import (
	"image"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTracePointGPU(t *testing.T) {
	if os.Getenv("DZS_GPU_TEST") != "1" {
		t.Skip("set DZS_GPU_TEST=1 to require a hardware composition")
	}

	for _, density := range []float32{1, 1.25, 2} {
		draw := func(legacy bool) *image.RGBA {
			var result *image.RGBA
			var stats TraceStats
			r := NewRenderer()
			defer r.Release()
			d := &Delta{Frame: Frame{Scene: "stars", Width: 320, Height: 180, Background: "#071027"}}
			for i := 0; i < 530; i++ {
				freq := float64(i) * .041
				x := float32(155 + 76*math.Sin(freq) + 38*math.Sin(8*freq))
				y := float32(75 + 48*math.Cos(freq) + 19*math.Sin(3*freq))
				size := float32(7.92)
				if i%2 == 0 {
					size = float32(3 + math.Sin(freq)*2.125)
				}
				node := &Node{ID: "p" + strconv.Itoa(i), Source: "root", Kind: "shape", Shape: "ellipse", Width: size, Height: size, Alpha: float32(1+i%19) / 20, Transform: [8]float32{1, .06, -.009, 1, x, y}, Style: store.O{"bg": []string{"#144afa", "#eb24a799", "#ffb764", "#37e9fb", "#1835D2"}[i%5]}}
				// An inert angle forces a separate compositing surface as a reference.
				if legacy {
					node.Appearance = store.O{"angle": 124.}
				}
				d.Nodes = append(d.Nodes, node)
			}
			c := render.Composition{Width: int(320 * density), Height: int(180 * density), Frames: 1, Scale: density, View: func(f render.Frame) {
				ui.Box().Style(s.Width(320), s.Height(180)).Draw(func(p *ui.Painter, b ui.Rect) { r.Paint(p, b, d); stats = r.TraceStats() })
			}}
			err := render.Frames(t.Context(), c, render.Options{Renderer: render.GPU, Workers: 1}, func(_ int, img *image.RGBA) error {
				result = image.NewRGBA(img.Bounds())
				copy(result.Pix, img.Pix)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if result == nil {
				t.Fatal("no GPU frame")
			}
			if !legacy && (stats.PointHits < 264 || stats.PointSheets != 1) {
				t.Fatal("no reuse", stats)
			}
			return result
		}
		ref, now := draw(true), draw(false)
		worst, total, on, changed := 0, 0, 0, 0
		for i, v := range ref.Pix {
			if i%4 != 3 && v > 70 {
				on++
			}
			delta := int(v) - int(now.Pix[i])
			if delta < 0 {
				delta = -delta
			}
			total += delta
			worst = max(worst, delta)
			if delta != 0 {
				changed++
			}
		}
		t.Logf("density %.2f max %d/255 mean %.4f changed %.4f%% signal %d", density, worst, float64(total)/float64(len(ref.Pix)), 100*float64(changed)/float64(len(ref.Pix)), on)
		if worst > 4 || on < 900 {
			t.Fatal("coverage", on, worst)
		}
	}
}
