package stage

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSoftwareFrameLifetime(t *testing.T) {
	s := softwareFrame{extent: image.Pt(512, 512)}
	w, h := 100, 76
	s.budget = 2 * 128 * 128
	fill := func(dst *image.RGBA) { dst.Pix[0] = 128 }
	a, b := s.render(w, h, fill), s.render(w, h, fill)
	if a == b || len(s.layers) != 2 || s.layers[0].front == s.layers[1].front {
		t.Fatal("two layers share a live destination")
	}
	if c := s.render(w, h, fill); c == a || c == b || len(s.layers) != 2 {
		t.Fatal("overflow joined an active buffer")
	}
	front := s.layers[0].front
	s.finish()
	for i := range 4 {
		s.budget = 128 * 128
		previous := s.layers[0].front
		got := s.render(w+i, h-i, func(dst *image.RGBA) {
			if dst == previous || previous.Pix[0] != 128 || dst.Pix[0] != 0 {
				t.Fatal("modified a published bitmap before presenting its successor")
			}
			fill(dst)
		})
		s.finish()
		if got != a || len(s.layers) != 1 || (s.layers[0].front == front) != (i%2 == 1) {
			t.Fatal("wrong pair or an obsolete layer was retained")
		}
	}
	s.finish()
	if len(s.layers) != 0 || s.layers[:1][0].view != nil {
		t.Fatal("idle output retained surface")
	}
}

func TestSoftwareFrameIsolation(t *testing.T) {
	r, ref := NewRenderer(), NewRenderer()
	defer r.Release()
	defer ref.Release()
	// Fractional translation, changing transparent edges, two separate
	// draws and an intervening, differently scaled speaker preview.
	doc := &Delta{Frame: Frame{Width: 187, Height: 89, Scene: "live", Background: "#121a25"}}
	line := streamNode("moving")
	line.Geometry.Ops = [][]float32{{0, 15, 20}, {1, 31, 72}, {1, 143, 36}}
	stop := streamNode("pause")
	stop.Shape, stop.Geometry, stop.Appearance = "rect", nil, nil
	stop.Style = store.O{"bg": "#16ac64"}
	doc.Nodes = []*Node{line, stop, streamNode("another")}
	for i := range 7 {
		line.Transform[4] = float32(i) * 1.375
		got := ui.RenderDraw(374, 178, 1, func(p *ui.Painter, b ui.Rect) { r.PaintAudience(p, b, doc, i != 6) })
		if !bytes.Equal(got.Pix, ref.Render(doc, 374, 178).Pix) {
			t.Fatalf("stale content in live frame %d", i)
		}
		if i == 6 {
			break
		}
		if len(r.cache.software.layers) == 0 || r.software != nil {
			t.Fatal("wrong lifetime for the audience buffers")
		}
		current := r.cache.software.layers[0].front
		preview := r.Render(doc, 187, 89)
		if r.cache.software.layers[0].front != current || !bytes.Equal(preview.Pix, ref.Render(doc, 187, 89).Pix) {
			t.Fatal("monitor used live frame storage")
		}
	}
	if len(r.cache.software.layers) != 0 {
		t.Fatal("presentation paused without releasing the pairs")
	}
}
