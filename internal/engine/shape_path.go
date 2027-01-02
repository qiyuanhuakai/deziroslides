package engine

import (
	"math"
	"slices"
	"sort"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// Point and Bezier use presentation coordinates except inside normalized
// shape contours. Cubic control handles survive subdivision and trimming.
type Point [2]float64

func (a Point) lerp(b Point, t float64) Point { return Point{mix(a[0], b[0], t), mix(a[1], b[1], t)} }
func (a Point) dist(b Point) float64          { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
func (a Point) distance(b Point, w, h float64) float64 {
	return math.Hypot((a[0]-b[0])*w, (a[1]-b[1])*h)
}

type Bezier [4]Point

func (q Bezier) Split(t float64) (Bezier, Bezier) {
	ab, bc, cd := q[0].lerp(q[1], t), q[1].lerp(q[2], t), q[2].lerp(q[3], t)
	l, r := ab.lerp(bc, t), bc.lerp(cd, t)
	p := l.lerp(r, t)
	return Bezier{q[0], ab, l, p}, Bezier{p, r, cd, q[3]}
}

type knot struct {
	p, in, out         Point
	incoming, outgoing bool
}

func (k knot) object() Object {
	o := Object{"x": k.p[0], "y": k.p[1]}
	if k.incoming {
		o["inX"], o["inY"] = k.in[0], k.in[1]
	}
	if k.outgoing {
		o["outX"], o["outY"] = k.out[0], k.out[1]
	}
	return o
}
func (k knot) control(in bool) Point {
	if in && k.incoming {
		return k.in
	}
	if !in && k.outgoing {
		return k.out
	}
	return k.p
}
func (a knot) cubic(b knot) Bezier {
	if !a.outgoing && !b.incoming {
		return Bezier{a.p, a.p.lerp(b.p, 1./3), a.p.lerp(b.p, 2./3), b.p}
	}
	return Bezier{a.p, a.control(false), b.control(true), b.p}
}

type contour struct {
	v            []knot
	closed       bool
	depth, index int
	center       Point
	area         float64
}

func reverseKnots(v []knot, closed bool) []knot {
	out := make([]knot, len(v))
	for i, p := range v {
		p.in, p.out = p.out, p.in
		p.incoming, p.outgoing = p.outgoing, p.incoming
		j := len(v) - 1 - i
		if closed {
			j = (j + 1) % len(v)
		}
		out[j] = p
	}
	return out
}
func containsPoint(poly []Point, p Point) bool {
	inside := false
	for i, a := range poly {
		b := poly[(i+len(poly)-1)%len(poly)]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside
}
func contours(key Object) []contour {
	var out []contour
	var outlines [][]Point
	var v []knot
	add := func(closed bool) {
		if len(v) < 2 {
			v = nil
			return
		}
		closed = closed || truth(key["closed"])
		var outline []Point
		for i, a := range v {
			b := v[(i+1)%len(v)]
			outline = append(outline, a.p)
			if (i+1 < len(v) || closed) && (a.outgoing || b.incoming) {
				c := a.cubic(b)
				for j := 1; j < 8; j++ {
					l, _ := c.Split(float64(j) / 8)
					outline = append(outline, l[3])
				}
			}
		}
		c := contour{v: v, closed: closed, index: len(out)}
		for i, a := range outline {
			b := outline[(i+1)%len(outline)]
			c.area += (a[0]*b[1] - b[0]*a[1]) / 2
			c.center[0] += a[0] / float64(len(outline))
			c.center[1] += a[1] / float64(len(outline))
		}
		outlines = append(outlines, outline)
		out = append(out, c)
		v = nil
	}
	for _, raw := range list(key["points"]) {
		a := obj(raw)
		if truth(a["move"]) && len(v) > 0 {
			add(false)
		}
		p := knot{p: Point{num(a["x"], 0), num(a["y"], 0)}, incoming: a["inX"] != nil, outgoing: a["outX"] != nil,
			in: Point{num(a["inX"], 0), num(a["inY"], 0)}, out: Point{num(a["outX"], 0), num(a["outY"], 0)}}
		v = append(v, p)
		if truth(a["close"]) {
			add(true)
		}
	}
	if len(v) > 0 {
		add(false)
	}
	for i := range out {
		c := &out[i]
		if !c.closed {
			continue
		}
		for j, q := range out {
			if i != j && q.closed && math.Abs(q.area) > math.Abs(c.area) && containsPoint(outlines[j], c.v[0].p) {
				c.depth++
			}
		}
		if (c.area < 0) != (c.depth%2 == 1) {
			c.v = reverseKnots(c.v, true)
		}
	}
	return out
}
func grow(c contour, n int) []knot {
	if len(c.v) == n {
		return c.v
	}
	pts := make([]knot, len(c.v), n)
	copy(pts, c.v)
	for len(pts) < n {
		best, j := -1., 0
		for i := 0; i < len(pts) && (c.closed || i+1 < len(pts)); i++ {
			q := pts[i].cubic(pts[(i+1)%len(pts)])
			cost := q[0].dist(q[1]) + q[1].dist(q[2]) + q[2].dist(q[3])
			if cost > best {
				best, j = cost, i
			}
		}
		a, b := &pts[j], &pts[(j+1)%len(pts)]
		l, r := a.cubic(*b).Split(.5)
		m := knot{p: l[3]}
		if a.outgoing || b.incoming {
			a.outgoing, a.out = true, l[1]
			m.incoming, m.in, m.outgoing, m.out = true, l[2], true, r[1]
			b.incoming, b.in = true, r[2]
		}
		pts = slices.Insert(pts, j+1, m)
	}
	return pts
}
func rotateKnots(v []knot, n int) []knot {
	if n == 0 {
		return v
	}
	return slices.Concat(v[n:], v[:n])
}

type shapePair struct {
	a, b              contour
	start, end        []knot
	fallback, removed bool
}

func paired(a, b contour, fixed bool) shapePair {
	if a.closed != b.closed || a.depth%2 != b.depth%2 {
		return shapePair{a: a, b: b, start: a.v, end: b.v, fallback: true}
	}
	n := max(len(a.v), len(b.v))
	v, w := grow(a, n), grow(b, n)
	if !fixed {
		if a.closed {
			best, offset := math.Inf(1), 0
			for k := range n {
				score := 0.
				for j := 0; j < n && score < best; j++ {
					p, q := v[j].p, w[(j+k)%n].p
					score += square(p[0]-q[0]) + square(p[1]-q[1])
				}
				if score < best {
					best, offset = score, k
				}
			}
			w = rotateKnots(w, offset)
		} else if v[0].p.dist(w[n-1].p)+v[n-1].p.dist(w[0].p) < v[0].p.dist(w[0].p)+v[n-1].p.dist(w[n-1].p) {
			w = reverseKnots(w, false)
		}
	}
	return shapePair{a: a, b: b, start: v, end: w}
}
func shrink(c contour) contour {
	c.v = make([]knot, len(c.v))
	for i := range c.v {
		c.v[i].p = c.center
	}
	return c
}
func alignContours(left, right []contour, key Object) []shapePair {
	var out []shapePair
	used := make([]bool, len(right))
	for _, a := range left {
		best := -1
		if order := list(key["order"]); order != nil {
			best = int(num(entry(order, a.index), -1))
		} else {
			cost := math.Inf(1)
			for i, b := range right {
				if used[i] || a.closed != b.closed || a.depth%2 != b.depth%2 {
					continue
				}
				d := a.center.dist(b.center) + math.Abs(math.Sqrt(math.Abs(a.area))-math.Sqrt(math.Abs(b.area))) + math.Abs(float64(a.depth-b.depth))
				if d < cost {
					cost, best = d, i
				}
			}
		}
		var seg shapePair
		if best < 0 || best >= len(right) {
			seg = paired(a, shrink(a), truth(key["keepStart"]))
			seg.removed = true
		} else {
			used[best] = true
			seg = paired(a, right[best], truth(key["keepStart"]))
		}
		out = append(out, seg)
	}
	for i, b := range right {
		if !used[i] {
			out = append(out, paired(shrink(b), b, true))
		}
	}
	return out
}
func (seg shapePair) sample(t float64) contour {
	if seg.fallback {
		if t < .5 {
			return seg.a
		}
		return seg.b
	}
	c := seg.a
	c.v = make([]knot, len(seg.start))
	for i, p := range seg.start {
		q := seg.end[i]
		k := knot{p: p.p.lerp(q.p, t), incoming: p.incoming || q.incoming, outgoing: p.outgoing || q.outgoing}
		if k.incoming {
			k.in = p.control(true).lerp(q.control(true), t)
		}
		if k.outgoing {
			k.out = p.control(false).lerp(q.control(false), t)
		}
		c.v[i] = k
	}
	return c
}

// Only the arc-length lookup is approximated. Output is a clipped portion
// of the original cubic, including its exact tangent handles.
type shapeArc struct {
	c         Bezier
	t, length []float64
	span      float64
	index     int
	curved    bool
}

func (a *shapeArc) measure(q Bezier, w, h, lo, hi float64, depth int, budget *int) {
	l, r := q.Split(.5)
	mid := (lo + hi) / 2
	d := max(q[1].distance(q[0].lerp(q[3], 1./3), w, h), q[2].distance(q[0].lerp(q[3], 2./3), w, h))
	if depth < 11 && *budget > 0 && d > .18 {
		*budget--
		a.measure(l, w, h, lo, mid, depth+1, budget)
		a.measure(r, w, h, mid, hi, depth+1, budget)
	} else {
		a.span += q[0].distance(l[3], w, h) + l[3].distance(q[3], w, h)
		a.t = append(a.t, hi)
		a.length = append(a.length, a.span)
	}
}
func (a *shapeArc) at(d float64) float64 {
	if d <= 0 {
		return 0
	}
	if d >= a.span {
		return 1
	}
	i := sort.SearchFloat64s(a.length, d)
	return a.t[i-1] + (a.t[i]-a.t[i-1])*(d-a.length[i-1])/max(1e-12, a.length[i]-a.length[i-1])
}
func trimmed(paths []contour, w, h, from, to float64) []any {
	var arcs []shapeArc
	budget, total := 8192, 0.
	for i, c := range paths {
		for j, p := range c.v {
			if !c.closed && j+1 == len(c.v) {
				break
			}
			q := c.v[(j+1)%len(c.v)]
			a := shapeArc{c: p.cubic(q), length: []float64{0}, t: []float64{0}, index: i, curved: p.outgoing || q.incoming}
			a.measure(a.c, w, h, 0, 1, 0, &budget)
			arcs = append(arcs, a)
			total += a.span
		}
	}
	pts := []any{}
	pos, last := 0., -1
	for _, a := range arcs {
		s, e := from*total-pos, to*total-pos
		pos += a.span
		if s >= a.span || e <= 0 || a.span <= 1e-12 {
			continue
		}
		lo, hi := a.at(s), a.at(e)
		if hi <= lo {
			continue
		}
		left, _ := a.c.Split(hi)
		_, v := left.Split(lo / hi)
		if last != a.index {
			p := knot{p: v[0]}.object()
			if len(pts) > 0 {
				p["move"] = true
			}
			pts = append(pts, p)
			last = a.index
		}
		p, q := obj(pts[len(pts)-1]), knot{p: v[3]}.object()
		if a.curved {
			p["outX"], p["outY"] = v[1][0], v[1][1]
			q["inX"], q["inY"] = v[2][0], v[2][1]
		}
		pts = append(pts, q)
	}
	return pts
}

type shapeProgram struct {
	times  []float64
	keys   []any
	shapes [][]contour
	spans  [][]shapePair
	rings  []*trajectory.Path
	closed bool
}

// Authored vertex correspondence lets us share the key storage directly.
// No matching, growing or arc-length tables are needed in that case. Winding
// normalization must match contours even when the user fixes vertex zero.
func normalizeRing(points *trajectory.Path, closed bool) *trajectory.Path {
	if closed {
		area := 0.
		for j := range points.Len() {
			n := (j + 1) % points.Len()
			area += (points.At(j, 0)*points.At(n, 1) - points.At(n, 0)*points.At(j, 1)) / 2
		}
		if area < 0 {
			points = points.ReverseRing()
		}
	}
	return points
}

func fixedContours(keys []any) *shapeProgram {
	p := &shapeProgram{keys: keys, closed: truth(obj(keys[0])["closed"]), rings: make([]*trajectory.Path, len(keys))}
	for i, key := range keys {
		k := obj(key)
		if i > 0 && !truth(k["keepStart"]) || truth(k["closed"]) != p.closed || k["trim"] != nil || k["order"] != nil {
			return nil
		}
		points, ok := k["points"].(*trajectory.Path)
		if !ok || points.Fields() != "xy" || i > 0 && points.Len() != p.rings[0].Len() {
			return nil
		}
		p.rings[i] = normalizeRing(points, p.closed)
	}
	return p
}

// CompileVertexTween binds the same fixed-correspondence interpolation as
// Deck for a prepared native layer. Curves, reordering, trimming and
// varying vertex counts remain with the general shape program.
func CompileVertexTween(spec Object) *VertexTween {
	p := motionShape(spec, true)
	if p == nil {
		return nil
	}
	return &VertexTween{program: p, id: spec["id"], reverse: truth(spec["reverse"])}
}
func (p *shapeProgram) geometry(spec Object, r, w, h float64) Object {
	if truth(spec["reverse"]) {
		r = 1 - r
	}
	geometry := p.at(r, w, h)
	geometry["motionId"], geometry["fraction"] = spec["id"], r
	return geometry
}
func compileShape(keys []any) *shapeProgram {
	if len(keys) < 2 {
		return nil
	}
	if fixed := fixedContours(keys); fixed != nil {
		return fixed
	}
	p := &shapeProgram{keys: keys, shapes: [][]contour{contours(obj(keys[0]))}}
	for i := 1; i < len(keys); i++ {
		k := obj(keys[i])
		pairs := alignContours(p.shapes[i-1], contours(k), k)
		var next []contour
		for _, pair := range pairs {
			if pair.removed {
				continue
			}
			c := pair.b
			v := c.v
			if !pair.fallback {
				if len(v) == len(pair.end) {
					v = pair.end
				} else if c.closed {
					best := 0
					pt := pair.end[0].p
					for j := 1; j < len(v); j++ {
						if v[j].p.dist(pt) < v[best].p.dist(pt) {
							best = j
						}
					}
					v = rotateKnots(v, best)
				} else if v[len(v)-1].p.dist(pair.end[0].p) < v[0].p.dist(pair.end[0].p) {
					v = reverseKnots(v, false)
				}
			}
			c.v = v
			next = append(next, c)
		}
		p.spans = append(p.spans, pairs)
		p.shapes = append(p.shapes, next)
	}
	return p
}
func (p *shapeProgram) interval(t float64) (int, float64) {
	t = unit(t)
	if ts := p.times; ts != nil {
		i := sort.Search(len(ts)-2, func(k int) bool { return ts[k+1] >= t })
		return i, unit((t - ts[i]) / max(1e-12, ts[i+1]-ts[i]))
	}
	// Find the interval on the left of an exact interior key. A seek
	// must produce the same path regardless of the previous sample.
	i := sort.Search(len(p.keys)-2, func(k int) bool { return num(obj(p.keys[k+1])["t"], 0) >= t })
	a, b := obj(p.keys[i]), obj(p.keys[i+1])
	r := unit((t - num(a["t"], 0)) / max(1e-12, num(b["t"], 1)-num(a["t"], 0)))
	return i, r
}
func (p *shapeProgram) at(t, w, h float64) Object {
	i, r := p.interval(t)
	if p.rings != nil {
		return Object{"points": p.rings[i].Between(p.rings[i+1], r), "closed": p.closed}
	}
	a, b := obj(p.keys[i]), obj(p.keys[i+1])
	var paths []contour
	switch {
	case r <= 0:
		paths = p.shapes[i]
	case r >= 1:
		paths = p.shapes[i+1]
	default:
		for _, pair := range p.spans[i] {
			paths = append(paths, pair.sample(r))
		}
	}
	trim := func(k int, def float64) float64 {
		return num(entry(list(a["trim"]), k), def)*(1-r) + num(entry(list(b["trim"]), k), def)*r
	}
	u, v := trim(0, 0), trim(1, 1)
	if u > 0 || v < 1 {
		pts := trimmed(paths, w, h, u, v)
		return Object{"points": pts, "closed": false, "trimmed": true, "empty": len(pts) < 2}
	}
	pts := []any{}
	closed := true
	for _, path := range paths {
		closed = closed && path.closed
		for j, vertex := range path.v {
			pt := vertex.object()
			if len(pts) > 0 && j == 0 {
				pt["move"] = true
			}
			if len(paths) > 1 && path.closed && j == len(path.v)-1 {
				pt["close"] = true
			}
			pts = append(pts, pt)
		}
	}
	return Object{"points": pts, "closed": closed}
}

// VertexTween is immutable. Slot ownership is supplied at sample time.
type VertexTween struct {
	program *shapeProgram
	id      any
	reverse bool
}

// VertexBuffer stores only outputs for the current owner. No old frame
// is searched by ID or by time. A nil destination produces owned values.
type VertexBuffer struct {
	points trajectory.Output
	data   Object
	shape  ShapeGeometry
}

func (v *VertexTween) Sample(t, w, h float64, dst *VertexBuffer) (Object, *ShapeGeometry) {
	if dst == nil {
		dst = &VertexBuffer{}
	}
	if v.reverse {
		t = 1 - t
	}
	i, r := v.program.interval(t)
	path := dst.points.Interpolate(v.program.rings[i], v.program.rings[i+1], r)
	if dst.data == nil {
		dst.data = make(Object, 4)
	}
	dst.data["points"], dst.data["closed"] = path, v.program.closed
	dst.data["motionId"], dst.data["fraction"] = v.id, t
	setLineVertices(&dst.shape, path, w, h, v.program.closed)
	return dst.data, &dst.shape
}
