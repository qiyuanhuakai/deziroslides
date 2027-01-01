package engine

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var errDiagram = errors.New("INVALID_DIAGRAM")
var errUndefinedPoint = errors.New("UNDEFINED_POINT")
var errDiagramLimit = errors.New("DIAGRAM_LIMIT")
var slotPattern = regexp.MustCompile(`\{\{([a-zA-Z_][a-zA-Z_0-9]*)\}\}`)

type diagram struct {
	graph     Object
	box       Box
	x, y      domain
	basis     [4]float64
	items     map[string]Object
	cache     map[string]vertex
	visiting  map[string]bool
	context   Context
	remaining *int
	scale     float64
	issues    *[]string
	warning   bool
}

func (g *diagram) warn(message, id string) {
	g.warning = true
	*g.issues = append(*g.issues, message+" "+str(g.graph["id"])+"/"+id)
}
func (g *diagram) value(expr, coordinate any, item Object, phases *[]float64) (float64, error) {
	ctx := g.context
	ctx.Input = nil
	ctx.Phases = phases
	ctx.MemberIndex = num(item["memberIndex"], 0)
	v, err := evaluateAt(expr, ctx, coordinate)
	if err != nil {
		return 0, err
	}
	if !number(v) {
		return 0, errors.New("INVALID_NUMBER")
	}
	return num(v, 0), nil
}
func (g *diagram) curve(item Object, t float64, phases *[]float64) (vertex, error) {
	if item == nil || !finite(t) {
		return vertex{}, errUndefinedPoint
	}
	span := graphRange(item["domain"], g.x)
	if t < span[0] || t > span[1] || hasBreak(item, t, t) {
		return vertex{}, errUndefinedPoint
	}
	input := any(t)
	var err error
	x, expr := t, item["expr"]
	switch item["kind"] {
	case "parametric":
		x, err = g.value(item["x"], input, item, phases)
		if err != nil {
			return vertex{}, err
		}
		expr = item["y"]
	case "curve":
	default:
		return vertex{}, errDiagram
	}
	y, err := g.value(expr, input, item, phases)
	return xy(x, y), err
}
func hasBreak(item Object, lo, hi float64) bool {
	for _, v := range list(item["breaks"]) {
		if t := num(v, math.NaN()); lo <= t && t <= hi {
			return true
		}
	}
	return false
}
func (g *diagram) intersect(item Object) (vertex, error) {
	a, b := g.items[str(item["curveId"])], g.items[str(item["otherId"])]
	span := graphRange(item["interval"], g.x)
	lo, hi := span[0], span[1]
	if hasBreak(a, lo, hi) || hasBreak(b, lo, hi) {
		return vertex{}, errUndefinedPoint
	}
	f := func(x float64) (float64, error) {
		p, err := g.curve(a, x, nil)
		if err != nil {
			return 0, err
		}
		q, err := g.curve(b, x, nil)
		return p.y - q.y, err
	}
	fl, err := f(lo)
	if err != nil {
		return vertex{}, err
	}
	fh, err := f(hi)
	if err != nil {
		return vertex{}, err
	}
	if fl*fh > 0 {
		return vertex{}, errors.New("NO_INTERSECTION")
	}
	for range 52 {
		m := (lo + hi) / 2
		fm, err := f(m)
		if err != nil {
			return vertex{}, err
		}
		if fl*fm <= 0 {
			hi, fh = m, fm
		} else {
			lo, fl = m, fm
		}
	}
	x := hi
	if math.Abs(fl) < math.Abs(fh) {
		x = lo
	}
	v, err := f(x)
	if err != nil {
		return vertex{}, err
	}
	if math.Abs(v) > 1e-6 {
		return vertex{}, errors.New("NO_INTERSECTION")
	}
	return g.curve(a, x, nil)
}
func (g *diagram) point(id string) (vertex, error) {
	if p, ok := g.cache[id]; ok {
		return p, nil
	}
	if len(g.visiting) >= 32 || g.visiting[id] {
		return vertex{}, errors.New("BINDING_CYCLE")
	}
	g.visiting[id] = true
	defer delete(g.visiting, id)
	item := g.items[id]
	var p vertex
	var err error
	switch {
	case item == nil:
		return vertex{}, errors.New("DANGLING_POINT")
	case item["kind"] == "intersection":
		p, err = g.intersect(item)
	case truth(item["curveId"]):
		var t float64
		t, err = g.value(or(item["t"], item["x"]), nil, item, nil)
		if err == nil {
			p, err = g.curve(g.items[str(item["curveId"])], t, nil)
		}
	default:
		p.x, err = g.value(item["x"], nil, item, nil)
		if err == nil {
			p.y, err = g.value(item["y"], nil, item, nil)
		}
	}
	if err == nil {
		g.cache[id] = p
	}
	return p, err
}

type mapping func(x, y float64) vertex

func (g *diagram) mapper(item Object) mapping {
	return func(x, y float64) vertex {
		m, b := g.basis, g.box
		if item["transform"] != false {
			x, y = m[0]*x+m[1]*y, m[2]*x+m[3]*y
		}
		return xy(b[0]+(x-g.x[0])/(g.x[1]-g.x[0])*b[2], b[1]+(g.y[1]-y)/(g.y[1]-g.y[0])*b[3])
	}
}
func (g *diagram) inside(p vertex) bool {
	b := g.box
	return p.x >= b[0] && p.x <= b[0]+b[2] && p.y >= b[1] && p.y <= b[1]+b[3]
}
func (g *diagram) lines(item Object, project mapping) ([]vertex, error) {
	b := lineBuilder{box: g.box}
	grid := item["kind"] == "grid"
	if !grid {
		b.add(project(g.x[0], 0), project(g.x[1], 0), false)
		b.add(project(0, g.y[0]), project(0, g.y[1]), false)
	}
	for dim, span := range [2]domain{g.x, g.y} {
		step := num(item[[]string{"xStep", "yStep"}[dim]], 1)
		count := (span[1] - span[0]) / step
		if !finite(step) || step <= 0 || !finite(count) || count > 200 {
			return nil, errDiagramLimit
		}
		start := math.Ceil(span[0] / step)
		for i := 0; i <= int(math.Ceil(count)); i++ {
			n := (start + float64(i)) * step
			if n > span[1]+1e-12 {
				break
			}
			if !grid && n == 0 {
				continue
			}
			switch {
			case grid && dim == 1:
				b.add(project(g.x[0], n), project(g.x[1], n), false)
			case grid:
				b.add(project(n, g.y[0]), project(n, g.y[1]), false)
			case dim == 1:
				p := project(0, n)
				b.add(xy(p.x-5, p.y), xy(p.x+5, p.y), false)
			default:
				p := project(n, 0)
				b.add(xy(p.x, p.y-5), xy(p.x, p.y+5), false)
			}
		}
	}
	return b.pts, nil
}
func (g *diagram) plot(item Object, project mapping) ([]vertex, error) {
	source := item
	if item["kind"] == "area" {
		source = g.items[str(item["curveId"])]
	}
	limit := min(*g.remaining, int(num(item["samples"], 2048)))
	if limit < 8 {
		return nil, errDiagramLimit
	}
	var problem error
	result := sampleGraph(graphRange(or(item["domain"], source["domain"]), g.x), list(source["breaks"]), g.box, func(t float64) probe {
		if problem != nil {
			return probe{}
		}
		var phases []float64
		p, err := g.curve(source, t, &phases)
		if err != nil {
			if !oneOf(err.Error(), "UNDEFINED_POINT", "INVALID_VALUE", "DIVIDE_BY_ZERO", "INVALID_NUMBER") {
				problem = err
			}
			return probe{}
		}
		return probe{project(p.x, p.y), phases, true}
	}, num(item["errorPx"], .65)/g.scale, limit)
	*g.remaining -= result.samples
	if problem != nil {
		return nil, problem
	}
	if result.uncertain > 0 {
		g.warn("UNCERTAIN_SEGMENT", str(item["id"]))
	}
	if item["kind"] != "area" {
		return result.points, nil
	}
	var polygon []vertex
	var first, last vertex
	baseline := clamp(project(0, num(item["baseline"], 0)).y, g.box[1], g.box[1]+g.box[3])
	finish := func() {
		if len(polygon) > 0 {
			polygon = append(polygon, xy(last.x, baseline), vertex{x: first.x, y: baseline, close: true})
		}
	}
	for _, p := range result.points {
		if p.move {
			finish()
			first = p
		}
		polygon = append(polygon, p)
		last = p
	}
	finish()
	return polygon, nil
}
func (g *diagram) segment(item Object, project mapping) ([]vertex, error) {
	b := lineBuilder{box: g.box}
	var p, q vertex
	if item["kind"] == "tangent" || item["kind"] == "secant" {
		f := g.items[str(item["curveId"])]
		x, err := g.value(item["x"], nil, item, nil)
		if err != nil {
			return nil, err
		}
		dx := (g.x[1] - g.x[0]) * 1e-5
		left := x - dx
		if item["kind"] == "secant" {
			dx, err = g.value(item["delta"], nil, item, nil)
			if err != nil {
				return nil, err
			}
			left = x
		}
		right := x + dx
		if math.Abs(right-left) < 1e-12 || hasBreak(f, min(left, right), max(left, right)) {
			return nil, errUndefinedPoint
		}
		a, err := g.curve(f, right, nil)
		if err != nil {
			return nil, err
		}
		c, err := g.curve(f, left, nil)
		if err != nil {
			return nil, err
		}
		pt, err := g.curve(f, x, nil)
		if err != nil {
			return nil, err
		}
		slope := (a.y - c.y) / (right - left)
		p, q = project(g.x[0], pt.y+(g.x[0]-x)*slope), project(g.x[1], pt.y+(g.x[1]-x)*slope)
	} else {
		x, err := g.value(or(item["startX"], 0.), nil, item, nil)
		if err != nil {
			return nil, err
		}
		y, err := g.value(or(item["startY"], 0.), nil, item, nil)
		if err != nil {
			return nil, err
		}
		end, err := g.point(str(item["id"]))
		if err != nil {
			return nil, err
		}
		p, q = project(x, y), project(end.x, end.y)
	}
	b.add(p, q, false)
	if item["kind"] == "vector" && g.inside(q) && math.Hypot(p.x-q.x, p.y-q.y) > 1e-6 {
		angle := math.Atan2(q.y-p.y, q.x-p.x)
		for _, d := range []float64{-.47, .47} {
			b.add(q, xy(q.x-math.Cos(angle+d)*14, q.y-math.Sin(angle+d)*14), false)
		}
	}
	return b.pts, nil
}

func (g *diagram) readout(item, node Object, project mapping) (Object, error) {
	field := "content"
	if node["x-kind"] == "equation" {
		field = "x-source"
	} else if node["type"] == "shape" {
		field = "text"
	}
	s := text(or(item["template"], node[field]))
	vars := map[string]string{}
	for _, row := range list(item["slots"]) {
		slot := obj(row)
		value, err := g.value(slot["expr"], nil, item, nil)
		if err != nil {
			return nil, err
		}
		v := strconv.FormatFloat(value, 'f', clampInt(int(num(slot["digits"], 2)), 0, 100), 64)
		if strings.HasPrefix(v, "-0") && strings.Trim(v[1:], "0.") == "" {
			v = v[1:]
		}
		vars[str(slot["name"])] = v
	}
	var problem error
	s = slotPattern.ReplaceAllStringFunc(s, func(slot string) string {
		k := slot[2 : len(slot)-2]
		v, ok := vars[k]
		if !ok {
			problem = errors.New("DANGLING_SLOT")
		}
		return v
	})
	if problem != nil {
		return nil, problem
	}
	if tooLong(s) {
		return nil, errors.New("EXPRESSION_LIMIT")
	}
	delta := Object{field: s}
	if truth(item["anchorId"]) {
		pos, err := g.point(str(item["anchorId"]))
		if err != nil {
			return nil, err
		}
		pt := project(pos.x, pos.y)
		if !g.inside(pt) {
			return Object{"visible": false}, nil
		}
		delta["x"], delta["y"] = pt.x+num(item["offsetX"], 10), pt.y+num(item["offsetY"], -36)
	}
	return delta, nil
}

func (g *diagram) draw(item, node Object) (Object, error) {
	project := g.mapper(item)
	var pts []vertex
	var err error
	switch item["kind"] {
	case "axes", "grid":
		pts, err = g.lines(item, project)
	case "curve", "parametric", "area":
		pts, err = g.plot(item, project)
	case "point", "intersection":
		q, err := g.point(str(item["id"]))
		if err != nil {
			return nil, err
		}
		pt := project(q.x, q.y)
		if !g.inside(pt) {
			return Object{"visible": false}, nil
		}
		return Object{"x": pt.x - num(node["w"], 0)/2, "y": pt.y - num(node["h"], 0)/2}, nil
	case "vector", "segment", "tangent", "secant":
		pts, err = g.segment(item, project)
	case "readout":
		return g.readout(item, node, project)
	default:
		return nil, errDiagram
	}
	if err != nil {
		return nil, err
	}
	if len(pts) < 2 {
		return Object{"visible": false}, nil
	}
	delta := Object{"x": g.box[0], "y": g.box[1], "w": g.box[2], "h": g.box[3], "shape": "polyline"}
	geometry := Object{"generated": true, "closed": item["kind"] == "area", "points": localPoints(delta, pts)}
	delta["x-appearance"] = merge(obj(node["x-appearance"]), Object{"geometry": geometry})
	return delta, nil
}
func diagramState(s State, rows []any, ctx Context, issues *[]string, scale float64) State {
	if len(rows) == 0 {
		return s
	}
	next := fork(s)
	remaining, budget := 16384, 350000
	ctx.Budget = &budget
	for _, raw := range rows {
		graph := obj(raw)
		frame := s.Elements[str(graph["frameId"])]
		b := Box{num(frame["x"], 0), num(frame["y"], 0), num(frame["w"], 1), num(frame["h"], 1)}
		g := diagram{graph: graph, box: b, x: graphRange(graph["xRange"], domain{-1, 1}), y: graphRange(graph["yRange"], domain{-1, 1}), basis: [4]float64{1, 0, 0, 1},
			items: map[string]Object{}, cache: map[string]vertex{}, visiting: map[string]bool{}, context: ctx, remaining: &remaining, scale: clamp(scale*num(s.Camera["zoom"], 1), .01, 100), issues: issues}
		g.context.Point = func(id, axis string) (float64, error) {
			p, err := g.point(id)
			if axis == "x" {
				return p.x, err
			}
			return p.y, err
		}
		items := list(graph["items"])
		for _, row := range items {
			item := obj(row)
			g.items[str(item["id"])] = item
		}
		if truth(graph["frameId"]) && (frame == nil || b[2] <= 0 || b[3] <= 0) {
			g.warn("INVALID_FRAME", "frame")
		} else if basis := list(graph["matrix"]); len(basis) == 4 {
			for i, expr := range basis {
				value, err := g.value(expr, nil, nil, nil)
				if err != nil {
					g.warn(err.Error(), "frame")
					break
				}
				g.basis[i] = value
			}
		}
		invalid := g.warning
		for _, row := range items {
			item := obj(row)
			id := str(item["targetId"])
			node := s.Elements[id]
			if node == nil {
				continue
			}
			if invalid {
				patch(next, id, Object{"visible": false})
				continue
			}
			delta, err := g.draw(item, node)
			if err != nil {
				g.warn(err.Error(), str(item["id"]))
				delta = Object{"visible": false}
			}
			patch(next, id, delta)
		}
		if id := str(graph["warningId"]); id != "" {
			patch(next, id, Object{"visible": g.warning})
		}
	}
	return next
}
