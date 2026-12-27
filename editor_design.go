package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func updateSlide(id string, patch O) O {
	return O{"type": "update_slide", "slide_id": id, "patch": patch}
}
func sceneRecord(scene, key string, item O) O {
	return O{"type": "upsert_scene_item", "scene_id": scene, "collection": key, "record": item}
}
func removeRecord(scene, key, id string) O {
	if scene != "" {
		return O{"type": "delete_scene_item", "scene_id": scene, "collection": key, "id": id}
	}
	return O{"type": "delete_record", "collection": key, "id": id}
}
func (d *editDialog) pageSize() {
	w, h := store.Viewport(d.deck())
	width, height := ui.NewSignal(numStr(w)), ui.NewSignal(numStr(h))
	var mode *inputValue
	d.build = func() {
		ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
			for _, pair := range [][2]string{{"1280", "720"}, {"960", "720"}, {"720", "1280"}, {"720", "960"}, {"1920", "1080"}} {
				d.Button(pair[0]+" × "+pair[1], false, false, func() { width.Set(pair[0]); height.Set(pair[1]) })
			}
		})
		d.pair(func() { d.header("width"); d.Field(d.T("width"), width) }, func() { d.header("height"); d.Field(d.T("height"), height) })
		mode = d.selectEnum("pageSize", "fit", "fit=resizeFit reflow=resizeFlow")
		d.hint(d.T("resizeHint"))
	}
	d.single(func() (O, error) {
		x, e := numberField(width, 1, 100000)
		if e != nil {
			return nil, e
		}
		y, e := numberField(height, 1, 100000)
		if e != nil {
			return nil, e
		}
		return O{"type": "resize", "width": x, "height": y, "mode": mode.Peek()}, nil
	})
}
func (d *editDialog) pageChoices() []desktop.Choice {
	var out []desktop.Choice
	for _, p := range d.pages() {
		out = append(out, desktop.Choice{ID: p.ID, Label: fmt.Sprintf("%02d   %s", p.Number, p.Title)})
	}
	return out
}
func (d *editDialog) selectPages() func() []string {
	d.header("pages")
	ids := map[string]bool{d.page: true}
	if !d.pickState().sections && len(d.pickState().ids) > 1 {
		for _, id := range d.pickState().ids {
			ids[id] = true
		}
	}
	options := d.pageChoices()
	signals := map[string]*ui.Signal[bool]{}
	for _, opt := range options {
		signals[opt.ID] = ui.NewSignal(ids[opt.ID])
	}
	selectAll := func(b bool) {
		for _, v := range signals {
			v.Set(b)
		}
	}
	ui.Row().Style(centeredRow).Children(func() {
		d.Button(d.T("selectAll"), false, false, func() { selectAll(true) })
		d.Button(d.T("currentOnly"), false, false, func() { selectAll(false); signals[d.page].Set(true) })
	})
	for _, opt := range options {
		checked := signals[opt.ID]
		ui.Dynamic(func() { d.Toggle(opt.Label, checked.Get(), checked.Set) })
	}
	return func() []string {
		out := []string{}
		for _, opt := range options {
			if signals[opt.ID].Peek() {
				out = append(out, opt.ID)
			}
		}
		return out
	}
}
func (d *editDialog) pickState() pagePick { return d.nativeEditor.pick }
func (d *editDialog) layoutChoices() []desktop.Choice {
	var out []desktop.Choice
	for _, id := range store.Layouts {
		out = append(out, desktop.Choice{ID: id, Label: d.T("pageLayout." + id)})
	}
	for _, raw := range store.List(d.deck()["layouts"]) {
		item := store.Obj(raw)
		out = append(out, desktop.Choice{ID: recID(item), Label: store.Str(item["title"])})
	}
	return out
}
func (d *editDialog) batchLayout() {
	var layout *inputValue
	var pages func() []string
	d.build = func() {
		layout = d.pick("pageLayout", cmp.Or(store.Str(d.slide()["layoutId"]), "blank"), d.layoutChoices())
		pages = d.selectPages()
	}
	d.transaction(func() ([]any, O, error) {
		var list []any
		for _, id := range pages() {
			list = append(list, O{"type": "apply_layout", "slide_id": id, "layout_id": layout.Peek(), "language": d.Language})
		}
		if len(list) == 0 {
			return nil, nil, errors.New(d.T("routeNone"))
		}
		return list, nil, nil
	})
}
func (d *editDialog) saveLayout() {
	els := store.List(store.Obj(d.local()["base"])["elements"])
	var candidates []any
	for _, v := range els {
		obj := store.Obj(v)
		if obj["parentId"] == nil && obj["planeId"] == nil && obj["type"] != "group" && obj["type"] != "edge" {
			candidates = append(candidates, obj)
		}
	}
	if len(candidates) == 0 {
		d.build = func() { d.hint(d.T("layoutEmpty")) }
		return
	}
	w, h := store.Viewport(d.deck())
	var title *inputValue
	var choose func() []string
	id := store.Unique("layout")
	d.build = func() {
		title = d.field("title", d.T("newLayout"))
		d.hint(d.T("layoutHint"))
		sel := slices.Clone(d.selection)
		if len(sel) == 0 {
			for _, v := range candidates {
				sel = append(sel, recID(store.Obj(v)))
			}
		}
		choose = d.setOf(candidates, sel, func(v O) string { return cmp.Or(shortLabel(v), store.Str(v["name"]), recID(v)) })
	}
	d.transaction(func() ([]any, O, error) {
		list := choose()
		if len(list) == 0 {
			return nil, nil, errors.New(d.T("layoutEmpty"))
		}
		var commands, slots []any
		for i, k := range list {
			o := lookup(candidates, k)
			name := "slot"
			switch o["type"] {
			case "image", "figure", "svg":
				name = "figure"
			case "chart":
				name = "chart"
			}
			slot := cmp.Or(store.Str(o["slotId"]), name+strconv.Itoa(i+1))
			role := cmp.Or(store.Str(o["role"]), "Body")
			slots = append(slots, O{"id": slot, "role": role, "content": d.T("contentPlaceholder"), "x": store.Num(o["x"], 0) * 1280 / w, "y": store.Num(o["y"], 0) * 720 / h, "w": store.Num(o["w"], 1) * 1280 / w, "h": store.Num(o["h"], 1) * 720 / h})
			commands = append(commands, patchObject(d.scene, k, O{"role": role, "slotId": slot}))
		}
		commands = append([]any{upsert("layouts", O{"id": id, "title": title.Peek(), "slots": slots})}, commands...)
		return append(commands, updateSlide(d.page, O{"layoutId": id})), nil, nil
	})
}

// A record picker rebuilds just the detail fields. The document is never
// mutated by switching records or by closing the dialog.
func (d *editDialog) recordForm(label, id string, items []any, add string, build func(O) editDraft) {
	var details editDraft
	d.build = func() {
		current := d.listSelect(label, id, items, add)
		ui.Dynamic(func() { item := lookup(items, current.Get()); details = build(item) })
	}
	d.transaction(func() ([]any, O, error) {
		if details == nil {
			return nil, nil, errors.New(d.T("invalid"))
		}
		return details()
	})
}

func (d *editDialog) editRoutes() {
	list := d.pages()
	fresh := store.Unique("route")
	var next string
	d.recordForm("route", d.h.routeID, store.List(d.deck()["routes"]), "routeNew", func(item O) editDraft {
		id := cmp.Or(recID(item), fresh)
		ids := vals(store.List(item["slideIds"]))
		if item == nil {
			for _, p := range list {
				if !p.Hidden {
					ids = append(ids, p.ID)
				}
			}
		}
		numbers := make([]string, 0, len(ids))
		for _, k := range ids {
			for _, p := range list {
				if p.ID == k {
					numbers = append(numbers, strconv.Itoa(p.Number))
				}
			}
		}
		title := d.field("routeTitle", cmp.Or(store.Str(item["title"]), d.T("routeNew")))
		d.hint(d.T("routeRepeat"))
		seq := d.area("pageNumbersList", strings.Join(numbers, ", "), 78, false)
		active := d.flag("activateRoute", true)
		ui.Dynamic(func() {
			var names []string
			for _, part := range stringsOf(seq.Get()) {
				i, _ := strconv.Atoi(part)
				if i >= 1 && i <= len(list) {
					names = append(names, fmt.Sprintf("%d  %s", i, list[i-1].Title))
				}
			}
			d.hint(strings.Join(names, "\n"))
		})
		remove := ui.NewSignal(false)
		if item != nil {
			remove = d.flag("delete", false)
		}
		return func() ([]any, O, error) {
			next = ""
			if remove.Peek() {
				if d.h.routeID == id {
					next = "defaultRoute"
				}
				return []any{removeRecord("", "routes", id)}, nil, nil
			}
			ids := []string{}
			for _, part := range stringsOf(seq.Peek()) {
				i, err := strconv.Atoi(part)
				if err != nil || i < 1 || i > len(list) {
					return nil, nil, errors.New(d.T("offRoute"))
				}
				ids = append(ids, list[i-1].ID)
			}
			if len(ids) == 0 {
				return nil, nil, errors.New(d.T("routeNone"))
			}
			if active.Peek() {
				next = id
			}
			return []any{upsert("routes", O{"id": id, "slideIds": ids, "title": title.Peek()})}, nil, nil
		}
	})
	apply := d.apply
	d.apply = func() error {
		if err := apply(); err != nil {
			return err
		}
		if next != "" {
			return d.h.act("page.route", next)
		}
		return nil
	}
}
func (d *editDialog) themeForm() {
	meta := store.Obj(d.deck()["meta"])
	cur := cmp.Or(store.Str(meta["themeId"]), "academic")
	existing := slices.Clone(store.List(d.deck()["themes"]))
	for _, key := range []string{"academic", "jade", "night", "print"} {
		if lookup(existing, key) == nil {
			item := store.Theme(key)
			item["title"] = d.T(key)
			existing = append(existing, item)
		}
	}
	d.recordForm("themeEditor", cur, existing, "newTheme", func(base O) editDraft {
		theme := store.Copy(base)
		if base == nil {
			theme = store.Theme(cur)
			theme["id"] = store.Unique("theme")
			theme["title"] = d.T("newTheme")
		}
		title := d.field("title", store.Str(theme["title"]))
		var paper, accent, space, radius *inputValue
		d.pair(func() { paper = d.field("background", cmp.Or(store.Str(theme["background"]), "#ffffff")) }, func() { accent = d.field("accentColor", cmp.Or(store.Str(theme["accent"]), "#2455b5")) })
		d.pair(func() { space = d.num("gap", store.Num(theme["spacing"], 24)) }, func() { radius = d.num("cornerRadius", store.Num(theme["radius"], 12)) })
		palette := d.field("chartPalette", strings.Join(vals(store.List(theme["chartColors"])), ", "))
		editStyles := d.roleStyles(store.Obj(theme["styles"]))
		return func() ([]any, O, error) {
			n, err := numberField(space, 0, 4096)
			if err != nil {
				return nil, nil, err
			}
			rad, err := numberField(radius, 0, 4096)
			if err != nil {
				return nil, nil, err
			}
			styles, err := editStyles()
			if err != nil {
				return nil, nil, err
			}
			for _, k := range []string{"Heading", "Emphasis"} {
				if style := store.Obj(styles[k]); style != nil && style["color"] == theme["accent"] {
					style["color"] = accent.Peek()
				}
			}
			rec := store.With(theme, O{"title": title.Peek(), "styles": styles, "spacing": n, "radius": rad, "background": paper.Peek(), "accent": accent.Peek(), "chartColors": stringsOf(palette.Peek())})
			return []any{upsert("themes", rec), O{"type": "set_meta", "patch": O{"themeId": recID(rec)}}}, nil, nil
		}
	})
}

var roleNames = []string{"Title", "Subtitle", "Heading", "Body", "Caption", "Citation", "Emphasis", "Label", "Annotation", "Code", "Equation"}

func (d *editDialog) roleStyles(initial O) func() (O, error) {
	draft := O{}
	if initial != nil {
		draft = store.Copy(initial)
	}
	var options []desktop.Choice
	options = append(options, desktop.Choice{ID: "*", Label: d.T("role.All")})
	for _, key := range roleNames {
		options = append(options, desktop.Choice{ID: key, Label: d.T("role." + key)})
	}
	selected := d.pick("roleStyle", "*", options)
	type props struct{ family, size, weight, line, color *inputValue }
	values := map[string]props{}
	ui.Dynamic(func() {
		k := selected.Get()
		v, ok := values[k]
		if !ok {
			prev := store.Obj(draft[k])
			signal := func(attr string) *inputValue { return ui.NewSignal(valText(prev[attr])) }
			v = props{signal("fontFamily"), signal("fontSize"), signal("fontWeight"), signal("lineHeight"), signal("color")}
			values[k] = v
		}
		input := func(key string, v *inputValue) func() { return func() { d.header(key); d.Field(d.T(key), v) } }
		d.pair(input("fontFamily", v.family), input("fontPixels", v.size))
		d.pair(input("fontWeight", v.weight), input("lineHeight", v.line))
		input("fontColor", v.color)()
	})
	return func() (O, error) {
		out := store.Copy(draft)
		for k, v := range values {
			style := store.Ensure(out, k)
			for name, field := range map[string]*inputValue{"fontFamily": v.family, "fontSize": v.size, "fontWeight": v.weight, "lineHeight": v.line, "color": v.color} {
				if strings.TrimSpace(field.Peek()) == "" {
					delete(style, name)
					continue
				}
				if name == "fontFamily" || name == "color" {
					style[name] = field.Peek()
					continue
				}
				n, err := numberField(field, .1, 4096)
				if err != nil {
					return nil, err
				}
				style[name] = n
			}
			if len(style) == 0 {
				delete(out, k)
			}
		}
		return out, nil
	}
}

func (d *editDialog) masterForm() {
	page := d.slide()
	selected := cmp.Or(store.Str(page["masterId"]), store.Str(store.Obj(d.deck()["meta"])["masterId"]))
	d.recordForm("masterLabel", selected, store.List(d.deck()["masters"]), "newMaster", func(orig O) editDraft {
		item := store.Copy(orig)
		if orig == nil {
			item = O{"id": store.Unique("master"), "title": d.T("newMaster"), "pageNumbers": true}
		}
		title := d.field("masterName", store.Str(item["title"]))
		global := d.flag("masterDefault", page["masterId"] == nil)
		hide := d.flag("hideMaster", page["hideMaster"] == true)
		hasCustom, writeCustom := d.customFields(item)
		numbers := ui.NewSignal(item["pageNumbers"] == true)
		if hasCustom && item["pageNumbers"] != true {
			d.hint(d.T("customPageHint"))
		} else {
			numbers = d.flag("masterNumber", item["pageNumbers"] == true)
		}
		progress := d.flag("masterProgress", item["sectionProgress"] == true)
		d.hint(d.T("globalMasterHint"))
		d.hint(d.T("masterTags"))
		fields := map[string]*inputValue{}
		for _, row := range [][2]string{{"header", "masterHeader"}, {"footer", "masterFooter"}, {"numberFormat", "pageNumberFormat"}, {"background", "background"}} {
			if row[0] == "numberFormat" && hasCustom && item["pageNumbers"] != true {
				continue
			}
			fields[row[0]] = d.field(row[1], store.Str(item[row[0]]))
		}
		var images []any
		for _, v := range store.List(d.deck()["assets"]) {
			a := store.Obj(v)
			if strings.HasPrefix(store.Str(a["mediaType"]), "image/") {
				images = append(images, O{"id": a["id"], "title": a["filename"]})
			}
		}
		logo := d.listSelect("masterLogo", store.Str(item["logoId"]), images, "noLogo")
		editStyles := d.roleStyles(store.Obj(item["styles"]))
		return func() ([]any, O, error) {
			record := store.With(store.Copy(item), O{"title": title.Peek(), "pageNumbers": numbers.Peek(), "sectionProgress": progress.Peek()})
			if err := writeCustom(record); err != nil {
				return nil, nil, err
			}
			for k, v := range fields {
				if val := v.Peek(); val == "" {
					delete(record, k)
				} else {
					record[k] = val
				}
			}
			for _, key := range []string{"header", "footer", "numberFormat"} {
				if store.TimeInterval(store.Str(record[key])) > 0 && record[key] != item[key] {
					record["x-timeFields"] = true
				}
			}
			for _, o := range store.FieldElements(record) {
				if store.TimeInterval(store.Str(o["content"])) > 0 && o["x-masterField"] == true {
					o["x-timeFields"] = true
				}
			}
			if logo.Peek() != "" {
				record["logoId"] = logo.Peek()
			} else {
				delete(record, "logoId")
			}
			styles, err := editStyles()
			if err != nil {
				return nil, nil, err
			}
			if len(styles) > 0 {
				record["styles"] = styles
			} else {
				delete(record, "styles")
			}
			commands := []any{upsert("masters", record)}
			slide := updateSlide(d.page, O{"hideMaster": hide.Peek()})
			if global.Peek() {
				commands = append(commands, O{"type": "set_meta", "patch": O{"masterId": recID(item)}})
				slide["unset"] = []string{"masterId"}
			} else {
				store.Obj(slide["patch"])["masterId"] = recID(item)
			}
			return append(commands, slide), nil, nil
		}
	})
}
func (d *editDialog) styleOrigin() {
	if !d.requireSelection(1) {
		return
	}
	id := d.targetID()
	el := store.Definition(d.local(), id)
	keys := slices.Sorted(maps.Keys(store.Obj(el["style"])))
	var role *inputValue
	var clear func() []string
	d.build = func() {
		options := []desktop.Choice{{ID: "", Label: d.T("role.All")}}
		for _, key := range roleNames {
			options = append(options, desktop.Choice{ID: key, Label: d.T("role." + key)})
		}
		role = d.pick("roleStyle", store.Str(el["role"]), options)
		d.hint(d.T("removeOverrides"))
		var positions []any
		for _, key := range keys {
			positions = append(positions, O{"id": key})
		}
		clear = d.setOf(positions, nil, func(v O) string { key := recID(v); return d.T(key) + "   " + valText(store.Obj(el["style"])[key]) })
		if len(keys) == 0 {
			d.hint(d.T("noOverrides"))
		}
		d.hint(d.T("resolvedAppearance"))
		d.Area(d.T("styleOrigin"), ui.NewSignal(indentJSON(d.stateAt().Elements[id]["style"])), true, true).Style(s.Height(152), s.Width(s.Fill))
	}
	d.transaction(func() ([]any, O, error) {
		var commands []any
		for _, key := range clear() {
			commands = append(commands, O{"type": "reset_style", "scene_id": d.scene, "element_id": id, "key": key})
		}
		if role.Peek() != "" {
			commands = append(commands, patchObject(d.scene, id, O{"role": role.Peek()}))
		} else if el["role"] != nil {
			cmd := patchObject(d.scene, id, O{})
			cmd["unset"] = []string{"role"}
			commands = append(commands, cmd)
		}
		if len(commands) == 0 {
			return nil, nil, errors.New(d.T("noChanges"))
		}
		return commands, nil, nil
	})
}
