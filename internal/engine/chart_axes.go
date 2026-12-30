package engine

import (
	"math"
	"strings"
)

func (b *chart) pie() {
	if len(b.series) > 1 {
		b.warn("firstSeries")
	}
	col := str(b.series[0]["id"])
	values := make([]float64, len(b.rows))
	total := 0.
	for i, row := range b.rows {
		if v := chartNumber(obj(row["values"])[col]); finite(v) && v > 0 {
			values[i] = v
			total += v
		}
	}
	if total == 0 || !finite(total) {
		b.warn("noData")
		return
	}
	h, size := b.bottom-b.top, b.size
	cx, cy, r := b.w*.5, b.top+h*.51, min(b.w*.43, h*.43)
	if b.legend {
		cx, r = b.w*.29, min(b.w*.24, h*.43)
	}
	start := (numeric(b.cfg["startAngle"], 0) - 90) * math.Pi / 180
	at := func(t float64) string { return coords(cx+math.Cos(t)*r, cy+math.Sin(t)*r) }
	step := min((h-size*2)/float64(len(values)), size*1.7)
	if b.legend && step < size*.94 {
		b.warn("tight")
	}
	b.area("plotArea", cx-r, cy-r, 2*r, 2*r)
	b.addSeries(col, 0, "area", cx-r, cy-r, 2*r, 2*r, nil)
	for i, n := range values {
		row := b.rows[i]
		id := str(row["id"])
		angle := n / total * math.Pi * 2
		end := start + angle
		g, st := b.point(row, b.series[0], i, chartNumber(obj(row["values"])[col]))
		b.root.children = append(b.root.children, g)
		props := stroke(st, "white", 1.5)
		props["fill"] = st["bg"]
		if n == total {
			props["cx"], props["cy"], props["r"] = cx, cy, r
			g.put("circle", props)
		} else if n > 0 {
			large := "0"
			if angle > math.Pi {
				large = "1"
			}
			props["d"] = "M " + coords(cx, cy) + " L " + at(start) + " A " + coords(r, r) + " 0 " + large + " 1 " + at(end) + " Z"
			g.put("path", props)
		}
		if n > 0 && b.hits {
			b.Parts = append(b.Parts, chartPart("point", col, id, col, "arc", cx-r, cy-r, r*2, r*2, st, cx, cy, r, start, end))
		}
		mid := (start + end) * .5
		start = end
		if b.legend {
			left, y := b.w*.59, b.top+(h-float64(len(values)-1)*step)/2+float64(i)*step
			b.root.put("circle", Object{"cx": left, "cy": y - size*.29, "r": size * .27, "fill": st["bg"]})
			factor := clamp(step*.78/size, .72, 1)
			b.tx(b.root, "legend", left+size*.65, y, text(obj(row["values"])[b.key]), "left", factor, col, id, b.key, 0)
			b.tx(b.root, "share", b.w-size*.6, y, fixed(n/total*100, 1)+"%", "right", factor, col, id, col, 0)
		}
		if truth(b.cfg["values"]) && n > 0 {
			b.tx(g, "value", cx+math.Cos(mid)*r*.62, cy+math.Sin(mid)*r*.62, formatValue(n, b.fy), "center", .83, col, id, col, 0)
		}
	}
}
func (b *chart) errorOffset(row Object, col string) float64 {
	if !truth(b.cfg["errorBars"]) {
		return 0
	}
	field := str(obj(b.cfg["errors"])[col])
	if field == "" {
		field = str(b.cfg["errorColumn"])
	}
	if field != "" {
		if v := chartNumber(obj(row["values"])[field]); v > 0 && finite(v) {
			return v
		}
	}
	return 0
}
func (b *chart) domain(lo, hi float64, fmt Object) (float64, float64) {
	if !finite(lo + hi) {
		lo, hi = 0, 1
		b.warn("noData")
	}
	if lo == hi {
		half := max(.5, math.Abs(lo)*1e-9)
		lo -= half
		hi += half
	}
	u := math.Pow10(int(math.Floor(math.Log10(hi-lo) - .5)))
	a, c := numeric(fmt["min"], math.Floor(lo/u)*u, -1e100, 1e100), numeric(fmt["max"], math.Ceil(hi/u)*u, -1e100, 1e100)
	if a >= c || !finite(a+c) {
		b.warn("axisRange")
		return lo, hi
	}
	return a, c
}
func (b *chart) ticks(fmt Object, lo, hi float64) []float64 {
	step := numeric(fmt["step"], 0, 0, 1e100)
	if step > 0 && (hi-lo)/step <= 128 {
		ticks := make([]float64, int((hi-lo)/step+1e-7)+1)
		for j := range ticks {
			ticks[j] = lo + float64(j)*step
		}
		return ticks
	}
	if step > 0 {
		b.warn("tight")
	}
	return []float64{lo, lo + (hi-lo)/4, lo + (hi-lo)/2, lo + (hi-lo)*.75, hi}
}
func (b *chart) axis(id string, x, y, u, v float64) {
	st := b.part(id, "", "")
	b.line(x, y, u, v, .58, st)
	if b.hits {
		b.Parts = append(b.Parts, chartPart(id, "", "", "", "lines", x, y, max(1, u-x), max(1, v-y), st, x, y, u, v))
	}
}

func (b *chart) legends(left, right float64) {
	size := b.size
	each := (right - left) / float64(len(b.series))
	needed := make([]float64, len(b.series))
	wrapped := false
	for i, c := range b.series {
		col := str(c["id"])
		label := text(or(obj(b.cfg["labelOverrides"])[chartKey("legend", col, "")], chartTitle(c)))
		width := estimatedLength(label, numeric(b.part("legend", col, "")["fontSize"], size*.9, 1, 2048))
		needed[i] = max(size*3, width+size*2.35)
		wrapped = wrapped || needed[i] > each
	}
	at, row := left, 0.
	for i, c := range b.series {
		if wrapped && at > left && at+needed[i] > right {
			row++
			at = left
		}
		x, y := at, b.top+row*size*1.42
		if !wrapped {
			x = left + each*float64(i)
		}
		id := str(c["id"])
		st := b.part("legend", id, "")
		color := ink(b.marker(id, i)["bg"], b.hue(i))
		b.root.put("rect", Object{"x": x + numeric(st["dx"], 0), "y": y + size*.64 + numeric(st["dy"], 0), "width": size * .99, "height": size * .55, "rx": size * .09, "fill": color})
		b.tx(b.root, "legend", x+size*1.4, y+size*1.2, chartTitle(c), "left", .9, id, "", id, 0)
		at += needed[i]
	}
	b.top += row * size * 1.42
}
func (b *chart) cartesian(key Object) {
	scatter := b.kind == "scatter"
	low, high, xmin, xmax := 0., 0., 0., 1.
	if scatter {
		low, high, xmin, xmax = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	}
	for _, row := range b.rows {
		values := obj(row["values"])
		if x := chartNumber(values[b.key]); scatter && finite(x) {
			xmin, xmax = min(xmin, x), max(xmax, x)
		}
		for _, c := range b.series {
			col := str(c["id"])
			n := chartNumber(values[col])
			if finite(n) {
				e := b.errorOffset(row, col)
				low, high = min(low, n-e), max(high, n+e)
			}
		}
	}
	low, high = b.domain(low, high, b.fy)
	if scatter {
		xmin, xmax = b.domain(xmin, xmax, b.fx)
	}
	size := b.size
	yName, xName := b.name("yTitle"), b.name("xTitle")
	if xName == "" && scatter && b.cfg["showXTitle"] != false {
		xName = chartTitle(key)
	}
	left := min(.26*b.w, max(3.5, labelLength(formatValue(low, b.fy), formatValue(high, b.fy))*.62+1)*size)
	if yName != "" {
		left += size * 1.35
	}
	left = min(b.w*.38, left)
	right := max(left+2, b.w-size*(.7+boolValue(scatter)))
	if b.legend {
		b.legends(left, right)
	}
	top, bottom := b.top+size*(1+1.4*boolValue(b.legend)), b.bottom-size*(1.9+1.14*boolValue(xName != ""))
	bottom = max(top+2, bottom)
	if bottom-top < size*3 || bottom > b.bottom-size {
		b.warn("tight")
	}
	step := (right - left) / float64(len(b.rows))
	y := func(n float64) float64 { return bottom - (bottom-top)*(n-low)/(high-low) }
	x := func(r Object, i int) float64 {
		if scatter {
			return left + (chartNumber(obj(r["values"])[b.key])-xmin)/(xmax-xmin)*(right-left)
		}
		return left + (float64(i)+.5)*step
	}
	b.area("plotArea", left, top, right-left, bottom-top)
	yTicks := b.ticks(b.fy, low, high)
	if b.cfg["grid"] != false {
		st := b.part("grid", "", "")
		var path []float64
		for _, tick := range yTicks {
			yy := y(tick)
			opacity := .19
			if tick == 0 {
				opacity = .5
			}
			b.line(left, yy, right, yy, opacity, st)
			if b.hits {
				path = append(path, left, yy, right, yy)
			}
		}
		if b.hits {
			b.Parts = append(b.Parts, chartPart("grid", "", "", "", "lines", left, top, right-left, bottom-top, st, path...))
		}
	}
	if b.cfg["axes"] != false && b.fy["visible"] != false {
		b.axis("yAxis", left, top, left, bottom)
		if b.fy["ticks"] != false {
			for _, tick := range yTicks {
				b.tx(b.root, "yTick", left-size*.55, y(tick)+size*.28, formatValue(tick, b.fy), "right", .85, "", significant(tick, 8), "", 0)
			}
		}
		if yName != "" {
			b.tx(b.root, "yTitle", size*1.12, (top+bottom)/2, yName, "center", 1, "", "", "", -90)
		}
	}
	if b.cfg["axes"] != false && b.fx["visible"] != false {
		b.axis("xAxis", left, bottom, right, bottom)
		if b.fx["ticks"] != false {
			if scatter {
				for _, tick := range b.ticks(b.fx, xmin, xmax) {
					b.tx(b.root, "xTick", left+(right-left)*(tick-xmin)/(xmax-xmin), bottom+size*1.15, formatValue(tick, b.fx), "center", .85, "", significant(tick, 8), "", 0)
				}
			} else {
				skip := max(1, int(math.Ceil(3*size/step)))
				if skip > 1 {
					b.warn("tight")
				}
				for i, r := range b.rows {
					if i%skip == 0 {
						b.tx(b.root, "xTick", x(r, i), bottom+size*1.18, text(obj(r["values"])[b.key]), "center", .9, "", str(r["id"]), b.key, 0)
					}
				}
			}
		}
		if xName != "" {
			b.tx(b.root, "xTitle", (left+right)/2, b.bottom-size*.27, xName, "center", 1, "", "", b.key, 0)
		}
	}
	gap := numeric(b.cfg["gap"], .27, 0, .96)
	for k, col := range b.series {
		id := str(col["id"])
		base := b.marker(id, k)
		color := ink(base["bg"], b.hue(k))
		var points []*graphic
		var vertices []chartVertex
		var pieces []float64
		var marks []ChartPart
		var prior *chartVertex
		x1, y1, x2, y2 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for i, row := range b.rows {
			n := chartNumber(obj(row["values"])[id])
			cx, cy := x(row, i), y(n)
			if !finite(n+cx+cy) || cx < left-.01 || cx > right+.01 || cy < top-.01 || cy > bottom+.01 {
				if finite(n) || scatter {
					b.warn("outOfRange")
				}
				prior = nil
				continue
			}
			rid := str(row["id"])
			g, st := b.point(row, col, k, n)
			points = append(points, g)
			shape, at := "rect", cx
			var box Box
			if b.kind == "bar" {
				zero := clamp(y(0), top, bottom)
				g.attrs["data-zero"] = zero
				w := step * (1 - gap) / float64(len(b.series))
				x0 := cx - step*(1-gap)/2 + float64(k)*w
				y0, h := min(cy, zero), math.Abs(zero-cy)
				at = x0 + w*.455
				border, weight := "none", 0.
				if truth(st["border"]) {
					border, weight = b.ink, 1
				}
				g.put("rect", merge(stroke(st, border, weight), Object{"x": x0, "y": y0, "width": w * .91, "height": h, "rx": min(3, w*.1), "fill": st["bg"]}))
				box = Box{x0, y0, w * .91, max(.5, h)}
			} else {
				if b.kind == "line" && base["lineStyle"] != "none" {
					vertex := chartVertex{x: cx, y: cy, move: prior == nil}
					if prior != nil {
						vertex.length = math.Hypot(cx-prior.x, cy-prior.y)
						if b.hits {
							pieces = append(pieces, prior.x, prior.y, cx, cy)
						}
					}
					vertices = append(vertices, vertex)
					prior = &vertices[len(vertices)-1]
				}
				radius := numeric(st["markerSize"], max(3, size*(.21+.07*boolValue(scatter)))*2, 1, 300) * .5
				shape = str(or(st["marker"], "circle"))
				width := st["lineWidth"]
				if b.kind == "line" {
					width = 1.2
				}
				props := stroke(merge(st, Object{"lineWidth": or(st["outlineWidth"], width), "lineStyle": st["outlineStyle"]}), "white", 1.2)
				props["fill"] = st["bg"]
				drawMarker(g, shape, cx, cy, radius, props)
				box = Box{cx - radius, cy - radius, radius * 2, radius * 2}
			}
			x1, x2 = min(x1, box[0]), max(x2, box[0]+box[2])
			y1, y2 = min(y1, box[1]), max(y2, box[1]+box[3])
			if b.hits {
				marks = append(marks, chartPart("point", id, rid, id, shape, box[0], box[1], box[2], box[3], st))
			}
			delta := b.errorOffset(row, id)
			if delta > 0 {
				start, end, dx := clamp(y(n+delta), top, bottom), clamp(y(n-delta), top, bottom), size*.25
				props := stroke(b.part("errorBar", id, rid), b.ink, 1.2)
				path := "M" + coords(at, start) + "L" + coords(at, end) + "M" + coords(at-dx, start) + "H" + numberText(at+dx) + "M" + coords(at-dx, end) + "H" + numberText(at+dx)
				g.put("path", merge(props, Object{"d": path, "fill": "none"}))
				if b.hits {
					marks = append(marks, chartPart("errorBar", id, rid, id, "lines", at-dx, start, dx*2, end-start, props, at, start, at, end))
				}
			}
			if truth(b.cfg["values"]) {
				b.tx(g, "value", at, clamp(y(n+delta), top, bottom)-size*.5, formatValue(n, b.fy), "center", .83, id, rid, id, 0)
			}
		}
		if len(vertices) > 0 {
			props := stroke(merge(base, Object{"border": or(base["bg"], base["border"])}), color, max(2, size*.15))
			props["d"], props["fill"], props["stroke-linejoin"] = chartPath(vertices, 1), "none", "round"
			b.root.put("path", props).path = vertices
		}
		b.root.children = append(b.root.children, points...)
		if x2 >= x1 {
			shape := "area"
			if b.kind == "line" {
				shape = "lines"
			}
			b.addSeries(id, k, shape, x1, y1, x2-x1, y2-y1, pieces)
			b.Parts = append(b.Parts, marks...)
		} else {
			b.warn("noData")
		}
	}
}

type chartVertex struct {
	x, y, length float64
	move         bool
}

func chartPath(path []chartVertex, r float64) string {
	if r <= 0 {
		return ""
	}
	var s strings.Builder
	left := math.Inf(1)
	if r < 1 {
		total := 0.
		for _, p := range path {
			total += p.length
		}
		left = total * r
	}
	for i, p := range path {
		if left <= 0 {
			break
		}
		if i != 0 {
			s.WriteByte(' ')
		}
		if p.move {
			s.WriteByte('M')
		} else {
			s.WriteByte('L')
		}
		if p.length > left {
			prev := path[i-1]
			t := left / p.length
			s.WriteString(coords(mix(prev.x, p.x, t), mix(prev.y, p.y, t)))
			break
		}
		s.WriteString(coords(p.x, p.y))
		left -= p.length
	}
	return s.String()
}
