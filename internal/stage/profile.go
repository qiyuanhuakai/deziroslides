package stage

import (
	"image"
	"maps"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// CacheBytes reports local references, not an extra charge for shared pixels.
func (r *Renderer) CacheBytes() map[string]int64 {
	defer runtime.KeepAlive(r)
	_, traces := resource.Shared.Measure(r.scope, resource.Traces)
	_, svg := resource.Shared.Measure(r.scope, resource.SVG)
	_, layouts := resource.Shared.Measure(r.scope, resource.Layouts)
	_, surfaces := resource.Shared.Measure(r.scope, resource.Surfaces)
	_, charts := resource.Shared.Measure(r.scope, resource.Charts)
	var pixels int64
	for _, v := range r.cache.images {
		w, h := v.bitmap.Size()
		pixels += int64(w) * int64(h) * 4
	}
	return map[string]int64{"traceMasks": traces, "decoded": pixels, "svg": svg, "layouts": layouts, "surfaces": surfaces, "charts": charts}
}
func (r *Renderer) initCaches() {
	r.failed = map[string]error{}
	r.vectors = map[string]*ui.SVG{}
	r.scope = resource.NewScope()
	r.strokes.init(r.scope)
	r.filters.planes = resource.Table[planeKey, *filterPlane]{Owner: r.scope, Kind: resource.Surfaces}
	r.runs.paths = resource.Table[vectorBatchKey, *vectorBatch]{Owner: r.scope, Kind: resource.Scenes}
	r.cache = &bitmapViews{owner: r.scope, images: map[string]bitmapView{}}
	r.charts = resource.Table[string, *ui.SVG]{Owner: r.scope, Kind: resource.Charts}
	r.layouts = resource.Table[layoutKey, *textLayout]{Owner: r.scope, Kind: resource.Layouts}
	r.formulas = resource.Table[formulaKey, formulaBox]{Owner: r.scope, Kind: resource.Layouts}
	r.rasterized = resource.Table[svgKey, *svgRaster]{Owner: r.scope, Kind: resource.SVG}
	r.composites = resource.Table[string, *layerSurface]{Owner: r.scope, Kind: resource.Surfaces}
	r.cleanup = runtime.AddCleanup(r, (*bitmapViews).releaseAll, r.cache)
}

// Preview carries only immutable presentation inputs across the thread
// boundary. It has no access to the live renderer or its media callbacks.
type Preview struct {
	resources store.O
	fonts     map[string]string
	noStep    string
}

func (r *Renderer) StaticPreview() Preview {
	return Preview{r.resources, maps.Clone(r.fonts), r.NoStep}
}

// RenderDraw lends the callback a private text system. Its fonts and
// layouts must stay together and must not survive the callback. A shared
// layout would let two different text locks guard the very same font.
func (v Preview) Render(f *Delta, width, height int) *image.RGBA {
	return ui.RenderDraw(width, height, 1, func(p *ui.Painter, box ui.Rect) {
		r := NewRenderer()
		defer r.Release()
		r.resources, r.fonts, r.NoStep = v.resources, v.fonts, v.noStep
		r.textPainter = p
		r.Paint(p, box, f)
	})
}

// Release detaches scoped resources without invalidating already-recorded
// draw commands. Static source data and GPU handles follow their own owners.
func (r *Renderer) Release() {
	if r == nil || r.cache == nil {
		return
	}
	r.cleanup.Stop()
	r.cache.releaseAll()
	*r = Renderer{}
}
func (r *Renderer) Reset() {
	r.Release()
	r.initCaches()
}

type PaintTiming struct{ Layout, Image time.Duration }

func elapsed(target *time.Duration) func() {
	start := time.Now()
	return func() { *target += time.Since(start) }
}
