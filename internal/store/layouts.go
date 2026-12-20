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
	styles := O{"*": O{"fontFamily": "Segoe UI", "fontSize": 28, "color": ink, "lineHeight": 1.35},
		"Title": O{"fontSize": 52, "fontWeight": 700}, "Heading": O{"fontSize": 35, "fontWeight": 700, "color": accent},
		"Body": O{"fontSize": 28}, "Caption": O{"fontSize": 21, "color": muted}, "Citation": O{"fontSize": 18, "color": muted},
		"Emphasis": O{"fontSize": 31, "fontWeight": 650, "color": accent}, "Code": O{"fontSize": 22, "fontFamily": "monospace"},
		"Equation": O{"fontSize": 33}}
	fill := "#D7E4FF"
	if id == "night" {
		fill = "#28436a"
	}
	return O{"id": id, "title": id, "background": paper, "accent": accent, "shapeFill": fill, "styles": styles,
		"spacing": 24, "radius": 12, "chartColors": []any{accent, "#1c9980", "#d88642", "#9474b8", "#629fc7"}}
}

func builtinSlots(name, lang string) []any {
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
	if name != "blank" && name != "cover" && name != "section" && name != "thanks" && name != "fullImage" {
		slot("title", "Title", title, 72, 42, 1136, 88)
	}
	switch name {
	case "cover":
		slot("title", "Title", tr("汇报标题", "Presentation title"), 84, 195, 1112, 160)
		slot("subtitle", "Heading", tr("研究主题与副标题", "Research topic and subtitle"), 88, 366, 1104, 88)
		slot("author", "Caption", tr("汇报人 · 单位 · 日期", "Author · Affiliation · Date"), 88, 584, 1104, 48)
	case "section", "thanks":
		label := tr("章节标题", "Section title")
		if name == "thanks" {
			label = tr("谢谢", "Thank you")
		}
		slot("title", "Title", label, 94, 230, 1092, 118)
		slot("subtitle", "Body", tr("双击输入说明", "Double-click to add a subtitle"), 98, 368, 1084, 110)
	case "agenda", "references", "content":
		text, role := body, "Body"
		if name == "agenda" {
			text = tr("目录", "Contents")
		}
		if name == "references" {
			text = tr("参考文献", "References")
			role = "Citation"
		}
		slot("body1", role, text, 76, 164, 1128, 470)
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
	case "compare", "cards", "method", "timeline", "summary":
		count := 3
		if name == "compare" {
			count = 2
		}
		if name == "method" || name == "timeline" {
			count = 4
		}
		width := (1136 - 40*float64(count-1)) / float64(count)
		for i := 0; i < count; i++ {
			x := 72 + (width+40)*float64(i)
			h := heading
			if name == "method" {
				h = tr("步骤", "Step")
			}
			if name == "timeline" {
				h = tr("时间点", "Milestone")
			}
			slot(fmt.Sprintf("heading%d", i+1), "Heading", fmt.Sprintf("%s %d", h, i+1), x, 180, width, 90)
			slot(fmt.Sprintf("body%d", i+1), "Body", body, x, 275, width, 325)
		}
	}
	return out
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
		slots = builtinSlots(name, language)
	}
	page["layoutId"] = name
	base := Ensure(scene, "base")
	list := List(base["elements"])
	used := map[string]bool{}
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
	for _, x := range List(d["scenes"]) {
		sc := Obj(x)
		camera := Ensure(Ensure(sc, "base"), "camera")
		if !Has(camera, "perspective") {
			camera["perspective"] = 1200.
		}
		scale(camera, false)
		for _, v := range allObjects(sc) {
			scale(v, Str(v["parentId"]) != "" || Str(v["planeId"]) != "")
			scale(Obj(v["style"]), true)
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
			for _, x := range List(Obj(s)["ops"]) {
				op := Obj(x)
				def := Definition(sc, Str(op["targetId"]))
				scale(Obj(op["to"]), false)
				set := Obj(op["set"])
				scale(set, Str(def["parentId"]) != "" || Str(def["planeId"]) != "")
				scale(Obj(set["style"]), true)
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
