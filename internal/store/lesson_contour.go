package store

import "slices"

// An asymmetric cutout distinguishes correspondence from merely matching
// array indices. The second key intentionally starts at the hole and reverses
// both paths. The separate curve tests length-based drawing on a wide canvas.
func (l *lesson) contourLesson() {
	t := l.tx
	l.head(t("矢量图形    /    轮廓与弧长", "VECTOR PATHS    /    CONTOURS AND ARC LENGTH"), t("孔洞随轮廓变形，标注跟着笔尖移动", "A cutout morphs as a label follows the pen"))
	l.text("cutLabel", t("内外轮廓", "Outer and inner paths"), 90, 213, 456, 45, 25, "#B6CAE3", 560)
	l.text("lengthLabel", t("沿弧长绘制", "Trace by arc length"), 706, 213, 490, 45, 25, "#B6CAE3", 560)
	l.shape("divider", "rect", 630, 211, 2, 387, "#28425D")
	start := []any{O{"x": .04, "y": .08}, O{"x": .96, "y": .08}, O{"x": .96, "y": .92}, O{"x": .04, "y": .92}, O{"x": .20, "y": .31, "move": true}, O{"x": .20, "y": .72}, O{"x": .6, "y": .72}, O{"x": .6, "y": .31}}
	oval := func(x, y, rx, ry float64, rev bool) []any {
		h, v := rx*.55228475, ry*.55228475
		points := []any{
			O{"x": x + rx, "y": y, "inX": x + rx, "inY": y - v, "outX": x + rx, "outY": y + v},
			O{"x": x, "y": y + ry, "inX": x + h, "inY": y + ry, "outX": x - h, "outY": y + ry},
			O{"x": x - rx, "y": y, "inX": x - rx, "inY": y + v, "outX": x - rx, "outY": y - v},
			O{"x": x, "y": y - ry, "inX": x - h, "inY": y - ry, "outX": x + h, "outY": y - ry},
		}
		if rev {
			slices.Reverse(points)
			for _, raw := range points {
				p := Obj(raw)
				p["outX"], p["inX"] = p["inX"], p["outX"]
				p["outY"], p["inY"] = p["inY"], p["outY"]
			}
		}
		return points
	}
	inner, outer := oval(.61, .5, .18, .25, false), oval(.5, .5, .48, .48, true)
	Obj(outer[0])["move"] = true
	ring := l.shape("ring", "freeform", 113, 275, 404, 305, "#53DBC2")
	ring["appearance"] = O{"geometry": O{"points": start, "closed": true}}
	trail := []any{O{"x": 0., "y": .8, "outX": .22, "outY": -.62}, O{"x": .62, "y": .64, "inX": .35, "inY": 1.3, "outX": .73, "outY": .43}, O{"x": 1., "y": .1, "inX": .92, "inY": .65}}
	curve := l.shape("curve", "freeform", 716, 314, 434, 216, "transparent")
	curve["style"] = O{"bg": "transparent", "borderWidth": 5., "border": "#FFBA6B"}
	// The resting page shows the pen at the origin, even before motion is sampled.
	curve["appearance"] = O{"geometry": O{"points": []any{O{"x": 0., "y": .8}, O{"x": .0001, "y": .7994}}}}
	point := l.shape("pen", "ellipse", 706, 476, 20, 20, "#FFBA6B")
	point["style"] = O{"bg": "#FFBA6B", "borderWidth": 2., "border": "#FFFFFF"}
	l.text("pointLabel", "P", 722, 435, 50, 45, 25, "#FFCB8E", 630)
	l.scene["relations"] = []any{
		O{"id": "trackPen", "sourceId": "curve", "targetId": "pen", "type": "follow", "params": O{"port": -1.}},
		O{"id": "labelPen", "sourceId": "curve", "targetId": "pointLabel", "type": "anchor", "params": O{"port": -1., "dx": 20., "dy": -36.}},
	}
	l.member(l.text("explain", t("内外轮廓分别配对。曲线按经过的长度逐渐显现。", "The contours pair separately. The stroke advances by distance along the curve."), 90, 600, 1100, 49, 24, "#C7D8EB", 540))
	l.params = append(l.params, O{"id": "explainInk", "type": "color", "default": "#C7D8EB", "label": t("讲解文字", "Explanation"), "bindings": []any{O{"slot": "explain", "property": "style.color"}}})
	morph := lessonAction("cutout", "shapePath", "ring", 3600.)
	morph["shapeKeys"] = []any{O{"t": 0., "points": start, "closed": true}, O{"t": 1., "points": append(inner, outer...), "closed": true}}
	draw := lessonAction("drawing", "shapePath", "curve", 3600.)
	draw["shapeKeys"] = []any{O{"t": 0., "points": trail, "trim": []any{0., .0002}}, O{"t": 1., "points": trail}}
	l.steps = append(l.steps, O{"id": "move", "title": t("轮廓形变与路径裁切", "Morph contours and trim the path"), "ops": []any{}, "motion": []any{morph, draw}})
	l.finish(t("轮廓说明", "Contour caption"))
	Obj(List(l.doc["components"])[0])["atomic"] = false
}
