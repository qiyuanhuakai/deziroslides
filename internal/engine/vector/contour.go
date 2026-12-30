package vector

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Point is a fraction of the SVG viewport, after applying nested transforms.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (p Point) add(q Point) Point                { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) sub(q Point) Point                { return Point{p.X - q.X, p.Y - q.Y} }
func (p Point) scale(k float64) Point            { return Point{p.X * k, p.Y * k} }
func (p Point) length() float64                  { return math.Hypot(p.X, p.Y) }
func (p Point) between(q Point, t float64) Point { return p.add(q.sub(p).scale(t)) }
func (p Point) finite(limit float64) bool        { return math.Abs(p.X) <= limit && math.Abs(p.Y) <= limit }

type contour struct {
	pts    []Point
	closed bool
}

var scalar = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

type coordinates struct {
	rest string
	bad  bool
}

func (c *coordinates) more() bool {
	c.rest = strings.TrimLeft(c.rest, " ,\r\t\n")
	return !c.bad && len(c.rest) > 0
}
func (c *coordinates) number() float64 {
	c.more()
	word := scalar.FindString(c.rest)
	if word == "" || len(word) > 48 {
		c.bad = true
		return 0
	}
	c.rest = c.rest[len(word):]
	v, e := strconv.ParseFloat(word, 64)
	if e != nil || math.Abs(v) > 1e7 {
		c.bad = true
		return 0
	}
	return v
}
func (c *coordinates) flag() bool {
	if !c.more() || c.rest[0] != '0' && c.rest[0] != '1' {
		c.bad = true
		return false
	}
	v := c.rest[0] == '1'
	c.rest = c.rest[1:]
	return v
}
func (c *coordinates) point(base Point) Point {
	return base.add(Point{c.number(), c.number()})
}

// SVG arcs use an endpoint representation. Rotate into the ellipse frame,
// expand radii as necessary, then choose the center for the two arc flags.
func arcPoints(a, b Point, rx, ry, angle float64, large, sweep bool) []Point {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx < 1e-7 || ry < 1e-7 || a == b {
		return []Point{b}
	}
	sn, cs := math.Sincos(angle * math.Pi / 180)
	d := a.sub(b).scale(.5)
	x, y := (cs*d.X+sn*d.Y)/rx, (-sn*d.X+cs*d.Y)/ry
	k := math.Hypot(x, y)
	if k < 1e-10 {
		return []Point{b}
	}
	if k > 1 {
		rx *= k
		ry *= k
		x /= k
		y /= k
		k = 1
	}
	f := math.Sqrt(max(0, 1-k*k)) / k
	if large == sweep {
		f = -f
	}
	cx, cy := y*f, -x*f
	start := math.Atan2(y-cy, x-cx)
	extent := math.Atan2(-y-cy, -x-cx) - start
	if sweep && extent < 0 {
		extent += 2 * math.Pi
	}
	if !sweep && extent > 0 {
		extent -= 2 * math.Pi
	}
	count := max(2, int(math.Ceil(math.Abs(extent)*48/math.Pi)))
	mid := a.between(b, .5)
	pts := make([]Point, 0, count)
	for j := 1; j < count; j++ {
		v, u := math.Sincos(start + extent*float64(j)/float64(count))
		px, py := (u+cx)*rx, (v+cy)*ry
		pts = append(pts, mid.add(Point{px*cs - py*sn, px*sn + py*cs}))
	}
	return append(pts, b)
}
func readContours(d string) []contour {
	c := coordinates{rest: d}
	var out []contour
	var active []Point
	var cur, ctrl Point
	var op, prev byte
	count := 0
	finish := func(closed bool) {
		if len(active) > 1 {
			out = append(out, contour{active, closed})
		}
		active = nil
	}
	for c.more() {
		ch := c.rest[0]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
			op = ch
			c.rest = c.rest[1:]
		}
		if op == 0 {
			return nil
		}
		base := Point{}
		kind := op
		if kind >= 'a' {
			kind -= 'a' - 'A'
			base = cur
		}
		if prev == 0 && kind != 'M' {
			return nil
		}
		if len(active) == 0 && kind != 'M' {
			active = append(active, cur)
		}
		n := len(active)
		switch kind {
		case 'M':
			finish(false)
			n = 0
			cur = c.point(base)
			active = append(active, cur)
			if op == 'm' {
				op = 'l'
			} else {
				op = 'L'
			}
		case 'L', 'H', 'V':
			switch kind {
			case 'L':
				cur = c.point(base)
			case 'H':
				cur.X = base.X + c.number()
			case 'V':
				cur.Y = base.Y + c.number()
			}
			active = append(active, cur)
		case 'Q', 'T', 'C', 'S':
			cubic := kind == 'C' || kind == 'S'
			u := cur
			if kind == 'C' || kind == 'Q' {
				u = c.point(base)
			} else if (cubic && (prev == 'C' || prev == 'S')) || (!cubic && (prev == 'Q' || prev == 'T')) {
				u = cur.scale(2).sub(ctrl)
			}
			v := u
			if cubic {
				v = c.point(base)
			}
			end := c.point(base)
			ctrl = v
			steps := int(min(80, max(6, math.Ceil(math.Sqrt((u.sub(cur).length()+v.sub(u).length()+end.sub(v).length())*2)))))
			for j := 1; j <= steps; j++ {
				t := float64(j) / float64(steps)
				p, q := cur.between(u, t), v.between(end, t)
				if cubic {
					mid := u.between(v, t)
					p, q = p.between(mid, t), mid.between(q, t)
				}
				active = append(active, p.between(q, t))
			}
			cur = end
		case 'A':
			rx, ry, angle := c.number(), c.number(), c.number()
			large, sweep := c.flag(), c.flag()
			end := c.point(base)
			active = append(active, arcPoints(cur, end, rx, ry, angle, large, sweep)...)
			cur = end
		case 'Z':
			cur = active[0]
			finish(true)
			op = 0
			n = 0
		default:
			return nil
		}
		prev = kind
		count += len(active) - n
		if c.bad || len(out) > 128 || count > 32768 || !cur.finite(1e8) {
			return nil
		}
	}
	finish(false)
	return out
}

// Equally spaced samples let a curve match a polygon independently of how
// many control points its author chose. Closed contours also need a common
// orientation and seam, or the entire shape can turn inside out.
const matchSamples = 96

func (c contour) samples() []Point {
	pts := c.pts
	if len(pts) < 2 {
		return nil
	}
	n := len(pts)
	if c.closed {
		n++
	}
	d := make([]float64, n)
	for i := 1; i < n; i++ {
		d[i] = d[i-1] + pts[i%len(pts)].sub(pts[i-1]).length()
	}
	if d[n-1] < 1e-10 {
		return nil
	}
	end := matchSamples - 1
	if c.closed {
		end++
	}
	out := make([]Point, matchSamples)
	j := 1
	for i := range out {
		x := d[n-1] * float64(i) / float64(end)
		for j < n-1 && d[j] < x {
			j++
		}
		out[i] = pts[j-1].between(pts[j%len(pts)], (x-d[j-1])/max(1e-12, d[j]-d[j-1]))
	}
	return out
}
func winding(pts []Point) float64 {
	area := 0.0
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		area += p.X*q.Y - q.X*p.Y
	}
	return area
}
func alignContour(a, b contour) ([]Point, []Point) {
	if a.closed != b.closed {
		return nil, nil
	}
	src, dst := a.samples(), b.samples()
	if len(src) == 0 || len(dst) == 0 {
		return nil, nil
	}
	if !a.closed {
		return src, dst
	}
	if winding(src)*winding(dst) < 0 {
		for i, j := 0, len(dst)-1; i < j; i, j = i+1, j-1 {
			dst[i], dst[j] = dst[j], dst[i]
		}
	}
	seam, best := 0, math.Inf(1)
	for k := range dst {
		cost := 0.0
		for j := 0; j < len(src); j += 3 {
			delta := src[j].sub(dst[(j+k)%len(dst)])
			cost += delta.X*delta.X + delta.Y*delta.Y
		}
		if cost < best {
			seam, best = k, cost
		}
	}
	return src, append(dst[seam:], dst[:seam]...)
}
