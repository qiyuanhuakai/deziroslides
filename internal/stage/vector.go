package stage

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Only traceable primitives are converted. Text, gradients, clips and
// references keep their original full-color SVG in a layered transition.
type vectorStyle struct {
	fill, stroke                            s.Color
	weight, opacity, fillAlpha, strokeAlpha float32
	rule                                    ui.FillRule
	matrix                                  [6]float64
}
type vectorShape struct {
	vectorStyle
	loops []contour
}
type vectorPair struct{ left, right *vectorShape }
type vectorBlend struct {
	left, right []vec
	closed      bool
}

func svgNumbers(raw string, limit int) []float64 {
	it := coordinates{rest: raw}
	var args []float64
	for it.more() {
		if len(args) >= limit {
			return nil
		}
		args = append(args, it.number())
	}
	if it.bad {
		return nil
	}
	return args
}
func svgUnit(value string, d float64) float64 {
	if value == "" {
		return d
	}
	a := svgNumbers(strings.TrimSuffix(strings.TrimSpace(value), "px"), 1)
	if len(a) == 1 {
		return a[0]
	}
	return math.NaN()
}
func product(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[2]*b[1], a[1]*b[0] + a[3]*b[1],
		a[0]*b[2] + a[2]*b[3], a[1]*b[2] + a[3]*b[3],
		a[0]*b[4] + a[2]*b[5] + a[4], a[1]*b[4] + a[3]*b[5] + a[5],
	}
}
func (v *vectorStyle) transform(raw string) bool {
	for raw != "" {
		op, tail, ok := strings.Cut(raw, "(")
		if !ok {
			return false
		}
		data, rest, ok := strings.Cut(tail, ")")
		if !ok {
			return false
		}
		args := svgNumbers(data, 6)
		n := len(args)
		m := [6]float64{1, 0, 0, 1, 0, 0}
		op = strings.TrimSpace(op)
		switch {
		case op == "matrix" && n == 6:
			copy(m[:], args)
		case op == "translate" && (n == 1 || n == 2):
			m[4] = args[0]
			if n == 2 {
				m[5] = args[1]
			}
		case op == "scale" && (n == 1 || n == 2):
			m[0], m[3] = args[0], args[n-1]
		case op == "rotate" && (n == 1 || n == 3):
			sn, cs := math.Sincos(args[0] * math.Pi / 180)
			m = [6]float64{cs, sn, -sn, cs, 0, 0}
			if n == 3 {
				x, y := args[1], args[2]
				m[4], m[5] = x*(1-cs)+y*sn, y*(1-cs)-x*sn
			}
		case op == "skewX" && n == 1:
			m[2] = math.Tan(args[0] * math.Pi / 180)
		case op == "skewY" && n == 1:
			m[1] = math.Tan(args[0] * math.Pi / 180)
		default:
			return false
		}
		v.matrix = product(v.matrix, m)
		raw = strings.Trim(rest, " ,\t\n\r")
	}
	return true
}
func (v *vectorStyle) apply(a map[string]string) bool {
	for key, value := range a {
		switch key {
		case "fill", "stroke":
			if value == "inherit" {
				continue
			}
			paint, valid := paintColor(value)
			if !valid || value == "currentColor" {
				return false
			}
			if key == "fill" {
				v.fill = paint
			} else {
				v.stroke = paint
			}
		case "fill-rule":
			v.rule = ui.NonZero
			if value == "evenodd" {
				v.rule = ui.EvenOdd
			}
		case "opacity", "fill-opacity", "stroke-opacity", "stroke-width":
			q := float32(svgUnit(value, 1))
			if !(q >= 0 && q <= 100) {
				return false
			}
			switch key {
			case "stroke-width":
				v.weight = q
			case "fill-opacity":
				v.fillAlpha = clamp(q)
			case "stroke-opacity":
				v.strokeAlpha = clamp(q)
			default:
				v.opacity *= clamp(q)
			}
		case "transform":
			if !v.transform(value) {
				return false
			}
		case "clip-path", "mask", "vector-effect", "marker-start", "marker-mid", "marker-end", "stroke-dasharray":
			return false
		}
	}
	return true
}

func primitive(kind string, a map[string]string) []contour {
	q := func(key string) float64 { return svgUnit(a[key], 0) }
	var pts []vec
	switch kind {
	case "path":
		return readContours(a["d"])
	case "polygon", "polyline":
		xy := svgNumbers(a["points"], 65536)
		if len(xy) < 4 || len(xy)%2 != 0 {
			return nil
		}
		for i := 0; i < len(xy); i += 2 {
			pts = append(pts, vec{xy[i], xy[i+1]})
		}
	case "line":
		pts = []vec{{q("x1"), q("y1")}, {q("x2"), q("y2")}}
	case "circle", "ellipse":
		x, y, rx, ry := q("cx"), q("cy"), q("rx"), q("ry")
		if kind == "circle" {
			rx, ry = q("r"), q("r")
		}
		if rx <= 0 || ry <= 0 {
			return nil
		}
		for i := range matchSamples {
			sn, cs := math.Sincos(float64(i) * 2 * math.Pi / matchSamples)
			pts = append(pts, vec{x + rx*cs, y + ry*sn})
		}
	case "rect":
		x, y, w, h := q("x"), q("y"), q("width"), q("height")
		if w <= 0 || h <= 0 {
			return nil
		}
		rx, ry := min(w/2, svgUnit(a["rx"], q("ry"))), min(h/2, svgUnit(a["ry"], q("rx")))
		if rx <= 0 || ry <= 0 {
			pts = []vec{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
		} else {
			for i, center := range []vec{{x + w - rx, y + ry}, {x + w - rx, y + h - ry}, {x + rx, y + h - ry}, {x + rx, y + ry}} {
				for j := 0; j <= 12; j++ {
					sn, cs := math.Sincos((float64(i-1) + float64(j)/12) * math.Pi / 2)
					pts = append(pts, center.add(vec{rx * cs, ry * sn}))
				}
			}
		}
	default:
		return nil
	}
	return []contour{{pts, kind != "line" && kind != "polyline"}}
}
func vectorShapes(raw []byte) []vectorShape {
	if len(raw) > 1500000 {
		return nil
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	var shapes []vectorShape
	stack := []vectorStyle{{fill: s.RGB(0, 0, 0), weight: 1, opacity: 1, fillAlpha: 1, strokeAlpha: 1, matrix: [6]float64{1, 0, 0, 1}}}
	var x, y, w, h float64
	budget, loops := 32768, 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch el := token.(type) {
		case xml.StartElement:
			kind := el.Name.Local
			switch kind {
			case "defs", "title", "desc", "clipPath", "mask", "symbol", "pattern", "linearGradient", "radialGradient":
				if d.Skip() != nil {
					return nil
				}
				continue
			}
			if len(stack) > 64 {
				return nil
			}
			style := stack[len(stack)-1]
			a := map[string]string{}
			for _, pair := range el.Attr {
				a[pair.Name.Local] = pair.Value
			}
			for part := range strings.SplitSeq(a["style"], ";") {
				if k, v, ok := strings.Cut(part, ":"); ok {
					a[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
			if !style.apply(a) {
				return nil
			}
			stack = append(stack, style)
			switch kind {
			case "svg":
				if len(stack) != 2 {
					return nil
				}
				if box := svgNumbers(a["viewBox"], 4); len(box) == 4 {
					x, y, w, h = box[0], box[1], box[2], box[3]
				} else {
					w, h = svgUnit(a["width"], 100), svgUnit(a["height"], 100)
				}
				if !(w > 1e-8 && h > 1e-8) {
					return nil
				}
			case "g":
				continue
			default:
				parts := primitive(kind, a)
				loops += len(parts)
				if len(parts) == 0 || len(shapes) >= 256 || loops > 384 {
					return nil
				}
				m := style.matrix
				// Width lives in the source SVG's units. Normalize it using the
				// area scale of the transformed viewBox before blending two assets.
				factor := math.Sqrt(math.Abs(m[0]*m[3]-m[1]*m[2]) / (w * h))
				if !(factor <= 64) {
					return nil
				}
				style.weight *= float32(factor)
				for _, part := range parts {
					budget -= len(part.pts)
					if budget < 0 {
						return nil
					}
					for i, p := range part.pts {
						q := vec{(m[0]*p.x + m[2]*p.y + m[4] - x) / w, (m[1]*p.x + m[3]*p.y + m[5] - y) / h}
						if !q.finite(64) {
							return nil
						}
						part.pts[i] = q
					}
				}
				shapes = append(shapes, vectorShape{style, parts})
			}
		case xml.EndElement:
			if len(stack) < 2 {
				return nil
			}
			stack = stack[:len(stack)-1]
		}
	}
	return shapes
}
func (r *Renderer) artwork(id string) []vectorShape {
	if art, ok := r.contours[id]; ok {
		return art
	}
	if r.contours == nil || len(r.contours) >= 32 {
		r.contours = map[string][]vectorShape{}
		r.blends = nil
	}
	var art []vectorShape
	if a := store.Obj(r.resources[id]); a != nil && a["mediaType"] == "image/svg+xml" {
		raw, release, err := store.RenderBytes(a)
		if err == nil {
			art = vectorShapes(raw)
			release()
		}
	}
	r.contours[id] = art
	return art
}

func (r *Renderer) align(a, b *vectorShape) []vectorBlend {
	key := vectorPair{a, b}
	if paths, ok := r.blends[key]; ok {
		return paths
	}
	if r.blends == nil || len(r.blends) >= 512 {
		r.blends = map[vectorPair][]vectorBlend{}
	}
	var paths []vectorBlend
	if len(a.loops) == len(b.loops) {
		for i, part := range a.loops {
			left, right := alignContour(part, b.loops[i])
			if left == nil {
				paths = nil
				break
			}
			paths = append(paths, vectorBlend{left, right, part.closed})
		}
	}
	r.blends[key] = paths
	return paths
}

func vectorInk(a, b s.Color, t float32) s.Color {
	blend := func(x, y byte) byte { return byte(float32(x)*(1-t) + float32(y)*t + .5) }
	if a.A == 0 {
		return tint(b, t)
	}
	if b.A == 0 {
		return tint(a, 1-t)
	}
	return s.RGBA(blend(a.R, b.R), blend(a.G, b.G), blend(a.B, b.B), float32(blend(a.A, b.A))/255)
}
func drawContour(path *ui.Path, b ui.Rect, src, dest []vec, t float64, closed bool) {
	for i, q := range src {
		if dest != nil {
			q = q.between(dest[i], t)
		}
		x, y := b.X+float32(q.x)*b.W, b.Y+float32(q.y)*b.H
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	if closed {
		path.Close()
	}
}
func paintContour(p *ui.Painter, path *ui.Path, box ui.Rect, look vectorStyle, alpha float32, trace store.O) {
	if alpha <= 0 {
		return
	}
	path.FillRule(look.rule)
	fill := tint(look.fill, alpha*look.opacity*look.fillAlpha)
	stroke := tint(look.stroke, alpha*look.opacity*look.strokeAlpha)
	width := min(2048, look.weight*float32(math.Sqrt(float64(box.W)*float64(box.H))))
	fraction := float32(1)
	if trace != nil {
		fraction = traceFraction(trace)
		if fraction <= 0 {
			return
		}
		if trace["color"] != nil {
			stroke = colorOf(trace["color"], "#519fcf", alpha)
		} else if stroke.A == 0 {
			stroke = fill
		}
		width = max(1, width)
		fill = tint(fill, clamp((fraction-.7)/.3))
	}
	if fill.A > 0 {
		p.FillPath(path, fill)
	}
	if stroke.A > 0 && width > 0 {
		p.StrokePath(path.Trim(0, fraction), width, stroke)
	}
}
func drawOriginal(p *ui.Painter, b ui.Rect, shape *vectorShape, alpha float32, trace store.O) {
	path := new(ui.Path)
	for _, part := range shape.loops {
		drawContour(path, b, part.pts, nil, 0, part.closed)
	}
	paintContour(p, path, b, shape.vectorStyle, alpha, trace)
}

// Only a pair with incompatible topology fades. Matching paths in the
// same drawing keep their geometry, explicit order and winding.
func (r *Renderer) blendShapes(p *ui.Painter, box ui.Rect, src, dst []vectorShape, m store.O, alpha float32) {
	t := clamp(value(m, "r", 0))
	requested := explicitPairs(m)
	used := make([]bool, len(dst))
	for i := range src {
		a := &src[i]
		j, ok := requested[i]
		if !ok {
			j = i
		}
		if j < 0 || j >= len(dst) || used[j] {
			drawOriginal(p, box, a, alpha*(1-t), nil)
			continue
		}
		b := &dst[j]
		used[j] = true
		parts := r.align(a, b)
		if len(parts) == 0 || a.rule != b.rule {
			drawOriginal(p, box, a, alpha*(1-t), nil)
			drawOriginal(p, box, b, alpha*t, nil)
			continue
		}
		path := new(ui.Path)
		for _, part := range parts {
			drawContour(path, box, part.left, part.right, float64(t), part.closed)
		}
		style := vectorStyle{
			rule: a.rule, opacity: 1, fillAlpha: 1, strokeAlpha: 1,
			fill:   vectorInk(tint(a.fill, a.opacity*a.fillAlpha), tint(b.fill, b.opacity*b.fillAlpha), t),
			stroke: vectorInk(tint(a.stroke, a.opacity*a.strokeAlpha), tint(b.stroke, b.opacity*b.strokeAlpha), t),
			weight: a.weight*(1-t) + b.weight*t,
		}
		paintContour(p, path, box, style, alpha, nil)
	}
	for i := range dst {
		if !used[i] {
			drawOriginal(p, box, &dst[i], alpha*t, nil)
		}
	}
}
func (r *Renderer) vectorMotion(p *ui.Painter, n *Node, box ui.Rect, svg *ui.SVG, ink s.Color) bool {
	for _, m := range n.Motion {
		if dest := store.Obj(m["destination"]); dest != nil {
			id := store.Str(dest["x-assetId"])
			if id == "" || r.ensure(id) != nil || r.vectors[id] == nil {
				return false
			}
			src, dst := r.artwork(n.Asset), r.artwork(id)
			if len(src) > 0 && len(dst) > 0 {
				r.blendShapes(p, box, src, dst, m, n.Alpha)
			} else {
				t := clamp(value(m, "r", 0))
				r.svg(p, svg, box, ink, n.Alpha*(1-t))
				r.svg(p, r.vectors[id], box, ink, n.Alpha*t)
			}
			return true
		}
		if m["kind"] == "trace" || m["kind"] == "write" {
			if m["reverse"] != true && traceFraction(m) >= 1 {
				continue
			}
			src := r.artwork(n.Asset)
			if len(src) == 0 {
				continue
			}
			for i := range src {
				drawOriginal(p, box, &src[i], n.Alpha, m)
			}
			return true
		}
	}
	return false
}
