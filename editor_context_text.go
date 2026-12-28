package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (t *contextTarget) bodyFormat() (store.TextFormat, string, bool) {
	if t.x != nil && t.x.summary.appearance.Family != "" {
		f := t.x.summary.appearance
		return f, f.Family, f.MixedFamily
	}
	if t.cached == nil {
		f := store.TextFormatting(t.items)
		t.cached = &f
	}
	return *t.cached, t.cached.Family, t.cached.MixedFamily
}
func hexColorTool(c s.Color) string {
	raw := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	if c.A != 255 {
		raw += fmt.Sprintf("%02x", c.A)
	}
	return raw
}
func (t *contextTarget) activeTool(k string) bool {
	if k == "codeWrap" {
		return t.style["noWrap"] != true
	}
	if x := t.x; x != nil {
		f := x.summary
		switch k {
		case "bold":
			return f.bold == rt.FormatOn
		case "italic":
			return f.italic == rt.FormatOn
		case "underline":
			return f.underline == rt.FormatOn
		case "strike":
			return f.strike == rt.FormatOn
		case "localZoom":
			return x.zoomed
		case "bullets":
			return f.list == rt.Bullets
		case "numbering":
			return f.list == rt.Numbers
		case "superscript":
			return f.tag == "super"
		case "subscript":
			return f.tag == "sub"
		}
	}
	switch k {
	case "clipLoop":
		return readClip(store.Obj(t.item["x-data"])).loop
	case "clipMute":
		return readClip(store.Obj(t.item["x-data"])).muted
	case "clipToggle":
		return t.film != nil && t.film.playing
	case "bold":
		return stage.FontWeight(t.style) >= 600
	case "italic", "underline":
		return t.style[k] == true
	case "ratioLock":
		return t.item["x-lockAspect"] == true
	case "pinContext":
		return t.h.shell.ToolsPinned.Peek()
	case "lockObject":
		return t.locked
	}
	return false
}
func (t *contextTarget) bodyColor(k string) (string, bool) {
	if k == "color" || k == "stroke" {
		f, _, _ := t.bodyFormat()
		if k == "stroke" {
			return cmp.Or(store.Str(t.style["color"]), store.Str(t.style["stroke"]), "#6981ab"), false
		}
		return f.Color, f.MixedColor
	}
	if k == "highlight" && t.x != nil {
		return hexColorTool(t.x.summary.background), false
	}
	v := store.Str(t.style[k])
	for _, o := range t.items[1:] {
		if v != store.Str(store.Obj(o["style"])[k]) {
			return v, true
		}
	}
	return v, false
}
func (t *contextTarget) setColor(k, v string) {
	if !t.valid() || t.disable(k) {
		return
	}
	if k == "border" && v != "" && store.Num(t.style["borderWidth"], 2) == 0 && (t.kind == "text" || t.kind == "shape") {
		t.fail(t.editBox(O{"border": v, "borderWidth": 2.}))
		return
	}
	if k == "highlight" {
		c, _ := s.ParseHex(v)
		t.editRuns(func(a *rt.Attributes) { a.Background = c })
		return
	}
	if k == "stroke" {
		k = "color"
	}
	t.do("style."+k, v)
}
func (t *contextTarget) changeRuns(x *inlineEdit, k string) {
	doc := x.doc
	switch k {
	case "bullets":
		doc.ToggleList(rt.Bullets)
	case "numbering":
		doc.ToggleList(rt.Numbers)
	case "indentIn":
		doc.Indent(1)
	case "indentOut":
		doc.Indent(-1)
	case "clearFormat":
		doc.Format(func(a *rt.Attributes) { *a = rt.Attributes{Link: a.Link, Attachment: a.Attachment, Weight: 400} })
	case "superscript", "subscript":
		tag := "super"
		if k == "subscript" {
			tag = "sub"
		}
		if doc.Formatting().Attributes.Tag == tag {
			tag = ""
		}
		doc.Format(func(a *rt.Attributes) { a.Tag = tag })
	default:
		x.Command(k, true)
	}
}
func (t *contextTarget) editRuns(fn func(*rt.Attributes)) {
	t.modifyText(func(x *inlineEdit) { x.doc.Format(fn) })
}

// Formatting a whole box shares the same run transformations as an
// inline range. Never change the caret just to apply a toolbar style.
func (t *contextTarget) modifyText(fn func(*inlineEdit)) {
	if !t.valid() || t.blocked {
		return
	}
	if x := t.x; x != nil {
		fn(x)
		x.element.Focus()
		return
	}
	patches := map[string]O{}
	for _, o := range t.items {
		if store.Str(o["x-kind"]) != "" || o["type"] != "text" && o["type"] != "shape" {
			continue
		}
		prop := "content"
		if o["type"] == "shape" {
			prop = "text"
		}
		style := store.Obj(o["style"])
		doc := rt.NewDocument(inlineContent(store.Str(o[prop]), style))
		doc.SetSelection(0, doc.Text().Len())
		x := &inlineEdit{doc: doc, style: style, property: prop}
		fn(x)
		patches[recID(o)] = x.patch()
	}
	t.fail(t.patchAll(patches))
}
func (t *contextTarget) fontValue() (string, bool) {
	f, _, _ := t.bodyFormat()
	if f.MixedSize {
		return "", true
	}
	return t.displaySize(f.Size), false
}
func (t *contextTarget) displaySize(n float64) string {
	if t.SizeUnit() == "pt" {
		n *= .75
	}
	return numStr(math.Round(n*1000) / 1000)
}
func (t *contextTarget) changeSize(sv string) {
	n, err := strconv.ParseFloat(strings.TrimSpace(sv), 64)
	if !t.valid() || t.disable("fontSize") {
		return
	}
	if t.SizeUnit() == "pt" {
		n *= 4. / 3
	}
	if err != nil || math.IsNaN(n) || n <= 0 || n > 2048 {
		t.notify(t.T("invalid"))
		return
	}
	t.do("style.fontSize", numStr(math.Round(n*1e6)/1e6))
}
func (t *contextTarget) drawTool(slot fittedTool) {
	k, w := slot.k, slot.w
	label := t.title(k)
	icon := contextualIcons[k]
	switch k {
	case "textStyles":
		if !t.disable(k) {
			t.rolePicker(label, w)
			return
		}
	case "fontSize":
		v, mixed := t.fontValue()
		ui.Row().Style(s.Width(w), s.NoShrink(true), s.Gap(0), s.Align(s.Center)).Children(func() {
			t.ToolNumber(label, v, mixed, t.changeSize).Disabled(t.disable(k)).Style(fillRest).Tooltip(cmp.Or(t.toolDriver(k), label+" · "+t.SizeUnit()))
			t.ToolKey(t.SizeUnit(), false, func() { t.runTool("fontUnit") }).Label(t.T("fontUnit")).Tooltip(t.T("fontUnit")).Style(s.Width(24), s.Padding(0), s.FontSize(11))
		})
		return
	case "fontFamily":
		_, first, mixed := t.bodyFormat()
		if mixed {
			first = t.T("mixed")
		}
		if first == "system-ui" {
			first = t.T("font.system-ui")
		}
		t.fontPopover(label, first, w)
		return
	case "color", "stroke", "highlight", "bg", "border":
		t.colorPopover(k)
		return
	case "paragraphAlign":
		if v := store.Str(t.style["textAlign"]); v == "center" {
			icon = "alignCenter"
		} else if v == "right" {
			icon = "alignRight"
		}
	case "lockObject", "ratioLock":
		if !t.activeTool(k) {
			icon = "openLock"
		}
	}
	children := t.childTools(k)
	if len(children) > 0 {
		if icon != "" {
			t.ToolGlyphMenu(icon, label, children, t.runTool)
			return
		}
		t.ToolMenu(label, children, t.runTool).Style(s.Width(w), s.Padding(0, 4), s.FontSize(13), s.Justify(s.Center)).Tooltip(label)
		return
	}
	action := func() { t.runTool(k) }
	if icon != "" {
		t.ToolIcon(icon, label, t.activeTool(k), t.disable(k), action).Tooltip(label)
		return
	}
	t.ToolKey(label, t.activeTool(k), action).Disabled(t.disable(k)).Style(s.Width(w)).Tooltip(label)
}
func (t *contextTarget) fontPopover(label, family string, w float32) {
	open := ui.NewSignal(false)
	button := t.ToolKey(family, false, func() { open.Set(true) }).Disabled(t.disable("fontFamily")).Label(label).Tooltip(cmp.Or(t.toolDriver("fontFamily"), label+" · "+family)).Style(s.Width(w), s.Overflow(s.Clip))
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(s.Width(288), s.Padding(10), s.Gap(8))
		name := family
		if name == t.T("font.system-ui") {
			name = "system-ui"
		}
		v := ui.NewSignal(name)
		apply := func() {
			if name := strings.TrimSpace(v.Peek()); t.valid() && name != "" && name != t.T("mixed") {
				open.Set(false)
				t.do("style.fontFamily", name)
			}
		}
		if len(t.h.fonts) > 0 {
			t.FontPicker(v, t.h.fonts)
			ui.Watch(v.Get, func(next, prev string) {
				if prev != "" && next != prev && slices.Contains(t.h.fonts, next) {
					apply()
				}
			})
		} else {
			t.Field(label, v).OnSubmit(apply).AutoFocus().Style(s.Width(s.Fill))
		}
		t.Button(t.T("apply"), true, false, apply)
	})
}
func (t *contextTarget) colorPopover(k string) {
	label := t.title(k)
	raw, mixed := t.bodyColor(k)
	color, err := s.ParseHex(raw)
	if err != nil || color.A == 0 {
		color = s.Hex("#68788f")
	}
	if mixed {
		color = s.Hex("#8492a5")
		label += " · " + t.T("mixed")
	}
	open := ui.NewSignal(false)
	glyph := k
	if k == "stroke" {
		glyph = "border"
	} else if k == "highlight" {
		glyph = "highlighter"
	}
	button := t.ToolIcon(glyph, label, false, t.disable(k), func() { open.Set(true) }).Tooltip(cmp.Or(t.toolDriver(k), label))
	button.Children(func() {
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Bottom(2), s.Left(s.Length((t.Metrics().Control-16)/2)), s.Width(16), s.Height(3), s.Radius(1), s.Background(color))
	})
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(s.Padding(10), s.Width(265), s.Gap(8), s.Align(s.Stretch))
		picked := ui.NewSignal(color)
		ui.Text(t.T(k)).Style(s.FontSize(13), s.FontWeight(s.Bold))
		ui.OnCleanup(t.endPreview)
		ui.Watch(picked.Get, func(next, old s.Color) {
			if next != old {
				t.previewColor(k, hexColorTool(next))
			}
		})
		apply := func(v string) { t.endPreview(); open.Set(false); t.setColor(k, v) }
		ui.Row().Style(centeredRow, s.Gap(5)).Children(func() {
			for _, v := range contextPalette {
				ui.ButtonBase().Label(v).FocusRing(true).Style(s.Width(22), s.Height(22), s.Radius(5), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Background(s.Hex(v))).OnHover(func(on bool) {
					if on {
						t.previewColor(k, v)
					} else {
						t.endPreview()
					}
				}).OnClick(func() { apply(v) })
			}
		})
		ui.ColorPicker(picked).Label(label)
		ui.Row().Style(centeredRow).Children(func() {
			t.ToolValue(t.T("resetColor"), func() { apply("") })
			ui.Spacer()
			t.Button(t.T("apply"), true, false, func() { apply(hexColorTool(picked.Peek())) })
		})
	})
}

var contextPalette = []string{"#111827", "#ffffff", "#64748b", "#316ced", "#0d9488", "#7c3aed", "#ef4444", "#ffae36", "#ffe66a"}

func (t *contextTarget) numberChoices(key string, values ...float64) []desktop.Choice {
	var choices []desktop.Choice
	for _, v := range values {
		str := numStr(v)
		label := str
		if key == "fontSize" {
			label = t.displaySize(v) + " " + t.SizeUnit()
		}
		choices = append(choices, desktop.Choice{ID: key + "=" + str, Label: label})
	}
	return choices
}

func (t *contextTarget) adjustType(delta float64) {
	t.modifyText(func(x *inlineEdit) {
		base := store.Num(x.style["fontSize"], 26)
		x.doc.Format(func(a *rt.Attributes) {
			size := float64(a.Size)
			if size <= 0 {
				size = base
			}
			a.Size = float32(max(1, min(2048, size+delta)))
		})
	})
}
