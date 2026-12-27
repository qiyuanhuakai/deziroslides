package stage

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// MyGo can return advances even when its OS text backend failed to load.
// Check for actual ink before promising an offscreen preview or export.
// This runs once per process, independently of the document and the GUI.
var canRenderText = sync.OnceValue(func() bool {
	return drawsText("Ag")
})

func drawsText(sample string) bool {
	layout := ui.ShapeText(sample, s.Of(s.FontSize(24)), 84)
	if layout == nil || len(layout.Lines) == 0 {
		return false
	}
	for _, glyph := range layout.Lines[0].Glyphs {
		if glyph.ID == 0 {
			return false
		}
	}
	img := ui.RenderDraw(96, 48, 1, func(p *ui.Painter, box ui.Rect) {
		p.Fill(box, s.RGB(255, 255, 255), 0)
		p.Text(layout, 4, 4, s.RGB(0, 0, 0))
	})
	if img != nil {
		for i := 0; i+3 < len(img.Pix); i += 4 {
			if img.Pix[i+3] == 255 && img.Pix[i] < 128 {
				return true
			}
		}
	}
	return false
}

func Offscreen(p *store.Plan) (Selection, *Renderer, error) {
	if !canRenderText() {
		return Selection{}, nil, &store.Problem{Code: "TEXT_RENDERER_UNAVAILABLE", Path: "/target"}
	}
	selection, renderer := Select(p, "stageNative")
	renderer.full = true
	return selection, renderer, nil
}
