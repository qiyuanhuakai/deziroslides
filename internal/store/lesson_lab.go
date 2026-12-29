package store

import (
	"math"
	"strconv"
)

func (l *lesson) finishLab(name string) {
	l.member(Find(O{"elements": l.elements}, "elements", "title"))
	l.params = append(l.params, O{"id": "titleInk", "type": "color", "label": l.tx("标题颜色", "Title color"), "default": "#F3F7FF", "bindings": []any{O{"slot": "title", "property": "style.color"}}})
	l.finish(name)
	Obj(List(l.doc["components"])[0])["atomic"] = false
}

func (l *lesson) grouping() error {
	l.head(l.tx("规则生成   /   稳定分组", "RULE GENERATOR   /   STABLE PARTITION"), l.tx("以 10 为界分组，组内保持输入顺序", "Group at 10 and keep the order within each group"))
	rows := []any{}
	for i, v := range []int{3, 14, 8, 10, 5, 19, 1, 13, 17, 4, 2, 16} {
		rows = append(rows, O{"id": "v" + strconv.Itoa(i+1), "value": float64(v)})
	}
	l.shape("keyLow", "ellipse", 72, 214, 16, 16, "#64E1C8")
	l.shape("keyHigh", "ellipse", 444, 214, 16, 16, "#FFBF67")
	l.text("low", l.tx("第一行    x < 10", "Top row     x < 10"), 100, 202, 426, 40, 23, "#64E1C8", 610)
	l.text("high", l.tx("第二行    x ≥ 10", "Bottom row     x ≥ 10"), 472, 202, 538, 40, 23, "#FFBF67", 610)
	l.shape("rule", "rect", 68, 554, 1144, 2, "#28425D")
	l.text("trace", l.tx("跟踪 14 和 10", "Follow 14 and 10"), 69, 581, 286, 48, 27, "#FFBF67", 650)
	l.text("explain", l.tx("14 先于 10 出现。分组后，它仍排在 10 前面。", "14 appears before 10 in the input and still comes first in its group."), 365, 581, 851, 70, 23, "#C9D6EA", 450)
	l.finishLab(l.tx("稳定分组", "Stable partition"))
	rule := O{"kind": "grid", "columns": 6., "input": rows, "frame": O{"x": 54., "y": 260., "w": 1172., "h": 262.}, "template": O{"text": "{{value}}", "size": 158., "fontSize": 42., "radius": 18., "fill": "#64E1C8", "accent": "#FFBF67"}}
	cmd := O{"generator_id": "samples", "rule": rule, "animate": false}
	if err := applyGenerator(l.scene, cmd); err != nil {
		return err
	}
	return applyGenerator(l.scene, With(cmd, O{"rule": With(rule, O{"groupBy": "x>=10"}), "animate": true}))
}

func (l *lesson) labPath(id, name, ink string, x, y, w, h, width float64) O {
	n := l.shape(id, "polyline", x, y, w, h, "transparent")
	n["name"] = name
	n["style"] = O{"bg": "transparent", "border": ink, "borderWidth": width}
	return n
}

func (l *lesson) spring() {
	t := l.tx
	l.head(t("力学    /    阻尼振动", "MECHANICS    /    DAMPED OSCILLATION"), t("阻尼越强，振幅衰减越快", "Damping controls how fast the oscillation decays"))
	l.slider("omega", t("固有角频率", "Natural frequency"), "rad/s", 4, .5, 8, .25)
	l.slider("damping", t("阻尼比", "Damping ratio"), "", .075, 0, .9, .025)
	l.text("explain", t("向右为正，位移从平衡位置量起。", "Displacement is measured to the right from equilibrium."), 68, 193, 744, 48, 22, "#AAC1D9", 520)
	l.shape("rail", "rect", 88, 300, 674, 2, "#35506A")
	l.shape("rest", "rect", 470, 250, 2, 100, "#FFB85B")
	l.shape("anchor", "rect", 84, 256, 13, 88, "#9EB2CF")
	l.labPath("coil", t("弹簧", "Spring"), "#95C3EE", 97, 284, 564, 32, 4)
	l.member(l.shape("mass", "ellipse", 625, 273, 54, 54, "#65E8CE"))
	l.text("label", t("平衡位置", "Equilibrium"), 387, 351, 232, 36, 19, "#FFC06A", 600)
	l.shape("chart", "rect", 68, 412, 709, 210, "#11253B")
	l.shape("time", "rect", 81, 516, 682, 2, "#37587B")
	l.labPath("trace", "x(t)", "#65E8CE", 82, 418, 680, 198, 3.5)
	l.text("vertical", "x", 40, 424, 25, 30, 19, "#B1C8E0", 500)
	l.text("measure", t("位移 x(t)", "Displacement x(t)"), 70, 360, 311, 38, 19, "#ADC6DE", 500)
	l.text("interval", "0 – 8 s", 695, 360, 108, 38, 19, "#ADC6DE", 500)
	l.shape("aside", "rect", 808, 219, 2, 401, "#28425D")
	l.text("formula", "x″ + 2ζω x′ + ω²x = 0", 850, 222, 366, 56, 29, "#FFFFFF", 650)
	l.text("init", t("初始位移为 180 px，初速度为零。", "The mass starts 180 px from equilibrium with zero velocity."), 851, 300, 351, 96, 23, "#C4D7EC", 450)
	l.text("hint", t("调大阻尼比 ζ，观察接下来几个波峰的高度。", "Increase ζ and compare the next few peaks."), 851, 421, 351, 112, 24, "#FFCA7D", 600)
	l.member(l.text("meter", "t = 0.00 s", 852, 563, 365, 67, 18, "#64E1C8", 550))
	l.scene["simulations"] = []any{O{"id": "oscillator", "version": 1., "kind": "spring", "targetId": "mass", "coilId": "coil", "readoutId": "meter", "plotId": "trace", "plotRange": 214.,
		"initial": O{"x": 180.}, "origin": O{"x": 472., "y": 300.}, "anchor": O{"x": 96., "y": 300.}, "rate": 120., "durationMs": 8000., "seed": 23., "integrator": "rk4", "stopsMs": []any{4000., 8000.},
		"controls": []any{O{"property": "omega", "variableId": "omega"}, O{"property": "damping", "variableId": "damping"}}}}
	l.steps = []any{O{"id": "release", "title": t("释放质量块", "Release the mass"), "minDurationMs": 4000., "ops": []any{}}, O{"id": "decay", "title": t("比较后续振幅", "Compare later peaks"), "minDurationMs": 4000., "ops": []any{}}}
	l.finishLab(t("阻尼振动", "Damped oscillation"))
}

func (l *lesson) vortex() error {
	t := l.tx
	l.head(t("向量场    /    旋转", "VECTOR FIELDS    /    ROTATION"), t("角速度相同时，线速度与半径成正比", "Linear speed scales with radius at fixed angular speed"))
	l.slider("spin", t("角速度", "Angular speed"), "rad/s", 1, .25, 3, .25)
	l.shape("fieldPanel", "rect", 130, 195, 480, 480, "#101F35")
	l.text("formula", "v = (–ωy, ωx)", 706, 216, 522, 66, 41, "#FFFFFF", 690)
	l.text("explain", t("箭头指向速度方向，长度表示相对速率。", "Arrows show direction. Their lengths show relative speed."), 708, 307, 470, 112, 25, "#CCDDF2", 480)
	l.shape("divider", "rect", 709, 442, 467, 2, "#28425D")
	l.text("observation", t("两点绕同一中心运动。每转一圈，外侧点走过的路程是内侧点的两倍。", "Both markers turn through the same angle. The outer marker travels twice as far."), 708, 457, 474, 160, 24, "#FFCC80", 550)
	l.text("axis", t("原点在中心，y 轴向上。", "Origin at center, y points up."), 708, 625, 481, 39, 19, "#9BB7D5", 500)
	l.steps = []any{O{"id": "turn", "title": t("跟踪两个质点", "Follow two markers"), "minDurationMs": 6284., "ops": []any{}}}
	l.finishLab(t("旋转向量场", "Rotating field"))
	rule := O{"kind": "field", "series": O{"count": 196.}, "columns": 14., "frame": O{"x": 135., "y": 200., "w": 470., "h": 470.}, "template": O{"fill": "#3A688C"}}
	if err := applyGenerator(l.scene, O{"generator_id": "velocity", "animate": false, "rule": rule}); err != nil {
		return err
	}
	l.elements = List(Obj(l.scene["base"])["elements"])
	for i, key := range []string{"outer", "inner"} {
		color := []string{"#FFBC69", "#58F1D7"}[i]
		radius := []float64{190., 95.}[i]
		l.labPath(key+"Trail", t("轨迹", "Trace"), color, 370-radius, 435-radius, 2*radius, 2*radius, 3)
		l.shape(key, "ellipse", 370+radius-10, 425, 20, 20, color)
		l.scene["simulations"] = append(List(l.scene["simulations"]), O{"version": 1., "id": key + "Motion", "kind": "field", "targetId": key, "trailId": key + "Trail", "origin": O{"x": 370., "y": 435.}, "initial": O{"x": radius}, "durationMs": 6284., "controls": []any{O{"variableId": "spin", "property": "spin"}}})
	}
	Obj(l.scene["base"])["elements"] = l.elements
	return nil
}

func (l *lesson) layerLesson() {
	t := l.tx
	l.head(t("图层合成    /    局部遮罩", "LAYER COMPOSITING    /    LOCAL MASKS"), t("遮罩只限制光晕，保留完整路径", "A mask limits the glow while the path stays intact"))
	l.shape("panel", "rect", 68, 211, 724, 390, "#101E35")
	for i := 0; i < 5; i++ {
		l.shape("grid"+strconv.Itoa(i), "rect", 107, 260+float64(i)*70, 646, 1, "#223953")
	}
	l.shape("boundary", "rect", 430, 235, 2, 330, "#7892AB")
	l.text("left", t("光晕可见", "Glow visible"), 113, 223, 218, 35, 18, "#64E1C8", 650)
	l.text("right", t("光晕被遮挡", "Glow masked"), 465, 223, 286, 35, 18, "#AAC2DA", 650)
	path := l.labPath("wave", t("信号", "Signal"), "#60F0DC", 119, 299, 620, 198, 7)
	points := []any{}
	for i := 0; i <= 160; i++ {
		u := float64(i) / 160
		points = append(points, O{"x": u, "y": .5 - .43*math.Sin(4*math.Pi*u)})
	}
	path["appearance"] = O{"geometry": O{"points": points}}
	l.shape("start", "ellipse", 110, 389, 18, 18, "#D1FFF6")
	l.shape("end", "ellipse", 730, 389, 18, 18, "#D1FFF6")
	l.shape("cursor", "ellipse", 110, 531, 18, 18, "#FFBE63")
	l.text("key", t("橙色点从左向右匀速移动。", "The orange dot moves to the right at constant speed."), 70, 618, 722, 47, 21, "#FFC978", 520)
	for i, row := range [][2]string{
		{t("原始路径", "Source path"), t("两边是同一条可编辑的曲线。", "Both halves belong to one editable curve.")},
		{t("发光", "Glow"), t("复制轮廓，模糊后放在路径下方。", "Blur a copy and place it behind the line.")},
		{t("光晕遮罩", "Mask the glow"), t("遮罩只作用于光晕。右半段的线条依然清晰。", "Mask only the glow. The line stays sharp on the right.")},
	} {
		y := 212. + float64(i)*147
		l.text("num"+strconv.Itoa(i), "0"+strconv.Itoa(i+1), 837, y, 62, 44, 24, "#6BE5CF", 690)
		l.text("label"+strconv.Itoa(i), row[0], 893, y, 317, 44, 26, "#F3F7FF", 670)
		l.text("body"+strconv.Itoa(i), row[1], 893, y+45, 318, 97, 21, "#ACC3DB", 450)
	}
	l.steps = []any{O{"id": "scan", "title": t("沿路径扫描", "Follow the signal"), "minDurationMs": 3200., "ops": []any{O{"op_id": "move", "targetId": "cursor", "action": "update", "at": 0., "set": O{"x": 730.}, "anim": O{"type": "morph", "duration": 3200., "ease": "linear"}}}}}
	l.scene["composites"] = []any{
		O{"id": "paper", "version": 1., "targets": []any{"panel"}, "effects": []any{O{"kind": "texture", "pattern": "grain", "period": 2., "color": "#6085A6", "opacity": .1, "seed": 5.}}},
		O{"id": "neon", "version": 1., "targets": []any{"wave", "start", "end"}, "effects": []any{
			O{"kind": "glow", "radius": 11., "color": "#16FCD7", "strength": 3.},
			O{"kind": "mask", "scope": "effect", "shape": "rect", "region": O{"x": -.2, "y": -.5, "w": .7, "h": 2.}, "feather": 1.}}},
		O{"id": "shutter", "version": 1., "targets": []any{"cursor"}, "effects": []any{O{"kind": "motionBlur", "shutterMs": 110., "samples": 11.}}},
	}
	l.finishLab(t("局部遮罩", "Local mask"))
}
