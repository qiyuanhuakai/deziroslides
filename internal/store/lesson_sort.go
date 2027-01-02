package store

import (
	"fmt"
	"math"
	"slices"
	"strconv"
)

func sortID(id string) string   { return "item_" + id }
func sortStep(id string) string { return "event_" + id }

// Legacy algorithm frames retain their editable layout. Their inputs are
// already recorded events, including when an external trace was supplied.
type lesson struct {
	doc, page       O
	tx              func(string, string) string
	elements, steps []any
}

func (l *lesson) add(o O) O {
	l.elements = append(l.elements, o)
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
func sortingBaseline(model O) ([]any, []any) {
	l := lesson{doc: O{"meta": O{}}, page: O{}, tx: func(zh, en string) string {
		if model["language"] == "en" {
			return en
		}
		return zh
	}}
	l.sortVisuals(model)
	return l.elements, l.steps
}

func (l *lesson) sortVisuals(model O) {
	t := l.tx
	input := List(model["input"])
	brief := model["route"] == "brief"
	external := model["kind"] == "trace"
	bubble := model["kind"] == "bubble"
	topic := t("稳定排序保留相等元素的原始顺序", "Stable sorts keep equal keys in order")
	tag := t("算法    /    插入排序", "ALGORITHMS    /    INSERTION SORT")
	if bubble {
		tag = t("算法    /    冒泡排序", "ALGORITHMS    /    BUBBLE SORT")
	}
	if external {
		topic = t("按事件追踪数组的变化", "Trace the array one event at a time")
		tag = t("算法    /    导入事件", "ALGORITHMS    /    IMPORTED EVENTS")
	}
	l.head(tag, topic)
	// The same cards can occupy half a screen in a comparison.
	section := Find(O{"elements": l.elements}, "elements", "section")
	Obj(section["style"])["fontSize"] = 24.
	section["h"] = 38.
	left, available := 68., 680.
	length := float64(len(input))
	stride := math.Min(154, available/length)
	width := stride - math.Min(13, stride*.15)
	origin := left + (available-stride*length)/2
	x := func(i int) float64 { return origin + float64(i)*stride }
	legend := t("数据项    /    字母标记原始身份", "ARRAY    /    LETTERS TRACK EACH ITEM")
	if external {
		legend = t("数据项    /    标识随数据移动", "ARRAY    /    IDENTITIES TRAVEL WITH VALUES")
	}
	l.text("arrayCaption", legend, left, 183, 675, 39, 24, "#A4BEDB", 570)
	values, badges := map[string]string{}, map[string]string{}
	useIndex := false
	for _, v := range input {
		if len(Str(Obj(v)["id"])) > 4 {
			useIndex = true
		}
	}
	if useIndex {
		Obj(l.elements[len(l.elements)-1])["content"] = t("数据项    /    编号标记输入时的位置", "ARRAY    /    NUMBERS TRACK INPUT POSITIONS")
	}
	for i, raw := range input {
		row := Obj(raw)
		key := Str(row["id"])
		val := strconv.Itoa(int(Num(row["value"], 0)))
		values[key] = val
		card := l.shape(sortID(key), "rect", x(i), 302, width, 94, "#174366")
		card["name"] = key + " · " + val
		card["text"] = val
		card["style"] = O{"bg": "#174366", "radius": math.Min(width/6, 16), "textAlign": "center", "verticalAlign": "middle", "fontSize": math.Min(55, width/(float64(len(val))*.66+.2)), "fontWeight": 680., "color": "#EFF8FF", "padding": 0.}
		badge := key
		if useIndex {
			badge = fmt.Sprintf("%02d", i+1)
		}
		badges[key] = badge
		node := l.text("identity_"+key, badge, x(i), 398, width, 36, math.Min(25, width/math.Max(1, float64(len(badge))*.75)), "#70DDCB", 680)
		Obj(node["style"])["textAlign"] = "center"
	}
	// The active pair remains visible at a stop, even after the pulse has ended.
	for _, id := range []string{"focusLeft", "focusRight"} {
		mark := l.shape(id, "rect", x(0), 285, width, 6, "#FFCB79")
		mark["opacity"] = 0.
	}
	l.shape("traceSeparator", "rect", 774, 215, 2, 389, "#2C455F")
	l.text("counterLabel", t("比较次数", "COMPARISONS"), 818, 207, 344, 38, 24, "#A4BEDB", 540)
	l.text("counter", "0", 818, 247, 360, 78, 49, "#FFCB79", 700)
	rows := []string{t("比较相邻元素", "Compare neighbors"), t("较大的元素右移", "Shift larger items right"), t("插入当前元素", "Insert the item"), t("排序完成", "Finish the sort")}
	if bubble {
		rows = []string{t("从右向左比较", "Compare right to left"), t("交换逆序相邻项", "Swap if out of order"), t("本轮最小值就位", "Fix the next minimum"), t("排序完成", "Finish the sort")}
	}
	if external {
		rows = []string{t("比较", "Compare"), t("移动", "Move"), t("插入", "Insert"), t("完成", "Finish")}
	}
	const lineY = 352.
	marker := l.shape("cursor", "rect", 815, lineY, 395, 51, "#1E4158")
	marker["style"] = O{"bg": "#1E4158", "radius": 8.}
	marker["opacity"] = 0.
	for i, v := range rows {
		y := lineY + float64(i)*62.
		l.text(fmt.Sprintf("line_%d", i), fmt.Sprintf("%02d    %s", i+1, v), 828, y+2, 382, 46, 24, "#DEEEFC", 580)
	}
	l.text("explain", t("从左到右，把每个元素插入前面的有序区间。", "Insert each item into the sorted prefix."), left, 511, 682, 92, 27, "#F3F7FF", 570)
	if bubble {
		Obj(l.elements[len(l.elements)-1])["content"] = t("每轮从右向左交换，最小值移到未排序区间的开头。", "Each right-to-left pass brings the minimum to the front of the unsorted range.")
	}
	if external {
		Obj(l.elements[len(l.elements)-1])["content"] = t("按导入的事件依次更新顺序。", "Follow the imported order changes.")
	}
	mode := t("精讲    /    显示每次比较和移动", "Detailed    /    Each comparison and move")
	if brief {
		mode = t("略讲    /    汇总每次插入的结果", "Brief    /    One stop per insertion")
	}
	if Has(model, "stops") {
		mode = t("自定义停顿", "Custom stops")
	}
	l.text("route", mode, left, 614, 1150, 48, 24, "#90AAC7", 470)
	narrative, _ := narrativeEvents(model)
	order := algorithmOrder(input)
	for _, st := range narrative {
		fact := st.fact
		a, b, k := Str(fact["a"]), Str(fact["b"]), Str(fact["kind"])
		sid := sortStep(Str(fact["id"]))
		ops := []any{}
		op := func(id string, props O, ms float64) O {
			ops = append(ops, O{"action": "update", "targetId": id, "op_id": sid + "_" + id, "set": props, "at": 0., "anim": O{"type": "morph", "duration": ms}})
			return Obj(ops[len(ops)-1])
		}
		display := func(id string) string { return values[id] + " (" + badges[id] + ")" }
		at := map[string]int{"compare": 0, "move": 1, "insert": 2, "done": 3}[k]
		desc := rows[at]
		if !external {
			switch k {
			case "compare":
				desc = fmt.Sprintf(t("比较 %s 和 %s。", "Compare %s with %s."), display(a), display(b))
				if values[a] == values[b] {
					desc += t(" 两者相等，保留原顺序。", " Equal keys stay in order.")
				}
			case "move":
				desc = fmt.Sprintf(t("%s 较大，向右移一位。", "Shift the larger item %s one position right."), display(a))
				if bubble {
					desc = fmt.Sprintf(t("交换 %s 和 %s，较小的数向左移。", "Swap %s and %s to move the smaller value left."), display(a), display(b))
				}
			case "insert":
				desc = fmt.Sprintf(t("%s 已就位，左侧区间已有序。", "Insert %s. The prefix is now sorted."), display(a))
			case "done":
				desc = t("数组已有序。相等元素保持了输入时的顺序。", "Sorted. Equal items retain their original order.")
			}
		} else if Str(fact["caption"]) != "" {
			desc = Str(fact["caption"])
		}
		op("cursor", O{"y": lineY + float64(at)*62., "opacity": 1.}, 230.)
		op("counter", O{"content": strconv.Itoa(st.comparisons)}, 0)
		op("explain", O{"content": desc}, 0)
		locations := map[string]int{}
		for i, v := range order {
			locations[Str(v)] = i
		}
		swapping := !slices.Equal(order, List(fact["order"]))
		order = List(fact["order"])
		for i, mark := range []string{"focusLeft", "focusRight"} {
			pick := []string{a, b}[i]
			props := O{"opacity": 0.}
			if pick != "" && k != "done" {
				for position, v := range order {
					if v == pick {
						props = O{"x": x(position), "opacity": 1.}
						break
					}
				}
			}
			if swapping {
				fade := op(mark, O{"opacity": 0.}, 45)
				fade["op_id"] = sid + "_hide_" + mark
				op(mark, props, 55)["at"] = 425.
			} else {
				op(mark, props, 160)
			}
		}
		var lanes [2][]any
		for j, v := range order {
			id := Str(v)
			if j == locations[id] {
				continue
			}
			side := 0
			if j > locations[id] {
				side = 1
			}
			for _, part := range []string{sortID(id), "identity_" + id} {
				op(part, O{"x": x(j)}, 270.)["at"] = 105.
				lanes[side] = append(lanes[side], part)
			}
		}
		step := O{"id": sid, "title": desc, "ops": ops, "minDurationMs": 480.}
		// Separate opposing moves before crossing. Each ID travels with
		// its card, and the offset returns to zero at the original stop.
		for side, ids := range lanes {
			if len(ids) == 0 {
				continue
			}
			shift := []float64{-72, 72}[side]
			track := O{"version": 1., "id": fmt.Sprintf("lane_%d_%s", side, sid), "kind": "keyframes", "property": "y", "targets": ids,
				"blend": "add", "durationMs": 480., "at": 0., "keys": []any{
					O{"t": 0., "value": 0., "ease": "smooth"}, O{"t": .22, "value": shift},
					O{"t": .78, "value": shift, "ease": "smooth"}, O{"t": 1., "value": 0.},
				}}
			step["motion"] = append(List(step["motion"]), track)
		}
		if k == "compare" || k == "insert" {
			targets := []any{}
			if a != "" {
				targets = append(targets, sortID(a))
			}
			if b != "" {
				targets = append(targets, sortID(b))
			}
			if len(targets) > 0 {
				step["motion"] = append(List(step["motion"]), O{"version": 1., "id": "mark_" + sid, "kind": "surround", "targets": targets, "durationMs": 480., "at": 0., "color": "#FFCB79"})
			}
		}
		l.steps = append(l.steps, step)
	}
}
