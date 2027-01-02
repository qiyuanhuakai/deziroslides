package engine

import (
	"encoding/json"
	"html"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/qiyuanhuakai/deziroslides/internal/marks"
)

type ChartPart struct {
	Key    string     `json:"key"`
	Kind   string     `json:"kind"`
	Series string     `json:"series"`
	Row    string     `json:"row"`
	Column string     `json:"column"`
	Auto   string     `json:"auto"`
	Text   string     `json:"text"`
	Shape  string     `json:"shape"`
	Box    [4]float32 `json:"box"`
	Path   []float32  `json:"path,omitempty"`
	Style  Object     `json:"style,omitempty"`
	Angle  float32    `json:"angle,omitempty"`
}
type ChartScene struct {
	Parts    []ChartPart `json:"parts"`
	Warnings []string    `json:"warnings"`
	SVG      string      `json:"svg"`
}
type graphic struct {
	tag, label string
	attrs      Object
	children   []*graphic
	path       []chartVertex
}

func (g *graphic) put(tag string, attrs Object) *graphic {
	child := &graphic{tag: tag, attrs: attrs}
	g.children = append(g.children, child)
	return child
}
func (g *graphic) svg(s *strings.Builder, accessible bool) {
	s.WriteString("<" + g.tag)
	for _, k := range slices.Sorted(maps.Keys(g.attrs)) {
		if !accessible && strings.HasPrefix(k, "data-") || g.attrs[k] == nil {
			continue
		}
		s.WriteString(" " + k + `="` + html.EscapeString(text(g.attrs[k])) + `"`)
	}
	s.WriteByte('>')
	if g.label != "" {
		s.WriteString(html.EscapeString(g.label))
	}
	for _, c := range g.children {
		c.svg(s, accessible)
	}
	s.WriteString("</" + g.tag + ">")
}

var chartPaint = regexp.MustCompile(`(?i)^(?:#[0-9a-f]{3,8}|[a-z]+|rgba?\([\d,. %]+\))$`)
var defaultPaint = []string{"#2257b5", "#087f71", "#b95718", "#8653be", "#408ba6", "#a34069"}

func ink(v any, def string) string {
	if s := str(v); s != "" && chartPaint.MatchString(s) {
		return s
	}
	return def
}
func chartKey(kind, series, row string) string {
	// Part keys are JSON arrays. Keep the same unescaped Unicode and HTML
	// characters in their identity as the document authoring tools.
	if !strings.ContainsAny(kind+series+row, "\"\\\n\r\t\b\f\x00") {
		return `["` + kind + `","` + series + `","` + row + `"]`
	}
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode([3]string{kind, series, row})
	return strings.TrimSpace(buf.String())
}
func numeric(v any, d float64, bounds ...float64) float64 {
	a, b := -1e6, 1e6
	if len(bounds) >= 2 {
		a, b = bounds[0], bounds[1]
	}
	if x := chartNumber(v); finite(x) {
		return clamp(x, a, b)
	}
	return d
}
func significant(v float64, n int) string {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', n, 64), 64)
	return numberText(r)
}
func formatValue(v float64, fmt Object) string {
	suffix := ""
	if truth(fmt["percent"]) {
		v *= 100
		suffix = "%"
	}
	var s string
	if p := int(numeric(fmt["precision"], -1, -1, 12)); p >= 0 {
		s = fixed(v, p)
	} else if v == 0 {
		s = "0"
	} else if math.Abs(v) >= 1e5 || math.Abs(v) < .001 {
		s = strings.ReplaceAll(strings.ReplaceAll(strconv.FormatFloat(v, 'e', 1, 64), "e-0", "e-"), "e+0", "e+")
	} else {
		s = significant(v, 4)
	}
	return s + suffix + str(fmt["unit"])
}
func estimatedLength(s string, size float64) float64 {
	n := 0.
	for _, c := range s {
		switch {
		case c > 255:
			n++
		case strings.ContainsRune("il.,:;'1 ", c):
			n += .34
		case strings.ContainsRune("WM@%", c):
			n += .9
		default:
			n += .61
		}
	}
	return n * size
}
func stroke(st Object, color string, width float64) Object {
	n := numeric(st["lineWidth"], width, 0, 68)
	a := Object{"stroke": ink(st["border"], color), "stroke-width": n}
	switch st["lineStyle"] {
	case "none":
		a["stroke-width"] = 0.
	case "dash":
		a["stroke-dasharray"] = numberText(n*4) + " " + numberText(n*2)
	case "dot":
		a["stroke-dasharray"] = numberText(n) + " " + numberText(n*2)
	}
	return a
}
func coords(x, y float64) string { return numberText(x) + " " + numberText(y) }
func drawMarker(g *graphic, shape string, x, y, r float64, attrs Object) {
	switch shape {
	case "none":
		return
	case "square":
		g.put("rect", merge(attrs, Object{"x": x - r, "y": y - r, "width": r * 2, "height": r * 2}))
	case "diamond", "triangle":
		at, extra := y+r, ""
		if shape == "diamond" {
			at = y
			extra = " L" + coords(x, y+r)
		}
		g.put("path", merge(attrs, Object{"d": "M" + coords(x, y-r) + " L" + coords(x+r, at) + extra + " L" + coords(x-r, at) + " Z"}))
	default:
		g.put("circle", merge(attrs, Object{"cx": x, "cy": y, "r": r}))
	}
}

type chart struct {
	ChartScene
	root                              *graphic
	w, h, size, top, bottom           float64
	kind, ink, key, hide              string
	hits, observe, legend, accessible bool
	palette                           []any
	cfg, style, fy, fx                Object
	rows, series                      []Object
}

func (b *chart) warn(k string) {
	if b.observe && !slices.Contains(b.Warnings, k) {
		b.Warnings = append(b.Warnings, k)
	}
}
func (b *chart) hue(i int) string {
	def := defaultPaint[i%len(defaultPaint)]
	if len(b.palette) == 0 {
		return def
	}
	return ink(b.palette[i%len(b.palette)], def)
}
func (b *chart) name(k string) string {
	if b.cfg["show"+strings.ToUpper(k[:1])+k[1:]] == false {
		return ""
	}
	return str(b.cfg[k])
}
func (b *chart) part(k, s, r string) Object { return obj(obj(b.cfg["partStyles"])[chartKey(k, s, r)]) }
func (b *chart) marker(id string, i int) Object {
	st := merge(obj(obj(b.cfg["seriesStyles"])[id]), b.part("series", id, ""))
	st["fallback"] = b.hue(i)
	return st
}
func chartPart(k, s, r, col, shape string, x, y, w, h float64, style Object, path ...float64) ChartPart {
	p := ChartPart{Kind: k, Series: s, Row: r, Column: col, Key: chartKey(k, s, r), Shape: shape, Box: [4]float32{float32(x), float32(y), float32(w), float32(h)}, Style: style}
	for _, v := range path {
		p.Path = append(p.Path, float32(v))
	}
	return p
}
func (b *chart) area(k string, x, y, w, h float64) {
	st := b.part(k, "", "")
	if truth(st["bg"]) || truth(st["border"]) {
		c := "none"
		if truth(st["border"]) {
			c = b.ink
		}
		b.root.put("rect", merge(stroke(st, c, 1), Object{"x": x, "y": y, "width": w, "height": h, "fill": ink(st["bg"], "none")}))
	}
	if b.hits {
		b.Parts = append(b.Parts, chartPart(k, "", "", "", "", x, y, w, h, st))
	}
}
func (b *chart) addSeries(col string, i int, shape string, x, y, w, h float64, path []float64) {
	if !b.hits {
		return
	}
	st := b.marker(col, i)
	st["bg"] = ink(st["bg"], b.hue(i))
	b.Parts = append(b.Parts, chartPart("series", col, "", "", shape, x, y, w, h, st, path...))
}
func (b *chart) line(x, y, u, v, alpha float64, st Object) {
	b.root.put("line", merge(stroke(st, b.ink, 1), Object{"x1": x, "y1": y, "x2": u, "y2": v, "stroke-opacity": alpha}))
}
func chartTitle(c Object) string {
	v := str(c["title"])
	if unit := str(c["unit"]); unit != "" {
		v += " (" + unit + ")"
	}
	return v
}
func (b *chart) point(row, column Object, i int, value float64) (*graphic, Object) {
	r, c := str(row["id"]), str(column["id"])
	opacity := numeric(obj(b.cfg["itemOpacity"])[r], 1, 0, 1)
	if slices.Contains(list(b.cfg["hidden"]), any(r)) {
		opacity = 0
	} else if focus := list(b.cfg["emphasis"]); len(focus) > 0 && !slices.Contains(focus, any(r)) {
		opacity *= .28
	}
	g := &graphic{tag: "g", attrs: Object{"data-item": r, "data-series": c, "opacity": opacity}}
	if finite(value) {
		g.attrs["data-numeric"] = value
	}
	if b.accessible {
		label := text(obj(row["values"])[b.key]) + " · " + chartTitle(column)
		if finite(value) {
			label += " " + numberText(value)
		}
		g.put("title", nil).label = label
	}
	base, local := b.marker(c, i), b.part("point", c, r)
	color := ink(local["bg"], ink(obj(b.cfg["colors"])[r], ink(base["bg"], b.hue(i))))
	maps.Copy(base, local)
	base["bg"] = color
	return g, base
}
func (b *chart) tx(g *graphic, kind string, x, y float64, auto, align string, factor float64, col, row, column string, angle float64) {
	k := chartKey(kind, col, row)
	st := merge(b.part(kind, "", ""), b.part(kind, col, row))
	label, ok := obj(b.cfg["labelOverrides"])[k].(string)
	if !ok {
		label = auto
	}
	size := numeric(st["fontSize"], b.size*factor, 1, 2048)
	weight := 400.
	if kind == "chartTitle" {
		weight = 650
	}
	weight = numeric(st["fontWeight"], weight, 100, 900)
	fill := ink(st["color"], b.ink)
	x += numeric(st["dx"], 0)
	y += numeric(st["dy"], 0)
	align = str(or(st["textAlign"], align))
	angle = numeric(st["angle"], angle, -360, 360)
	anchor := "start"
	if align == "center" {
		anchor = "middle"
	} else if align == "right" {
		anchor = "end"
	}
	attrs := Object{"x": x, "y": y, "fill": fill, "font-size": size, "font-weight": weight, "text-anchor": anchor}
	if truth(st["italic"]) {
		attrs["font-style"] = "italic"
	}
	if truth(st["underline"]) {
		attrs["text-decoration"] = "underline"
	}
	if font := str(or(st["fontFamily"], b.style["fontFamily"])); font != "" {
		attrs["font-family"] = font
		st["fontFamily"] = font
	}
	if angle != 0 {
		attrs["transform"] = "rotate(" + numberText(angle) + " " + coords(x, y) + ")"
	}
	if k != b.hide {
		g.put("text", attrs).label = label
	}
	if !b.observe {
		return
	}
	width := max(.55*size, estimatedLength(label, size))
	l := x
	if align == "center" {
		l -= width / 2
	} else if align == "right" {
		l -= width
	}
	if angle == 0 && (l < -.5 || l+width > b.w+.5 || y > b.h+1 || y-size < -.5) {
		b.warn("tight")
	}
	if b.hits {
		st["fontSize"], st["fontWeight"], st["color"], st["textAlign"] = size, weight, fill, align
		p := chartPart(kind, col, row, column, "text", l, y-size, width, size*1.27, st, x, y)
		p.Auto, p.Text, p.Angle = auto, label, float32(angle)
		b.Parts = append(b.Parts, p)
	}
}
func ChartDraft(o Object) *ChartScene {
	return renderChart(o, obj(o["dataset"]), obj(o["config"]), nil, true, false, nil)
}
func chartSVG(o Object, m []Object, accessible bool) string {
	return renderChart(o, obj(o["x-dataset"]), obj(o["x-data"]), m, false, accessible, nil).SVG
}
func renderChart(o, ds, cfg Object, frames []Object, observe, accessible bool, index *marks.Replay) *ChartScene {
	b := &chart{w: numeric(o["w"], 800, 1, 1e5), h: numeric(o["h"], 450, 1, 1e5), style: obj(o["style"]), cfg: cfg, fx: obj(cfg["axisX"]), fy: obj(cfg["axisY"]), kind: str(or(cfg["chartType"], "bar")), palette: list(cfg["palette"]), legend: cfg["legend"] != false, observe: observe, hits: observe && o["hits"] != false, hide: str(o["hide"])}
	b.accessible = accessible
	b.ink = ink(b.style["color"], "#16213b")
	if len(b.palette) == 0 {
		b.palette = list(o["x-chartColors"])
	}
	b.root = &graphic{tag: "svg", attrs: Object{"xmlns": "http://www.w3.org/2000/svg", "viewBox": "0 0 " + coords(b.w, b.h), "width": b.w, "height": b.h}}
	b.area("chartArea", 0, 0, b.w, b.h)
	if b.kind == "marks" || b.kind == "matrix" {
		if index == nil {
			index, _ = marks.Open(cfg)
		}
		if index == nil {
			b.warn("invalid_" + b.kind)
		} else if b.kind == "matrix" {
			b.matrix(index.Matrix, str(o["x-gridCursor"]))
		} else {
			b.marks(index, str(o["x-gridCursor"]))
		}
	} else {
		b.plot(ds)
	}
	if !observe || o["image"] != false {
		if len(frames) > 0 {
			b.root.animate(frames)
		}
		var s strings.Builder
		b.root.svg(&s, accessible)
		b.SVG = s.String()
	}
	return &b.ChartScene
}
func (b *chart) plot(ds Object) {
	cols := list(ds["columns"])
	if len(cols) == 0 {
		b.warn("noData")
		return
	}
	key := find(ds, "columns", str(b.cfg["x"]))
	if key == nil {
		key = obj(cols[0])
	}
	b.key = str(key["id"])
	if selected := list(b.cfg["series"]); len(selected) > 0 {
		for _, id := range selected {
			if c := find(ds, "columns", str(id)); c != nil {
				b.series = append(b.series, c)
			}
		}
	} else {
		for _, v := range cols {
			if obj(v)["id"] != b.key {
				b.series = append(b.series, obj(v))
			}
		}
	}
	filter := list(b.cfg["filter"])
	for _, v := range list(ds["rows"]) {
		r := obj(v)
		if filter == nil || slices.Contains(filter, r["id"]) {
			b.rows = append(b.rows, r)
		}
	}
	if len(b.rows) == 0 || len(b.series) == 0 {
		b.warn("noData")
		return
	}
	if truth(b.cfg["transpose"]) {
		old := b.rows
		b.rows = nil
		for _, c := range b.series {
			values := Object{b.key: c["title"]}
			for _, r := range old {
				values[str(r["id"])] = or(obj(r["values"])[str(c["id"])], "")
			}
			b.rows = append(b.rows, Object{"id": c["id"], "values": values})
		}
		b.series = nil
		for _, r := range old {
			b.series = append(b.series, Object{"id": r["id"], "title": text(or(obj(r["values"])[b.key], r["id"]))})
		}
	}
	b.size = max(9, min(numeric(b.style["fontSize"], 20, 1, 2048), b.h/10, b.w/15))
	if b.size+1 < numeric(b.style["fontSize"], 20) {
		b.warn("tight")
	}
	b.bottom = b.h
	if title := b.name("title"); title != "" {
		h := numeric(b.part("chartTitle", "", "")["fontSize"], b.size*1.22, 1, 2048)
		b.tx(b.root, "chartTitle", b.w/2, h*1.05, title, "center", 1.22, "", "", "", 0)
		b.top = h * 1.42
	}
	for _, k := range []string{"source", "note"} {
		if label := b.name(k); label != "" {
			h := numeric(b.part(k, "", "")["fontSize"], b.size*.79, 1, 2048)
			b.tx(b.root, k, b.size*.52, b.bottom-h*.32, label, "left", .79, "", "", "", 0)
			b.bottom -= h * 1.48
		}
	}
	if b.bottom-b.top < b.size*3 {
		b.warn("tight")
		b.bottom = max(b.bottom, b.top+b.size*3)
	}
	if b.kind == "pie" {
		b.pie()
	} else {
		b.cartesian(key)
	}
}
func labelLength(a, b string) float64 {
	return float64(max(utf8.RuneCountInString(a), utf8.RuneCountInString(b)))
}
