package store

import "math"

func calc(op string, args ...any) O { return O{"op": op, "args": args} }
func variable(id string) O          { return O{"var": id} }
func coord(id, key string) O        { return O{"pointId": id, "coordinate": key} }
func slot(name string, expr any, digits int) O {
	return O{"name": name, "expr": expr, "digits": digits}
}
func (l *lesson) slider(id, label, unit string, value, min, max, step float64) O {
	p := l.number(id, label, l.tx("参数", "Parameters"), unit, value, min, max, step, true)
	p["variableId"] = id
	l.scene["variables"] = append(List(l.scene["variables"]), O{"id": id, "type": "number", "initial": value})
	return variable(id)
}

type lessonGraph struct {
	*lesson
	def        O
	x, y, w, h float64
}

func (l *lesson) graph(x, y, w, h, x0, x1, y0, y1 float64) *lessonGraph {
	box := l.member(l.shape("plot", "rect", x, y, w, h, "#101F34"))
	box["name"] = l.tx("绘图区", "Plot region")
	def := O{"id": "figure", "frameId": "plot", "xRange": []any{x0, x1}, "yRange": []any{y0, y1}, "items": []any{}, "warningId": "unresolved"}
	l.scene["diagrams"] = []any{def}
	msg := l.text("unresolved", l.tx("部分区间无法可靠计算，已留空", "Uncertain or undefined intervals are omitted"), 640, 42, 577, 33, 17, "#FFC169", 520)
	msg["visible"] = false
	return &lessonGraph{l, def, x, y, w, h}
}
func (g *lessonGraph) item(id, kind string, props O) O {
	o := With(O{"id": id, "kind": kind, "targetId": id}, props)
	g.def["items"] = append(List(g.def["items"]), o)
	return o
}
func (g *lessonGraph) path(id, label, kind, color string, width float64, props O) O {
	n := g.member(g.shape(id, "polyline", g.x, g.y, g.w, g.h, "transparent"))
	n["name"] = label
	n["style"] = O{"bg": "transparent", "border": color, "borderWidth": width}
	return g.item(id, kind, props)
}
func (g *lessonGraph) axes(sx, sy float64) {
	opts := O{"xStep": sx, "yStep": sy, "transform": false}
	g.path("grid", g.tx("网格", "Grid"), "grid", "#223C58", 1., opts)
	g.path("axes", g.tx("坐标轴", "Axes"), "axes", "#6685A3", 1.6, opts)
}
func (g *lessonGraph) point(id, label, color string, props O) O {
	p := g.member(g.shape(id, "ellipse", g.x, g.y, 17, 17, color))
	p["name"] = label
	p["style"] = O{"bg": color, "border": "#F4FCFF", "borderWidth": 2.2}
	return g.item(id, "point", props)
}
func (g *lessonGraph) readout(id, initial, template, color string, x, y, w, h, size float64, slots ...any) O {
	g.member(g.text(id, initial, x, y, w, h, size, color, 620))
	return g.item(id, "readout", O{"template": template, "slots": append([]any{}, slots...)})
}
func (l *lesson) sine() {
	t := l.tx
	l.head(t("函数    /    正弦曲线", "FUNCTIONS    /    SINE WAVE"), t("振幅决定波峰的高度，角频率决定周期", "Amplitude sets peak height, ω sets the period"))
	a := l.slider("amplitude", t("振幅 A", "Amplitude A"), "", 1, .1, 2, .1)
	w := l.slider("omega", t("角频率 ω", "Angular frequency ω"), "rad/s", 1, .25, 4, .25)
	g := l.graph(75, 233, 744, 337, 0, 4*math.Pi, -2.25, 2.25)
	g.axes(math.Pi, 1)
	l.text("axisY", "y", 68, 188, 64, 35, 21, "#92B1CF", 620)
	for i, tick := range []string{"2", "1", "0", "−1", "−2"} {
		label := l.text("level"+string(rune('0'+i)), tick, 20, g.y+g.h*(float64(i)+.25)/4.5-16, 40, 32, 18, "#A7BCD5", 540)
		Obj(label["style"])["textAlign"] = "right"
	}
	for i, s := range []string{"0", "π", "2π", "3π", "4π"} {
		label := l.text("tick"+string(rune('0'+i)), s, 47+186*float64(i), 576, 56, 34, 19, "#A7BCD5", 540)
		Obj(label["style"])["textAlign"] = "center"
	}
	l.text("time", t("时间 t (s)", "Time t (s)"), 655, 617, 183, 35, 18, "#A7BCD5", 470)
	g.path("wave", t("正弦函数", "Sine wave"), "curve", "#50E8CE", 4., O{"expr": calc("mul", a, calc("sinRad", calc("mul", w, O{"input": "x"}))), "errorPx": .55})
	at := calc("mul", O{"time": "progress"}, 4*math.Pi)
	g.point("probe", t("采样点 P", "Sample P"), "#FFB762", O{"curveId": "wave", "x": at})
	marker := g.readout("mark", "P", "P", "#FFD495", 0, 0, 40, 35, 22)
	marker["anchorId"] = "probe"
	marker["offsetY"] = -47.
	marker["offsetX"] = -7.
	l.shape("sideRule", "rect", 868, 222, 2, 377, "#304964")
	l.text("formula", "y = A sin(ωt)", 914, 225, 304, 64, 34, "#F1F6FF", 680)
	g.readout("values", "A = 1.0     ω = 1.00", "A = {{a}}     ω = {{w}}", "#50E8CE", 916, 306, 290, 46, 24, slot("a", a, 1), slot("w", w, 2))
	g.readout("period", "T = 6.28 s", "T = {{period}} s", "#B8CCE6", 916, 363, 290, 46, 24, slot("period", calc("div", 2*math.Pi, w), 2))
	l.shape("aside", "rect", 915, 438, 287, 2, "#304964")
	g.readout("seconds", "t = 0.00 s", "t = {{t}} s", "#F4F7FF", 916, 470, 290, 45, 24, slot("t", coord("probe", "x"), 2))
	g.readout("height", "y = 0.00", "y = {{y}}", "#FFCB85", 914, 520, 290, 66, 37, slot("y", coord("probe", "y"), 2))
	l.steps = append(l.steps, O{"id": "sample", "title": t("沿曲线读数", "Trace the wave"), "minDurationMs": 12000., "ops": []any{}})
	l.finish(t("正弦曲线", "Sine wave"))
}
