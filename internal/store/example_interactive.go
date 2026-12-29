package store

import (
	"fmt"
	"math"
)

// Lessons are ordinary editable records. Only deck-wide identities need the
// insertion prefix. Scenes keep stable local keys when copied between books.
type lesson struct {
	doc, scene, page        O
	tx                      func(string, string) string
	prefix                  string
	elements, steps, params []any
	members                 []any
	slots                   O
}

func newLesson(kind string, doc, sc, page O, prefix string, tx func(string, string) string) (O, error) {
	l := &lesson{doc: doc, scene: sc, page: page, prefix: prefix, tx: tx, slots: O{}, params: []any{}, steps: []any{}}
	page["background"] = "#0B1525"
	switch kind {
	case "layers":
		l.layerLesson()
	case "spring":
		l.spring()
	case "vortex":
		if err := l.vortex(); err != nil {
			return nil, err
		}
	case "gridRule":
		if err := l.grouping(); err != nil {
			return nil, err
		}
	case "contours":
		l.contourLesson()
	case "rearrange":
		if err := l.rearrange(); err != nil {
			return nil, err
		}
	case "linear":
		l.linear()
	case "tangent":
		l.tangent()
	case "sortCompare":
		l.sortingPair()
	case "sort":
		l.sorting()
	case "sine":
		l.sine()
	case "waves":
		l.waves()
	}
	if _, err := Compile(doc); err != nil {
		return nil, err
	}
	return doc, nil
}
func (l *lesson) add(o O) O {
	l.elements = append(l.elements, o)
	return o
}
func (l *lesson) member(o O) O {
	id := Str(o["id"])
	l.slots[id] = id
	l.members = append(l.members, id)
	return o
}
func (l *lesson) text(id, body string, x, y, w, h, size float64, color string, weight int) O {
	return l.add(O{"id": id, "type": "text", "content": body, "x": x, "y": y, "w": w, "h": h, "style": O{"fontSize": size, "color": color, "fontWeight": weight}})
}
func (l *lesson) shape(id, shape string, x, y, w, h float64, fill string) O {
	return l.add(O{"id": id, "type": "shape", "shape": shape, "text": "", "x": x, "y": y, "w": w, "h": h, "style": O{"bg": fill, "borderWidth": 0.}})
}
func (l *lesson) head(label, title string) {
	Obj(l.doc["meta"])["title"] = title
	l.page["title"] = title
	l.text("section", label, 68, 42, 1148, 33, 19, "#64E1C8", 650)
	l.text("title", title, 65, 82, 1152, 67, 41, "#F3F7FF", 710)
	l.shape("line", "rect", 68, 167, 1144, 2, "#28425D")
}
func (l *lesson) finish(name string) {
	id := l.prefix + "model"
	l.scene["base"] = O{"elements": l.elements}
	l.scene["steps"] = l.steps
	l.doc["components"] = []any{O{"id": id, "atomic": true, "name": name, "family": id, "version": 1., "slots": l.members, "parameters": l.params, "fallback": O{"kind": "elements", "stepId": ""}}}
	l.scene["instances"] = []any{O{"id": "model", "componentId": id, "slots": l.slots}}
}
func (l *lesson) number(id, label, group, unit string, value, lo, hi, step float64, live bool) O {
	p := O{"id": id, "type": "number", "label": label, "group": group, "unit": unit, "min": lo, "max": hi, "default": value, "step": step, "bindings": []any{}, "presenter": live, "animatable": false}
	l.params = append(l.params, p)
	return p
}
func paramLink(p O, slot, action, prop string) {
	b := O{"slot": slot, "property": prop}
	if action != "" {
		b["actionId"] = action
	}
	p["bindings"] = append(List(p["bindings"]), b)
}
func lessonAction(id, kind, target string, ms float64) O {
	return O{"version": 1., "kind": kind, "id": id, "targets": []any{target}, "at": 0., "durationMs": ms, "ease": "linear"}
}

func (l *lesson) waves() {
	t := l.tx
	l.head(t("运动设计    /    粒子发射器", "MOTION DESIGN    /    PARTICLE EMITTERS"), t("同一组曲线可以承载不同速度的光流", "The same paths carry light at different speeds"))
	style, particles := t("外观", "Appearance"), t("粒子", "Particles")
	hue := O{"id": "tint", "label": t("起始色", "Start color"), "type": "color", "group": style, "default": "#5DE6FE", "bindings": []any{}, "animatable": false}
	l.params = append(l.params, hue)
	width := l.number("width", t("线宽", "Stroke"), style, "px", 1.5, .5, 4, .25, false)
	size := l.number("density", t("每条曲线的粒子数", "Particles per path"), particles, "", 48, 4, 144, 1, true)
	rate := l.number("rate", t("局部流速", "Local flow"), particles, "×", 1.4, .1, 4, .1, true)
	tail := l.number("trail", t("拖尾长度", "Trail length"), particles, "", .18, 0, 1, .01, true)
	motions := []any{}
	for i := 0; i < 12; i++ {
		k := float64(i) / 11
		path, local := []any{}, []any{}
		for j := 0; j <= 96; j++ {
			u := float64(j) / 96
			y := .5 + .26*math.Sin(u*math.Pi*2.25+k*1.74)*(1.3-.63*math.Cos(u*math.Pi*2))*.8 + (k-.5)*.14
			local = append(local, O{"x": u, "y": y})
			path = append(path, O{"x": 72 + 1136*u, "y": 196 + 383*y})
		}
		id := fmt.Sprintf("ribbon%02d", i+1)
		line := l.member(l.shape(id, "polyline", 72, 196, 1136, 383, "transparent"))
		line["name"] = fmt.Sprintf(t("光轨 %02d", "Path %02d"), i+1)
		line["style"] = O{"bg": "transparent", "border": "#2A6794", "borderWidth": 1.5}
		line["appearance"] = O{"geometry": O{"points": local}}
		aid := "emit_" + id
		m := With(lessonAction(aid, "particles", id, 9600), O{"path": path, "effect": "trail", "seed": float64(421 + i), "count": 48., "rate": 1.4, "trail": .18, "color": "#5DE6FE", "endColor": "#DBADFF"})
		motions = append(motions, m)
		paramLink(hue, id, aid, "color")
		paramLink(width, id, "", "style.borderWidth")
		paramLink(size, id, aid, "count")
		paramLink(rate, id, aid, "rate")
		paramLink(tail, id, aid, "trail")
	}
	l.text("legend", t("12 条轨迹", "12 PATHS"), 68, 550, 228, 48, 25, "#64E1C8", 650)
	l.text("comment", t("调整流速或粒子数，轨迹和播放时长保持不变。", "Vary the speed or density. The paths and duration stay fixed."), 285, 546, 927, 58, 24, "#B5C8E2", 470)
	l.steps = append(l.steps, O{"id": "flow", "title": t("沿轨迹流动", "Follow the paths"), "ops": []any{}, "motion": motions})
	l.finish(t("光流", "Light trails"))
}
