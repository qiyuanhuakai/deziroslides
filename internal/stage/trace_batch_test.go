package stage

import (
	"image"
	"math"
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func traceDemo(count int) *Delta {
	d := &Delta{Frame: Frame{Scene: "arcs", Width: 132, Height: 88, Background: "#07172b"}, Sequence: 1}
	for i := 0; i < count; i++ {
		angle := float64(i) * .083
		var verts []any
		for j := 0; j <= 64; j++ {
			a := float64(j)*2*math.Pi/64 + angle
			verts = append(verts, store.O{"x": 59 + 44*math.Cos(a), "y": 38 + (22+float64(i%3))*math.Sin(2*a)})
		}
		id := "r" + strconv.Itoa(i)
		n := &Node{ID: id, Source: id, Kind: "shape", Shape: "rect", Alpha: .51, Width: d.Width, Height: d.Height, Style: store.O{"bg": "transparent"}, Transform: [8]float32{1, .04, -.04, 1, 3, 2}}
		tone := "#50ccff"
		if i%2 == 0 {
			tone = "#ff5959"
		}
		n.Motion = []store.O{{"kind": "trace", "r": 1.0, "color": tone, "amount": 2.25, "controlPoints": verts}}
		d.Nodes = append(d.Nodes, n)
	}
	return d
}

func checkTracePixels(t *testing.T, expected, actual *image.RGBA, tolerance int) {
	t.Helper()
	if expected.Bounds() != actual.Bounds() {
		t.Fatal("different surface bounds")
	}
	worst, i := 0, 0
	for y := 0; y < expected.Bounds().Dy(); y++ {
		for x := 0; x < expected.Bounds().Dx()*4; x++ {
			delta := int(expected.Pix[y*expected.Stride+x]) - int(actual.Pix[y*actual.Stride+x])
			if k := max(delta, -delta); k > worst {
				worst = k
				i = y*expected.Stride + x
			}
		}
	}
	if worst > tolerance {
		t.Fatalf("max channel error %d at (%d,%d), want <= %d", worst, (i%expected.Stride)/4, i/expected.Stride, tolerance)
	}
}

// Exercise the instance program with MyGo's software shader interpreter
// too, so this comparison runs on CI machines without any display or GPU.
func TestTraceCoverage(t *testing.T) {
	for _, tc := range []struct {
		name        string
		frac, scale float32
		reverse     bool
	}{
		{"self-crossing", 1, 1, false}, {"extending", .71, 1.5, false}, {"reverse", .41, 1.25, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := traceDemo(1)
			n := d.Nodes[0]
			m := n.Motion[0]
			m["r"], m["reverse"] = float64(tc.frac), tc.reverse
			pose := ui.Matrix{A: tc.scale, D: tc.scale}
			const w, h = 200, 135
			draw := func(mode int) *image.RGBA {
				ren := NewRenderer()
				defer ren.Release()
				c := &ren.strokes
				c.collect(n, 1, 1)
				c.draws[0].key.device = mode == 2
				if mode != 0 {
					c.prepare(c.draws, false)
				}
				return ui.RenderDraw(w, h, 1, func(p *ui.Painter, b ui.Rect) {
					p.Fill(b, s.RGB(7, 23, 43), 0)
					switch mode {
					case 0:
						p.Transform(n.Matrix().Then(pose), func() { traceLine(p, n, m, tracePath(n, m)) })
					case 1:
						p.ImageRegion(c.composite(c.draws, pose, w, h, nil), ui.Rect{}, b)
					case 2:
						c.record(p, c.draws, ui.Identity, pose)
					}
				})
			}
			expected := draw(0)
			checkTracePixels(t, expected, draw(1), 4)
			checkTracePixels(t, expected, draw(2), 4)
		})
	}
}

func TestTraceLayerBoundariesAndInvalidation(t *testing.T) {
	d := traceDemo(12)
	r := NewRenderer()
	defer r.Release()
	cold := r.Render(d, 198, 132)
	if q := r.TraceStats(); q.Builds != 12 || q.LayerBuilds != 0 || q.Tiles == 0 {
		t.Fatalf("cold %+v", q)
	}
	checkTracePixels(t, cold, r.Render(d, 198, 132), 0)
	if r.TraceStats().LayerBuilds != 1 {
		t.Fatal("did not store a complete run")
	}
	checkTracePixels(t, cold, r.Render(d, 198, 132), 0)
	if r.TraceStats().LayerHits != 1 {
		t.Fatal("missing hit")
	}
	// A moving transparent carrier doesn't displace any stroke. Its
	// particles are rendered independently in the effects pass.
	carrier := &Node{ID: "live", Kind: "shape", Shape: "rect", Width: 100, Height: 50, Transform: [8]float32{1, 0, 0, 1}, Style: store.O{"bg": "transparent"}, Motion: []store.O{{"kind": "particles"}}}
	d.Nodes = append(d.Nodes, nil)
	copy(d.Nodes[7:], d.Nodes[6:])
	d.Nodes[6] = carrier
	r.Render(d, 198, 132)
	if r.TraceStats().LayerHits != 1 {
		t.Fatal("no-paint carrier invalidated the surface")
	}
	// Make a real face: preserving draw order takes precedence over batching.
	carrier.Alpha = 1
	carrier.Style["bg"] = "#00ff00"
	carrier.Motion = nil
	split := r.Render(d, 198, 132)
	if r.TraceStats().LayerHits != 0 || split.RGBAAt(35, 35).G < 120 {
		t.Fatalf("batched through opaque item: %+v", r.TraceStats())
	}
	d.Nodes = append(d.Nodes[:6], d.Nodes[7:]...)
	checkTracePixels(t, cold, r.Render(d, 198, 132), 0)
	for _, change := range []func(){
		func() { d.Nodes[0].Motion[0]["color"] = "#ffee66" },
		func() { d.Nodes[1].Alpha = .91 },
		func() { d.Nodes[3].Transform[5] += 7.25 },
		func() { d.Nodes[0], d.Nodes[1] = d.Nodes[1], d.Nodes[0] },
		func() { d.View.Zoom = 1.1; d.View.Center = [2]float32{.5, .5} },
	} {
		change()
		r.Render(d, 198, 132)
		if q := r.TraceStats(); q.LayerHits != 0 || q.Builds != 0 || q.Hits != 12 {
			t.Fatalf("stale layer or rebuilt geometry: %+v", q)
		}
		r.Render(d, 198, 132)
	}
	pts := store.List(d.Nodes[4].Motion[0]["controlPoints"])
	store.Obj(pts[0])["y"] = 62
	r.Render(d, 198, 132)
	if q := r.TraceStats(); q.Builds != 1 || q.Hits != 11 || q.LayerHits != 0 {
		t.Fatalf("edited path: %+v", q)
	}
	d.Highlights = []store.O{{"sceneId": d.Scene, "elementId": d.Nodes[7].ID}}
	if traceCandidate(d.Nodes[7], d.Scene, d.Highlights) {
		t.Fatal("highlight swallowed by batch")
	}
}

func TestTraceProgressIsAbsolute(t *testing.T) {
	d := traceDemo(12)
	r := NewRenderer()
	defer r.Release()
	paint := func(f float64) *image.RGBA {
		for _, node := range d.Nodes {
			node.Motion[0]["r"] = f
		}
		return r.Render(d, 132, 88)
	}
	mid := paint(.52)
	finished := paint(1)
	paint(.86)
	if q := r.TraceStats(); q.TipTiles == 0 || q.TipTiles >= q.Tiles || q.Builds != 0 {
		t.Fatalf("did not restrict updates to advancing tips: %+v", q)
	}
	checkTracePixels(t, mid, paint(.52), 0)
	checkTracePixels(t, finished, paint(1), 0)
	first := store.List(d.Nodes[0].Motion[0]["controlPoints"])
	if len(first) != 65 || store.Obj(first[0])["x"] != float64(103) {
		t.Fatal("motion source was trimmed in place")
	}
	for _, n := range d.Nodes {
		n.Motion[0]["reverse"] = true
	}
	checkTracePixels(t, finished, paint(0), 0)
}

func TestTracePrimerAndScope(t *testing.T) {
	d := traceDemo(12)
	r := NewRenderer()
	defer r.Release()
	for _, n := range d.Nodes {
		n.Motion[0]["r"] = 0
	}
	r.Render(d, 132, 88)
	if r.cache.primer.batch != nil {
		t.Fatal("offline renderer started speculative work")
	}
	r.PrewarmTraces = true
	r.Render(d, 132, 88)
	wait := func(w *warmBatch) {
		t.Helper()
		if w == nil {
			t.Fatal("missing speculative batch")
		}
		select {
		case <-w.done:
		case <-time.After(10 * time.Second):
			t.Fatal("stuck preparing reusable geometry")
		}
	}
	wait(r.cache.primer.batch)
	for _, n := range d.Nodes {
		n.Motion[0]["r"] = .7
	}
	r.Render(d, 132, 88)
	if q := r.TraceStats(); q.Hits != 12 || q.Builds != 0 {
		t.Fatalf("warm paths weren't reused: %+v", q)
	}
	old := r.scope
	r.Release()
	if _, n := resource.Shared.Measure(old, resource.Traces); n != 0 {
		t.Fatal("retained masks after release")
	}
	r = NewRenderer()
	r.PrewarmTraces = true
	for _, n := range d.Nodes {
		n.Motion[0]["r"] = 0
	}
	r.Render(d, 132, 88)
	job := r.cache.primer.batch
	old = r.scope
	r.Release()
	wait(job)
	if _, n := resource.Shared.Measure(old, resource.Traces); n != 0 {
		t.Fatal("late publication after cancellation")
	}
}

func TestTraceGeometryLimitsAndDeduplication(t *testing.T) {
	r := NewRenderer()
	defer r.Release()
	d := traceDemo(1)
	for range 12 {
		r.strokes.collect(d.Nodes[0], 1, 1)
	}
	r.strokes.prepare(r.strokes.draws, false)
	if r.TraceStats().Builds != 1 {
		t.Fatal("identical paths built more than once")
	}
	for _, item := range r.strokes.draws {
		if item.page == nil || item.page != r.strokes.draws[0].page {
			t.Fatal("missing shared stencil")
		}
	}
	k := traceKey{width: 2, scale: 1}
	for _, points := range [][]ui.Point{
		{{}, {X: 1 << 20, Y: 1 << 20}}, {{}, {X: float32(math.NaN())}}, {{}, {X: float32(math.Inf(1))}}, {{}, {}},
	} {
		if traceGeometry(k, points) != nil {
			t.Fatal("unbounded or empty geometry accepted")
		}
	}
}

func TestTraceDeviceLayerReplay(t *testing.T) {
	d := traceDemo(4)
	r := NewRenderer()
	defer r.Release()
	view := ui.Matrix{A: 1.2, D: 1.2, X: 4.5, Y: 2.25}
	const density = float32(1.25)
	render := func(ordinary bool) *image.RGBA {
		r.used = 0
		r.frameID++
		c := &r.strokes
		c.stats = TraceStats{}
		c.draws = c.draws[:0]
		c.points = c.points[:0]
		for _, n := range d.Nodes {
			c.collect(n, 1, density)
			c.draws[len(c.draws)-1].key.device = true
		}
		return ui.RenderDraw(215, 144, density, func(p *ui.Painter, b ui.Rect) {
			p.Fill(b, s.RGB(7, 23, 43), 0)
			p.Transform(view, func() {
				if ordinary {
					for _, n := range d.Nodes {
						p.Transform(n.Matrix(), func() { traceLine(p, n, n.Motion[0], tracePath(n, n.Motion[0])) })
					}
					return
				}
				if !r.traceLayer(p, &d.Frame, c.draws, view, true, true) {
					c.prepare(c.draws, false)
					c.record(p, c.draws, inverseTrace(view), view.Then(ui.Matrix{A: density, D: density}))
				}
			})
		})
	}
	ref := render(true)
	first := render(false)
	checkTracePixels(t, ref, first, 6)
	second := render(false)
	if q := r.TraceStats(); q.LayerBuilds != 1 || q.Builds != 0 {
		t.Fatalf("device submission %+v", q)
	}
	checkTracePixels(t, first, second, 4)
	checkTracePixels(t, second, render(false), 0)
	if r.TraceStats().LayerHits != 1 {
		t.Fatal("layer unavailable on replay")
	}
	// The atlas is still reachable and budgeted with the retained canvas.
	if count, _ := resource.Shared.Measure(r.scope, resource.Traces); count != 1 {
		t.Fatalf("retained both cached paths and the layer: %d", count)
	}
	d.Nodes[0].Transform[4] += 4
	changed := render(false)
	if q := r.TraceStats(); q.Hits != 4 || q.Builds != 0 || q.LayerHits != 0 {
		t.Fatalf("wrong mask lifetime: %+v", q)
	}
	// Even after the new transform settles, a second canvas must not take
	// ownership of the first canvas's four replay inputs. Original and
	// transformed views can alternate in the two presentation windows.
	checkTracePixels(t, changed, render(false), 0)
	if q := r.TraceStats(); q.LayerBuilds != 0 || q.Hits != 4 || q.Builds != 0 {
		t.Fatalf("duplicate device replay: %+v", q)
	}
	checkTracePixels(t, render(true), changed, 6)
	d.Nodes[0].Transform[4] -= 4
	checkTracePixels(t, second, render(false), 0)
	if r.TraceStats().LayerHits != 1 {
		t.Fatal("original replay was displaced")
	}
	resource.Shared.Forget(r.scope)
	render(false)
	render(false)
	if r.TraceStats().LayerBuilds != 1 {
		t.Fatal("stale reverse index prevented admission after eviction")
	}
}

func TestTraceDormantCarriers(t *testing.T) {
	d := traceDemo(24)
	r := NewRenderer()
	defer r.Release()
	reference := r.Render(d, 198, 132)
	var alternating []*Node
	for i, n := range d.Nodes {
		m := &Node{ID: "dot" + strconv.Itoa(i), Kind: "shape", Shape: "ellipse", Width: 20, Height: 20, Alpha: 1, Transform: [8]float32{1, 0, 0, 1, 81, 46}, Style: store.O{"bg": "transparent"}}
		alternating = append(alternating, n, m)
	}
	d.Nodes = alternating
	// Before its delayed particle action starts, the carrier has no Motion
	// item at all. Its position must not push neighboring lines off the GPU.
	for i := 0; i < 3; i++ {
		got := r.Render(d, 198, 132)
		stats := r.TraceStats()
		if stats.SkippedFaces != 48 || stats.OrdinaryPaths != 0 || (i == 2 && stats.LayerHits != 1) {
			t.Fatalf("idle particle carrier split a dense run at %d: %+v", i, stats)
		}
		checkTracePixels(t, reference, got, 0)
	}
	for i := 1; i < len(alternating); i += 2 {
		alternating[i].Motion = []store.O{{"kind": "particles", "r": 0.}}
	}
	r.Render(d, 198, 132)
	if r.TraceStats().LayerHits != 1 {
		t.Fatal("activating the particles invalidated identical strokes")
	}
	for i := 1; i < len(alternating); i += 2 {
		alternating[i].Motion = nil
	}
	item := d.Nodes[23]
	item.Style["bg"] = "#009944"
	r.Render(d, 198, 132)
	if r.TraceStats().LayerHits != 0 || traceCandidate(item, d.Scene, nil) {
		t.Fatal("painted face ignored")
	}
	item.Style["bg"] = "transparent"
	d.Highlights = []store.O{{"sceneId": d.Scene, "elementId": item.ID}}
	if traceCandidate(item, d.Scene, d.Highlights) {
		t.Fatal("highlight ignored")
	}
	item.Appearance = store.O{"gradient": "#00ffff"}
	if traceCandidate(item, d.Scene, nil) {
		t.Fatal("visible gradient ignored")
	}
}

// Compare batched partial tiles with an independent device recording per
// stroke, including completed paths between moving, overlapping tips.
func TestSharedTraceTipsMatchIndividualStrokes(t *testing.T) {
	d := traceDemo(24)
	for i, n := range d.Nodes {
		n.Motion[0]["r"] = []float64{1, .01, .75, .33, .58, 1, .49, .88}[i%8]
		n.Motion[0]["reverse"] = i%3 == 0 && n.Motion[0]["r"] != 1.0
	}
	draw := func(batch bool) *image.RGBA {
		ren := NewRenderer()
		defer ren.Release()
		c := &ren.strokes
		for _, n := range d.Nodes {
			c.collect(n, 1, 1)
		}
		if len(c.draws) != len(d.Nodes) {
			t.Fatalf("collected %d draws", len(c.draws))
		}
		for i := range c.draws {
			c.draws[i].key.device = true
		}
		c.prepare(c.draws, false)
		return ui.RenderDraw(170, 110, 1, func(p *ui.Painter, b ui.Rect) {
			p.Fill(b, s.RGB(7, 23, 43), 0)
			if batch {
				c.record(p, c.draws, ui.Identity, ui.Identity)
				if len(c.tips) != len(c.draws) || c.stats.TipTiles < 2 {
					t.Fatal("expected multiple moving tips")
				}
			} else {
				for i := range c.draws {
					c.record(p, c.draws[i:i+1], ui.Identity, ui.Identity)
				}
			}
		})
	}
	checkTracePixels(t, draw(false), draw(true), 0)
}

// Revisited cells have a stable image between separate visits. Rendering
// cached prefixes must be pixel identical to trimming every tile afresh.
func TestTracePrefixCrossings(t *testing.T) {
	d := traceDemo(7)
	r := NewRenderer()
	defer r.Release()
	c := &r.strokes
	for _, n := range d.Nodes {
		c.collect(n, 1, 1)
	}
	draws := c.draws
	for i := range draws {
		draws[i].key.device = true
	}
	c.prepare(draws, false)
	plain := append([]traceDraw(nil), draws...)
	gaps := 0
	for i := range plain {
		q := *plain[i].page.curve
		gaps += len(q.gaps)
		q.gaps = nil
		plain[i].page = &traceStencil{&q, q.fullSheet(false)}
	}
	if gaps == 0 {
		t.Fatal("expected revisited tiles")
	}
	draw := func(run []traceDraw) *image.RGBA {
		return ui.RenderDraw(156, 112, 1, func(p *ui.Painter, b ui.Rect) {
			p.Fill(b, s.RGB(7, 23, 43), 0)
			c.record(p, run, ui.Identity, ui.Identity)
		})
	}
	var cached, baseline int
	for _, f := range []float32{.01, .16, .49, .68, .91, 1, .74, .43, .19} {
		for i := range draws {
			draws[i].fraction = f
			plain[i].fraction = f
		}
		c.stats = TraceStats{}
		a := draw(plain)
		baseline += c.stats.TipTiles
		c.stats = TraceStats{}
		b := draw(draws)
		cached += c.stats.TipTiles
		checkTracePixels(t, a, b, 0)
	}
	if cached >= baseline {
		t.Fatalf("tips %d >= %d", cached, baseline)
	}
}

func TestTraceTipReuseAndInvalidation(t *testing.T) {
	ren := NewRenderer()
	defer ren.Release()
	c := &ren.strokes
	d := traceDemo(6)
	for _, n := range d.Nodes {
		n.Motion[0]["r"] = .47
		c.collect(n, 1, 1)
	}
	for i := range c.draws {
		c.draws[i].key.device = true
	}
	c.prepare(c.draws, false)
	c.nextFrame(1)
	a, parts := c.tipAtlas(c.draws)
	if a.mask == nil || len(parts) != len(d.Nodes) {
		t.Fatal("missing mask")
	}
	c.nextFrame(2)
	b, _ := c.tipAtlas(c.draws)
	if a.mask != b.mask {
		t.Fatal("presenter re-uploaded identical tips")
	}
	c.draws[1].fraction = .58
	changed, _ := c.tipAtlas(c.draws)
	if changed.mask == nil || changed.mask == a.mask {
		t.Fatal("stale mask after seek")
	}
	c.draws[0], c.draws[1] = c.draws[1], c.draws[0]
	if _, ok := c.reuseTips(c.draws); ok {
		t.Fatal("stale mask after reordering")
	}
	c.nextFrame(4)
	if _, ok := c.atlas.Get(0); ok {
		t.Fatal("inactive tip still reachable")
	}
}

func TestHollowShapeSingleStroke(t *testing.T) {
	r := NewRenderer()
	defer r.Release()
	n := Node{ID: "ring", Kind: "shape", Shape: "ellipse", Width: 350, Height: 350,
		Alpha: .42, Style: store.O{"bg": "transparent", "border": "#cfd9ff", "borderWidth": 1.45}}
	for _, scale := range []float32{.45, 1, 1.75} {
		size := int(370*scale) + 2
		draw := func(layer bool) *image.RGBA {
			return ui.RenderDraw(size, size, 1, func(p *ui.Painter, b ui.Rect) {
				p.Fill(b, s.RGB(18, 23, 33), 0)
				p.Transform(ui.Matrix{A: scale, D: scale, X: 6.25, Y: 7.5}, func() {
					if layer {
						r.layer(p, &n)
					} else {
						r.draw(p, &n)
					}
				})
			})
		}
		checkTracePixels(t, draw(false), draw(true), 0)
	}
	if _, ok := r.composites.Get("#ring"); ok {
		t.Fatal("allocated a color surface for a hollow ring")
	}
	delete(n.Style, "bg")
	if singleOutline(&n) {
		t.Fatal("default shape fill was ignored")
	}
	n.Style["fill"] = "transparent"
	if !singleOutline(&n) {
		t.Fatal("fill alias ignored")
	}
	for _, key := range []string{"shadow", "bg"} {
		n.Style[key] = "#123456"
		if singleOutline(&n) {
			t.Fatalf("ignored %s", key)
		}
		delete(n.Style, key)
	}
	n.Text = "label"
	if singleOutline(&n) {
		t.Fatal("label must fade with the shape")
	}
}

func TestSimpleShapeOpacity(t *testing.T) {
	r := NewRenderer()
	defer r.Release()
	n := Node{ID: "bar", Kind: "shape", Shape: "pill", Width: 46, Height: 18, Style: store.O{"fill": "#ff0000"}, Alpha: .5}
	draw := func(layer bool) *image.RGBA {
		return ui.RenderDraw(64, 32, 1, func(p *ui.Painter, b ui.Rect) {
			p.Fill(b, s.RGB(0, 0, 0), 0)
			if layer {
				r.layer(p, &n)
			} else {
				r.draw(p, &n)
			}
		})
	}
	a, b := draw(true), draw(false)
	checkTracePixels(t, b, a, 0)
	if v := a.RGBAAt(20, 9); v.R < 126 || v.R > 129 || v.G != 0 || v.B != 0 {
		t.Fatalf("double or missing opacity %v", v)
	}
	if _, ok := r.composites.Get("#bar"); ok {
		t.Fatal("solid bar allocated a render target")
	}
	n.Text = "label"
	if plainShapeFace(&n) {
		t.Fatal("label requires group opacity")
	}
	n.Text = ""
	n.Caption = "alt"
	if plainShapeFace(&n) {
		t.Fatal("caption requires group opacity")
	}
	n.Caption = ""
	n.Appearance = store.O{"gradient": "#ededff"}
	if plainShapeFace(&n) {
		t.Fatal("gradient was treated as a solid bar")
	}
}

// This path is also exercised by the production GPU build on a CPU
// canvas. It checks both the batch cutoff and the order of mixed effects.
func TestParticleBatchOrder(t *testing.T) {
	if _, ok := any((*ui.Painter)(nil)).(discPainter); !ok {
		t.Skip("requires native graphics")
	}
	pulse := func(count int, trail float64, color string) store.O {
		return store.O{"kind": "particles", "active": true, "seed": 144., "raw": .48, "amount": 5.2, "count": float64(count), "trail": trail, "color": color, "endColor": "#e5c912"}
	}
	f := &Frame{Width: 180, Height: 128, Nodes: []*Node{
		{Box: [4]float32{14, 23, 132, 75}, Motion: []store.O{pulse(4500, 0, "#891be2"), pulse(4096, 0, "#4765ed")}},
		{Box: [4]float32{14, 23, 132, 75}, Motion: []store.O{pulse(21, .1, "#f05aff"), pulse(79, 0, "#00d582")}},
		{Box: [4]float32{53, 35, 61, 54}, Motion: []store.O{{"kind": "spotlight", "raw": .4}}},
		{Box: [4]float32{14, 23, 132, 75}, Motion: []store.O{pulse(98, 0, "#44adff")}},
	}}
	paint := func(batch *discBatch) *image.RGBA {
		return ui.RenderDraw(200, 150, 1.25, func(p *ui.Painter, b ui.Rect) {
			p.Fill(b, s.RGB(9, 21, 60), 0)
			p.Transform(ui.Matrix{A: .98, D: 1.03, X: 1.5, Y: 1.75}, func() { paintEffects(p, f, .78, batch) })
		})
	}
	var batch discBatch
	checkTracePixels(t, paint(nil), paint(&batch), 0)
	if cap(batch.rects) < 8192 || len(batch.rects) != 0 || len(batch.colors) != 0 {
		t.Fatal("disc run not flushed")
	}
}
