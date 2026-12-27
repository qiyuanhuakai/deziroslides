package store

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Layout coordinates are logical pixels on the 1280 × 720 reference canvas.
// Placeholders are ordinary editable elements with stable semantic slot IDs.
var Layouts = strings.Fields("blank cover agenda section content split compare cards fullImage chartConclusion method timeline summary thanks references")

func Theme(id string) O {
	ink, accent, muted, paper := "#15273f", "#2455b5", "#566a80", "#ffffff"
	switch id {
	case "jade":
		ink, accent, muted, paper = "#123d39", "#00776a", "#4a6967", "#f6faf9"
	case "night":
		ink, accent, muted, paper = "#f6f9ff", "#83bab8", "#b3c2da", "#122034"
	case "print":
		ink, accent, muted, paper = "#222222", "#913a25", "#615f5e", "#fffdf8"
	}
	styles := O{"*": O{"fontFamily": "system-ui", "fontSize": 28, "color": ink, "lineHeight": 1.35},
		"Title": O{"fontSize": 52, "fontWeight": 700}, "Heading": O{"fontSize": 35, "fontWeight": 700, "color": accent},
		"Body": O{"fontSize": 28}, "Caption": O{"fontSize": 21, "color": muted}, "Citation": O{"fontSize": 18, "color": muted},
		"Emphasis": O{"fontSize": 31, "fontWeight": 650, "color": accent}, "Code": O{"fontSize": 22, "fontFamily": "monospace"},
		"Subtitle": O{"fontSize": 32, "color": muted}, "Label": O{"fontSize": 20, "fontWeight": 600, "color": accent}, "Annotation": O{"fontSize": 18, "italic": true, "color": muted}, "Equation": O{"fontSize": 33}}
	fill := "#D7E4FF"
	if id == "night" {
		fill = "#28436a"
	}
	return O{"id": id, "title": id, "background": paper, "accent": accent, "shapeFill": fill, "styles": styles,
		"spacing": 24, "radius": 12, "chartColors": []any{accent, "#1c9980", "#d88642", "#9474b8", "#629fc7"}}
}

// BuiltinSlots returns new editable layout definitions in reference coordinates.
func BuiltinSlots(name, lang string) []any {
	tr := func(zh, en string) string {
		if lang == "en" {
			return en
		}
		return zh
	}
	var out []any
	slot := func(key, role, text string, x, y, w, h float64) {
		out = append(out, O{"id": key, "role": role, "content": text, "x": x, "y": y, "w": w, "h": h})
	}
	title := tr("输入标题", "Add a title")
	body := tr("双击输入正文", "Double-click to add text")
	heading := tr("小标题", "Heading")
	figure := tr("插入图片", "Insert image")
	if name == "references" {
		title = tr("参考文献", "References")
	}
	if name == "summary" {
		title = tr("总结与展望", "Summary and outlook")
	}
	if name != "blank" && name != "cover" && name != "section" && name != "thanks" && name != "fullImage" && name != "agenda" {
		slot("title", "Title", title, 72, 42, 1136, 88)
	}
	switch name {
	case "cover":
		slot("title", "Title", tr("汇报标题", "Presentation title"), 84, 195, 1112, 160)
		slot("subtitle", "Heading", tr("研究主题与副标题", "Research topic and subtitle"), 88, 366, 1104, 88)
		slot("author", "Caption", tr("汇报人 · 单位 · 日期", "Author · Affiliation · Date"), 88, 584, 1104, 48)
	case "section":
		slot("title", "Title", tr("章节标题", "Section title"), 94, 230, 1092, 118)
		slot("subtitle", "Body", tr("双击输入说明", "Double-click to add a subtitle"), 98, 368, 1084, 110)
	case "thanks":
		slot("title", "Title", tr("谢谢", "Thank you"), 84, 162, 1112, 115)
		slot("subtitle", "Body", tr("欢迎提问", "Questions and discussion"), 88, 284, 1104, 88)
		slot("contact", "Caption", tr("联系方式", "Contact details"), 88, 558, 1104, 56)
	case "content":
		slot("body1", "Body", body, 76, 164, 1128, 470)
	case "agenda":
		slot("title", "Title", tr("目录", "Contents"), 76, 111, 345, 118)
		for i := 0; i < 4; i++ {
			n := i + 1
			y := 90 + float64(i)*137
			slot(fmt.Sprintf("heading%d", n), "Heading", fmt.Sprintf("%02d", n), 458, y, 85, 72)
			slot(fmt.Sprintf("body%d", n), "Body", tr("章节标题", "Section title"), 568, y+18, 630, 96)
		}
	case "references":
		for i := 0; i < 3; i++ {
			slot(fmt.Sprintf("body%d", i+1), "Citation", tr("作者，标题，出版物，年份。", "Author, title, publication, year."), 76, 170+float64(i)*154, 1128, 138)
		}
	case "timeline":
		for i := 0; i < 4; i++ {
			n := i + 1
			y := 146 + float64(i)*128
			slot(fmt.Sprintf("heading%d", n), "Heading", fmt.Sprintf("%s %d", tr("时间点", "Date"), n), 78, y, 277, 78)
			slot(fmt.Sprintf("body%d", n), "Body", tr("关键进展", "Milestone"), 390, y+18, 810, 96)
		}
	case "summary":
		for i, label := range []string{tr("主要发现", "Key findings"), tr("下一步", "Next steps")} {
			x := 72 + float64(i)*586
			slot(fmt.Sprintf("heading%d", i+1), "Heading", label, x, 173, 550, 82)
			slot(fmt.Sprintf("body%d", i+1), "Body", body, x, 265, 550, 220)
		}
		slot("takeaway", "Emphasis", tr("一句话总结", "Key takeaway"), 72, 523, 1136, 98)
	case "fullImage":
		slot("figure1", "Body", figure, 0, 0, 1280, 720)
	case "split", "chartConclusion":
		key, text := "figure1", figure
		if name == "chartConclusion" {
			key, text = "chart1", tr("插入图表", "Insert chart")
		}
		slot(key, "Body", text, 72, 155, 650, 430)
		slot("caption1", "Caption", tr("图注", "Figure caption"), 72, 596, 650, 62)
		slot("heading1", "Heading", heading, 775, 170, 430, 86)
		slot("body1", "Body", body, 775, 270, 430, 346)
	case "compare", "cards", "method":
		count := 3
		if name == "compare" {
			count = 2
		}
		if name == "method" {
			count = 4
		}
		width := (1136 - 40*float64(count-1)) / float64(count)
		for i := 0; i < count; i++ {
			x := 72 + (width+40)*float64(i)
			h := heading
			y, height := 180., 325.
			if name == "method" {
				h = tr("步骤", "Step")
				y, height = 144+float64(i)*68, 208
			}
			slot(fmt.Sprintf("heading%d", i+1), "Heading", fmt.Sprintf("%s %d", h, i+1), x, y, width, 90)
			slot(fmt.Sprintf("body%d", i+1), "Body", body, x, y+95, width, height)
		}
	}
	return out
}

// SlotKind keeps media placeholders distinct from prose even when both
// inherit the same typography role.
func SlotKind(id string) string {
	switch {
	case strings.HasPrefix(id, "figure"):
		return "image"
	case strings.HasPrefix(id, "chart"):
		return "chart"
	}
	return ""
}

func compatibleSlot(o, slot O) bool {
	current := SlotKind(Str(o["slotId"]))
	switch o["type"] {
	case "image", "figure", "svg":
		current = "image"
	case "chart":
		current = "chart"
	}
	return current == SlotKind(Str(slot["id"]))
}

func ApplyLayout(d O, pageID, name, language string) error {
	page := Find(d, "slides", pageID)
	if page == nil {
		return issue("NOT_FOUND", "/slide_id", pageID)
	}
	scene := Find(d, "scenes", Str(page["sceneId"]))
	if scene == nil {
		return issue("DANGLING_SCENE", "/sceneId", pageID)
	}
	layout := Find(d, "layouts", name)
	slots := List(layout["slots"])
	if layout == nil {
		if !slices.Contains(Layouts, name) {
			return issue("NOT_FOUND", "/layout_id", name)
		}
		slots = BuiltinSlots(name, language)
	}
	page["layoutId"] = name
	base := Ensure(scene, "base")
	list := List(base["elements"])
	used := map[string]bool{}
	// Reserve all exact matches before a fallback can consume one. For
	// example, a picture slot often precedes the existing body paragraph.
	reserved := map[string]bool{}
	for _, raw := range slots {
		reserved[Str(Obj(raw)["id"])] = true
	}
	width, height := Viewport(d)
	for _, v := range slots {
		slot := Obj(v)
		var match O
		for _, by := range []string{"slotId", "role"} {
			key := slot["id"]
			if by == "role" {
				key = slot["role"]
			}
			for _, v := range list {
				o := Obj(v)
				if by == "role" && (reserved[Str(o["slotId"])] || !compatibleSlot(o, slot)) {
					continue
				}
				if !used[Str(o["id"])] && o[by] == key && key != nil {
					match = o
					break
				}
			}
			if match != nil {
				break
			}
		}
		if match == nil {
			match = O{"id": Unique("slot"), "type": "text", "content": Str(slot["content"]), "x-placeholder": true}
			list = append(list, match)
		}
		used[Str(match["id"])] = true
		match["slotId"], match["role"] = slot["id"], slot["role"]
		if Obj(match["meta"])["lockedLayout"] != true && match["locked"] != true {
			for _, k := range []string{"x", "y", "w", "h"} {
				factor := width / 1280
				if k == "y" || k == "h" {
					factor = height / 720
				}
				match[k] = Num(slot[k], 0) * factor
			}
		}
	}
	unplaced := []any{}
	for _, v := range list {
		o := Obj(v)
		if Has(o, "slotId") && !used[Str(o["id"])] {
			unplaced = append(unplaced, o["id"])
		}
	}
	base["elements"] = list
	page["unplaced"] = unplaced
	return nil
}

func Resize(d O, w, h float64, mode string) error {
	if w <= 0 || h <= 0 || math.IsInf(w+h, 0) || math.IsNaN(w+h) || w > 1e5 || h > 1e5 {
		return issue("INVALID_SIZE", "/meta/viewport")
	}
	oldW, oldH := Viewport(d)
	fx, fy := w/oldW, h/oldH
	zoom := math.Min(fx, fy)
	x0, y0 := 0., 0.
	switch mode {
	case "fit", "":
		fx, fy = zoom, zoom
		x0, y0 = (w-oldW*zoom)/2, (h-oldH*zoom)/2
	case "reflow":
	default:
		return issue("INVALID_SIZE_MODE", "/mode", mode)
	}
	scale := func(o O, local bool) {
		for _, k := range []string{"x", "y", "w", "h", "pivotX", "pivotY", "z", "perspective", "gap", "padding", "spacing", "paddingTop", "paddingBottom", "paddingLeft", "paddingRight", "fontSize", "radius", "borderWidth", "strokeWidth", "letterSpacing", "minWidth", "minHeight", "maxWidth", "maxHeight"} {
			if !Has(o, k) || o[k] == nil {
				continue
			}
			f, base := zoom, 0.
			switch k {
			case "x", "w", "pivotX", "minWidth", "maxWidth":
				f = fx
			case "y", "h", "pivotY", "minHeight", "maxHeight":
				f = fy
			}
			if !local && k == "x" {
				base = x0
			}
			if !local && k == "y" {
				base = y0
			}
			o[k] = Num(o[k], 0)*f + base
		}
	}
	distance := func(o O, k string, limit float64) {
		if value, ok := o[k]; ok && value != nil {
			o[k] = max(-limit, min(limit, Num(value, 0)*zoom))
		}
	}
	appearance := func(o O) {
		if o == nil {
			return
		}
		scale(o, true)
		scale(Obj(o["focus"]), true)
		for key, limit := range map[string]float64{"stroke": 128, "glow": 256, "shadow": 256, "blur": 80, "dash": 500, "depth": 100000, "feather": 1024} {
			distance(o, key, limit)
		}
	}
	// Keep element-local crop and annotation coordinates independent of
	// letterboxing. Page-space cameras, layout regions and their paths
	// receive the same offset as the authored page.
	cue := func(o O, local bool) {
		kind := Str(o["kind"])
		scale(o, true)
		scale(Obj(o["origin"]), local || kind == "follow")
		scale(Obj(o["rect"]), local || kind == "mask" || kind == "spotlight" || kind == "magnify")
		for _, k := range []string{"region", "fromRegion", "camera"} {
			scale(Obj(o[k]), false)
		}
		for _, k := range []string{"path", "lookPath", "controlPoints"} {
			for _, pt := range List(o[k]) {
				scale(Obj(pt), k == "controlPoints" || local && kind == "path")
			}
		}
		for _, k := range []string{"feather", "dash"} {
			distance(o, k, 1024)
		}
		if slices.Contains([]string{"float", "indicate", "surround", "trace", "write", "shadow", "glow", "blur"}, kind) {
			distance(o, "amount", 1e5)
		}
	}
	for _, x := range List(d["scenes"]) {
		sc := Obj(x)
		for _, v := range List(sc["namedViews"]) {
			cue(Obj(v), false)
		}
		for _, v := range List(sc["views"]) {
			scale(Obj(Obj(v)["region"]), false)
		}
		board := Obj(sc["viewLayout"])
		scale(board, true)
		scale(Obj(board["region"]), false)
		distance(board, "head", 1e4)
		camera := Ensure(Ensure(sc, "base"), "camera")
		if !Has(camera, "perspective") {
			camera["perspective"] = 1200.
		}
		scale(camera, false)
		for _, v := range allObjects(sc) {
			scale(v, Str(v["parentId"]) != "" || Str(v["planeId"]) != "")
			scale(Obj(v["style"]), true)
			appearance(Obj(v["appearance"]))
			if v["type"] == "figure" {
				scale(Obj(v["data"]), true)
			}
		}
		for _, field := range []string{"containers", "planes"} {
			for _, v := range List(sc[field]) {
				scale(Obj(v), Str(Obj(v)["parentId"]) != "")
			}
		}
		for _, s := range List(sc["steps"]) {
			for _, m := range List(Obj(s)["motion"]) {
				a := Obj(m)
				var def O
				if targets := List(a["targets"]); len(targets) > 0 {
					def = Definition(sc, Str(targets[0]))
				}
				cue(a, Str(def["parentId"]) != "" || Str(def["planeId"]) != "")
			}
			for _, x := range List(Obj(s)["ops"]) {
				op := Obj(x)
				def := Definition(sc, Str(op["targetId"]))
				scale(Obj(op["to"]), false)
				set := Obj(op["set"])
				scale(set, Str(def["parentId"]) != "" || Str(def["planeId"]) != "")
				scale(Obj(set["style"]), true)
				appearance(Obj(set["appearance"]))
			}
		}
	}
	for _, kind := range []string{"themes", "masters", "layouts", "slides"} {
		for _, x := range List(d[kind]) {
			o := Obj(x)
			if kind == "themes" {
				scale(o, true)
			}
			if kind == "masters" {
				for _, element := range List(o["elements"]) {
					v := Obj(element)
					scale(v, Str(v["parentId"]) != "")
					scale(Obj(v["style"]), true)
				}
			}
			for _, props := range Obj(Obj(x)["styles"]) {
				scale(Obj(props), true)
			}
		}
	}
	Ensure(d, "meta")["viewport"] = O{"width": w, "height": h}
	return nil
}
