package store

import (
	"cmp"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
)

// Project virtual master objects into each root without copying them into the
// authored scene. Numbering follows section membership even in a short route.
func (b *Book) masterElements(doc, slide, master O) []any {
	page, ok := b.Page(Str(slide["id"]))
	if !ok {
		return nil
	}
	w, h := Viewport(doc)
	f := min(w/1280, h/720)
	sec := page.Section
	pos := slices.Index(List(sec["slideIds"]), any(page.ID())) + 1
	count := len(List(sec["slideIds"]))
	progress := fmt.Sprintf("%d / %d", pos, count)
	tokens := strings.NewReplacer("{page}", strconv.Itoa(page.Number), "{page:02}", fmt.Sprintf("%02d", page.Number), "{pages}", strconv.Itoa(len(b.Pages)), "{section}", Str(sec["title"]), "{progress}", progress, "{title}", page.Title(), "{document}", Str(Obj(doc["meta"])["title"]))
	out := []any{}
	add := func(key string, item O) {
		if master["x-timeFields"] == true && TimeInterval(Str(item["content"])) > 0 {
			item["x-timeFields"] = true
		}
		item["x-master"] = master["id"]
		item["x-locked"] = true
		item["id"] = "m_" + Str(master["id"]) + "_" + key
		item["meta"] = O{"lockedLayout": true}
		out = append(out, item)
	}
	for _, v := range List(master["elements"]) {
		o := Copy(Obj(v))
		if o["x-fieldHidden"] == true {
			continue
		}
		if text := Str(o["content"]); text != "" {
			o["content"] = tokens.Replace(text)
		}
		add(Str(o["id"]), o)
	}
	label := func(key, text string, x, y, width float64, align string) {
		if text == "" {
			return
		}
		add(key, O{"type": "text", "role": "Caption", "x": x, "y": y, "w": width, "h": 31 * f, "content": html.EscapeString(tokens.Replace(text)),
			"style": O{"fontSize": 16 * f, "textAlign": align}})
	}
	left, right := 68*f, w-68*f
	if logo := Str(master["logoId"]); logo != "" {
		add("logo", O{"type": "image", "assetId": logo, "x": right - 106*f, "y": 20 * f, "w": 106 * f, "h": 44 * f, "fit": "contain"})
	}
	label("header", Str(master["header"]), left, 9*f, w-270*f, "left")
	label("footer", Str(master["footer"]), left, h-48*f, w-370*f, "left")
	if master["pageNumbers"] == true {
		label("number", cmp.Or(Str(master["numberFormat"]), "{page} / {pages}"), right-124*f, h-48*f, 124*f, "right")
	}
	if master["sectionProgress"] == true {
		label("progress", "{section}   {progress}", right-328*f, h-48*f, 194*f, "right")
		accent := cmp.Or(Str(master["accent"]), Str(b.Get("themes", cmp.Or(Str(slide["themeId"]), Str(Obj(doc["meta"])["themeId"])))["accent"]), "#2455b5")
		add("progressBar", O{"type": "shape", "shape": "rect", "x": 0, "y": h - 4*f, "w": w * float64(pos) / float64(count), "h": 4 * f, "style": O{"bg": accent, "radius": 0}})
	}
	return out
}
