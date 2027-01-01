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
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Exercise real shader loops, uniform page boundaries and instance order.
// The software reference integrates individual scanlines in Go.
func TestPathStreamGPU(t *testing.T) {
	if os.Getenv("DZS_GPU_TEST") != "1" {
		t.Skip("set DZS_GPU_TEST=1 for hardware composition")
	}
	d := &Delta{Frame: Frame{Scene: "waves", Width: 320, Height: 180, Background: "#0b1121"}}
	for i := range 14 {
		n := streamNode(strconv.Itoa(i))
		n.Transform = [8]float32{1, 0, 0, 1, 3.125, 6.75}
		n.Style = store.O{"border": []string{"#fb9432", "#44ede7", "#f9f8ff"}[i%3], "borderWidth": .55 + float64(i%4)}
		var ops [][]float32
		for j := range 162 {
			x := float32(j)*2.22 - 16
			y := float32(90 + 82*math.Sin(float64(j)*.095+float64(i)*.27))
			ops = append(ops, []float32{float32(min(j, 1)), x, y})
		}
		n.Geometry.Ops = ops
		if i%5 == 3 {
			n.Geometry = &ShapeGeometry{Ops: [][]float32{{0, 32.5, 76.3}, {1, 162.25, 13.1}, {1, 222, 149.75}, {1, 55.5, 112}, {4}}}
			n.Style = store.O{"bg": "#f76293"}
			n.Shape = "freeform"
			n.Transform[4] += float32(i * 4)
		}
		if i == 4 {
			n.Geometry.Ops = [][]float32{{0, -70, 15}, {2, 100, 290, 160, 52}, {3, 190, -150, 243, 150, 332, 56}}
		}
		if i == 5 {
			n.Shape = "ellipse"
			n.Geometry = (*ShapeGeometry)(engine.BuildShape(n.Shape, 231, 137, nil))
			n.Style = store.O{"bg": "transparent", "border": "#99ddff", "borderWidth": 1.5}
		}
		d.Nodes = append(d.Nodes, n)
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		var stream pathStream
		var gpu *image.RGBA
		var stats StreamStats
		w, h := int(320*scale), int(180*scale)
		c := render.Composition{Width: w, Height: h, Scale: scale, Frames: 1, View: func(f render.Frame) {
			ui.Box().Style(s.Width(320), s.Height(180)).Draw(func(p *ui.Painter, b ui.Rect) {
				// Offscreen recording does not advertise an accelerated
				// window. Request the device path explicitly.
				p.Fill(b, s.RGB(11, 17, 33), 0)
				stream.device.begin(p, ui.Matrix{A: 1, D: 1})
				npath := 0
				for _, n := range d.Nodes {
					style, ok := streamStyle(n, 1)
					if !ok || !stream.project(n.Geometry, n.Matrix().Then(ui.Matrix{A: scale, D: scale}), &style) ||
						!stream.spans(image.Rect(0, 0, w, h), style, stream.device.emit) {
						break
					}
					npath++
				}
				stream.device.flush()
				stream.device.p = nil
				stats = StreamStats{Paths: npath, Draws: stream.device.draws}
			})
		}}
		err := render.Frames(t.Context(), c, render.Options{Renderer: render.GPU, Workers: 1}, func(_ int, img *image.RGBA) error {
			gpu = image.NewRGBA(img.Bounds())
			copy(gpu.Pix, img.Pix)
			return nil
		})
		if err != nil || gpu == nil || stats.Paths != len(d.Nodes) || stats.Draws < 2 {
			t.Fatalf("scale %v GPU path stream %+v %v", scale, stats, err)
		}
		ref := NewRenderer()
		cpu := ref.Render(d, w, h)
		ref.Release()
		total, worst := 0, 0
		for i, x := range cpu.Pix {
			diff := int(x) - int(gpu.Pix[i])
			delta := max(diff, -diff)
			total += delta
			worst = max(worst, delta)
		}
		mean := float64(total) / float64(len(cpu.Pix))
		t.Logf("density %.2f max %d/255 mean %.4f, %d submissions", scale, worst, mean, stats.Draws)
		if worst > 10 || mean > .5 {
			t.Fatalf("scale %v divergent coverage", scale)
		}
	}
}
