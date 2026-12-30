// Package vector compiles supported SVG primitives into normalized draw
// instructions for both native and WebAssembly renderers. A nil program
// requests a crossfade of the intact original images.
package vector

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strings"
)

// Only traceable primitives are converted. Text, gradients, clips and
// references keep their original full-color SVG in a layered transition.
type vectorStyle struct {
	fill, stroke                            Color
	weight, opacity, fillAlpha, strokeAlpha float32
	evenOdd                                 bool
	matrix                                  [6]float64
}
type vectorShape struct {
	vectorStyle
	loops []contour
}

// Artwork holds a parsed SVG. It can be reused across transitions.
type Artwork []vectorShape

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
			if !valid {
				return false
			}
			if key == "fill" {
				v.fill = paint
			} else {
				v.stroke = paint
			}
		case "fill-rule":
			if value == "inherit" {
				continue
			}
			if value != "evenodd" && value != "nonzero" {
				return false
			}
			v.evenOdd = value == "evenodd"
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
		case "clip-path", "mask", "vector-effect", "marker-start", "marker-mid", "marker-end", "stroke-dasharray", "filter", "display", "visibility":
			return false
		}
	}
	return true
}

func primitive(kind string, a map[string]string) []contour {
	q := func(key string) float64 { return svgUnit(a[key], 0) }
	var pts []Point
	switch kind {
	case "path":
		return readContours(a["d"])
	case "polygon", "polyline":
		xy := svgNumbers(a["points"], 65536)
		if len(xy) < 4 || len(xy)%2 != 0 {
			return nil
		}
		for i := 0; i < len(xy); i += 2 {
			pts = append(pts, Point{xy[i], xy[i+1]})
		}
	case "line":
		pts = []Point{{q("x1"), q("y1")}, {q("x2"), q("y2")}}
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
			pts = append(pts, Point{x + rx*cs, y + ry*sn})
		}
	case "rect":
		x, y, w, h := q("x"), q("y"), q("width"), q("height")
		if w <= 0 || h <= 0 {
			return nil
		}
		rx, ry := min(w/2, svgUnit(a["rx"], q("ry"))), min(h/2, svgUnit(a["ry"], q("rx")))
		if rx <= 0 || ry <= 0 {
			pts = []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
		} else {
			for i, center := range []Point{{x + w - rx, y + ry}, {x + w - rx, y + h - ry}, {x + rx, y + h - ry}, {x + rx, y + ry}} {
				for j := 0; j <= 12; j++ {
					sn, cs := math.Sincos((float64(i-1) + float64(j)/12) * math.Pi / 2)
					pts = append(pts, center.add(Point{rx * cs, ry * sn}))
				}
			}
		}
	default:
		return nil
	}
	return []contour{{pts, kind != "line" && kind != "polyline"}}
}

// Parse returns nil when a complete rendition requires the original SVG.
func Parse(raw []byte) Artwork {
	if len(raw) > 1500000 {
		return nil
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	var shapes []vectorShape
	stack := []vectorStyle{{fill: Color{A: 255}, weight: 1, opacity: 1, fillAlpha: 1, strokeAlpha: 1, matrix: [6]float64{1, 0, 0, 1}}}
	var x, y, w, h float64
	var root bool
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
			if len(stack) > 64 {
				return nil
			}
			if len(stack) == 1 {
				if root || kind != "svg" {
					return nil
				}
				root = true
			}

			switch kind {
			case "defs", "title", "desc", "clipPath", "mask", "symbol", "pattern", "linearGradient", "radialGradient":
				if d.Skip() != nil {
					return nil
				}
				continue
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
				} else if a["viewBox"] != "" {
					return nil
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
						q := Point{(m[0]*p.X + m[2]*p.Y + m[4] - x) / w, (m[1]*p.X + m[3]*p.Y + m[5] - y) / h}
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
