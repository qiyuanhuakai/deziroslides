package engine

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// DataPlot carries the positions and data values for the native and
// browser painters. Missing values never participate in maxima.
type DataPlot struct {
	Ink       string     `json:"ink"`
	Title     string     `json:"title"`
	Metric    string     `json:"metric"`
	KeyID     string     `json:"keyId"`
	ValueID   string     `json:"valueId"`
	MaxLabel  string     `json:"maxLabel"`
	From      string     `json:"from"`
	Form      string     `json:"form"`
	Highlight float32    `json:"highlight"`
	Domain    PlotDomain `json:"domain"`
	Pos       PlotPose   `json:"pos"`
	Items     []PlotRow  `json:"items"`
}
type PlotDomain struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Unit float64 `json:"unit"`
	Span float64 `json:"span"`
}
type PlotPose struct {
	X       float32 `json:"x"`
	Y       float32 `json:"y"`
	BW      float32 `json:"bw"`
	Height  float32 `json:"height"`
	Angle   float32 `json:"angle"`
	TX      float32 `json:"tx"`
	TY      float32 `json:"ty"`
	KX      float32 `json:"kx"`
	KY      float32 `json:"ky"`
	Wheel   float32 `json:"wheel"`
	P       float32 `json:"p"`
	Base    float32 `json:"base"`
	Scale   float32 `json:"scale"`
	Inner   float32 `json:"inner"`
	CX      float32 `json:"cx"`
	CY      float32 `json:"cy"`
	Step    float32 `json:"step"`
	Table   float32 `json:"table"`
	Summary float32 `json:"summary"`
}
type PlotRow struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Content string   `json:"content"`
	Color   string   `json:"color"`
	Present bool     `json:"present"`
	Focus   bool     `json:"focus"`
	Q       PlotPose `json:"q"`
	Size    float32  `json:"size"`
	V       float64  `json:"v"`
}

func chartNumber(v any) float64 {
	if s, ok := v.(string); ok {
		x, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err == nil && finite(x) {
			return x
		}
		return math.NaN()
	}
	return num(v, math.NaN())
}
func domainOf(low, high float64) PlotDomain {
	low, high = min(0, low), max(0, high)
	raw := max(1e-8, (high-low)/5)
	power := math.Pow10(int(math.Floor(math.Log10(raw))))
	step := 10 * power
	for _, k := range [...]float64{1, 2, 2.5, 5, 10} {
		if raw <= k*power {
			step = k * power
			break
		}
	}
	lo, hi := math.Floor(low/step)*step, math.Ceil(high/step)*step
	if hi == 0 && low == 0 {
		hi = step
	}
	return PlotDomain{lo, hi, step, hi - lo}
}

func boolValue(v bool) float64 {
	if v {
		return 1
	}
	return 0
}
func polarPose(i, count int, v float64, d PlotDomain, form, from string, r, w, h float64) PlotPose {
	n := float64(max(1, count))
	step := w * .83125 / n
	bars := func(s string) float64 { return boolValue(s == "bars" || s == "radial" || s == "summary") }
	wheel := mix(boolValue(from == "radial"), boolValue(form == "radial"), r)
	p := mix(bars(from), bars(form), r)
	scale := h * .79661 / d.Span
	base := h*.79661 + d.Min*scale
	cx, cy := w/2, h*.48814
	a := (float64(i) - (n-1)/2) * (math.Pi * 2 / n)
	angle := a * wheel
	inner := min(h*.14068, w*.17) + (-d.Min/d.Span)*h*.14
	radius := mix(step*n/(2*math.Pi), inner, wheel)
	x, y := cx+(float64(i)-(n-1)/2)*step, mix(h*.54237, base, p)
	if wheel != 0 {
		x = cx + math.Sin(angle)/wheel*radius
		y = mix(base, cy-inner, wheel) - min(h*.22034, w*.097)*math.Sin(math.Pi*wheel) + radius*2*square(math.Sin(angle/2))/wheel
	}
	height := mix(mix(h*.18983, scale*v, p), min(h*.19153, w*.15)*v/d.Span, wheel)
	width := min(step*.865, h*.202)
	bw := mix(mix(width, min(step*.587, h*.135), p), min(inner*4/n, h*.05424), wheel)
	sign := 1.
	if v < 0 {
		sign = -1
	}
	dist := height + mix(-h*.09492, h*.05254*sign, p)
	tx, ty := x+math.Sin(angle)*dist, y-math.Cos(angle)*dist
	l := min(h*(.42373+.025*square(square(math.Sin(a)))), w*.41)
	kx, ky := mix(x, cx+math.Sin(a)*l, wheel), mix(y+h*.07627, cy-math.Cos(a)*l, wheel)
	return PlotPose{float32(x), float32(y), float32(bw), float32(height), float32(angle), float32(tx), float32(ty), float32(kx), float32(ky), float32(wheel), float32(p), float32(base), float32(scale), float32(inner), float32(cx), float32(cy), float32(step), 0, 0}
}

func dataPose(i, n int, v float64, d PlotDomain, form, from string, r, w, h float64) PlotPose {
	if form != "summary" && form != "table" && from != "summary" && from != "table" {
		return polarPose(i, n, v, d, form, from, r, w, h)
	}
	pose := func(k string) PlotPose {
		q := polarPose(i, n, v, d, k, k, 1, w, h)
		pitch := h * .94 / float64(n+1)
		y := h*.03 + pitch*(1.5+float64(i))
		switch k {
		case "table":
			q.Table, q.P, q.Angle = 1, 0, 0
			q.X, q.Y, q.BW, q.Height = float32(w*.73), float32(y+pitch*.36), float32(w*.39), float32(pitch*.72)
			q.TX, q.TY, q.KX, q.KY = q.X, float32(y), float32(w*.27), float32(y)
		case "summary":
			q.Summary, q.P, q.Angle = 1, 1, math.Pi/2
			q.X, q.Y, q.BW, q.Height = float32(w*(.255-.49*d.Min/d.Span)), float32(y), float32(pitch*.58), float32(w*.49*v/d.Span)
			q.TX, q.TY, q.KX, q.KY = float32(w*.862), float32(y), float32(w*.133), float32(y)
		}
		return q
	}
	if r <= 0 {
		return pose(from)
	}
	if r >= 1 {
		return pose(form)
	}
	a, b := pose(from), pose(form)
	m := func(x, y float32) float32 { return x + (y-x)*float32(r) }
	return PlotPose{m(a.X, b.X), m(a.Y, b.Y), m(a.BW, b.BW), m(a.Height, b.Height), m(a.Angle, b.Angle), m(a.TX, b.TX), m(a.TY, b.TY), m(a.KX, b.KX), m(a.KY, b.KY), m(a.Wheel, b.Wheel), m(a.P, b.P), m(a.Base, b.Base), m(a.Scale, b.Scale), m(a.Inner, b.Inner), m(a.CX, b.CX), m(a.CY, b.CY), m(a.Step, b.Step), m(a.Table, b.Table), m(a.Summary, b.Summary)}
}

type dataOrder map[string]int

func ranks(a Object) dataOrder {
	order := list(a["dataOrder"])
	if len(order) == 0 {
		return nil
	}
	out := make(dataOrder, len(order))
	for i, v := range order {
		out[str(v)] = i
	}
	return out
}
func (rank dataOrder) fraction(m Object, id string, i, n int, gap float64) float64 {
	a := obj(m["a"])
	raw, duration := num(m["raw"], 0), num(m["duration"], 0)
	if rank == nil {
		return Curve(a, Stagger(raw, duration, i, n, gap), true)
	}
	index, ok := rank[id]
	if !ok {
		return 1
	}
	r := Stagger(raw, duration, index, len(rank), num(a["staggerMs"], 0))
	return r * r * (3 - 2*r)
}

func chartMotion(o Object, frames []Object) *DataPlot {
	m := lastMotion(frames, "dataMorph", false)
	if m == nil {
		return nil
	}
	a := obj(m["a"])
	w, h := num(o["w"], 0), num(o["h"], 0)
	cfg, ds := obj(o["x-data"]), obj(o["x-dataset"])
	cols := list(ds["columns"])
	if len(cols) == 0 {
		return nil
	}
	key := find(ds, "columns", str(cfg["x"]))
	if key == nil {
		key = obj(cols[0])
	}
	metric := find(ds, "columns", str(or(a["columnId"], entry(list(cfg["series"]), 0))))
	if metric == nil {
		metric = obj(entry(cols, 1))
	}
	largest := lastMotion(frames, "max", false)
	mx := obj(largest["a"])
	g := &DataPlot{Ink: str(or(obj(o["style"])["color"], "#334155")), Title: str(key["title"]), Metric: str(metric["title"]), KeyID: str(key["id"]), ValueID: str(metric["id"]), MaxLabel: str(or(mx["label"], "MAX")), From: str(or(a["fromForm"], "cards")), Form: str(or(a["form"], "bars"))}
	if largest != nil {
		if truth(mx["hold"]) {
			g.Highlight = float32(num(largest["r"], 0))
		} else {
			g.Highlight = float32(math.Sin(math.Pi * num(largest["raw"], 0)))
		}
	}
	filter := list(cfg["filter"])
	low, peak := 0., math.Inf(-1)
	for _, raw := range list(ds["rows"]) {
		row := obj(raw)
		id := str(row["id"])
		if filter != nil && !slices.Contains(filter, any(id)) {
			continue
		}
		fields := obj(row["values"])
		value := fields[g.ValueID]
		it := PlotRow{ID: id, Label: text(or(fields[g.KeyID], id)), V: chartNumber(value), Content: "–"}
		it.Present = finite(it.V)
		if it.Present {
			low, peak = min(low, it.V), max(peak, it.V)
			it.Content = text(value)
			if a["precision"] != nil {
				it.Content = fixed(it.V, int(num(a["precision"], 0)))
			}
			it.Content += str(or(a["unit"], metric["unit"]))
		} else {
			it.V = 0
		}
		g.Items = append(g.Items, it)
	}
	g.Domain = domainOf(low, peak)
	n := len(g.Items)
	pitch := h * .94 / float64(n+1)
	g.Pos = dataPose(0, n, 0, g.Domain, g.Form, g.From, num(m["r"], 0), w, h)
	order := ranks(a)
	for i := range g.Items {
		it := &g.Items[i]
		r := order.fraction(m, it.ID, i, n, num(a["staggerMs"], 0))
		it.Q = dataPose(i, n, it.V, g.Domain, g.Form, g.From, r, w, h)
		it.Focus = it.Present && it.V == peak
		if it.Focus {
			it.Color = str(or(mx["color"], or(a["endColor"], "#ffb950")))
		} else {
			it.Color = str(or(obj(cfg["colors"])[it.ID], or(a["color"], "#2373b9")))
		}
		q := it.Q
		it.Size = float32(mix(min(h*mix(.05763, .03898, float64(q.Wheel)), float64(q.Step)*.28), min(pitch*.52, h*.06), float64(q.Table+q.Summary)))
	}
	return g
}
