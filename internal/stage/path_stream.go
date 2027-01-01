package stage

import (
	"cmp"
	"image"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A path which changes at every tick has no useful mask lifetime. Project
// eligible geometry onto the current device and stream only horizontal runs
// touched by edges plus the solid interiors. Each pixel belongs to at most
// one run of a given path, even at a join or a self-intersection.
const (
	pathBandHeight = 24
	pathMaxEdges   = 512
	pathTileWidth  = 48
	// A single edge can cross many bands and tiles. Bound that
	// multiplication before emitting any part of a path.
	pathMaxReferences = 64 << 10
)

type pathLine struct{ x, y, u, v float32 }
type pathEdge struct {
	line        pathLine
	left, right int
	winding     float32
}
type pathBand struct {
	y, end, left, right int
	edges               []pathEdge
}
type pathStyle struct {
	color  s.Color
	radius float32 // zero for a non-zero-winding fill
}
type pathStream struct {
	device pathDevice
	soft   pathSoftware
	warm   bool
	lines  []pathLine
	cuts   []int
	bands  []pathBand
	work   []pathEdge
	stats  StreamStats
}

// StreamStats is scoped to a single paint, without retaining the frame.
type StreamStats struct {
	Paths, Segments, Spans, Draws, OverBudget int
}

func (r *Renderer) StreamStats() StreamStats { return r.stream.stats }

// The engine's unit contours share the same command representation as
// authored shapes. A changing object's width, height and transform are
// independent of its outline.
var unitOutlines = func() map[string]*ShapeGeometry {
	out := map[string]*ShapeGeometry{}
	for _, kind := range []string{"circle", "ellipse", "diamond", "hexagon"} {
		out[kind] = (*ShapeGeometry)(engine.BuildShape(kind, 1, 1, nil))
	}
	return out
}()

func streamCandidate(n *Node) bool {
	// A generated solid face without authored geometry can share one
	// disjoint static vector batch with its neighbours.
	if n.Geometry != nil {
		return n.Geometry.Open || n.Appearance["geometry"] != nil || n.Style["border"] != nil
	}
	return n.Kind == "shape" && n.Style["border"] != nil && unitOutlines[n.Shape] != nil
}

func streamStyle(n *Node, alpha float32) (pathStyle, bool) {
	if !streamCandidate(n) || !emptyShape(n) || n.ComparisonOnly || len(n.Motion) != 0 || n.Style["clip"] == true ||
		n.Style["borderDash"] != nil || len(n.Appearance) > 1 || len(n.Appearance) == 1 && n.Appearance["geometry"] == nil {
		return pathStyle{}, false
	}
	open := n.Geometry != nil && n.Geometry.Open
	edge := colorOf(n.Style["border"], "transparent", 1)
	width := value(n.Style, "borderWidth", 2)
	if open && n.Style["border"] == nil {
		edge = colorOf(n.Style["color"], "#3870ba", 1)
		width = value(n.Style, "borderWidth", 3)
	}
	if width <= 0 {
		edge.A = 0
	}
	if open || edge.A != 0 && n.Hollow() {
		return pathStyle{tint(edge, n.Alpha*alpha), width * .5}, true
	}
	// A compound face needs group opacity. Ordinary built-in solid shapes
	// already have a cheap primitive renderer.
	if edge.A != 0 || n.Geometry == nil {
		return pathStyle{}, false
	}
	fill, _ := shapeFill(n)
	return pathStyle{color: tint(fill, alpha)}, true
}

func (c *pathStream) segment(a, b ui.Point) bool {
	if a == b {
		return true
	}
	if len(c.lines) >= pathMaxEdges {
		return false
	}
	c.lines = append(c.lines, pathLine{a.X, a.Y, b.X, b.Y})
	return true
}

func midpoint(a, b ui.Point) ui.Point {
	return ui.Point{X: (a.X + b.X) * .5, Y: (a.Y + b.Y) * .5}
}

// Subdivide in device space. The linear interpolation error of a cubic
// is bounded by max ||P”|| / 8. Each split quarters that bound. Stop
// before emission if the requested precision or work limit cannot be met.
func (c *pathStream) cubic(a, b, d, e ui.Point, depth int) bool {
	dx, dy := (b.X-a.X)-(d.X-b.X), (b.Y-a.Y)-(d.Y-b.Y)
	ux, uy := (d.X-b.X)-(e.X-d.X), (d.Y-b.Y)-(e.Y-d.Y)
	if max(dx*dx+dy*dy, ux*ux+uy*uy) <= .16*.16 {
		return c.segment(a, e)
	}
	if depth >= 10 {
		return false
	}
	ab, bd, de := midpoint(a, b), midpoint(b, d), midpoint(d, e)
	l, r := midpoint(ab, bd), midpoint(bd, de)
	m := midpoint(l, r)
	return c.cubic(a, ab, l, m, depth+1) && c.cubic(m, r, de, e, depth+1)
}

// Only similarity transforms preserve round strokes. All paths in one
// run use the same program and scratch storage, including Bézier outlines.
func (c *pathStream) project(g *ShapeGeometry, m ui.Matrix, ink *pathStyle) bool {
	return c.projectScaled(g, m, ink, 1, 1)
}

func (c *pathStream) projectScaled(g *ShapeGeometry, m ui.Matrix, ink *pathStyle, w, h float32) bool {
	if g == nil || len(g.Ops) < 2 || len(g.Ops) > pathMaxEdges+1 {
		return false
	}
	if ink.radius > 0 {
		scale := m.A*m.A + m.B*m.B
		if scale < 1e-10 || abs32(m.C*m.C+m.D*m.D-scale) > scale*1e-5 || abs32(m.A*m.C+m.B*m.D) > scale*1e-5 {
			return false
		}
		ink.radius *= float32(math.Sqrt(float64(scale)))
		if !(ink.radius > 0 && ink.radius <= 128) {
			return false
		}
	}
	// The four-corner fit also runs on flat shapes. Accept only projective
	// residues that vanish at every control point in device precision.
	at := func(x, y float32) (ui.Point, bool) {
		x, y = x*w, y*h
		u, v := m.A*x+m.C*y+m.X, m.B*x+m.D*y+m.Y
		return ui.Point{X: u, Y: v}, 1+m.G*x+m.H*y == 1 && abs32(u) <= 1<<21 && abs32(v) <= 1<<21
	}
	c.lines = c.lines[:0]
	var start, prev ui.Point
	started := false
	for _, op := range g.Ops {
		if len(op) == 0 {
			return false
		}
		if op[0] == 4 {
			if !started || g.Open || len(op) != 1 || !c.segment(prev, start) {
				return false
			}
			started = false
			continue
		}
		if len(op) < 3 {
			return false
		}
		p, ok := at(op[len(op)-2], op[len(op)-1])
		if !ok || !started && op[0] != 0 {
			return false
		}
		switch op[0] {
		case 0:
			if len(op) != 3 || started && !g.Open {
				return false
			}
			start, started = p, true
		case 1:
			if len(op) != 3 || !c.segment(prev, p) {
				return false
			}
		case 2, 3:
			if op[0] == 2 && len(op) != 5 || op[0] == 3 && len(op) != 7 {
				return false
			}
			l, ok := at(op[1], op[2])
			if !ok {
				return false
			}
			var r ui.Point
			if op[0] == 2 {
				r = ui.Point{X: (2*l.X + p.X) / 3, Y: (2*l.Y + p.Y) / 3}
				l = ui.Point{X: (2*l.X + prev.X) / 3, Y: (2*l.Y + prev.Y) / 3}
			} else if r, ok = at(op[3], op[4]); !ok {
				return false
			}
			if !c.cubic(prev, l, r, p, 0) {
				return false
			}
		default:
			return false
		}
		prev = p
	}
	return len(c.lines) > 0 && (g.Open || !started)
}
func abs32(x float32) float32 { return max(x, -x) }
func pathFloor(x float32) int { return int(math.Floor(float64(x))) }
func pathCeil(x float32) int  { return int(math.Ceil(float64(x))) }

type pathBands uint8

const (
	tiledBands pathBands = iota
	rowBands
	columnBands
)

// A long, thin fill usually crosses only two edges per strip if the
// strips are perpendicular to its long axis. Estimate that axis from
// the projected contour. The actual cost check below decides whether
// to draw whole strips or split them at vertices and interior gaps.
func (c *pathStream) fillBands() pathBands {
	var dx, dy float32
	for _, l := range c.lines {
		dx += abs32(l.u - l.x)
		dy += abs32(l.v - l.y)
	}
	if dx > dy {
		return columnBands
	}
	return rowBands
}

// Bound the sum of pixel/edge evaluations before emitting a single
// instance. Wide interiors and dense crossings keep the tiled route.
func (c *pathStream) stripBudget(clip image.Rectangle) bool {
	remaining := int64(1 << 20)
	for i := range c.bands {
		b := &c.bands[i]
		l, r := clip.Max.X, clip.Min.X
		for _, e := range b.edges {
			l, r = min(l, e.left), max(r, e.right)
		}
		b.left, b.right = max(l, clip.Min.X), min(r, clip.Max.X)
		remaining -= int64(max(0, b.right-b.left)) * int64(b.end-b.y) * int64(len(b.edges))
		if remaining < 0 {
			return false
		}
	}
	return true
}

// Split large fills at the two integer rows surrounding each vertex. An edge to
// the left of a span then adds the same signed height on every row of it.
func (c *pathStream) partition(clip image.Rectangle, ink pathStyle, mode pathBands) bool {
	compact := mode != tiledBands
	cuts := c.cuts[:0]
	stroke := ink.radius > 0
	pad := float32(0)
	if stroke {
		pad = ink.radius + .5
	}
	lo, hi := clip.Max.Y, clip.Min.Y
	for _, line := range c.lines {
		a, b := line.y, line.v
		if mode == columnBands {
			a, b = line.x, line.u
		}
		if a > b {
			a, b = b, a
		}
		lo = min(lo, pathFloor(a-pad))
		hi = max(hi, pathCeil(b+pad))
		if !stroke && !compact {
			for _, v := range [2]float32{a, b} {
				if v > float32(clip.Min.Y) && v < float32(clip.Max.Y) {
					cuts = append(cuts, pathFloor(v), pathCeil(v))
				}
			}
		}
	}
	lo, hi = max(lo, clip.Min.Y), min(hi, clip.Max.Y)
	c.bands = c.bands[:0]
	if lo >= hi {
		return true
	}
	for y := lo; y < hi; y += pathBandHeight {
		cuts = append(cuts, y)
	}
	cuts = append(cuts, hi)
	if !stroke && !compact {
		slices.Sort(cuts)
		cuts = slices.Compact(cuts)
	}
	c.cuts = cuts
	for i := 1; i < len(cuts); i++ {
		j := len(c.bands)
		if j < cap(c.bands) {
			c.bands = c.bands[:j+1]
		} else {
			c.bands = append(c.bands, pathBand{})
		}
		b := &c.bands[j]
		b.y, b.end, b.edges = cuts[i-1], cuts[i], b.edges[:0]
	}
	remaining := pathMaxReferences
	for _, line := range c.lines {
		if mode == columnBands {
			line = pathLine{line.y, line.x, line.v, line.u}
		}
		x, y, u, v := line.x, line.y, line.u, line.v
		sign := float32(1)
		if y > v {
			x, y, u, v, sign = u, v, x, y, -1
		}
		if !stroke && y == v || v+pad <= float32(lo) || y-pad >= float32(hi) {
			continue
		}
		from := max(lo, pathFloor(y-pad))
		j := (from - lo) / pathBandHeight
		if !stroke && !compact {
			j, _ = slices.BinarySearch(cuts, from)
		}
		slope := float32(0)
		if v > y {
			slope = (u - x) / (v - y)
		}
		for ; j < len(c.bands); j++ {
			b := &c.bands[j]
			if float32(b.y) >= v+pad {
				break
			}
			yl, yh := max(y, float32(b.y)-pad), min(v, float32(b.end)+pad)
			xl, xh := x, u
			if yl > y {
				xl = x + (yl-y)*slope
			}
			if yh < v {
				xh = u - (v-yh)*slope
			}
			left, right := pathFloor(min(xl, xh)-pad), pathCeil(max(xl, xh)+pad)
			if !compact && (left >= clip.Max.X || stroke && right <= clip.Min.X) {
				continue
			}
			// Allow for arbitrary alignment of the first tile. Offscreen
			// edges still contribute a winding value, but no tile copies.
			span := max(0, min(right, clip.Max.X)-max(left, clip.Min.X))
			remaining -= 1 + (span+pathTileWidth-1)/pathTileWidth
			if remaining < 0 {
				c.bands = nil
				return false
			}
			e := pathEdge{line: line, left: left, right: right}
			if !stroke && !compact {
				e.winding = sign * min(1, yh-yl)
			}
			b.edges = append(b.edges, e)
		}
	}
	return true
}

func compareEdge(a, b pathEdge) int { return cmp.Compare(a.left, b.left) }

// Disjoint spans preserve the painter's order. Long chains of crossings
// are partitioned further in X, so a pixel never scans an entire wave.
func (c *pathStream) spans(clip image.Rectangle, ink pathStyle, emit func(image.Rectangle, pathStyle, float32, []pathEdge)) bool {
	if ink.radius == 0 && c.device.p != nil {
		mode, box := c.fillBands(), clip
		if mode == columnBands {
			box = image.Rect(clip.Min.Y, clip.Min.X, clip.Max.Y, clip.Max.X)
		}
		if c.partition(box, ink, mode) && c.stripBudget(box) {
			// Include both sides of the contour even when offscreen.
			// The shader integrates partial edge heights at each row.
			for _, b := range c.bands {
				if b.left >= b.right {
					continue
				}
				rect := image.Rect(b.left, b.y, b.right, b.end)
				if mode == columnBands {
					rect = image.Rect(b.y, b.left, b.end, b.right)
					ink.radius = -1 // transpose shader coordinates to match the edges
				}
				emit(rect, ink, 0, b.edges)
			}
			return true
		}
	}
	if !c.partition(clip, ink, tiledBands) {
		return false
	}
	for _, b := range c.bands {
		edges := b.edges
		if len(edges) == 0 {
			continue
		}
		slices.SortFunc(edges, compareEdge)
		x := clip.Min.X
		base := float32(0)
		for len(edges) > 0 {
			l, r := edges[0].left, edges[0].right
			n := 1
			for n < len(edges) && edges[n].left < r {
				r = max(r, edges[n].right)
				n++
			}
			if l > x && abs32(base) > 1e-5 {
				emit(image.Rect(x, b.y, l, b.end), ink, base, nil)
			}
			left, right := max(clip.Min.X, l), min(clip.Max.X, r)
			if left < right {
				if n <= 4 || right-left <= pathTileWidth {
					emit(image.Rect(left, b.y, right, b.end), ink, base, edges[:n])
				} else {
					for at := left; at < right; at += pathTileWidth {
						end := min(right, at+pathTileWidth)
						c.work = c.work[:0]
						winding := base
						for _, e := range edges[:n] {
							if e.left >= end {
								break
							}
							if e.right <= at {
								winding += e.winding
							} else {
								c.work = append(c.work, e)
							}
						}
						emit(image.Rect(at, b.y, end, b.end), ink, winding, c.work)
					}
				}
			}
			for _, e := range edges[:n] {
				base += e.winding
			}
			x = max(x, right)
			edges = edges[n:]
		}
		if x < clip.Max.X && abs32(base) > 1e-5 {
			emit(image.Rect(x, b.y, clip.Max.X, b.end), ink, base, nil)
		}
	}
	return true
}

func (r *Renderer) paintPathRun(p *ui.Painter, f *Frame, i int, alpha float32, marks []store.O, view ui.Matrix) int {
	if !streamCandidate(f.Nodes[i]) || view.G != 0 || view.H != 0 || abs32(view.A*view.D-view.B*view.C) < 1e-9 {
		return i
	}
	scale := p.Scale()
	device := view.Then(ui.Matrix{A: scale, D: scale})
	v := p.Visible().Intersect(ui.Rect{W: f.Width, H: f.Height})
	if v.W <= 0 || v.H <= 0 {
		return i
	}
	clip := traceBounds(device, v.X, v.Y, v.W, v.H)
	if clip.Dx() > 16384 || clip.Dy() > 16384 {
		return i
	}
	c := &r.stream
	hardware := p.Accelerated()
	emit := c.device.emit
	if hardware {
		c.device.begin(p, view)
	} else {
		// A single software batch must fit in the visible surface. Leave
		// isolated static vectors and large print canvases to MyGo.
		if int64(clip.Dx())*int64(clip.Dy()) > 16<<20 || (i+1 == len(f.Nodes) || !streamCandidate(f.Nodes[i+1])) && store.Obj(f.Nodes[i].Appearance["geometry"])["motionId"] == nil {
			return i
		}
		c.soft.reset()
		emit = c.soft.emit
	}
	j := i
	for ; j < len(f.Nodes); j++ {
		n := f.Nodes[j]
		ink, ok := streamStyle(n, alpha)
		if !ok || slices.ContainsFunc(marks, func(m store.O) bool { return m["sceneId"] == f.Scene && m["elementId"] == n.ID }) {
			break
		}
		if ink.color.A == 0 {
			continue
		}
		g, w, h := n.Geometry, float32(1), float32(1)
		if g == nil {
			g, w, h = unitOutlines[n.Shape], n.Width, n.Height
		}
		if !c.projectScaled(g, n.Matrix().Then(device), &ink, w, h) {
			break
		}
		if !c.spans(clip, ink, emit) {
			c.stats.OverBudget++
			break
		}
		c.stats.Paths++
		c.stats.Segments += len(c.lines)
		if !hardware && (len(c.soft.runs) >= 32768 || len(c.soft.lines) >= pathMaxReferences) {
			j++
			break
		}
	}
	if hardware {
		c.device.flush()
		c.stats.Spans += c.device.spans
		c.stats.Draws += c.device.draws
		c.device.p = nil
	} else if len(c.soft.runs) > 0 {
		c.soft.paint(p, view, r.software)
		c.stats.Spans += len(c.soft.runs)
		c.stats.Draws++
		c.soft.reset()
	}
	return j
}
