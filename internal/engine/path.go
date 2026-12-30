package engine

import (
	"math"
	"sort"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// Path keeps dense timestamped coordinates in their packed document form.
// A query allocates one output point, independent of the length of the path.
type Path struct {
	packed          *trajectory.Path
	points          []any
	distance        []float64
	timed, ordered  bool
	timeIndex, n    int
	xyIndex, zIndex int
}

func NewPath(raw any, mode string) *Path {
	p := &Path{timeIndex: -1, ordered: true}
	if q, ok := raw.(*trajectory.Path); ok {
		p.packed = q
		p.timeIndex = strings.IndexByte(q.Fields(), 't')
		p.n = q.Len()
		p.xyIndex = strings.IndexByte(q.Fields(), 'x')
		p.zIndex = strings.IndexByte(q.Fields(), 'z')
	} else {
		p.points = list(raw)
		p.n = len(p.points)
	}
	if p.n == 0 {
		return nil
	}
	if p.time(0) == 0 && p.time(p.n-1) == 1 {
		p.timed = true
		for i := 1; i < p.n; i++ {
			if !finite(p.time(i)) {
				p.timed = false
				break
			}
			if p.time(i) < p.time(i-1) {
				p.ordered = false
			}
		}
		if p.timed {
			return p
		}
	}
	if (mode == "bezier" || mode == "") && p.n >= 3 {
		// Match the 96 samples per segment used by explicit preset expansion.
		// Each table contains only the arc lengths. Evaluate the two neighboring
		// points on demand, avoiding thousands of identical intermediate maps.
		p.distance = make([]float64, 1+96*((p.n+1)/3))
	} else {
		p.distance = make([]float64, p.n)
	}
	prev := p.coord(0)
	for i := 1; i < len(p.distance); i++ {
		pt := p.coord(i)
		x, y, z := pt[0]-prev[0], pt[1]-prev[1], pt[2]-prev[2]
		p.distance[i] = p.distance[i-1] + math.Sqrt(x*x+y*y+z*z)
		prev = pt
	}
	return p
}
func (p *Path) time(i int) float64 {
	if p.packed != nil {
		if p.timeIndex < 0 {
			return math.NaN()
		}
		return p.packed.At(i, p.timeIndex)
	}
	return num(obj(p.points[i])["t"], math.NaN())
}
func lerpPoint(a, b Object, t float64) Object {
	out := Object{"x": mix(num(a["x"], 0), num(b["x"], 0), t), "y": mix(num(a["y"], 0), num(b["y"], 0), t)}
	for _, k := range []string{"z", "zoom", "perspective", "tiltX", "tiltY", "roll", "w", "h"} {
		if a[k] == nil && b[k] == nil {
			continue
		}
		x, y := num(a[k], 0), num(b[k], 0)
		if k != "z" {
			if a[k] == nil {
				x = y
			}
			if b[k] == nil {
				y = x
			}
		}
		out[k] = mix(x, y, t)
	}
	return out
}
func (p *Path) vertex(i int) Object {
	if q := p.packed; q != nil {
		fields := q.Fields()
		o := make(Object, len(fields))
		for j := range len(fields) {
			o[fields[j:j+1]] = q.At(i, j)
		}
		return o
	}
	return obj(p.points[i])
}
func (p *Path) at(i int) Object {
	if len(p.distance) == p.n || i == 0 {
		return p.vertex(i)
	}
	start := ((i - 1) / 96) * 3
	t := float64(1+(i-1)%96) / 96
	n := min(4, p.n-start)
	var pts [4]Object
	for j := range n {
		pts[j] = p.vertex(start + j)
	}
	for j := n - 1; j > 0; j-- {
		for k := range j {
			pts[k] = lerpPoint(pts[k], pts[k+1], t)
		}
	}
	return pts[0]
}

// interval is shared by object tweens and large batches of sparks. The
// latter read XY without allocating maps for each trail segment.
func (p *Path) interval(t float64) (int, int, float64) {
	t = unit(t)
	if p.timed {
		i := 1
		if p.ordered {
			i = max(1, sort.Search(p.n, func(i int) bool { return p.time(i) >= t }))
		} else if t > 0 {
			for i < p.n-1 && p.time(i) < t {
				i++
			}
		}
		return i - 1, i, unit((t - p.time(i-1)) / max(1e-7, p.time(i)-p.time(i-1)))
	}
	last := len(p.distance) - 1
	if t <= 0 || last == 0 {
		return 0, 0, 0
	}
	if t >= 1 {
		return last, last, 0
	}
	if p.distance[last] == 0 {
		return 0, last, t
	}
	target := p.distance[last] * t
	i := max(1, sort.Search(last, func(i int) bool { return p.distance[i] >= target }))
	return i - 1, i, (target - p.distance[i-1]) / max(1e-10, p.distance[i]-p.distance[i-1])
}

func (p *Path) Sample(t float64) Object {
	if p == nil {
		return nil
	}
	i, j, r := p.interval(t)
	if q := p.packed; q != nil && p.timed {
		o := Object{}
		fields := q.Fields()
		for k := range len(fields) {
			if k != p.timeIndex {
				o[fields[k:k+1]] = mix(q.At(i, k), q.At(j, k), r)
			}
		}
		return o
	}
	if p.timed {
		return lerpPoint(obj(p.points[i]), obj(p.points[j]), r)
	}
	if i == j {
		return p.at(i)
	}
	return lerpPoint(p.at(i), p.at(j), r)
}

// Read the metric coordinates without materializing a packed trajectory
// or allocating intermediate object maps for each Bezier subdivision.
func (p *Path) xyz(i int) (v [3]float64) {
	if q := p.packed; q != nil {
		v[0], v[1] = q.At(i, p.xyIndex), q.At(i, p.xyIndex+1)
		if p.zIndex >= 0 {
			v[2] = q.At(i, p.zIndex)
		}
		return
	}
	o := obj(p.points[i])
	return [3]float64{num(o["x"], 0), num(o["y"], 0), num(o["z"], 0)}
}
func (p *Path) coord(i int) [3]float64 {
	if p.timed || len(p.distance) == p.n || i == 0 {
		return p.xyz(i)
	}
	start := ((i - 1) / 96) * 3
	t := float64(1+(i-1)%96) / 96
	n := min(4, p.n-start)
	var a [4][3]float64
	for j := range n {
		a[j] = p.xyz(start + j)
	}
	for j := n - 1; j > 0; j-- {
		for k := range j {
			for d := range 3 {
				a[k][d] = mix(a[k][d], a[k+1][d], t)
			}
		}
	}
	return a[0]
}

func (p *Path) XY(t float32) (float32, float32) {
	i, j, r := p.interval(float64(t))
	a, b := p.coord(i), p.coord(j)
	return float32(mix(a[0], b[0], r)), float32(mix(a[1], b[1], r))
}

func (p *Path) Arc() ([]Object, []float64) {
	pts := make([]Object, len(p.distance))
	for i := range pts {
		pts[i] = p.at(i)
	}
	return pts, p.distance
}
