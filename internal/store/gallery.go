package store

import (
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"math"
	"strings"
)

// Entries in the library are ordinary, dependency-complete editing commands.
// Each call allocates new record IDs. Immutable media can share a digest.
type Example struct {
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Use      string `json:"use"`
	Style    string `json:"style"`
	Page     string `json:"page"`
	Scene    string `json:"scene"`
	Commands []any  `json:"commands"`
	Cover    *Plan  `json:"cover"`
	Features []any  `json:"features"`
}

func MotionExamples(lang string, width, height float64) ([]Example, error) {
	if width < 1 || height < 1 || math.IsNaN(width+height) || math.IsInf(width+height, 0) {
		return nil, issue("INVALID_VALUE", "/viewport")
	}
	tx := func(zh, en string) string {
		if strings.HasPrefix(lang, "zh") {
			return zh
		}
		return en
	}
	catalog := []struct{ kind, title, purpose, style string }{
		{"points", tx("讲解顺序", "Talking points"), tx("每次前进一步，只出现一个要点。", "Advance once to reveal each point."), "Academic"},
		{"zoom", tx("界面细节", "A closer look"), tx("放大一处界面细节，再回到原图。", "Enlarge one detail, then return to the original image."), "Elegant"},
		{"series", tx("同一组数据", "One series"), tx("按行键绑定数据，在卡片、柱形和径向图之间转换。", "Keep each row linked across cards, bars and a radial view."), "Technical"},
		{"trace", tx("路径与方向", "Along a path"), tx("描出路线并让标记沿曲线移动。", "Trace a route and move a marker along its curve."), "Technical"},
		{"layers", tx("分层结构", "Layers"), tx("沿深度轴展开三个平面，用侧视图查看间距。", "Separate three planes and inspect them from the side."), "Cinematic"},
		{"detail", tx("局部特写", "Local detail"), tx("进入命名视角，检查局部差异后回到全景。", "Inspect a group from a named view and return to the overview."), "Cinematic"},
		{"panes", tx("四图对照", "Four views"), tx("从四图切到重点和双图对照，最后收拢为摘要。", "Focus on a view, compare a pair and finish with a summary."), "Elegant"},
		{"map", tx("章节地图", "Chapter map"), tx("将三个章节画框摆放在画布上，分别推进并回到全景。", "Visit three chapter frames and return to an overview."), "Elegant"},
	}
	seed := NewPresentation()
	Obj(seed["meta"])["viewport"] = O{"width": width, "height": height}
	blank, err := Compile(seed)
	if err != nil {
		return nil, err
	}
	s := math.Min(width/1280, height/720)
	x := func(a float64) float64 { return width/2 + (a-640)*s }
	y := func(a float64) float64 { return height/2 + (a-360)*s }
	const white = "#F2F6FF"
	const muted = "#ABC4D9"
	const bg = "#0E2134"
	palette := []string{"#63DEC4", "#F1AB72", "#8FB5FF", "#DF9ED0"}
	samples := []Example{}
	for index, d := range catalog {
		page, sid := Unique("page"), Unique("scene")
		el, steps, cmd := []any{}, []any{}, []any{}
		scene := O{"id": sid, "title": d.title, "background": bg, "motionStyle": O{"style": d.style}}
		slide := O{"id": page, "sceneId": sid, "title": d.title, "hideMaster": true, "background": bg}
		text := func(id, title string, a, b, w, h, size float64, color string) O {
			return O{"id": id, "type": "text", "x": x(a), "y": y(b), "w": w * s, "h": h * s, "content": title, "style": O{"fontSize": size * s, "fontWeight": 600., "color": color, "textAlign": "left"}}
		}
		block := func(id string, a, b, w, h, r float64, color string) O {
			return O{"id": id, "type": "shape", "shape": "rect", "x": x(a), "y": y(b), "w": w * s, "h": h * s, "style": O{"bg": color, "radius": r * s}}
		}
		add := func(collection string, v O) {
			cmd = append(cmd, O{"type": "upsert_record", "collection": collection, "record": v})
		}
		count := 0
		fx := func(kind string, ms float64, ids []any, params O) O {
			count++
			a := O{"version": 1., "kind": kind, "id": fmt.Sprintf("action%d", count), "targets": ids, "at": 0., "durationMs": ms, "ease": "smoother"}
			for k, v := range params {
				a[k] = v
			}
			return a
		}
		stop := func(title string, actions ...any) {
			steps = append(steps, O{"id": fmt.Sprintf("step%d", len(steps)+1), "ops": []any{}, "title": title, "motion": actions})
		}
		title := text("title", d.title, 70, 68, 1110, 65, 44, white)
		title["screenFixed"] = true
		kicker := text("index", fmt.Sprintf("0%d    /    %s", index+1, strings.ToUpper(d.style)), 72, 25, 1100, 35, 18, palette[index%4])
		kicker["screenFixed"] = true
		rule := block("rule", 71, 148, 1138, 2, 1, "#32516B")
		rule["screenFixed"] = true
		el = append(el, kicker, title, rule)
		switch d.kind {
		case "points":
			for i, line := range []string{tx("提出问题", "Ask a question"), tx("展示证据", "Show the evidence"), tx("说明局限", "Explain the limits")} {
				key := fmt.Sprintf("item%d", i+1)
				top := 197. + float64(i)*148
				el = append(el, text(key+"N", fmt.Sprintf("0%d", i+1), 92, top, 102, 108, 36, palette[i]), text(key, line, 228, top, 890, 108, 42, white))
				stop(line, fx("float", 310, []any{key + "N", key}, O{"amount": 14 * s, "staggerMs": 65.}))
			}
		case "zoom":
			resource, e := Resource("calendar.svg", "image/svg+xml", tx("日程示例", "Calendar example"), []byte(calendarIcon))
			if e != nil {
				return nil, e
			}
			add("assets", resource)
			el = append(el, O{"id": "screen", "type": "image", "assetId": resource["id"], "x": x(102), "y": y(185), "w": 1076 * s, "h": 465 * s, "fit": "contain", "appearance": O{"radius": 15 * s, "shadow": 10 * s}})
			stop(d.title, fx("magnify", 1800, []any{"screen"}, O{"rect": O{"x": 585 * s, "y": 85 * s, "w": 394 * s, "h": 210 * s}, "amount": 2.4}))
		case "series":
			data := Unique("table")
			series := []any{}
			for i, v := range []float64{24, 48, 32, 69, 51, 18, 33, 60} {
				id := fmt.Sprintf("r%d", i)
				series = append(series, O{"id": id, "values": O{"key": string(rune('A' + i)), "value": v}})
			}
			add("datasets", O{"id": data, "title": d.title, "columns": []any{O{"id": "key", "title": tx("类别", "Category")}, O{"id": "value", "title": tx("数值", "Value")}}, "rows": series})
			el = append(el, O{"id": "chart", "type": "chart", "datasetId": data, "data": O{"x": "key", "series": []any{"value"}, "chartType": "bar"}, "style": O{"color": white}, "x": x(55), "y": y(188), "w": 1170 * s, "h": 478 * s})
			from := "cards"
			for i, form := range []string{"bars", "radial", "bars"} {
				stop([]string{tx("柱形", "Bars"), tx("径向", "Radial"), tx("回到基线", "Return to baseline")}[i],
					fx("dataMorph", 1260, []any{"chart"}, O{"form": form, "fromForm": from, "staggerMs": []float64{65, 0, 0}[i], "color": palette[0], "endColor": palette[1]}))
				from = form
			}
		case "trace":
			a, b := block("left", 132, 462, 42, 42, 21, palette[0]), block("right", 1106, 316, 42, 42, 21, palette[1])
			el = append(el, a, b, text("from", "A", 136, 504, 95, 74, 35, white), text("to", "B", 1112, 358, 95, 74, 35, white))
			wire := O{"id": "route", "type": "edge", "from": "left", "to": "right", "anchor": O{"arrow": true, "behind": true}, "curve": -220 * s, "style": O{"strokeWidth": 6 * s, "color": palette[0]}, "appearance": O{"gradient": palette[1], "color": palette[0]}}
			el = append(el, wire)
			stop(tx("绘制曲线", "Trace the curve"), fx("trace", 1080, []any{"route"}, nil))
			stop(tx("流动方向", "Direction of travel"), fx("flow", 1400, []any{"route"}, O{"dash": 14 * s, "rate": .4}), fx("particles", 1400, []any{"route"}, O{"count": 18., "seed": 218., "color": palette[1], "rate": .6, "effect": "trail"}))
		case "layers":
			planes := []any{}
			targets := []any{}
			for i := range 3 {
				key := fmt.Sprintf("panel%d", i+1)
				targets = append(targets, key)
				planes = append(planes, O{"id": key, "title": string(rune('A' + i))})
				pane := block("tile"+key, 374+float64(i)*58, 219+float64(i)*58, 470, 253, 19, palette[i])
				pane["planeId"] = key
				pane["opacity"] = .93
				pane["text"] = string(rune('A' + i))
				Obj(pane["style"])["fontSize"] = 48 * s
				Obj(pane["style"])["color"] = bg
				el = append(el, pane)
			}
			scene["planes"] = planes
			stop(tx("沿深度轴展开", "Separate planes"), fx("unfold", 1200, targets, O{"axis": "z", "spacing": 244 * s}), fx("camera.orbit", 1200, []any{}, O{"angle": -43., "tilt": 17.}))
			stop(tx("收拢", "Fold"), fx("unfold", 950, []any{targets[2], targets[1], targets[0]}, O{"axis": "z", "spacing": 244 * s}), fx("camera.restore", 950, []any{}, nil))
		case "detail", "map":
			entries := []string{tx("背景", "Context"), tx("观察", "Observations"), tx("结论", "Conclusion")}
			targets, views := []any{}, []any{}
			for i, entry := range entries {
				key := fmt.Sprintf("chapter%d", i+1)
				left := 75 + float64(i)*387
				pane := block(key, left, 241, 354, 307, 15, "#1B394F")
				pane["text"] = entry
				pane["name"] = entry
				pane["continuityId"] = sid + "-" + key
				Obj(pane["style"])["fontSize"] = 31 * s
				Obj(pane["style"])["color"] = white
				el = append(el, pane, block(key+"band", left+30, 273, 62, 8, 4, palette[i]), text(key+"No", fmt.Sprintf("0%d", i+1), left+27, 470, 250, 45, 22, palette[i]))
				views = append(views, O{"id": "v" + key, "title": entry, "camera": O{"x": x(left + 177), "y": y(360), "zoom": 1.76, "perspective": 2800.}})
				if i == 1 || d.kind == "map" {
					targets = append(targets, key)
				}
			}
			scene["namedViews"] = views
			if d.kind == "map" {
				slide["frame"] = O{"x": 0., "y": 0., "w": width, "h": height}
			}
			for _, v := range targets {
				key := Str(v)
				stop(key, fx("camera.move", 950, []any{}, O{"viewId": "v" + key}), fx("surround", 580, []any{key}, O{"effect": "rect", "at": 690., "color": palette[0], "padding": 7 * s}))
			}
			stop(tx("返回全景", "Back to overview"), fx("camera.move", 880, []any{}, O{"camera": O{"x": width / 2, "y": height / 2, "zoom": 1., "tiltX": 0., "tiltY": 0., "roll": 0.}}))
		case "panes":
			scene["viewLayout"] = O{"layout": "grid", "gap": 19 * s, "head": 35 * s, "region": O{"x": x(70), "y": y(176), "w": 1140 * s, "h": 493 * s}, "showStage": false}
			scene["mode"] = "four"
			scene["arrangement"] = "grid"
			views, keys := []any{}, []any{}
			for j := range 4 {
				vs := Unique("inset")
				id := fmt.Sprintf("v%d", j)
				name := string(rune('A' + j))
				shape := []any{}
				vals := [][]float64{{.2, .4, .6, .8, 1}, {1, .8, .6, .4, .2}, {.3, .6, 1, .6, .3}, {.68, .68, .68, .68, .68}}
				for n, h := range vals[j] {
					shape = append(shape, block(fmt.Sprintf("bar%d", n+1), 230+float64(n)*175, 485-h*245, 108, h*245, 9, palette[j]))
				}
				add("scenes", O{"id": vs, "title": name, "base": O{"elements": shape}, "background": bg, "steps": []any{}})
				summary := []string{tx("递增", "Rising"), tx("递减", "Falling"), tx("中部最高", "Middle peak"), tx("保持不变", "Constant")}[j]
				views = append(views, O{"id": id, "sceneId": vs, "region": O{"x": x(148), "y": y(210), "w": 984 * s, "h": 308 * s}, "title": name, "accent": palette[j], "summary": summary})
				keys = append(keys, id)
			}
			scene["views"] = views
			for i, lay := range []string{"focus", "pair", "summary", "grid"} {
				stop([]string{tx("聚焦", "Focus"), tx("并排", "Pair"), tx("汇总", "Summary"), tx("四图", "Grid")}[i], fx("layout", 950, []any{}, O{"layout": lay, "viewIds": keys}))
			}
		}
		scene["base"] = O{"elements": el}
		scene["steps"] = steps
		cmd = append(cmd, O{"type": "insert_slide", "scene": scene, "slide": slide})
		preview, e := PreviewCommands(blank, sid, cmd)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", d.kind, e)
		}
		req, opt := dzs.Features(O{"slides": []any{slide}, "scenes": []any{scene}})
		samples = append(samples, Example{d.kind, d.title, d.purpose, d.style, page, sid, cmd, preview, append(req, opt...)})
	}
	return samples, nil
}

// An original local interface illustration for the replaceable image slot.
const calendarIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1076 465" width="1076" height="465">
<rect width="1076" height="465" rx="19" fill="#f1f6fc"/>
<rect width="214" height="465" fill="#c8e4ed"/>
<g fill="#1d4563"><rect x="33" y="38" width="113" height="17" rx="7"/><rect x="38" y="122" width="124" height="12" rx="5"/><rect x="38" y="172" width="89" height="12" rx="5"/><rect x="38" y="222" width="101" height="12" rx="5"/></g>
<g stroke="#c1d0de" stroke-width="2"><path d="M248 108H1040M248 200H1040M248 292H1040M248 384H1040"/><path d="M378 68V425M510 68V425M642 68V425M774 68V425M906 68V425"/></g>
<rect x="255" y="129" width="234" height="43" rx="10" fill="#5489dd"/>
<rect x="406" y="217" width="216" height="53" rx="10" fill="#41998c"/>
<rect x="677" y="126" width="209" height="55" rx="10" fill="#f4a755"/>
<rect x="792" y="319" width="212" height="47" rx="10" fill="#5489dd"/>
<circle cx="861" cy="151" r="14" fill="#193850"/>
<path d="M855 151L860 156L867 146" stroke="#ffffff" fill="none" stroke-width="3"/>
</svg>`
