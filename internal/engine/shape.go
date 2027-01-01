package engine

import (
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

type ShapeGrip struct {
	Key string  `json:"key"`
	X   float32 `json:"x"`
	Y   float32 `json:"y"`
}
type ShapeGeometry struct {
	Ops    [][]float32  `json:"ops"`
	Insets [4]float32   `json:"insets"`
	Ports  [][2]float32 `json:"ports"`
	Grips  []ShapeGrip  `json:"grips,omitempty"`
	Open   bool         `json:"open,omitempty"`
}

func shapeOf(o Object) *ShapeGeometry {
	if o["type"] != "shape" {
		return nil
	}
	kind := str(o["shape"])
	p := obj(obj(o["x-appearance"])["geometry"])
	if p == nil && oneOf(kind, "ellipse", "circle", "hexagon", "diamond", "pill") {
		return nil
	}
	return BuildShape(kind, num(o["w"], 0), num(o["h"], 0), p)
}

// BuildShape emits local commands (move, line, quadratic, cubic, close).
// Ports stay normalized so an attached connector follows shape edits.
func BuildShape(kind string, w, h float64, p Object) *ShapeGeometry {
	if w <= 0 || h <= 0 || kind == "" {
		return nil
	}
	g := &ShapeGeometry{Ports: [][2]float32{{.5, 0}, {1, .5}, {.5, 1}, {0, .5}}}
	op := func(code float32, coords ...float64) {
		v := make([]float32, 1+len(coords))
		v[0] = code
		for i := 0; i+1 < len(coords); i += 2 {
			v[i+1], v[i+2] = float32(coords[i]*w), float32(coords[i+1]*h)
		}
		g.Ops = append(g.Ops, v)
	}
	move := func(x, y float64) { op(0, x, y) }
	line := func(x, y float64) { op(1, x, y) }
	quad := func(x, y, u, v float64) { op(2, x, y, u, v) }
	cubic := func(x, y, u, v, a, b float64) { op(3, x, y, u, v, a, b) }
	closePath := func() { op(4) }
	poly := func(coords ...float64) {
		move(coords[0], coords[1])
		for i := 2; i < len(coords); i += 2 {
			line(coords[i], coords[i+1])
		}
		closePath()
	}
	pad := func(l, t, r, b float64) {
		g.Insets = [4]float32{float32(l * w), float32(t * h), float32(r * w), float32(b * h)}
	}
	ports := func(coords ...float64) {
		g.Ports = make([][2]float32, len(coords)/2)
		for i := range g.Ports {
			g.Ports[i] = [2]float32{float32(coords[2*i]), float32(coords[2*i+1])}
		}
	}
	adjust := func(def, lo, hi float64) float64 { return clamp(num(p["adjust"], def), lo, hi) }
	grip := func(key string, x, y float64) {
		g.Grips = append(g.Grips, ShapeGrip{key, float32(x * w), float32(y * h)})
	}
	const a = .55228475
	switch kind {
	case "rectangle":
		poly(0, 0, 1, 0, 1, 1, 0, 1)
	case "roundRect", "terminator", "pill":
		r := .5
		if kind == "roundRect" {
			r = adjust(.18, 0, .5)
		}
		r *= min(w, h)
		x, y := r/w, r/h
		move(x, 0)
		line(1-x, 0)
		cubic(1-x+a*x, 0, 1, y-a*y, 1, y)
		line(1, 1-y)
		cubic(1, 1-y+a*y, 1-x+a*x, 1, 1-x, 1)
		line(x, 1)
		cubic(x-a*x, 1, 0, 1-y+a*y, 0, 1-y)
		line(0, y)
		cubic(0, y-a*y, x-a*x, 0, x, 0)
		closePath()
		pad(x*.3, y*.3, x*.3, y*.3)
		if kind == "roundRect" {
			grip("radius", x, 0)
		}
	case "ellipse", "circle":
		v := a / 2
		move(.5, 0)
		cubic(.5+v, 0, 1, .5-v, 1, .5)
		cubic(1, .5+v, .5+v, 1, .5, 1)
		cubic(.5-v, 1, 0, .5+v, 0, .5)
		cubic(0, .5-v, .5-v, 0, .5, 0)
		closePath()
		pad(.15, .15, .15, .15)
	case "triangle":
		poly(.5, 0, 1, 1, 0, 1)
		pad(.25, .5, .25, .03)
		ports(.5, 0, .75, .5, .5, 1, .25, .5)
	case "rightTriangle":
		poly(0, 0, 1, 1, 0, 1)
		pad(.03, .5, .5, .03)
		ports(0, 0, .5, .5, .5, 1, 0, .5)
	case "decision", "diamond":
		poly(.5, 0, 1, .5, .5, 1, 0, .5)
		pad(.25, .25, .25, .25)
	case "parallelogram", "trapezoid":
		x, z := adjust(.19, 0, .45), 0.
		if kind == "trapezoid" {
			z = x
		}
		poly(x, 0, 1-z, 0, 1-x+z, 1, 0, 1)
		pad(x, 0, x, 0)
		grip("slant", x, 0)
		ports(.5+(x-z)/2, 0, 1-x/2, .5, .5-(x-z)/2, 1, x/2, .5)
	case "pentagon":
		poly(.5, 0, 1, .382, .809, 1, .191, 1, 0, .382)
		pad(.2, .26, .2, .035)
		ports(.5, 0, 1, .382, .5, 1, 0, .382)
	case "hexagon":
		x := adjust(.25, .025, .48)
		poly(x, 0, 1-x, 0, 1, .5, 1-x, 1, x, 1, 0, .5)
		pad(x*.85, .075, x*.85, .075)
		grip("slant", x, 0)
	case "star":
		d := adjust(.46, .14, .95)
		var pts [10]Point
		for i := range pts {
			r := 1.
			if i%2 == 1 {
				r = d
			}
			sin, cos := math.Sincos(float64(i) * math.Pi / 5)
			pt := Point{.5 + .52573111*r*sin, (1 - r*cos) / 1.80901699}
			pts[i] = pt
			if i == 0 {
				move(pt[0], pt[1])
			} else {
				line(pt[0], pt[1])
			}
		}
		closePath()
		grip("inner", pts[5][0], pts[5][1])
		pad(.5-.32*d, .5528-.32*d, .5-.32*d, .4472-.32*d)
		g.Ports = nil
		for _, i := range []int{0, 2, 5, 8, 4, 6} {
			g.Ports = append(g.Ports, [2]float32{float32(pts[i][0]), float32(pts[i][1])})
		}
	case "blockArrow", "blockBoth":
		y, l := adjust(.27, .035, .46), 0.
		if kind == "blockBoth" {
			l = .26
		}
		move(l, y)
		line(.72, y)
		line(.72, 0)
		line(1, .5)
		line(.72, 1)
		line(.72, 1-y)
		line(l, 1-y)
		if l > 0 {
			line(l, 1)
			line(0, .5)
			line(l, 0)
		}
		closePath()
		pad(l+.02, y, .28, y)
		grip("shaft", .45, y)
		ports(.5, y, 1, .5, .5, 1-y, 0, .5)
	case "bubble", "callout":
		x, y, r := unit(num(p["tailX"], .15)), unit(num(p["tailY"], 1)), 0.
		if kind == "bubble" {
			r = .11
		}
		move(r, 0)
		line(1-r, 0)
		quad(1, 0, 1, r)
		line(1, .76-r)
		quad(1, .76, 1-r, .76)
		mid := clamp(.25+x*.5, .26, .74)
		line(mid+.09, .76)
		line(x, y)
		line(mid-.09, .76)
		line(r, .76)
		quad(0, .76, 0, .76-r)
		line(0, r)
		quad(0, 0, r, 0)
		closePath()
		grip("tail", x, y)
		pad(.04, .04, .04, .28)
		ports(.5, 0, 1, .38, x, y, 0, .38)
	case "brace":
		move(.86, 0)
		cubic(.16, 0, .95, .5, .08, .5)
		cubic(.95, .5, .16, 1, .86, 1)
		g.Open = true
		pad(.76, .12, .02, .12)
		ports(.86, 0, .86, 1, .08, .5)
	case "process":
		poly(0, 0, 1, 0, 1, 1, 0, 1)
		move(.09, 0)
		line(.09, 1)
		move(.91, 0)
		line(.91, 1)
		pad(.11, .02, .11, .02)
	case "document":
		move(0, 0)
		line(1, 0)
		line(1, .82)
		cubic(.62, .53, .45, 1.18, 0, .9)
		closePath()
		pad(.03, .03, .03, .27)
		g.Ports[2][1] = .86
	case "storage":
		move(0, .145)
		cubic(0, -.04833, 1, -.04833, 1, .145)
		line(1, .855)
		cubic(1, 1.04833, 0, 1.04833, 0, .855)
		closePath()
		move(0, .145)
		cubic(0, .33833, 1, .33833, 1, .145)
		pad(.03, .31, .03, .145)
	case "polyline", "freeform":
		if path, ok := p["points"].(*trajectory.Path); ok && path.Fields() == "xy" && path.Len() >= 2 && !truth(p["generated"]) {
			setLineVertices(g, path, w, h, truth(p["closed"]))
			return g
		}
		if pts, ok := p["points"].(generatedPoints); ok && len(pts) >= 2 && truth(p["generated"]) {
			pts.outline(g, w, h, truth(p["closed"]))
			return g
		}
		pts := list(p["points"])
		if len(pts) < 2 {
			if kind == "polyline" {
				pts = []any{Object{"x": 0, "y": .85}, Object{"x": .26, "y": .19}, Object{"x": .65, "y": .78}, Object{"x": 1, "y": .15}}
			} else {
				pts = []any{Object{"x": 0, "y": .85, "outX": .07, "outY": .15}, Object{"x": .48, "y": .5, "inX": .32, "inY": 0, "outX": .65, "outY": 1}, Object{"x": 1, "y": .15, "inX": .9, "inY": .8}}
			}
		}
		g.Ports = nil
		segment := func(a, b Object) {
			x, y := num(b["x"], 0), num(b["y"], 0)
			if a["outX"] != nil || b["inX"] != nil {
				cubic(num(a["outX"], num(a["x"], 0)), num(a["outY"], num(a["y"], 0)), num(b["inX"], x), num(b["inY"], y), x, y)
			} else {
				line(x, y)
			}
		}
		var first, prev Object
		for i, raw := range pts {
			pt := obj(raw)
			x, y := num(pt["x"], 0), num(pt["y"], 0)
			if !truth(p["generated"]) || i == 0 || i == len(pts)-1 {
				g.Ports = append(g.Ports, [2]float32{float32(x), float32(y)})
			}
			if i == 0 || truth(pt["move"]) || truth(prev["close"]) {
				first = pt
				move(x, y)
			} else {
				segment(prev, pt)
			}
			if truth(pt["close"]) || i == len(pts)-1 || truth(obj(pts[i+1])["move"]) {
				if truth(pt["close"]) || truth(p["closed"]) {
					if pt["outX"] != nil || first["inX"] != nil {
						segment(pt, first)
					}
					closePath()
				} else {
					g.Open = true
				}
			}
			prev = pt
		}
		return g
	default:
		return nil
	}
	for k, key := range []string{"mirrorX", "mirrorY"} {
		if p[key] != true {
			continue
		}
		size := float32(w)
		if k == 1 {
			size = float32(h)
		}
		for _, op := range g.Ops {
			for j := k + 1; j < len(op); j += 2 {
				op[j] = size - op[j]
			}
		}
		for i := range g.Ports {
			g.Ports[i][k] = 1 - g.Ports[i][k]
		}
		for i := range g.Grips {
			if k == 0 {
				g.Grips[i].X = size - g.Grips[i].X
			} else {
				g.Grips[i].Y = size - g.Grips[i].Y
			}
		}
		g.Insets[k], g.Insets[k+2] = g.Insets[k+2], g.Insets[k]
	}
	return g
}

func (g *ShapeGeometry) port(index int) (Point, bool) {
	if g == nil {
		return Point{}, false
	}
	if index < 0 {
		index = len(g.Ports) - 1
	}
	if index < 0 || index >= len(g.Ports) {
		return Point{}, false
	}
	pt := g.Ports[index]
	return Point{float64(pt[0]), float64(pt[1])}, true
}

// setLineVertices writes a standalone geometry or a reserved frame slot.
// Neither the operation slices nor the ports refer to the source points.
func setLineVertices(g *ShapeGeometry, path *trajectory.Path, w, h float64, closed bool) {
	n := path.Len()
	if len(g.Ports) != n || len(g.Ops) < n {
		g.Ops = make([][]float32, n, n+1)
		g.Ports = make([][2]float32, n)
		xy := make([]float32, 3*n)
		for i := range n {
			g.Ops[i] = xy[3*i : 3*i+3 : 3*i+3]
		}
	}
	for i := range n {
		x, y := path.At(i, 0), path.At(i, 1)
		g.Ports[i] = [2]float32{float32(x), float32(y)}
		line := g.Ops[i]
		line[0], line[1], line[2] = 1, float32(x*w), float32(y*h)
	}
	g.Ops[0][0] = 0
	g.Open = !closed
	if closed {
		if len(g.Ops) == n {
			g.Ops = append(g.Ops, []float32{4})
		}
	} else {
		g.Ops = g.Ops[:n]
	}
}
