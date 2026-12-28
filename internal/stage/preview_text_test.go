package stage

import (
	"bytes"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestPreviewShapesWithItsOwnPainter(t *testing.T) {
	for _, raw := range []string{"ABC", "<b>ABC</b>", "ABC $x^2$"} {
		n := &Node{ID: "label", Kind: "text", Text: raw, Alpha: 1, Width: 200, Height: 60, Style: store.O{"fontSize": 24.0}}
		n.DraftText()
		shared := NewRenderer()
		global := shared.layout(n, content(n))
		ui.RenderDraw(200, 60, 1, func(p *ui.Painter, box ui.Rect) {
			r := NewRenderer()
			defer r.Release()
			r.textPainter = p
			own := r.layout(n, box)
			if own == global || own != r.layout(n, box) || n.draftLayout.value != global {
				t.Fatal("crossed a layout cache boundary", raw)
			}
			a, b := global.shaped.Lines, own.shaped.Lines
			if len(a) == 0 || len(b) == 0 || len(a[0].Glyphs) == 0 || len(b[0].Glyphs) == 0 {
				t.Fatal("no glyphs", raw)
			}
			if a[0].Glyphs[0].Font == b[0].Glyphs[0].Font {
				t.Error("preview used a global font", raw)
			}
			if own.text != global.text || own.metrics.InlineMath != global.metrics.InlineMath {
				t.Error("layout changed", raw)
			}
		})
		shared.Release()
	}
}

// Exercise both the reader and writer sides of a cold font initialization
// under the race detector. No view, display or application event loop required.
func TestPreviewConcurrentText(t *testing.T) {
	r := NewRenderer()
	v := r.StaticPreview()
	r.Release()
	for i := range 14 {
		d := &Delta{Frame: Frame{Width: 420, Height: 138, Background: "#ffffff"}}
		for j, raw := range []string{"Preview", "<b>Title</b> $a+b$", "x^2+y^2"} {
			kind := "text"
			if j == 2 {
				kind = "equation"
			}
			y := float32(j * 46)
			n := &Node{ID: raw, Kind: kind, Text: raw, SourceText: raw, Style: store.O{"fontSize": 18.0 + float64(i)*.28, "color": "#000000"}, Alpha: 1, Width: 420, Height: 46, Box: [4]float32{0, y, 420, 46}, Transform: [8]float32{1, 0, 0, 1, 0, y}}
			d.Nodes = append(d.Nodes, n)
		}
		var group sync.WaitGroup
		var pixels [2][]byte
		start := make(chan struct{})
		for k := range 2 {
			group.Go(func() { <-start; pixels[k] = v.Render(d, 280, 92).Pix })
		}
		close(start)
		group.Wait()
		if !bytes.Equal(pixels[0], pixels[1]) {
			t.Fatal("parallel previews differ", i)
		}
		for row := range 3 {
			line := pixels[0][row*30*280*4 : (row+1)*30*280*4]
			if !hasPreviewInk(line) {
				t.Fatal("missing text row", row)
			}
		}
	}
}

func hasPreviewInk(line []byte) bool {
	for i := 0; i < len(line); i += 4 {
		if line[i] < 175 && line[i+3] > 0 {
			return true
		}
	}
	return false
}
