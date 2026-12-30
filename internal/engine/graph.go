package engine

import (
	"math"
	"slices"
)

// A gap is explicit in the polyline. Clipping, singularities and exhausted
// sample budgets can never produce a chord across an undefined interval.
type lineBuilder struct {
	box  Box
	pts  []vertex
	join bool
}

func (g *lineBuilder) add(a, b vertex, join bool) {
	ok := g.clip(&a, &b)
	if !ok {
		g.join = false
		return
	}
	if !join || !g.join || len(g.pts) == 0 || math.Hypot(g.pts[len(g.pts)-1].x-a.x, g.pts[len(g.pts)-1].y-a.y) > 1e-5 {
		a.move = true
		g.pts = append(g.pts, a)
	}
	g.pts = append(g.pts, b)
	g.join = join
}
func (v vertex) good() bool { return math.Abs(v.x) < 1e15 && math.Abs(v.y) < 1e15 }
func (g *lineBuilder) clip(a, b *vertex) bool {
	if !a.good() || !b.good() {
		return false
	}
	dx, dy := b.x-a.x, b.y-a.y
	low, high := 0., 1.
	slab := func(v, d, lo, hi float64) bool {
		if d == 0 {
			return v >= lo && v <= hi
		}
		u, w := (lo-v)/d, (hi-v)/d
		low, high = max(low, min(u, w)), min(high, max(u, w))
		return low <= high
	}
	box := g.box
	if !slab(a.x, dx, box[0], box[0]+box[2]) || !slab(a.y, dy, box[1], box[1]+box[3]) {
		return false
	}
	*a, *b = xy(a.x+low*dx, a.y+low*dy), xy(a.x+high*dx, a.y+high*dy)
	return true
}

type probe struct {
	vertex
	phases []float64
	valid  bool
}
type graphResult struct {
	points                   []vertex
	samples, uncertain, gaps int
}
type domain [2]float64

func graphRange(v any, def domain) domain {
	if r := list(v); len(r) == 2 {
		return domain{num(r[0], def[0]), num(r[1], def[1])}
	}
	return def
}

// Use both a midpoint and a non-dyadic probe. Tracking phase changes
// prevents periodic expressions aliasing at multiples of pi.
func sampleGraph(span domain, breaks []any, box Box, evaluate func(float64) probe, tolerance float64, limit int) graphResult {
	out := lineBuilder{box: box}
	edges := []float64{span[0]}
	for _, v := range breaks {
		if n := num(v, math.NaN()); n > span[0] && n < span[1] {
			edges = append(edges, n)
		}
	}
	slices.Sort(edges)
	edges = append(slices.Compact(edges), span[1])
	var r graphResult
	limit = clampInt(limit, 8, 4096)
	get := func(t float64) probe {
		if r.samples >= limit {
			return probe{}
		}
		r.samples++
		p := evaluate(t)
		p.valid = p.valid && p.good()
		return p
	}
	gap := func() { r.uncertain++; out.join = false }
	var refine func(float64, float64, probe, probe, int)
	refine = func(l, h float64, a, b probe, depth int) {
		if r.samples+2 > limit {
			gap()
			return
		}
		mid, q := l+(h-l)*.5, .3819660112501051
		c, d := get(mid), get(l+(h-l)*q)
		if !a.valid && !b.valid && !c.valid && !d.valid {
			r.gaps++
			out.join = false
			return
		}
		valid := a.valid && b.valid && c.valid && d.valid
		if valid {
			if len(a.phases) == 0 && (max(a.x, b.x, c.x, d.x) < box[0] || min(a.x, b.x, c.x, d.x) > box[0]+box[2] || max(a.y, b.y, c.y, d.y) < box[1] || min(a.y, b.y, c.y, d.y) > box[1]+box[3]) {
				out.join = false
				return
			}
			errAt := func(p probe, t float64) float64 { return math.Hypot(p.x-a.x-(b.x-a.x)*t, p.y-a.y-(b.y-a.y)*t) }
			stable := true
			for i, v := range a.phases {
				for _, other := range [][]float64{b.phases, c.phases, d.phases} {
					if i < len(other) && math.Abs(v-other[i]) > math.Pi*.5 {
						stable = false
						break
					}
				}
				if !stable {
					break
				}
			}
			if stable && max(errAt(c, .5), errAt(d, q)) <= tolerance {
				out.add(a.vertex, b.vertex, true)
				return
			}
		}
		if depth >= 16 || mid == l || mid == h {
			if !valid {
				r.gaps++
				out.join = false
			} else {
				gap()
			}
			return
		}
		refine(l, mid, a, c, depth+1)
		refine(mid, h, c, b, depth+1)
	}
	for i := 1; i < len(edges); i++ {
		out.join = false
		from, to, n := edges[i-1], edges[i], clampInt(limit/(6*len(edges)), 1, 16)
		start, a := from, get(from)
		for j := 1; j <= n; j++ {
			if r.samples >= limit {
				gap()
				break
			}
			end := to
			if j < n {
				end = from + (to-from)*float64(j)/float64(n)
			}
			b := get(end)
			refine(start, end, a, b, 0)
			start, a = end, b
		}
	}
	r.points = out.pts
	return r
}
func clampInt(x, lo, hi int) int { return min(hi, max(lo, x)) }
