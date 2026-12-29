package store

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var Lessons = strings.Fields("sine waves sort sortCompare linear tangent rearrange contours gridRule spring vortex layers")
var Examples = append(strings.Fields("flow comparison curve matrix camera summary"), Lessons...)

// NewExample supplies ordinary editable records. The same factory is used by the
// application, CLI and public regression fixtures. Prefix is empty for a new
// document; inserting one into an existing book allocates a fresh namespace.
func NewExample(kind, lang, prefix string) (O, error) {
	if lang != "" && lang != "zh" && lang != "en" {
		return nil, issue("INVALID_ARGUMENT", "/language", lang)
	}
	if !slices.Contains(Examples, kind) {
		return nil, issue("NOT_FOUND", "/example", kind)
	}
	label := func(zh, en string) string {
		if lang == "en" {
			return en
		}
		return zh
	}
	d := NewPresentation()
	sc := Find(d, "scenes", "s1")
	page := Find(d, "slides", "p1")
	sid, pid := prefix+"scene", prefix+"page"
	sc["id"] = sid
	page["id"] = pid
	page["sceneId"] = sid
	Obj(List(d["sections"])[0])["slideIds"] = []any{pid}
	if slices.Contains(Lessons, kind) {
		return newLesson(kind, d, sc, page, prefix, label)
	}
	accent, hot, ink, gray := "#2457D6", "#D04E23", "#152943", "#506785"
	heading := map[string]string{
		"flow":       label("一份订单如何进入配送环节", "How an order reaches dispatch"),
		"comparison": label("三条线路的平均等候时间", "Average wait by transit line"),
		"curve":      label("系数 a 决定抛物线的开口", "The coefficient a changes the parabola"),
		"matrix":     label("五种方案的单位成本", "Unit cost across five designs"),
		"camera":     label("齿轮半径决定传动比", "Gear radius sets the speed ratio"),
		"summary":    label("实验室用电的三个变化", "Three changes in lab energy use"),
	}[kind]
	Obj(d["meta"])["title"] = heading
	page["title"] = heading
	page["background"] = "#F8FAFE"
	dataset := prefix + "values"
	entity := prefix + "concept"
	cid := prefix + "design"
	rows := []any{}
	datum := func(id string, name string, value any) {
		rows = append(rows, O{"id": id, "values": O{"name": name, "value": value}})
	}
	elements := []any{}
	relations := []any{}
	steps := []any{}
	slots := O{}
	add := func(o O) {
		elements = append(elements, o)
		if o["type"] != "edge" {
			slots[Str(o["id"])] = o["id"]
		}
	}
	txt := func(id, s string, x, y, w, h, size int, color string, bold bool) O {
		weight := 450
		if bold {
			weight = 680
		}
		return O{"id": id, "type": "text", "content": s, "x": x, "y": y, "w": w, "h": h, "style": O{"fontSize": size, "color": color, "fontWeight": weight}}
	}
	block := func(id, text string, x, y, w, h int, bg string) O {
		return O{"id": id, "type": "shape", "shape": "rect", "x": x, "y": y, "w": w, "h": h, "text": text, "style": O{"bg": bg, "radius": 12, "fontSize": 30, "fontWeight": 650, "color": "#FFFFFF"}}
	}
	bind := func(id, row, property, suffix string) {
		params := O{"property": property, "datasetId": dataset, "rowId": row, "columnId": "value", "format": "text", "suffix": suffix}
		relations = append(relations, O{"id": "data_" + id, "type": "data", "targetId": id, "params": params})
	}
	step := func(id, title, target string) {
		ops := []any{}
		if target != "" {
			ops = append(ops, O{"op_id": "focus_" + target, "action": "update", "targetId": target, "set": O{"opacity": 1.}, "anim": O{"type": "morph", "duration": 280}})
		}
		steps = append(steps, O{"id": id, "title": title, "ops": ops})
	}
	add(txt("series", label("教学示例　/　示意数据", "TEACHING EXAMPLE    /    ILLUSTRATIVE DATA"), 66, 44, 1100, 35, 20, accent, true))
	add(txt("title", heading, 64, 95, 1160, 74, 42, ink, true))
	add(block("rule", "", 66, 181, 1148, 2, "#D7E0EF"))
	footer := label("示意数值仅用于讲解。", "All values are illustrative.")
	switch kind {
	case "flow", "summary":
		names := []string{label("下单", "Order"), label("分拣", "Sort"), label("发货", "Dispatch")}
		values := []string{label("核对收货信息", "Check the address"), label("按目的地分组", "Group by destination"), label("交接给承运人", "Hand off to a carrier")}
		if kind == "summary" {
			names = []string{label("用电量", "Energy"), label("高峰负荷", "Peak load"), label("单位成本", "Unit cost")}
			values = []string{"−12%", "−7%", "+3%"}
			footer = label("与上月相比，用电量和峰值负荷下降，单位成本上升。", "Energy and peak load fell from last month, while unit cost rose.")
		}
		for i, name := range names {
			num := strconv.Itoa(i + 1)
			id := "part" + num
			value := "value" + num
			x := 70 + i*404
			datum(id, name, values[i])
			add(txt("step"+num, "0"+num, x, 252, 260, 47, 24, gray, true))
			b := block(id, name, x, 322, 320, 98, []string{accent, "#137C78", hot}[i])
			b["opacity"] = .6
			add(b)
			add(txt(value, values[i], x, 455, 355, 88, 26, ink, true))
			bind(value, id, "content", "")
			relations = append(relations, O{"id": "tag" + num, "type": "follow", "sourceId": id, "targetId": value, "params": O{"dy": 133}})
			if kind == "flow" && i > 0 {
				add(O{"id": "edge" + num, "type": "edge", "from": "part" + strconv.Itoa(i), "to": id, "style": O{"stroke": "#6D84A4", "strokeWidth": 3}})
			}
			step("s"+num, name, id)
		}
		if kind == "flow" {
			footer = label("每个箭头表示一次责任交接。", "Each arrow marks a handoff.")
		}
	case "comparison":
		suffix := label(" 分钟", " min")
		for i, n := range []int{8, 15, 11} {
			key := strconv.Itoa(i)
			id := "line" + key
			name := []string{"A", "B", "C"}[i]
			y := 247 + 116*i
			datum(id, name, n)
			add(txt("name"+key, name, 78, y+5, 80, 64, 34, ink, true))
			bar := block(id, "", 170, y, n*49, 65, []string{accent, hot, "#137C78"}[i])
			bar["opacity"] = .65
			add(bar)
			add(txt("val"+key, strconv.Itoa(n)+suffix, 195+n*49, y+7, 240, 63, 30, ink, true))
			relations = append(relations, O{"id": "bar" + key, "type": "data", "targetId": id, "params": O{"datasetId": dataset, "rowId": id, "columnId": "value", "property": "w", "format": "number", "scale": 49}}, O{"id": "label" + key, "type": "follow", "sourceId": id, "targetId": "val" + key, "params": O{"u": 1, "targetU": 0, "dx": 24, "dy": 7}})
			bind("val"+key, id, "content", suffix)
			step("s"+key, name, id)
		}
		footer = label("条形长度与平均等候时间成正比，所有线路使用同一刻度。", "All bars use the same scale. A longer bar means a longer wait.")
	case "curve":
		datum("formula", "f(x)", "y = a · x²")
		add(txt("formula", "y = a · x²", 78, 270, 380, 110, 53, accent, true))
		bind("formula", "formula", "content", "")
		add(txt("value", "a = 1", 80, 405, 350, 65, 34, hot, true))
		add(block("xaxis", "", 475, 530, 680, 2, "#A4B6D4"))
		add(block("yaxis", "", 813, 223, 2, 341, "#A4B6D4"))
		sc["variables"] = []any{O{"id": "a", "type": "number", "initial": 1.}}
		sc["controls"] = []any{O{"id": "slope", "kind": "handle", "elementId": "point30", "axis": "up", "travel": 244.125, "variableId": "a", "label": "a", "min": .25, "max": 2., "step": .25}}
		bindings := []any{O{"targetId": "value", "property": "content", "expr": O{"op": "concat", "args": []any{"a = ", O{"var": "a"}}}, "fallback": "a = 1"}}
		for i := -15; i <= 15; i++ {
			id := "point" + strconv.Itoa(i+15)
			rise := float64(i*i) * .62
			pt := block(id, "", 807+i*21, 523-int(rise), 14, 14, accent)
			pt["shape"] = "ellipse"
			center := 523.
			if i == 15 {
				center = 515
				pt = block(id, "", 799+i*21, 515-int(rise), 30, 30, hot)
				pt["shape"] = "ellipse"
				pt["alt"] = label("拖动调整系数 a", "Drag to adjust a")
			}
			add(pt)
			bindings = append(bindings, O{"targetId": id, "property": "y", "expr": O{"op": "sub", "args": []any{center, O{"op": "mul", "args": []any{O{"var": "a"}, rise}}}}, "fallback": center - rise})
		}
		sc["bindings"] = bindings
		footer = label("上下拖动右端圆点调节 a。横坐标不变，纵坐标按比例变化。", "Drag the right endpoint up or down. Each x stays fixed while y scales with a.")
	case "camera":
		datum("ratio", "ratio", "2 : 1")
		for i, n := range []int{168, 84} {
			id := "gear" + strconv.Itoa(i)
			x := 345 + i*252
			disk := block(id, []string{"2r", "r"}[i], x-n, 388-n, n*2, n*2, []string{accent, hot}[i])
			disk["shape"] = "ellipse"
			add(disk)
			for j := range 4 {
				mark := block(fmt.Sprintf("mark%d_%d", i, j), "", x+[]int{-4, n - 28, -4, -n + 20}[j], 388+[]int{-n + 20, -4, n - 28, -4}[j], 8, 8, "#FFFFFF")
				add(mark)
			}
		}
		add(txt("ratio", "2 : 1", 834, 318, 310, 115, 72, ink, true))
		bind("ratio", "ratio", "content", "")
		add(txt("caption", label("节圆半径之比", "Pitch radius ratio"), 835, 438, 360, 65, 27, gray, false))
		for i, cam := range []O{{"x": 513, "y": 388, "zoom": 2.35}, {"x": 640, "y": 360, "zoom": 1.}} {
			id := "camera" + strconv.Itoa(i)
			steps = append(steps, O{"id": id, "title": []string{label("观察接触点", "Contact point"), label("回到全图", "Overview")}[i], "ops": []any{O{"op_id": id, "action": "camera", "to": cam, "anim": O{"type": "camera3d", "duration": 680}}}})
		}
		footer = label("节圆相切处线速度相同，小轮转速是大轮的两倍。", "Equal tangential speed at contact makes the smaller wheel spin twice as fast.")
	case "matrix":
		sc["mode"] = "overview"
		sc["arrangement"] = "grid"
		sc["linked"] = true
		views := []any{}
		for i, n := range []int{46, 39, 52, 34, 48} {
			letter := string(rune('A' + i))
			part := prefix + "view" + letter
			datum(letter, letter, n)
			bar := block("bar", "", 110, 355, 17*n, 95, []string{accent, "#137C78", hot, "#7952B3", "#3D638C"}[i])
			scn := O{"id": part, "title": letter, "base": O{"elements": []any{txt("number", strconv.Itoa(n), 96, 84, 890, 226, 147, ink, true), bar, txt("units", label("单位成本（元）", "Cost per unit (CNY)"), 110, 510, 1100, 90, 54, gray, false)}}, "steps": []any{}, "relations": []any{
				O{"id": "value", "type": "data", "targetId": "number", "params": O{"datasetId": dataset, "rowId": letter, "columnId": "value", "property": "content", "format": "text"}},
				O{"id": "length", "type": "data", "targetId": "bar", "params": O{"datasetId": dataset, "rowId": letter, "columnId": "value", "property": "w", "format": "number", "scale": 17}},
			}}
			d["scenes"] = append(List(d["scenes"]), scn)
			views = append(views, O{"id": "pane" + letter, "sceneId": part, "title": label("方案 ", "Design ") + letter})
		}
		sc["views"] = views
		sc["viewLayout"] = O{"region": O{"x": 75, "y": 218, "w": 1130, "h": 357}, "gap": 16}
		footer = label("选择栏头查看单个方案，按住 Shift 选择两个方案进行比较。", "Select a heading to focus. Shift-select two designs to compare.")
	}
	add(txt("footer", footer, 66, 617, 1150, 67, 23, gray, false))
	sc["base"] = O{"elements": elements}
	sc["steps"] = steps
	sc["relations"] = relations
	if len(steps) > 0 {
		ids := []any{}
		for _, v := range steps {
			ids = append(ids, Obj(v)["id"])
		}
		sc["beats"] = []any{O{"id": "main", "title": heading, "stepIds": ids, "publicText": footer, "entityIds": []any{entity}}}
	}
	sc["occurrences"] = []any{O{"id": "heading", "elementId": "title", "entityId": entity}}
	d["entities"] = []any{O{"id": entity, "role": "title", "name": heading, "source": label("示意数据", "Illustrative data")}}
	d["datasets"] = []any{O{"id": dataset, "title": heading, "rows": rows, "columns": []any{O{"id": "name", "title": label("名称", "Name")}, O{"id": "value", "title": label("数值", "Value")}}}}
	params := []any{O{"id": "heading", "type": "text", "labelZh": "标题", "labelEn": "Title", "default": heading, "bindings": []any{O{"slot": "title", "property": "content"}}}, O{"id": "accent", "type": "color", "labelZh": "强调色", "labelEn": "Accent", "default": accent, "bindings": []any{O{"slot": "series", "property": "style.color"}}}}
	slotList := []any{}
	for _, o := range elements {
		if k := Str(Obj(o)["id"]); Has(slots, k) {
			slotList = append(slotList, k)
		}
	}
	d["components"] = []any{O{"id": cid, "family": cid, "name": heading, "version": 1, "parameters": params, "slots": slotList, "fallback": O{"kind": "elements", "stepId": ""}}}
	sc["instances"] = []any{O{"id": "example", "componentId": cid, "slots": slots}}
	p, e := Compile(d)
	if e != nil {
		return nil, e
	}
	// The zoom intentionally frames only the contact point. A moved
	// element, camera or changed animation invalidates its allowance.
	if kind == "camera" {
		var intents []any
		for _, step := range []int{1, 2} {
			for _, id := range strings.Fields("caption footer gear0 mark0_3 ratio rule series title") {
				if sig := IntentSignature(p, sid, id, "", step); sig != "" {
					intents = append(intents, O{"id": fmt.Sprintf("lens_%d_%s", step, id), "sceneId": sid, "elementId": id, "code": "OUTSIDE_PAGE", "step": step, "signature": sig})
				}
			}
		}
		d["x-visualIntent"] = intents
	}
	return d, nil
}
