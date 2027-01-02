package ui

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/net/html"
)

const defaultInspector float32 = 316

func (w *Shell) inspectorGrip() {
	var start, width float32
	dragging := false
	label := w.Model.Peek().T("resizeInspector")
	change := func(v float32) { w.panelWidth.Set(max(284, min(480, v))) }
	ui.Box().Role(ui.RoleSplitter).Focusable().Label(label).Tooltip(label).
		Style(s.Width(w.Model.Peek().Metrics().Splitter), s.NoShrink(true), s.Cursor(s.CursorResizeEW), s.Hover(s.Background(s.Palette.Accent)), s.Justify(s.Center), s.Align(s.Center)).
		OnPointer(func(e ui.PointerEvent) {
			switch e.Kind {
			case ui.PointerPress:
				if e.Button != 0 {
					return
				}
				if e.Clicks == 2 {
					change(defaultsFor(w.profiles.Peek().base()).RightWidth)
					return
				}
				start, width, dragging = e.Window.X, w.panelWidth.Peek(), true
			case ui.PointerMove:
				if dragging {
					change(width + w.PaneDelta(start-e.Window.X))
				}
			case ui.PointerCancel, ui.PointerRelease:
				dragging = false
			}
		}).OnKey(func(e ui.KeyEvent) bool {
		switch e.Key {
		case ui.KeyLeft:
			change(w.panelWidth.Peek() + w.PaneDelta(12))
		case ui.KeyRight:
			change(w.panelWidth.Peek() - w.PaneDelta(12))
		case ui.KeyEnter:
			change(defaultsFor(w.profiles.Peek().base()).RightWidth)
		default:
			return false
		}
		return true
	}).Children(func() {
		ui.Box().Style(s.Width(2), s.Height(36), s.Radius(1), s.Background(s.Palette.TextMuted), s.Opacity(.46))
	})
}

func (p panel) selectRow(key string, options []string, current string, fn func(string)) {
	ui.Row().Style(row).Children(func() {
		p.fieldLabel(key)
		p.choice(key, options, current, fn)
	})
}

type inspectorView struct {
	tab   string
	model *Model
}

// A page title has a separate binding below. Two ordinary pages with the
// same design can keep the select controls and their open/scroll state.
// Object, motion and layer panes track the complete document model.
func sameInspector(old, next inspectorView) bool {
	if old == next {
		return true
	}
	a, b := old.model, next.model
	if old.tab != "properties" || next.tab != old.tab || a == nil || b == nil ||
		a.Subscene || b.Subscene || a.PageID == "" || b.PageID == "" || a.Index != 0 || b.Index != 0 ||
		len(a.Selected) > 0 || len(b.Selected) > 0 {
		return false
	}
	return a.Prefs == b.Prefs && a.ReadOnly == b.ReadOnly && a.Title == b.Title &&
		a.Layout == b.Layout && a.Background == b.Background && a.Transition == b.Transition &&
		a.ThemeID == b.ThemeID && a.RouteID == b.RouteID && a.Width == b.Width && a.Height == b.Height &&
		(len(a.Objects) == 0) == (len(b.Objects) == 0) && slices.Equal(a.Routes, b.Routes) &&
		slices.Equal(a.Unplaced, b.Unplaced) && slices.Equal(a.CustomLayouts, b.CustomLayouts) &&
		maps.Equal(a.Labels, b.Labels) && reflect.DeepEqual(a.Camera, b.Camera)
}

func (p panel) inspectorTabs(hasPage bool) {
	tabs := []string{"properties", "motion", "layers"}
	if hasPage {
		tabs = []string{"properties", "motion"}
		if p.Workspace() == ReviewWorkspace {
			tabs = append(tabs, "reviewPanel")
		}
	}
	ui.Column().Style(s.Align(s.Stretch), s.Padding(p.Metrics().Padding, 10), s.NoShrink(true)).Children(func() {
		p.PanelTabs("inspector", tabs, p.tab, func() { p.inspectorScroll.ScrollTo(0, 0) })
	})
	ui.Divider()
}
func (p panel) inspector() {
	tab := p.tab.Get()
	// PanelTabs displays the first available tab in single-scene files.
	// Keep the preferred tab so opening a book restores its links view.
	if tab == "reviewPanel" && p.PageID == "" {
		tab = "properties"
	}
	var part func()
	if tab == "properties" {
		id := strings.Join(p.Selected, "\x00")
		if p.PartInspector != nil {
			var key string
			key, part = p.PartInspector()
			if part != nil {
				id += "\x00" + key
			}
		}
		if p.lastObject != id {
			p.inspectorScroll.ScrollTo(0, 0)
			p.lastObject = id
		}
	}
	if tab == "motion" && p.PageID != "" && p.AnimationPane != nil {
		if p.Workspace() == MotionWorkspace {
			ui.Column().Style(s.Padding(5, p.Metrics().PanelInset, 0), s.Align(s.Stretch), s.NoShrink(true)).Children(p.workspaceTools)
		}
		p.AnimationPane()
		return
	}
	ui.ScrollView().TrackScroll(p.inspectorScroll).ScrollbarStyle(p.Scrollbars()).Style(flex, s.Padding(p.Metrics().PanelInset-2, p.Metrics().PanelInset), s.Gap(p.Metrics().Gap)).Children(func() {
		switch tab {
		case "motion":
			if p.Workspace() == MotionWorkspace {
				p.workspaceTools()
			}
			if p.PageID != "" {
				ui.Row().Style(row).Children(func() {
					p.button("eventsEditor", false, func() { p.Do("author", "eventsEditor") }).Disabled(p.ReadOnly)
					p.button("dataBindings", false, func() { p.Do("author", "dataBindings") }).Disabled(p.ReadOnly)
				})
			}
			p.effects()
		case "reviewPanel":
			if p.Workspace() == ReviewWorkspace {
				p.workspaceTools()
			}
			p.heading("semanticDesign")
			for _, v := range []string{"semanticObject", "relationEditor", "componentEditor", "controlEditor", "guardEditor"} {
				p.button(v, false, func() { p.Do("author", v) }).Disabled(p.ReadOnly)
			}
			ui.Divider()
			p.heading("collaborate")
			for _, v := range []string{"briefEditor", "beatEditor", "proposalEditor", "visualEditor", "layoutProblems"} {
				if p.Workspace() == ReviewWorkspace && (v == "proposalEditor" || v == "layoutProblems") {
					continue
				}
				p.button(v, false, func() { p.Do("author", v) }).Disabled(p.ReadOnly)
			}
		case "layers":
			p.layers()
		default:
			if p.TimeInspector != nil {
				p.TimeInspector()
			}
			if part != nil {
				part()
				return
			}
			if p.MotionValues != nil && p.MotionOpen() && p.InlineText == nil {
				values, camera := p.MotionValues()
				if len(values) != 0 || camera != nil {
					// Never mutate the published model from an editor-only preview.
					local := *p.Model
					local.Objects = slices.Clone(p.Objects)
					for i, o := range local.Objects {
						if v := values[str(o["id"])]; v != nil {
							local.Objects[i] = store.With(o, v)
						}
					}
					if camera != nil {
						local.Camera = store.With(p.Camera, camera)
					}
					p.Model = &local
				}
			}
			for _, o := range p.Objects {
				if slices.Contains(p.Selected, str(o["id"])) {
					p.object(o)
					return
				}
			}
			if p.Subscene {
				p.heading("subscene")
				p.titleField("sceneTitle", p.PageTitle, "pageTitle")
				p.colorInput("background", "background", p.Background, false)
				p.button("subsceneLibrary", false, func() { p.Do("author", "subsceneLibrary") }).Disabled(p.ReadOnly)
			} else if p.PageID != "" {
				p.heading("page")
				// Keep the text buffer and IME composition alive across unrelated
				// model refreshes, but never reuse either on another page.
				binding := ui.NewMemo(func() [2]string {
					m := p.Shell.Model.Get()
					return [2]string{m.PageID, m.PageTitle}
				})
				ui.Dynamic(func() {
					binding.Get()
					current := p.Shell.panelFor(p.Shell.Model.Peek())
					current.titleField("pageTitle", current.PageTitle, "pageTitle")
				})
				p.selectRow("pageLayout", append(slices.Clone(store.Layouts), p.CustomLayouts...), p.Layout, func(k string) { p.Do("page.layout", k) })
				for _, id := range p.Unplaced {
					p.button(p.T("placeAgain")+" · "+id, false, func() { p.Do("page.restore", id) }).Disabled(p.ReadOnly)
				}
				p.colorInput("background", "background", p.Background, false)
				p.selectRow("transition", []string{"cut", "fade", "slide", "morph"}, p.Transition, func(k string) { p.Do("transition", k) })
				if p.Index > 0 {
					p.property("step", p.Cards[p.Index].Title, "stepTitle")
				}
				ui.Divider()
				p.heading("presentation")
				p.titleField("deckTitle", p.Title, "title")
				p.selectRow("documentTheme", []string{"academic", "jade", "night", "print"}, cmp.Or(p.ThemeID, "academic"), func(k string) { p.Do("page.theme", k) })
				if len(p.Routes) > 0 {
					p.selectRow("route", append([]string{"defaultRoute"}, p.Routes...), cmp.Or(p.RouteID, "defaultRoute"), func(k string) { p.Do("page.route", k) })
				}
			} else {
				p.heading("scene")
			}
			if !p.Subscene && p.PageID == "" {
				p.titleField("deckTitle", p.Title, "title")
			}
			if p.PageID != "" {
				p.button(fmt.Sprintf("%s   %.0f × %.0f", p.T("pageSize"), p.Width, p.Height), false, func() { p.Do("author", "pageSize") }).Disabled(p.ReadOnly)
			} else {
				p.pair(Object{"w": p.Width, "h": p.Height}, "viewport.", "w", "h")
			}
			if p.Index > 0 && (p.PageID == "" || p.Subscene) {
				p.property("step", p.Cards[p.Index].Title, "stepTitle")
			}
			ui.Divider()
			p.disclosure("camera", p.camera, func() {
				p.pair(p.Camera, "camera.", "x", "y")
				for _, k := range []string{"zoom", "perspective", "tiltX", "tiltY", "roll"} {
					p.property(k, p.Camera[k], "camera."+k)
				}
			})
			ui.Divider()
			if len(p.Objects) == 0 {
				p.caption("insertTip")
			} else {
				p.caption("empty")
			}
		}
	})
}

func (p panel) disclosure(label string, open *ui.Signal[bool], content func()) {
	p.appearance().form.Disclosure(ui.Current(), p.T(label), open, func() {
		ui.Column().Style(s.Align(s.Stretch), s.Gap(p.Metrics().Gap), s.NoShrink(true)).Children(content)
	})
}

// Prefer a recognisable caption in the layer list. The document ID remains
// available in the tooltip even when the caption is abbreviated.
// LayerName is the same concise label shown in layers and entry previews.
func LayerName(o Object) string { return layerName(o) }

func layerName(o Object) string {
	if o["type"] == "edge" && str(o["label"]) == "" {
		return str(o["from"]) + " → " + str(o["to"])
	}
	raw := cmp.Or(str(o["content"]), str(o["text"]), str(o["label"]))
	if raw != "" {
		var out strings.Builder
		z := html.NewTokenizer(strings.NewReader(raw))
		for out.Len() < 140 {
			kind := z.Next()
			if kind == html.ErrorToken {
				break
			}
			if kind == html.TextToken {
				out.Write(z.Text())
			}
			if kind == html.EndTagToken || kind == html.StartTagToken {
				if name, _ := z.TagName(); string(name) == "p" || string(name) == "br" {
					out.WriteByte(' ')
				}
			}
		}
		title := []rune(strings.Join(strings.Fields(out.String()), " "))
		if len(title) > 64 {
			return string(title[:64]) + "…"
		}
		if len(title) > 0 {
			return string(title)
		}
	}
	return str(o["id"])
}

// The motion engine lowers rich objects to text primitives. The inspector
// and layers panel use the authored kind, while animation keeps its primitive.
func displayKind(o Object) string {
	switch kind := str(o["x-kind"]); kind {
	case "image", "svg":
		return "picture"
	case "figure", "table", "chart", "equation", "code", "markdown", "citation", "reference":
		return kind
	}
	return str(o["type"])
}

func (p panel) hasPicture() bool {
	return slices.ContainsFunc(p.Objects, func(obj Object) bool {
		if !slices.Contains(p.Selected, str(obj["id"])) {
			return false
		}
		kind := displayKind(obj)
		return kind == "picture" || kind == "figure"
	})
}

func (p panel) layers() {
	if len(p.Objects) == 0 {
		p.caption("emptyLayers")
		return
	}
	var entries map[string]bool
	if p.Ordinary && len(p.Cards) > 1 && p.EntryPreview != nil && p.EntryTargets != nil {
		entries = p.EntryTargets()
		p.button("entryView", false, func() { p.EntryPreview("") }).Tooltip(p.T("entryHint"))
	}
	if len(p.Objects) > 1 {
		p.button("layout", false, p.run("layout")).Disabled(p.ReadOnly)
	}
	for i := len(p.Objects) - 1; i >= 0; i-- {
		o := p.Objects[i]
		id, name := str(o["id"]), layerName(o)
		active := slices.Contains(p.Selected, id)
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			b := ui.ButtonBase().Label(name).Tooltip(name+" · "+id).AccessSelected(active).FocusRing(true).Style(row, flex, s.Height(p.Metrics().Layer), s.Padding(0, 8), s.Radius(7), s.Hover(s.Background(s.Hex(p.palette.Selected)))).OnClick(func() { p.Do("select", id) })
			p.Kit.PaintCard(ui.Current(), b, func() bool { return active }, true)
			if active {
				b.Style(s.Background(s.Hex(p.palette.Selected)), s.TextColor(s.Palette.Accent))
			}
			b.Children(func() {
				icon(displayKind(o))
				ui.Text(name).Style(flex, s.SingleLine(true))
			})
			if shown, has := entries[id]; has {
				p.ToolIcon("motionEditor", p.T("entryObject")+" · "+name, shown, false, func() { p.EntryPreview(id) }).Tooltip(p.T("entryObject") + " · " + name)
			}
			action := "hide"
			if o["visible"] == false {
				b.Style(s.Opacity(.6))
				action = "show"
			}
			p.iconButton(action, false, p.ReadOnly, func() { p.Do("layerVisibility", id) }).Tooltip(p.T(action) + " · " + name)
		})
	}
}

func (p panel) object(o Object) {
	typ := displayKind(o)
	sel := p.selectedObjects()
	if slices.ContainsFunc(sel, func(o Object) bool { return o["x-locked"] == true }) {
		p.caption("unlockFirst")
		p.button("lockObject", false, p.run("lockObject")).Disabled(p.ReadOnly)
		return
	}
	multi := len(p.Selected) > 1
	blocked := p.ReadOnly || p.Model.Scope == "step-only"
	ui.Row().Style(row, s.Gap(6)).Children(func() {
		if multi {
			p.heading("selection")
			p.caption("× " + str(len(p.Selected)))
		} else {
			icon(typ)
			ui.Text(p.T(typ)).Style(s.FontWeight(s.Bold), s.FontSize(13))
			ui.Text(str(o["id"])).Style(flex, s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.SingleLine(true)).Tooltip(str(o["id"]))
		}
		ui.Spacer()
		if !multi && typ == "group" {
			p.iconButton("ungroup", false, blocked, p.run("ungroup"))
		}
		p.iconButton("duplicate", false, blocked, p.run("duplicate")).Tooltip(p.T("duplicate") + "  Ctrl+D")
		k := "delete"
		if p.Model.Scope == "step-only" {
			k = "hide"
		}
		p.iconButton(k, false, p.ReadOnly, p.run("delete")).Tooltip(p.T(k) + "  Del")
	})
	if !multi && store.Str(o["x-author"]) != "" {
		p.button("generatedItem", false, func() { p.Do("author", "generatedItem") })
	}
	style := store.Obj(o["style"])
	picture := p.hasPicture()
	if !multi && typ != str(o["type"]) {
		action := "editContent"
		if picture {
			action = "editImage"
		}
		p.appearance().form.Action(ui.Current(), p.T(action), icons[typ], p.ReadOnly).Style(s.Height(p.Metrics().Control)).OnClick(func() {
			p.Do("author", "editContent")
		})
	}
	if !picture && p.selectedKinds("shape", "text") {
		p.typography(o, sel)
		ui.Divider()
	}
	if p.selectedKinds("edge") {
		if !multi {
			p.property("label", o["label"], "prop.label")
		}
		ui.Row().Style(row).Children(func() {
			p.fieldLabel("curve")
			p.valueField("curve", store.Num(o["curve"], 0), "prop.curve", sel.mixed("curve"))
		})
		p.colorValue("color", "stroke", str(style["color"]), sel.mixed("color"))
	}
	if p.selectedKinds("shape") && !picture {
		ui.Row().Style(row).Children(func() {
			p.fieldLabel("shape")
			p.button("shapeMenu", false, func() { p.Do("shapeMenu", "") }).Disabled(p.ReadOnly)
		})
	}
	if !picture && p.selectedKinds("shape", "text") {
		p.colorValue("bg", "bg", str(style["bg"]), sel.mixed("bg"))
		p.colorValue("border", "border", str(style["border"]), sel.mixed("border"))
	}
	if p.selectedKinds("shape", "text", "group") {
		ui.Divider()
		p.heading("geometry")
		p.selectionPair(o, sel, "prop.", "x", "y")
		if p.selectedKinds("shape", "text") {
			p.selectionPair(o, sel, "prop.", "w", "h")
		}
		p.disclosure("spatial", p.spatial, func() {
			p.selectionPair(o, sel, "prop.", "z", "scale")
			p.selectionPair(o, sel, "prop.", "rotateX", "rotateY", "rotateZ")
			if p.selectedKinds("group") {
				p.selectionPair(o, sel, "prop.", "pivotX", "pivotY")
			} else if !multi {
				p.property("backContent", o["backContent"], "prop.backContent")
			}
		})
	}
	ui.Divider()
	ui.Row().Style(row).Children(func() {
		p.fieldLabel("opacity")
		p.valueField("opacity", store.Num(o["opacity"], 1), "prop.opacity", sel.mixed("opacity"))
	})
	visible, locked := true, true
	for _, entry := range sel {
		visible = visible && entry["visible"] != false
		locked = locked && store.Obj(entry["meta"])["lockedLayout"] == true
	}
	if p.MotionKey != nil && p.MotionOpen() {
		ui.Row().Style(row).Children(func() {
			ui.Box().Style(flex).Children(func() { p.toggleValue("visible", visible, sel.mixed("visible")) })
			p.keyButton("visible", sel.mixed("visible"))
		})
	} else {
		p.toggleValue("visible", visible, sel.mixed("visible"))
	}
	if p.selectedKinds("shape", "text", "group") {
		p.toggleValue("lockedLayout", locked, sel.mixed("lockedLayout"))
	}
}

func (p panel) typography(o Object, sel objectSelection) {
	var format store.TextFormat
	if p.InlineText != nil {
		format = *p.InlineText
	} else {
		format = store.TextFormatting(sel)
	}
	ui.Row().Style(row).Children(func() {
		p.fieldLabel("fontFamily")
		font := format.Family
		fonts := []string{font}
		for _, f := range p.Fonts {
			if !strings.EqualFold(f, font) {
				fonts = append(fonts, f)
			}
		}
		p.choiceValue("fontFamily", fonts, font, format.MixedFamily, func(v string) { p.Do("style.fontFamily", v) })
	})
	ui.Row().Style(row, s.Gap(5)).Children(func() {
		p.fieldLabel("fontSize")
		p.valueField("fontSize", format.Size, "style.fontSize", format.MixedSize)
		unit := p.SizeUnit()
		p.button(unit, false, func() {
			if unit == "pt" {
				p.Do("fontUnit", "px")
			} else {
				p.Do("fontUnit", "pt")
			}
		}).Tooltip(p.T("fontUnit")).Style(s.Width(p.Metrics().Target(34)), s.Height(p.Metrics().Field), s.Padding(0, 3), s.NoShrink(true))
		mixed := sel.mixed("fontWeight")
		bold := !mixed && selectionValue(o, "fontWeight") == "true"
		if p.InlineText != nil {
			mixed = p.InlineMixedBold
			bold = p.InlineBold
		}
		b := p.iconButton("bold", bold, p.ReadOnly || p.fieldLock("style.fontWeight") != "", func() {
			weight := "700"
			if bold {
				weight = "400"
			}
			p.Do("style.fontWeight", weight)
		})
		if mixed {
			label := p.T("bold") + " · " + p.T("mixed")
			b.Label(label).Tooltip(label)
		}
	})
	ui.Row().Style(row, s.Gap(5)).Children(func() {
		p.fieldLabel("paragraphAlign")
		align := selectionValue(o, "textAlign")
		if sel.mixed("textAlign") {
			align = ""
		}
		for _, option := range []struct{ key, value string }{{"alignLeft", "left"}, {"alignCenter", "center"}, {"alignRight", "right"}} {
			p.iconButton(option.key, align == option.value, p.ReadOnly || p.fieldLock("style.textAlign") != "", func() { p.Do("style.textAlign", option.value) })
		}
	})
	p.colorValue("color", "color", format.Color, format.MixedColor)
}

func (p panel) colorValue(key, label, val string, mixed bool) {
	p.colorInput("style."+key, label, val, mixed)
}
func (p panel) colorInput(command, label, val string, mixed bool) {
	c, err := s.ParseHex(val)
	if err != nil {
		c = s.Hex(p.palette.Background)
	}
	ui.Row().Style(row).Children(func() {
		p.fieldLabel(label)
		open := ui.NewSignal(false)
		reason := p.fieldLock(command)
		hint := p.T("editColors")
		if reason != "" {
			hint = reason
		}
		chip := ui.ButtonBase().Label(p.T("editColors")+" · "+p.T(label)).Tooltip(hint).Disabled(p.ReadOnly || reason != "").FocusRing(true).
			Style(s.Width(p.Metrics().Chip), s.Height(p.Metrics().Chip), s.NoShrink(true), s.Radius(7), s.Background(c), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer)).
			OnClick(func() { open.Set(true) })
		if mixed {
			chip.Tooltip(p.T("mixed")).Style(s.Background(s.Hex(p.palette.Background)), s.Align(s.Center), s.Justify(s.Center))
			chip.Children(func() { ui.Text("—").Style(s.FontWeight(s.Bold), s.FontSize(14)) })
		}
		ui.Popover(chip, open, func(panel ui.Element) {
			picked := ui.NewSignal(c)
			panel.Style(s.Padding(10), s.Gap(8))
			ui.ColorPicker(picked).Label(p.T(label))
			ui.Row().Style(row).Children(func() {
				ui.Spacer()
				p.button("cancel", false, func() { open.Set(false) })
				p.button("yes", true, func() {
					next := picked.Peek()
					open.Set(false)
					hex := fmt.Sprintf("#%02x%02x%02x", next.R, next.G, next.B)
					if next.A != 255 {
						hex += fmt.Sprintf("%02x", next.A)
					}
					if mixed || next != c || val == "" {
						p.Do(command, hex)
					}
				})
			})
		})
		p.valueField(label, val, command, mixed)
	})
}

func (p panel) effectOptions() []string {
	var options []string
	if p.selectedKinds("text", "shape", "group") {
		options = append(options, "morph", "elevate", "tilt3d")
	}
	if p.selectedKinds("text", "shape") {
		options = append(options, "flip3d")
	}
	if p.selectedKinds("text", "shape", "edge") {
		options = append(options, "highlight")
	}
	if len(p.Selected) > 0 {
		options = append(options, "hide", "show")
	}
	return append(options, "camera3d")
}

func (p panel) effects() {
	if p.MotionInspector != nil && p.MotionOpen() {
		if p.Index > 0 {
			p.property("step", p.Cards[p.Index].Title, "stepTitle")
		}
		p.MotionInspector()
		return
	}
	if p.Index == 0 {
		if len(p.Cards) > 1 && len(p.Cards[1].Motion) > 0 {
			p.motionSummary(p.Cards[1], false)
			return
		}
		p.caption("needStep")
		p.button("add", true, p.run("add")).Disabled(p.ReadOnly)
		return
	}
	c := p.Cards[p.Index]
	context := c.ID + "\x00" + strings.Join(p.Selected, "\x00")
	if p.effectContext != context {
		p.effectContext = context
		p.openEffect = ui.NewSignal("")
		p.inspectorScroll.ScrollTo(0, 0)
	}
	p.property("step", c.Title, "stepTitle")
	ui.Row().Style(row).Children(func() {
		p.menu("addMotion", p.effectOptions(), func(k string) {
			if k == "camera3d" {
				p.selectedEffects.Set(false)
			}
			p.Do("effect", k)
			next := p.lastEffect()
			if next != "" {
				p.openEffect.Set(next)
			}
		}).Disabled(p.ReadOnly)
		ui.Spacer()
		p.action("preview", len(c.Ops) == 0 && c.Duration == 0)
	})
	if len(p.Selected) > 0 {
		p.appearance().form.Toggle(ui.Current(), p.selectedEffects, p.T("onlySelected"))
	} else {
		p.caption("selectForMotion")
	}
	filter := len(p.Selected) > 0 && p.selectedEffects.Get()
	objects := make(map[string]Object, len(p.Objects))
	for _, entry := range p.Objects {
		objects[str(entry["id"])] = entry
	}
	expanded := p.openEffect.Get()
	shown := 0
	for i, o := range c.Ops {
		action := str(o["action"])
		id := str(o["targetId"])
		elem := store.Obj(o["element"])
		if elem != nil {
			id = str(elem["id"])
		}
		if filter && !slices.Contains(p.Selected, id) {
			continue
		}
		if obj := objects[id]; obj != nil {
			elem = obj
		}
		shown++
		opID := str(o["op_id"])
		prefix := fmt.Sprintf("op.%d.", i)
		title := cmp.Or(layerName(elem), id, p.T(action))
		anim := store.Obj(o["anim"])
		typ := cmp.Or(str(anim["type"]), "none")
		summary := p.T(action)
		if typ != "none" {
			summary = p.T(typ)
		}
		open := expanded == opID || (expanded == "" && shown == 1)
		at := c.Starts[opID]
		ui.Divider()
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			key := "expandOp"
			if open {
				key = "collapseOp"
			}
			toggle := func() {
				if open {
					p.openEffect.Set("-")
				} else {
					p.openEffect.Set(opID)
				}
			}
			p.iconButton(key, open, false, toggle)
			ui.Column().Style(flex, s.Gap(3), s.Cursor(s.CursorPointer)).Tooltip(title + " · " + id).OnClick(toggle).Children(func() {
				ui.Text(fmt.Sprintf("%02d   %s", i+1, title)).Style(s.SingleLine(true), s.FontWeight(s.Bold))
				ui.Text(fmt.Sprintf("%s · %d–%d ms", summary, at, at+store.Duration(anim))).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			p.iconButton("removeOp", false, p.ReadOnly, p.run(prefix+"remove")).Tooltip(p.T("removeOp") + " · " + title)
		})
		if !open {
			continue
		}
		timing := []string{"atStep", "atEnd"}
		if i > 0 {
			timing = append(timing, "withPrev", "afterPrev")
		}
		ui.Row().Style(row).Children(func() {
			p.menu("startTime", timing, func(k string) {
				p.Do(prefix+"at", map[string]string{"atStep": "0", "withPrev": "<<", "afterPrev": "<", "atEnd": ""}[k])
			}).Disabled(p.ReadOnly)
			// Keep relative syntax editable, even when the current start is numeric.
			p.field("at", str(o["at"]), prefix+"at")
			p.caption("ms")
		})
		if action != "reparent" {
			p.animation(prefix, action, str(elem["type"]), typ, anim)
		}
	}
	if count := p.motionSummary(c, filter); shown == 0 && count == 0 {
		p.caption("noMotion")
	}
}

func (p panel) lastEffect() string {
	m := p.Shell.Model.Peek()
	if m.Index <= 0 || m.Index >= len(m.Cards) {
		return ""
	}
	ops := m.Cards[m.Index].Ops
	if len(ops) == 0 {
		return ""
	}
	return str(ops[len(ops)-1]["op_id"])
}

func (p panel) animation(prefix, a, kind, typ string, anim Object) {
	opts := "fade scale slide"
	if kind == "edge" {
		opts = "fade"
	}
	switch a {
	case "camera":
		opts = "camera3d"
	case "create":
		if kind == "edge" {
			opts += " draw"
		} else {
			opts += " spawnFrom"
		}
	case "update":
		opts = "morph"
		if kind == "text" || kind == "shape" {
			opts += " flip3d"
		}
		if kind != "group" {
			opts += " highlight"
		}
		if kind != "edge" {
			opts += " elevate tilt3d"
		}
	}
	ui.Row().Style(row).Children(func() {
		p.caption("anim")
		p.choice("anim", strings.Fields("none "+opts), typ, func(v string) { p.Do(prefix+"type", v) })
	})
	if typ != "none" {
		p.property("duration", store.Duration(anim), prefix+"duration")
		ease := "inOutQuad"
		if a == "camera" {
			ease = "outCubic"
		}
		ui.Row().Style(row).Children(func() {
			p.menu("ease", []string{"linear", "inOutQuad", "inCubic", "outCubic", "outBounce"}, func(v string) { p.Do(prefix+"ease", v) }).Disabled(p.ReadOnly)
			p.field("ease", cmp.Or(str(anim["ease"]), ease), prefix+"ease")
		})
		switch typ {
		case "slide":
			p.choice("direction", []string{"left", "right", "up", "down"}, cmp.Or(str(anim["direction"]), "left"), func(v string) { p.Do(prefix+"direction", v) })
		case "flip3d":
			p.choice("axis", []string{"X", "Y"}, cmp.Or(str(anim["axis"]), "Y"), func(v string) { p.Do(prefix+"axis", v) })
		case "spawnFrom":
			src, _ := anim["source"].(Object)
			p.property("source", src["elementId"], prefix+"source")
			p.property("range", strings.Trim(str(src["range"]), "[]"), prefix+"range")
		}
	}
}

func (p panel) motionSummary(c Card, filter bool) int {
	count := 0
	if len(c.Motion) == 0 {
		return 0
	}
	for _, o := range c.Motion {
		targets := store.List(o["targets"])
		if filter && !slices.ContainsFunc(targets, func(id any) bool { return slices.Contains(p.Selected, str(id)) }) {
			continue
		}
		count++
		if count > 8 {
			continue
		}
		if count == 1 {
			ui.Divider()
			p.heading("workspace.motion")
		}
		id := str(o["id"])
		label := str(o["kind"])
		if p.MotionName != nil {
			label = p.MotionName(o)
		}
		if len(targets) > 0 {
			label += "   ·   " + str(targets[0])
		}
		p.button(label, false, func() {
			if p.SelectMotion != nil {
				p.SelectMotion(id)
			}
		}).Disabled(p.SelectMotion == nil || p.ReadOnly).Style(s.Overflow(s.Clip)).Tooltip(p.T("motionAdvanced") + " · " + id)
	}
	if count > 8 {
		p.caption(fmt.Sprintf(p.T("seqSeeAll"), count))
	}
	return count
}
