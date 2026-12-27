package stage

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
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
	r.cache = &bitmapViews{owner: r.scope, images: map[string]bitmapView{}}
	r.charts = resource.Table[string, *ui.SVG]{Owner: r.scope, Kind: resource.Charts}
	r.layouts = resource.Table[layoutKey, *textLayout]{Owner: r.scope, Kind: resource.Layouts}
	r.formulas = resource.Table[formulaKey, formulaBox]{Owner: r.scope, Kind: resource.Layouts}
	r.rasterized = resource.Table[svgKey, *ui.Bitmap]{Owner: r.scope, Kind: resource.SVG}
	r.composites = resource.Table[string, *ui.Canvas]{Owner: r.scope, Kind: resource.Surfaces}
	r.cleanup = runtime.AddCleanup(r, (*bitmapViews).releaseAll, r.cache)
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
