package stage

import (
	"image"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// CompositeRun is a slice of the existing paint order. An intervening
// object splits a layer so applying a filter never changes stacking or hit
// testing. The Office adapter uses these exact same runs and crop bounds.
type CompositeRun struct {
	Frame      *Frame
	Start, End int
	ID         string
	Effects    []store.O
	Masks      map[string]*Node
	Backdrop   bool
}

func (run *CompositeRun) Members() []*Node { return run.Frame.Nodes[run.Start:run.End] }
func (f *Frame) CompositeRuns() []*CompositeRun {
	if len(f.Composites) == 0 {
		return nil
	}
	owners := map[string]*CompositeRun{}
	for _, v := range f.Composites {
		run := &CompositeRun{Frame: f, ID: store.Str(v["id"])}
		for _, item := range store.List(v["effects"]) {
			e := store.Obj(item)
			if e["enabled"] == false {
				continue
			}
			if id := store.Str(e["maskId"]); id != "" {
				if run.Masks == nil {
					run.Masks = map[string]*Node{}
				}
				run.Masks[id] = f.ByID(id)
			}
			if e["kind"] == "blend" && e["mode"] != "normal" {
				run.Backdrop = true
			}
			run.Effects = append(run.Effects, e)
		}
		if len(run.Effects) == 0 {
			continue
		}
		for _, id := range store.List(v["targets"]) {
			owners[store.Str(id)] = run
		}
	}
	var runs []*CompositeRun
	for i := 0; i < len(f.Nodes); {
		owner := owners[f.Nodes[i].ID]
		if owner == nil || f.Nodes[i].ComparisonOnly || f.Nodes[i].Alpha <= 0 {
			i++
			continue
		}
		run := *owner
		run.Start = i
		i++
		for i < len(f.Nodes) && owners[f.Nodes[i].ID] == owner && !f.Nodes[i].ComparisonOnly {
			i++
		}
		run.End = i
		runs = append(runs, &run)
	}
	return runs
}

type planeKey struct {
	scene, id, first string
	gpu              bool
}
type filterPlane struct {
	stamp string
	image *ui.Bitmap
	cost  int64
}
type compositeCache struct {
	planes resource.Table[planeKey, *filterPlane]
	stats  FilterStats
}
type FilterStats struct {
	Draws, Reused, GPU, Skipped int
	Pixels                      int64
}

func (r *Renderer) FilterStats() FilterStats { return r.filters.stats }

type layerBox struct {
	region, content ui.Rect
	scale           float32
	w, h            int
}

func (run *CompositeRun) area(scale float32) layerBox {
	x, y, xx, yy := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	pad := float32(5)
	for _, node := range run.Members() {
		if node.Alpha <= 0 {
			continue
		}
		b := node.Box
		x, y, xx, yy = min(x, b[0]), min(y, b[1]), max(xx, b[0]+b[2]), max(yy, b[1]+b[3])
		if node.Kind == "edge" && node.Text != "" {
			pad = max(pad, 128)
		}
		if node.Style["shadow"] != nil {
			pad = max(pad, 55)
		}
		pad = max(pad, value(node.Style, "borderWidth", 0)*2, value(node.Appearance, "glow", 0)*3, 3*node.Blur)
	}
	if xx < x || yy < y {
		return layerBox{}
	}
	content := ui.Rect{X: x, Y: y, W: max(1, xx-x), H: max(1, yy-y)}
	for _, e := range run.Effects {
		switch e["kind"] {
		case "blur", "glow":
			pad += 3 * value(e, "radius", 8)
		case "motionBlur":
			pad += max(float32(math.Abs(float64(value(e, "dx", 0)))), float32(math.Abs(float64(value(e, "dy", 0)))))
		}
	}
	pad = min(pad, 768)
	x = max(-pad, float32(math.Floor(float64(x-pad))))
	y = max(-pad, float32(math.Floor(float64(y-pad))))
	w, h := min(xx+pad, run.Frame.Width+pad)-x, min(yy+pad, run.Frame.Height+pad)-y
	if !(w > 0 && h > 0) {
		return layerBox{}
	}
	// Decrease only filter resolution under pressure. The retained display
	// model and its sample points never depend on this raster budget.
	scale = min(max(scale, .5), 2, 3072/max(w, h), float32(math.Sqrt(1550000/float64(w*h))))
	iw, ih := int(math.Ceil(float64(w*scale))), int(math.Ceil(float64(h*scale)))
	if !(scale > .001 && iw > 0 && ih > 0) {
		return layerBox{}
	}
	return layerBox{ui.Rect{X: x, Y: y, W: float32(iw) / scale, H: float32(ih) / scale}, content, scale, iw, ih}
}
func (b layerBox) transform() ui.Matrix {
	return ui.Matrix{A: b.scale, D: b.scale, X: -b.region.X * b.scale, Y: -b.region.Y * b.scale}
}
func (b layerBox) maskRect(e store.O) ui.Rect {
	box := store.Obj(e["region"])
	return ui.Rect{X: (b.content.X - b.region.X + value(box, "x", 0)*b.content.W) * b.scale, Y: (b.content.Y - b.region.Y + value(box, "y", 0)*b.content.H) * b.scale,
		W: value(box, "w", 1) * b.content.W * b.scale, H: value(box, "h", 1) * b.content.H * b.scale}
}

// Keep completed runs only for the lifetime of the paint. Replaying the
// prefix for a backdrop reuses these pixels (even for uncached video/time
// fields) instead of recursively resolving all previous blends.
type preparedLayer struct {
	run   *CompositeRun
	box   layerBox
	plane *filterPlane
}

func (q preparedLayer) draw(p *ui.Painter, alpha float32) {
	p.ImageRegion(q.plane.image, ui.Rect{W: float32(q.box.w), H: float32(q.box.h)}, q.box.region, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
}
func (r *Renderer) paintBacking(p *ui.Painter, run *CompositeRun, prior []preparedLayer, view ui.Matrix) {
	part := *run.Frame
	part.Composites = nil
	start := 0
	for _, q := range prior {
		if q.plane == nil {
			continue
		}
		if start < q.run.Start {
			part.Nodes = run.Frame.Nodes[start:q.run.Start]
			r.paintNodes(p, &part, 1, nil, view)
		}
		q.draw(p, 1)
		start = q.run.End
	}
	if start < run.Start {
		part.Nodes = run.Frame.Nodes[start:run.Start]
		r.paintNodes(p, &part, 1, nil, view)
	}
}

func (r *Renderer) paintStack(p *ui.Painter, f *Frame, alpha float32, marks []store.O, view ui.Matrix) {
	if len(f.Composites) == 0 {
		r.paintNodes(p, f, alpha, marks, view)
		return
	}
	runs := f.CompositeRuns()
	part := *f
	part.Composites = nil
	start := 0
	lastBlend := -1
	for i, run := range runs {
		if run.Backdrop {
			lastBlend = i
		}
	}
	var prior []preparedLayer
	for i, run := range runs {
		if start < run.Start {
			part.Nodes = f.Nodes[start:run.Start]
			r.paintNodes(p, &part, alpha, marks, view)
		}
		start = run.End
		q := r.prepareComposite(p, run, r.renderScale, prior, i < lastBlend)
		if i < lastBlend {
			prior = append(prior, q)
		}
		if q.plane == nil {
			part.Nodes = run.Members()
			r.paintNodes(p, &part, alpha, marks, view)
			r.filters.stats.Skipped++
			continue
		}
		q.draw(p, alpha)
		for _, m := range marks {
			if m["sceneId"] != f.Scene {
				continue
			}
			for _, node := range run.Members() {
				if m["elementId"] == node.ID {
					p.Transform(node.Matrix(), func() {
						p.Border(ui.Rect{X: -4, Y: -4, W: node.Width + 8, H: node.Height + 8}, tint(s.RGB(255, 193, 58), alpha), 3, 7)
					})
				}
			}
		}
	}
	if start < len(f.Nodes) {
		part.Nodes = f.Nodes[start:]
		r.paintNodes(p, &part, alpha, marks, view)
	}
}

func (r *Renderer) prepareComposite(p *ui.Painter, run *CompositeRun, scale float32, prior []preparedLayer, cpu bool) preparedLayer {
	b := run.area(scale)
	if b.w == 0 {
		return preparedLayer{}
	}
	nodes := run.Members()
	for _, n := range nodes {
		if n.EditText != nil || n.EditLabel != nil || n.EditingSource {
			return preparedLayer{}
		}
	}
	// Bound the complete intermediate texture graph. Larger stacks fall
	// back to the CPU path with the same isolated crop and full inputs.
	passes := 1
	for _, e := range run.Effects {
		switch e["kind"] {
		case "blur":
			passes += 6
		case "glow", "mask":
			passes += 8
		default:
			passes++
		}
	}
	hw := !cpu && p.Accelerated() && !run.Backdrop && int64(b.w*b.h*passes) <= 5<<20
	key := planeKey{run.Frame.Scene, run.ID, nodes[0].ID, hw}
	deps := []any{b.region, b.scale, b.content, nodes, run.Masks, run.Effects}
	dynamic := false
	sources := nodes
	if run.Backdrop {
		sources = run.Frame.Nodes[:run.End]
		deps = append(deps, run.Frame.Background, run.Frame.Nodes[:run.Start])
		for _, q := range prior {
			if q.plane == nil || q.plane.stamp == "" {
				dynamic = true
				break
			}
			deps = append(deps, q.run.Start, q.run.End, q.plane.stamp)
		}
	}
	for _, n := range sources {
		if n.TimeFields || n.Kind == "video" || n.EditText != nil || n.EditLabel != nil || n.EditingSource {
			dynamic = true
		}
		if n.Asset != "" {
			deps = append(deps, r.identities[n.Asset])
		}
		if n.Text != "" {
			deps = append(deps, r.fonts)
		}
	}
	stamp := ""
	if !dynamic {
		stamp = store.Digest(deps)
	}
	plane, ok := r.filters.planes.Get(key)
	if ok && stamp != "" && plane.stamp == stamp {
		r.filters.stats.Reused++
	} else {
		if r.filters.stats.Pixels+int64(b.w*b.h) > 16<<20 {
			return preparedLayer{}
		}
		r.filters.stats.Pixels += int64(b.w * b.h)
		plane = &filterPlane{stamp: stamp, cost: int64(b.w*b.h)*4 + 256}
		draw := func(cp *ui.Painter) {
			part := *run.Frame
			part.Nodes = nodes
			part.Composites = nil
			mat := b.transform()
			cp.Transform(mat, func() { r.paintNodes(cp, &part, 1, nil, mat) })
		}
		if hw {
			plane.image = r.gpuComposite(p, b, run, draw)
			r.filters.stats.GPU++
			plane.cost *= int64(passes)
		} else {
			source := transparentStage(b.w, b.h, draw)
			r.applyLayer(source, b, run, prior)
			plane.image = ui.NewBitmap(source)
		}
		if !dynamic {
			r.filters.planes.Put(key, plane, plane.cost)
		}
	}
	r.filters.stats.Draws++
	return preparedLayer{run, b, plane}
}

// RenderComposite isolates just this layer for local editable Office export.
// Motion vectors, masks, clip order and alpha match the live frame.
func (r *Renderer) RenderComposite(run *CompositeRun, w, h int, scale, x, y float32) *image.RGBA {
	r.used = 0
	r.filters.stats = FilterStats{}
	prior := r.renderScale
	r.renderScale = scale
	defer func() { r.renderScale = prior }()
	return transparentStage(w, h, func(p *ui.Painter) {
		view := ui.Matrix{A: scale, D: scale, X: x, Y: y}
		p.Transform(view, func() {
			var planes []preparedLayer
			if run.Backdrop {
				for _, earlier := range run.Frame.CompositeRuns() {
					if earlier.Start >= run.Start {
						break
					}
					planes = append(planes, r.prepareComposite(p, earlier, scale, planes, true))
				}
			}
			if q := r.prepareComposite(p, run, scale, planes, true); q.plane != nil {
				q.draw(p, 1)
			} else {
				f := *run.Frame
				f.Nodes = run.Members()
				r.paintNodes(p, &f, 1, nil, view)
			}
		})
	})
}

func (run *CompositeRun) Bounds() ui.Rect { return run.area(1).region }
