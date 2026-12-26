package stage

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestMyGoAudience(t *testing.T) {
	for _, kind := range []string{"flow", "camera", "comparison", "curve"} {
		t.Run(kind, func(t *testing.T) {
			plan := sample(t, kind)
			e, err := NewEvaluator(plan)
			if err != nil {
				t.Fatal(err)
			}
			f, err := e.Sample(len(plan.Steps), math.Inf(1), nil)
			if err != nil {
				t.Fatal(err)
			}
			renderer := NewRenderer()
			title := renderer.Metrics(f.ByID("title"))
			if len(title.Lines) == 0 || title.Width <= 0 || len(title.Lines[0].Glyphs) < 2 || title.Lines[0].Baseline <= 0 {
				t.Fatalf("text layout %+v", title)
			}
			if kind == "flow" {
				b := f.ByID("part1")
				line := renderer.Metrics(b).Lines[0]
				if math.Abs(float64(2*line.X+line.Width-b.Width)) > .25 {
					t.Fatal("shape label not centered")
				}
			}
			img := renderer.Render(&Delta{Frame: *f}, 896, 504)
			if img.Bounds().Dx() != 896 || img.Bounds().Dy() != 504 {
				t.Fatal(img.Bounds())
			}
			var ink, color int
			for y := 0; y < 504; y++ {
				for x := 0; x < 896; x++ {
					c := img.RGBAAt(x, y)
					if y < 120 && c.G < 150 {
						ink++
					}
					if int(c.B)-int(c.R) > 60 && y > 120 {
						color++
					}
				}
			}
			if ink < 100 || color < 200 {
				t.Fatalf("blank output %d %d", ink, color)
			}
			if path := os.Getenv("DZS_TEST_RENDER_DIR"); path != "" {
				file, err := os.Create(filepath.Join(path, kind+"-mygo.png"))
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				if err = png.Encode(file, img); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
func TestGlyphMapping(t *testing.T) {
	r := NewRenderer()
	n := &Node{Text: "Hello\nA + B", Width: 300, Height: 90, Kind: "text", Style: store.O{"fontSize": 24}}
	a := r.Metrics(n)
	if len(a.Lines) != 2 || a.Lines[0].End != 5 || a.Lines[1].Start != 6 || a.Lines[1].Baseline <= a.Lines[0].Baseline {
		t.Fatal(a)
	}
	for _, l := range a.Lines {
		for _, g := range l.Glyphs {
			if g.End > l.End || g.Start < l.Start {
				t.Fatalf("cluster out of line %+v", g)
			}
		}
	}
}
