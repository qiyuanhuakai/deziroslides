package stage

import (
	"encoding/binary"
	"hash/maphash"
	"math"
	"math/bits"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var traceSeed = maphash.MakeSeed()

type traceStencil struct {
	curve *traceCurve
	sheet traceSheet
}
type traceLayerKey struct {
	scene     string
	source    string
	extent    [2]int
	transform ui.Matrix
	scale     float32
	stamp     uint64
	hardware  bool
}

// Shader.DrawInstances copies its input. Each renderer can reuse the same
// typed uniforms across all stationary masks and moving tips.
type coverageBindings struct {
	values            *shader.Values
	x, y, ink, corner shader.Uniform
}

func (b *coverageBindings) options(mask *ui.Bitmap, inv ui.Matrix, ink s.Color, corner ui.Point) shader.Options {
	if b.values == nil {
		sh := coverageProgram()
		b.values = sh.NewValues()
		b.x, b.y = sh.Uniform("InvX"), sh.Uniform("InvY")
		b.ink, b.corner = sh.Uniform("Ink"), sh.Uniform("Corner")
	}
	b.values.Vec3(b.x, inv.A, inv.C, inv.X).Vec3(b.y, inv.B, inv.D, inv.Y)
	b.values.Color(b.ink, ink).Vec2(b.corner, corner.X, corner.Y)
	return shader.Options{Images: [4]*ui.Bitmap{mask}, Values: b.values}
}

type traceCache struct {
	bindings        coverageBindings
	atlas           resource.Table[int, traceSheet]
	frame, cachedAt uint64
	pending         []tipKey
	pages           resource.Table[traceKey, *traceStencil]
	layers          resource.Table[traceLayerKey, *traceSurface]
	owners          map[traceKey]traceLayerKey
	rects           []ui.Rect
	data            []float32
	draws           []traceDraw
	partial         []traceTileRef
	tips            []traceTip
	points          []ui.Point
	stats           TraceStats
	seen            map[traceLayerKey]uint64
}

// TraceStats describes work actually recorded by this renderer. It measures
// neither presentation nor the framework's general-purpose path atlas.
type TraceStats struct {
	Hits, Builds, Tiles, TipTiles, LayerHits, LayerBuilds, SkippedFaces int
	DeviceBatches, SoftwareRuns, SoftwarePixels, OrdinaryPaths          int
	PointBuilds, PointHits, PointSheets                                 int
}

func (r *Renderer) TraceStats() TraceStats { return r.strokes.stats }

func (c *traceCache) init(scope resource.Scope) {
	c.pages.Owner, c.pages.Kind = scope, resource.Traces
	c.layers.Owner, c.layers.Kind = scope, resource.Traces
	c.atlas.Owner, c.atlas.Kind = scope, resource.Traces
}

type traceDraw struct {
	key      traceKey
	node     *Node
	ink      s.Color
	fraction float32
	page     *traceStencil
	coords   []ui.Point
}

func emptyTraceFace(n *Node) bool {
	if (n.Shape != "rect" && n.Shape != "ellipse") || len(n.Motion) > 1 || !plainShapeFace(n) {
		return false
	}
	st := n.Style
	return st["bg"] == "transparent" || st["bg"] == nil && st["fill"] == "transparent"
}
func traceCandidate(n *Node, scene string, marks []store.O) bool {
	if !emptyTraceFace(n) {
		return false
	}
	for _, mark := range marks {
		if mark["sceneId"] == scene && mark["elementId"] == n.ID {
			return false
		}
	}
	// A delayed particle carrier has no motion record before its start or
	// after its end. Its transparent face contributes no color to this pass.
	if len(n.Motion) == 0 {
		return true
	}
	m := n.Motion[0]
	if m["destination"] != nil {
		return false
	}
	switch m["kind"] {
	case "particles":
		return true // drawn in effects, after every ordinary object
	case "trace", "write":
		if u := n.Matrix(); u.G < -1e-12 || u.G > 1e-12 || u.H < -1e-12 || u.H > 1e-12 || math.Abs(float64(u.A*u.D-u.B*u.C)) < 1e-9 {
			return false
		}
		width := value(m, "amount", 3)
		size := pointCount(m["controlPoints"])
		return width > 0 && width <= 80 && size >= 2 && size <= maxTracePoints
	}
	return false
}

func (c *traceCache) collect(n *Node, alpha, scale float32) {
	if len(n.Motion) == 0 || n.ComparisonOnly || n.Alpha <= 0 {
		return
	}
	m := n.Motion[0]
	if m["kind"] == "particles" {
		return
	}
	fraction := traceFraction(m)
	if fraction <= 0 {
		return
	}
	tone := traceInk(n, m, n.Alpha*alpha)
	if tone.A == 0 {
		return
	}
	d := c.readTrace(m, scale)
	d.node, d.ink, d.fraction = n, tone, fraction
	c.draws = append(c.draws, d)
}

func traceDigest(points []ui.Point) uint64 {
	h := maphash.Hash{}
	h.SetSeed(traceSeed)
	var buf [8]byte
	for _, pt := range points {
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(pt.X))
		binary.LittleEndian.PutUint32(buf[4:], math.Float32bits(pt.Y))
		h.Write(buf[:])
	}
	return h.Sum64()
}

func (c *traceCache) readTrace(m store.O, scale float32) traceDraw {
	width := value(m, "amount", 3)
	if pts, ok := m["controlPoints"].(*motionPoints); ok {
		return traceDraw{key: traceKey{digest: pts.digest, count: len(pts.coords), width: width, scale: scale}, coords: pts.coords}
	}
	off := len(c.points)
	for _, item := range store.List(m["controlPoints"]) {
		xy := store.Obj(item)
		c.points = append(c.points, ui.Point{X: value(xy, "x", 0), Y: value(xy, "y", 0)})
	}
	pts := c.points[off:]
	return traceDraw{key: traceKey{digest: traceDigest(pts), count: len(pts), width: width, scale: scale}, coords: pts}
}

// Device layers can retain the bitmaps backing their replay commands.
// Transfer both the bitmap ownership and its charge to the layer. The small
// reverse index contains no pixel references and tolerates LRU eviction.
type traceSurface struct {
	bitmap   *ui.Bitmap
	retained map[traceKey]*traceStencil
}

func (q *traceStencil) cost() int64 {
	return 384 + q.sheet.bytes + int64(cap(q.curve.pts))*16 + int64(cap(q.curve.tiles))*32 + int64(cap(q.sheet.boxes))*12 + int64(cap(q.sheet.offsets))*2 + int64(cap(q.curve.gaps))*24
}
func (c *traceCache) lookup(key traceKey) *traceStencil {
	if owner, ok := c.owners[key]; ok {
		if layer, ok := c.layers.Get(owner); ok {
			return layer.retained[key]
		}
		delete(c.owners, key)
	}
	page, _ := c.pages.Get(key)
	return page
}

func (c *traceCache) prepare(draws []traceDraw, live bool) {
	var missing []int
	var unique map[traceKey]int
	for i := range draws {
		d := &draws[i]
		if d.page != nil {
			continue
		}
		if q := c.lookup(d.key); q != nil {
			d.page = q
			c.stats.Hits++
			continue
		}
		if unique == nil {
			unique = make(map[traceKey]int)
		}
		if _, ok := unique[d.key]; !ok {
			unique[d.key] = i
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return
	}
	// Bound scratch and in-flight pages even when a small number of points
	// spans a very large, mostly invisible rectangle. A rejected path keeps
	// its original StrokePath command at the same position in the run.
	workers := min(6, runtime.GOMAXPROCS(0), len(missing))
	limit := min(96*resource.MiB, max(16*resource.MiB, resource.Shared.Limit()*3/4))
	var bytes atomic.Int64
	var wg sync.WaitGroup
	end := resource.Shared.Reserve(resource.Traces, int64(workers)*resource.MiB)
	defer end()
	pending := make([]func(), len(missing))
	for j := 0; j < workers; j++ {
		wg.Go(func() {
			for k := j; k < len(missing); k += workers {
				d := &draws[missing[k]]
				if bytes.Load() >= limit {
					break
				}
				curve := traceGeometry(d.key, d.coords)
				if curve == nil {
					continue
				}
				n := int64(len(curve.tiles)+len(curve.gaps))*(traceStride*traceStride+64) + int64(cap(curve.pts))*16
				if bytes.Add(n) > limit {
					continue
				}
				pending[k] = resource.Shared.Reserve(resource.Traces, n)
				d.page = &traceStencil{curve, curve.fullSheet(live)}
				bytes.Add(d.page.cost() - n)
			}
		})
	}
	wg.Wait()
	for k, i := range missing {
		if pending[k] != nil {
			pending[k]()
		}
		if q := draws[i].page; q != nil {
			c.pages.Put(draws[i].key, q, q.cost())
			c.stats.Builds++
		}
	}
	for i := range draws {
		d := &draws[i]
		if d.page == nil {
			d.page = draws[unique[d.key]].page
		}
	}
}

// A device canvas retains its replay inputs. Do not charge the same paths
// to a second snapshot (a presenter view, or a shrinking completed run on
// reverse playback). Evicting a large snapshot can otherwise leave *both*
// windows rebuilding every path on the same frame.
func (c *traceCache) deviceLayerCost(draws []traceDraw, size int64) (int64, bool) {
	extra := size * 2
	for i := range draws {
		d := &draws[i]
		if _, owned := c.owners[d.key]; owned {
			return 0, false
		}
		if d.page != nil {
			extra += int64(len(d.page.curve.tiles))*96 + 512
		}
	}
	return extra, resource.Shared.CanRetain(resource.Traces, extra)
}

func (c *traceCache) remember(key traceLayerKey, bmp *ui.Bitmap, draws []traceDraw, size int64) {
	layer := &traceSurface{bitmap: bmp}
	if key.hardware {
		if c.owners == nil || len(c.owners) > 2048 {
			c.owners = make(map[traceKey]traceLayerKey)
		}
		layer.retained = make(map[traceKey]*traceStencil, len(draws))
		for i := range draws {
			d := &draws[i]
			if d.page != nil && layer.retained[d.key] == nil {
				layer.retained[d.key] = d.page
				size += d.page.cost()
			}
		}
		// Some inputs may have already fallen out of the cache.
		if size > resource.Shared.Limit()*7/10 {
			return
		}
		for k := range layer.retained {
			c.pages.Drop(k)
			c.owners[k] = key
		}
	}
	c.layers.Put(key, layer, size)
	c.stats.LayerBuilds++
}

// inverseTrace maps device pixel centers to pixels of the original mask.
// Non-affine transforms stay with the general path renderer.
func inverseTrace(m ui.Matrix) ui.Matrix {
	// Direct reciprocals preserve an exact unit product more often than
	// forming the determinant first. Even a 1-ulp residual would make the
	// software compositor resample a full-size image at every pixel.
	if m.B == 0 && m.C == 0 {
		return ui.Matrix{A: 1 / m.A, D: 1 / m.D, X: -m.X / m.A, Y: -m.Y / m.D}
	}
	det := m.A*m.D - m.B*m.C
	return ui.Matrix{A: m.D / det, B: -m.B / det, C: -m.C / det, D: m.A / det, X: (m.C*m.Y - m.D*m.X) / det, Y: (m.B*m.X - m.A*m.Y) / det}
}

var coverageProgram = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
// deziroslides:coverage/padded-v1
var InvX,InvY vec3
var Ink vec4
var Corner vec2
func Fragment(dst vec4,pos vec2)vec4{
 xy:=vec3(dst.xy,1)
 point:=vec2(dot(xy,InvX),dot(xy,InvY))
 q:=point-vec2(instanceData(2),instanceData(3))
 if q.x<0 || q.y<0 || q.x>=instanceData(5) || q.y>=instanceData(6) { return vec4(0) }
 uv:=vec2(instanceData(0),instanceData(1))+q
 coverage:=1.0
 reach:=max(vec2(0.5),0.375*(abs(vec2(InvX.x,InvY.x))+abs(vec2(InvX.y,InvY.y))))
 if point.x<Corner.x+reach.x || point.y<Corner.y+reach.y {
   coverage=0.0
   for j:=0;j<4;j++{
     for i:=0;i<4;i++{
       off:=vec2(float(i),float(j))*0.25-vec2(0.375)
       if point.x+dot(off,InvX.xy)>=Corner.x && point.y+dot(off,InvY.xy)>=Corner.y {
          coverage+=0.0625
       }
     }
   }
   if coverage==0 {return vec4(0)}
   uv+=clamp(Corner+vec2(0.5)-point,vec2(0),vec2(instanceData(5),instanceData(6))+vec2(0.5)-q)
 }
 rgb:=image0Sample(uv).rgb
 v:=rgb.r
 if instanceData(4)==1 {v=rgb.g}
 if instanceData(4)==2 {v=rgb.b}
 a:=v*Ink.a*coverage
 return vec4(Ink.rgb*a,a)
}
`)
})

func (c *traceCache) tiles(p *ui.Painter, sheet traceSheet, tiles []traceTileRef, end int, ink s.Color, pose ui.Matrix, corner ui.Point) {
	if ink.A == 0 || len(tiles) == 0 {
		return
	}
	k := 1 / p.Scale()
	inv := inverseTrace(pose)
	clip := p.Visible()
	c.rects = c.rects[:0]
	c.data = c.data[:0]
	flush := func() {
		if len(c.rects) == 0 {
			return
		}
		opts := c.bindings.options(sheet.mask, inv, ink, corner)
		c.stats.DeviceBatches++
		coverageProgram().DrawInstances(p, shader.Instances{Rects: c.rects, Data: c.data, Stride: 7}, opts)
		c.rects = c.rects[:0]
		c.data = c.data[:0]
	}
	for i, t := range tiles {
		if t.last >= end {
			if t.first > end {
				continue
			}
			i = sheet.prefix(i, end)
			if i < 0 {
				continue
			}
		}
		x, y := float32(t.x), float32(t.y)
		b := sheet.boxes[i]
		if b.w == 0 {
			continue
		}
		region := traceBounds(pose, x+float32(b.x), y+float32(b.y), float32(b.w), float32(b.h))
		if float32(region.Max.X)*k < clip.X || float32(region.Max.Y)*k < clip.Y || float32(region.Min.X)*k > clip.X+clip.W || float32(region.Min.Y)*k > clip.Y+clip.H {
			continue
		}
		c.stats.Tiles++
		// Project the quads into a common pixel grid before submission.
		// Interpolating a different local coordinate frame for every tile
		// can round a shared edge both ways, leaving holes after rotation.
		rect := ui.Rect{X: float32(region.Min.X-1) * k, Y: float32(region.Min.Y-1) * k, W: float32(region.Dx()+2) * k, H: float32(region.Dy()+2) * k}
		c.rects = append(c.rects, rect)
		c.data = append(c.data, float32(b.u)+1, float32(b.v)+1, x+float32(b.x), y+float32(b.y), float32(b.channel), float32(b.w), float32(b.h))
		if len(c.rects) == shader.MaxInstances {
			flush()
		}
	}
	flush()
}

func (d *traceDraw) projection(view ui.Matrix) ui.Matrix {
	k := 1 / d.key.scale
	return ui.Matrix{A: k, D: k}.Then(d.node.Matrix()).Then(view)
}

func (c *traceCache) visit(d *traceDraw, emit func(traceSheet, []traceTileRef, int, s.Color)) {
	curve := d.page.curve
	cut := curve.cut(d.fraction)
	ink := tint(d.ink, cut.length/(d.key.width*d.key.scale))
	emit(d.page.sheet, curve.tiles, cut.at, ink)
	if cut.at == len(curve.pts) {
		return
	}
	c.forgetTips()
	c.partial = c.partial[:0]
	for j, t := range curve.tiles {
		if t.first <= cut.at && t.last >= cut.at && d.page.sheet.prefix(j, cut.at) < 0 {
			c.partial = append(c.partial, t)
		}
	}
	c.stats.TipTiles += len(c.partial)
	tip := curve.pack(c.partial, cut)
	tip.transient()
	emit(tip, c.partial, len(curve.pts), ink)
}

// Only moving tips get this hint. They are immutable for the lifetime of
// the command and their pixels remain available for a later replay. The
// static stroke sheets keep their ordinary cache and restore policy.
func (s traceSheet) transient() {
	if s.mask == nil {
		return
	}
	if v, ok := any(s.mask).(interface{ MarkTransientMask() }); ok {
		v.MarkTransientMask()
	}
}

type traceTip struct {
	cut        traceCut
	first, end int
}

// The audience and presenter often paint the same cut at the same device
// scale. The mask depends only on the stroke and its progress. Colors,
// transforms, clips and z order are still applied in each view.
type tipKey struct {
	stroke   traceKey
	fraction float32
}

func (c *traceCache) nextFrame(frame uint64) {
	c.frame = frame
	if c.cachedAt != 0 && frame > c.cachedAt+1 {
		c.forgetTips()
	}
}

func (c *traceCache) forgetTips() {
	if c.cachedAt != 0 {
		c.atlas.Drop(0)
		c.cachedAt = 0
	}
}

func (c *traceCache) reuseTips(draws []traceDraw) (traceSheet, bool) {
	if c.cachedAt == 0 || len(c.pending) != len(draws) {
		return traceSheet{}, false
	}
	for i, d := range draws {
		if d.page == nil || c.pending[i] != (tipKey{d.key, d.fraction}) {
			return traceSheet{}, false
		}
	}
	return c.atlas.Get(0)
}

// Mix only the coverage data, never the compositing order. Uploading a
// separate tiny texture per moving pen grows the driver's resource pool
// even when the total pixel count is small. A shared atlas has exactly the
// same cropped blocks, one-pixel aprons and per-stroke color as before.
func (c *traceCache) tipAtlas(draws []traceDraw) (traceSheet, []traceTip) {
	active := 0
	for i := range draws {
		if d := &draws[i]; d.fraction < 1 && d.page != nil && d.key.device {
			active++
		}
	}
	if active < 2 {
		return traceSheet{}, nil
	}
	if s, ok := c.reuseTips(draws); ok {
		c.stats.TipTiles += len(c.partial)
		return s, c.tips
	}
	c.tips = slices.Grow(c.tips[:0], len(draws))[:len(draws)]
	c.forgetTips()
	c.partial = c.partial[:0]
	for i := range draws {
		d := &draws[i]
		tip := traceTip{first: len(c.partial)}
		if d.page != nil && d.key.device {
			curve := d.page.curve
			tip.cut = curve.cut(d.fraction)
			if tip.cut.at < len(curve.pts) {
				for j, t := range curve.tiles {
					if t.first <= tip.cut.at && t.last >= tip.cut.at && d.page.sheet.prefix(j, tip.cut.at) < 0 {
						// Bound the temporary atlas for pathological self-intersections.
						if len(c.partial) == 4096 {
							return traceSheet{}, nil
						}
						c.partial = append(c.partial, t)
					}
				}
			}
		}
		tip.end = len(c.partial)
		c.tips[i] = tip
	}
	c.stats.TipTiles += len(c.partial)
	current := 0
	sheet := packTraceSheet(true, len(c.partial), func(r *traceRaster, index int) []byte {
		// packTraceSheet samples once in source order before rearranging tiles.
		for index >= c.tips[current].end {
			current++
		}
		return r.tile(draws[current].page.curve, c.partial[index], c.tips[current].cut)
	})
	sheet.transient()
	if c.frame != 0 && sheet.mask != nil && sheet.bytes <= 2*resource.MiB {
		c.pending = slices.Grow(c.pending[:0], len(draws))[:len(draws)]
		for i := range draws {
			if draws[i].page == nil {
				return sheet, c.tips
			}
			c.pending[i] = tipKey{draws[i].key, draws[i].fraction}
		}
		c.atlas.Put(0, sheet, sheet.bytes+int64(len(sheet.boxes))*16)
		c.cachedAt = c.frame
	}
	return sheet, c.tips
}

func (c *traceCache) record(p *ui.Painter, draws []traceDraw, view, device ui.Matrix) {
	sheet, tips := c.tipAtlas(draws)
	for i := range draws {
		d := &draws[i]
		n := d.node
		if d.page == nil || !d.key.device {
			c.stats.OrdinaryPaths++
			k := 1 / p.Scale()
			p.Transform(n.Matrix().Then(device).Then(ui.Matrix{A: k, D: k}).Then(view), func() { p.StrokePath(tracePath(n, n.Motion[0]).Trim(0, d.fraction), d.key.width, d.ink) })
			continue
		}
		pose := d.projection(device)
		corner := d.edge()
		p.Transform(view, func() {
			if tips != nil {
				t := tips[i]
				curve := d.page.curve
				ink := tint(d.ink, t.cut.length/(d.key.width*d.key.scale))
				c.tiles(p, d.page.sheet, curve.tiles, t.cut.at, ink, pose, corner)
				if t.end > t.first {
					tip := sheet
					tip.boxes = sheet.boxes[t.first:t.end]
					c.tiles(p, tip, c.partial[t.first:t.end], len(curve.pts), ink, pose, corner)
				}
				return
			}
			c.visit(d, func(s traceSheet, tiles []traceTileRef, end int, ink s.Color) {
				c.tiles(p, s, tiles, end, ink, pose, corner)
			})
		})
	}
}

// Do not batch across a face, overlay, clipping operation or highlight.
// A particle carrier has no pixels in this pass; the particle pass still
// receives its unmodified node and motion metadata.
func (r *Renderer) paintTraceRun(p *ui.Painter, f *Frame, i int, alpha float32, marks []store.O, view ui.Matrix) int {
	if !traceCandidate(f.Nodes[i], f.Scene, marks) {
		return i
	}
	c := &r.strokes
	j, count := i, 0
	for ; j < len(f.Nodes) && traceCandidate(f.Nodes[j], f.Scene, marks); j++ {
		if motions := f.Nodes[j].Motion; len(motions) > 0 && motions[0]["kind"] != "particles" {
			count += pointCount(motions[0]["controlPoints"])
		}
		if count > 1<<18 || j-i >= 511 {
			j++
			break
		}
	}
	if count < 512 && j-i < 12 {
		return i
	}
	c.points = c.points[:0]
	c.draws = c.draws[:0]
	for _, n := range f.Nodes[i:j] {
		c.collect(n, alpha, p.Scale())
	}
	c.stats.SkippedFaces += j - i
	hardware := p.Accelerated()
	for i := range c.draws {
		c.draws[i].key.device = hardware
	}
	draw := func(run []traceDraw, reuse bool) {
		if len(run) == 0 {
			return
		}
		if (reuse || !hardware) && r.traceLayer(p, f, run, view, hardware, reuse) {
			return
		}
		c.prepare(run, r.PrewarmTraces)
		c.record(p, run, inverseTrace(view), view.Then(ui.Matrix{A: p.Scale(), D: p.Scale()}))
	}
	// Isolate large completed runs. Adjacent active and short runs share
	// one destination in software, in exactly the same painting order.
	next := 0
	for start := 0; start < len(c.draws); {
		if c.draws[start].fraction < 1 {
			start++
			continue
		}
		end := start + 1
		for end < len(c.draws) && c.draws[end].fraction >= 1 {
			end++
		}
		if end-start >= 4 {
			draw(c.draws[next:start], false)
			draw(c.draws[start:end], true)
			next = end
		}
		start = end
	}
	draw(c.draws[next:], false)
	clear(c.draws)
	if cap(c.points) > 65536 {
		c.points = nil
	}
	return j
}

// Cache only consecutive completed strokes with an unchanged projected
// appearance. The outer clip, board chrome and particle pass stay live.
func (r *Renderer) traceLayer(p *ui.Painter, f *Frame, draws []traceDraw, view ui.Matrix, hardware, reuse bool) bool {
	c := &r.strokes
	scale := p.Scale()
	if view.A <= 0 || view.D <= 0 || view.B != 0 || view.C != 0 || view.G != 0 || view.H != 0 {
		return false
	}
	v := p.Visible()
	x0, y0 := max(0, v.X), max(0, v.Y)
	x1, y1 := min(f.Width, v.X+v.W), min(f.Height, v.Y+v.H)
	if x0 >= x1 || y0 >= y1 {
		return false
	}
	left := float32(math.Floor(float64((x0*view.A + view.X) * scale)))
	top := float32(math.Floor(float64((y0*view.D + view.Y) * scale)))
	w := int(math.Ceil(float64((x1*view.A+view.X)*scale - left)))
	h := int(math.Ceil(float64((y1*view.D+view.Y)*scale - top)))
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 || w*h > 4<<20 || w*h+r.used > 16<<20 {
		return false
	}
	local := ui.Matrix{A: view.A * scale, D: view.D * scale, X: view.X*scale - left, Y: view.Y*scale - top}
	key := traceLayerKey{scene: f.Scene, source: draws[0].node.Source, extent: [2]int{w, h}, transform: local, scale: scale, hardware: hardware}
	if reuse {
		for i := range draws {
			d := &draws[i]
			signature := struct {
				path      traceKey
				transform [8]float32
				color     s.Color
				source    string
			}{d.key, d.node.Transform, d.ink, d.node.Source}
			key.stamp = bits.RotateLeft64(key.stamp, 7)*0x9e3779b185ebca87 + maphash.Comparable(traceSeed, signature)
		}
	}
	var layer *ui.Bitmap
	var ok bool
	if reuse {
		if present, found := c.layers.Get(key); found {
			layer, ok = present.bitmap, true
		}
	}
	if ok {
		c.stats.LayerHits++
	} else {
		if reuse {
			if c.seen == nil {
				c.seen = make(map[traceLayerKey]uint64)
			}
			last := c.seen[key]
			c.seen[key] = r.frameID
			// An animated transform or fade must not allocate one full-size
			// surface for every time sample. Wait until it actually settles.
			reuse = last != 0 && last+1 == r.frameID
			if !reuse && hardware {
				return false
			}
		}
		c.prepare(draws, r.PrewarmTraces)
		size := int64(w*h)*4 + 256
		if hardware {
			var fits bool
			if size, fits = c.deviceLayerCost(draws, size); !fits {
				return false
			}
			end := resource.Shared.Reserve(resource.Traces, int64(w*h)*8)
			surface := ui.NewCanvas(w, h)
			// A device replay may need the original immutable commands.
			commands := slices.Clone(draws)
			for i := range commands {
				commands[i].coords = nil
			}
			surface.Draw(p, func(cp *ui.Painter) { c.record(cp, commands, ui.Identity, local) })
			layer = surface.Bitmap()
			end()
		} else {
			for _, d := range draws {
				if d.page == nil {
					return false
				}
			}
			c.stats.SoftwareRuns++
			c.stats.SoftwarePixels += w * h
			target := r.software
			if reuse {
				target = nil
			}
			layer = c.composite(draws, local, w, h, target)
		}
		if reuse {
			c.remember(key, layer, draws, size)
		}
	}
	r.used += w * h
	unproject := ui.Matrix{A: 1 / view.A, D: 1 / view.D, X: -local.X / local.A, Y: -local.Y / local.D}
	p.Transform(unproject, func() {
		p.ImageRegion(layer, ui.Rect{W: float32(w), H: float32(h)}, ui.Rect{W: float32(w) / scale, H: float32(h) / scale})
	})
	return true
}
