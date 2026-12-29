package store

import "fmt"

func (l *lesson) bindValue(id, property string, expr any) {
	l.scene["bindings"] = append(List(l.scene["bindings"]), O{"targetId": id, "property": property, "expr": expr})
}
func (g *lessonGraph) label(id, anchor, text, color string, dx, dy float64) {
	item := g.readout(id, text, text, color, 0, 0, 70, 36, 23)
	item["anchorId"], item["offsetX"], item["offsetY"] = anchor, dx, dy
}

func (l *lesson) linear() {
	t := l.tx
	l.head(t("线性代数    /    基向量", "LINEAR ALGEBRA    /    BASIS VECTORS"), t("矩阵的两列给出两个基向量的去向", "Matrix columns show the images of e₁ and e₂"))
	const teal, amber = "#56E3C6", "#FFBF73"
	g := l.graph(66, 209, 665, 437, -3.5, 3.5, -2.3, 2.3)
	progress := O{"time": "progress"}
	mat := []any{}
	var changes [2][]any
	names := []string{"a11", "a12", "a21", "a22"}
	for i, x := range []float64{1.6, .8, .5, 1.4} {
		identity := []float64{1, 0, 0, 1}[i]
		label := []string{"a₁₁", "a₁₂", "a₂₁", "a₂₂"}[i]
		v := l.slider(names[i], label, "", x, -2, 2, .1)
		Obj(l.params[i])["group"] = []string{t("第一列", "First column"), t("第二列", "Second column")}[i%2]
		entry := calc("add", identity, calc("mul", progress, calc("sub", v, identity)))
		mat = append(mat, entry)
		changes[i%2] = append(changes[i%2], calc("ne", v, x))
	}
	g.def["matrix"] = mat
	g.axes(1, 1)
	g.path("lattice", t("变换后的网格", "Transformed grid"), "grid", "#3D718C", 1.75, O{"xStep": 1., "yStep": 1.})
	for i, v := range []string{"u", "v"} {
		color := []string{teal, amber}[i]
		name := []string{"e₁", "e₂"}[i]
		g.path(v, name, "vector", color, 5., O{"x": float64(1 - i), "y": float64(i)})
		dx, dy := 14., -18.
		if i == 1 {
			dx, dy = -23., -46.
		}
		g.label(v+"Label", v, "A"+name, color, dx, dy)
	}
	l.text("subtitle", t("当前变换", "Current transform"), 803, 205, 409, 44, 23, "#AEC7DF", 570)
	l.text("operator", "A  =", 802, 306, 126, 68, 39, "#F3F7FF", 630)
	for i, x := range []float64{926, 1180} {
		s := fmt.Sprint(i)
		l.shape("bracket"+s, "rect", x, 262, 4, 155, "#AEC7DF")
		for j, y := range []float64{262, 413} {
			l.shape(fmt.Sprintf("bar%d%d", i, j), "rect", x-14*float64(i), y, 18, 4, "#AEC7DF")
		}
		col := l.shape("column"+s, "rect", 943+115*float64(i), 269, 107, 142, []string{teal, amber}[i])
		col["opacity"] = .09
		Obj(col["style"])["radius"] = 8.
		l.bindValue(Str(col["id"]), "opacity", calc("if", calc("or", changes[i]...), .26, .09))
	}
	for i, n := range names {
		col, row := i%2, i/2
		color := []string{teal, amber}[col]
		g.readout(n+"Value", "0.0", "{{value}}", color, 946+115*float64(col), 278+67*float64(row), 101, 58, 33, slot("value", mat[i], 2))
		Obj(Obj(l.elements[len(l.elements)-1])["style"])["textAlign"] = "center"
	}
	l.shape("divider", "rect", 805, 454, 394, 2, "#2B425F")
	g.readout("e1", "Ae₁", "Ae₁  =  ({{x}},  {{y}})", teal, 804, 476, 408, 50, 27, slot("x", mat[0], 2), slot("y", mat[2], 2))
	g.readout("e2", "Ae₂", "Ae₂  =  ({{x}},  {{y}})", amber, 804, 531, 408, 50, 27, slot("x", mat[1], 2), slot("y", mat[3], 2))
	det := calc("sub", calc("mul", mat[0], mat[3]), calc("mul", mat[1], mat[2]))
	g.readout("det", "det A = 1.00", "det A  =  {{det}}", "#AEC7DF", 804, 598, 419, 48, 23, slot("det", det, 2))
	l.steps = append(l.steps, O{"id": "transform", "title": t("从单位矩阵变换到目标矩阵", "Transform the identity into the target matrix"), "minDurationMs": 3600., "ops": []any{}})
	l.finish(t("线性变换", "Linear transformation"))
}

func (l *lesson) tangent() {
	t := l.tx
	l.head(t("微积分    /    导数", "CALCULUS    /    DERIVATIVES"), t("两点逐渐靠近，割线趋近切线", "As Q nears P, the secant approaches the tangent"))
	const teal, amber = "#56E3C6", "#FFBF73"
	a := l.slider("a", t("切点横坐标 a", "Contact point a"), "", .6, .2, 1.2, .1)
	start := l.slider("gap", t("初始间距 h", "Initial gap h"), "", 1.2, .3, 1.2, .1)
	progress := O{"time": "progress"}
	h := calc("mul", start, calc("sub", 1., progress))
	separate := calc("gt", h, 1e-6)
	g := l.graph(66, 212, 661, 430, -1.45, 2.8, -.65, 6.25)
	g.axes(1, 1)
	arg := O{"input": "x"}
	g.path("curve", "y = x²", "curve", "#8CB2F4", 4.2, O{"expr": calc("mul", arg, arg), "errorPx": .45})
	g.path("tangent", t("切线", "Tangent"), "tangent", teal, 3., O{"curveId": "curve", "x": a})
	// At h=0 there is no secant to draw. Keep its inactive expression
	// well-defined and show only the tangent and the exact limiting slope.
	g.path("secant", t("割线", "Secant"), "secant", amber, 3.3, O{"curveId": "curve", "x": a, "delta": calc("if", separate, h, .1)})
	g.point("P", "P", teal, O{"curveId": "curve", "x": a})
	g.point("Q", "Q", amber, O{"curveId": "curve", "x": calc("add", a, h)})
	g.label("pLabel", "P", "P", teal, -34, -42)
	g.label("qLabel", "Q", "Q", amber, -40, -43)
	l.bindValue("qLabel", "visible", calc("gt", h, .2))
	for _, id := range []string{"secant", "Q", "slope", "slopeLabel"} {
		l.bindValue(id, "visible", separate)
	}
	l.text("function", "f(x) = x²", 800, 210, 393, 60, 36, "#F3F7FF", 670)
	g.readout("contact", "a = 0.60", "a = {{a}}       h = {{h}}", "#AEC7DF", 802, 276, 410, 49, 25, slot("a", a, 2), slot("h", h, 2))
	l.shape("divider", "rect", 803, 341, 387, 2, "#2B425F")
	l.text("slopeLabel", t("割线斜率    h ≠ 0", "Secant slope    h ≠ 0"), 803, 365, 413, 44, 23, amber, 590)
	g.readout("slope", "2a + h", "2a + h  =  {{m}}", amber, 801, 411, 405, 53, 30, slot("m", calc("add", calc("mul", 2., a), h), 2))
	l.text("limit", t("当 h → 0，斜率趋近 2a。", "As h → 0, the slope tends to 2a."), 802, 383, 417, 74, 25, "#E3EFFB", 570)
	l.bindValue("limit", "visible", calc("not", separate))
	l.text("derivativeLabel", t("切线斜率", "Tangent slope"), 803, 497, 414, 44, 23, teal, 590)
	g.readout("derivative", "f′(a) = 2a", "f′(a) = 2a  =  {{m}}", teal, 801, 548, 421, 60, 30, slot("m", calc("mul", 2., a), 2))
	l.steps = append(l.steps, O{"id": "limit", "title": t("让间隔 h 趋近于零", "Let h tend to zero"), "minDurationMs": 4800., "ops": []any{}})
	l.finish(t("割线趋近切线", "Secant to tangent"))
}
