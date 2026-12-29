package app

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (t *contextTarget) childTools(k string) []desktop.Choice {
	var out []desktop.Choice
	options := func(items, selected string) {
		for _, part := range strings.Fields(items) {
			value, title, ok := strings.Cut(part, ":")
			if !ok {
				title = value
			}
			out = append(out, desktop.Choice{ID: k + "=" + value, Label: t.T(title), Selected: selected == value})
		}
	}
	switch k {
	case "inlineEquation":
		options("typst:inlineTypst latex:inlineTeX", "")
		if t.x == nil && (t.kind == "text" || t.kind == "shape") {
			out = append(out, desktop.Choice{Label: t.T("inlineDefault"), Children: []desktop.Choice{
				{ID: "inlineSyntax=latex", Label: "LaTeX", Selected: t.style["mathSyntax"] != "typst"},
				{ID: "inlineSyntax=typst", Label: "Typst", Selected: t.style["mathSyntax"] == "typst"},
			}})
		}
	case "controlOrder":
		options("first:controlFirst earlier:controlEarlier later:controlLater last:controlLast", "")
	case "instanceParams", "instanceFields", "instanceItems":
		return t.instanceMenu(k)
	case "clipGain":
		current := readClip(store.Obj(t.item["x-data"]))
		for _, gain := range []int{0, 10, 25, 50, 75, 100} {
			out = append(out, desktop.Choice{ID: "clipGain=" + strconv.Itoa(gain), Label: fmt.Sprintf("%d%%", gain), Selected: !current.muted && int(math.Round(100*current.gain)) == gain})
		}
	case "chartCurrent":
		return t.chartParts()
	case "chartSwitch":
		options("bar line scatter pie", cmp.Or(store.Str(store.Obj(t.item["x-data"])["chartType"]), "bar"))
	case "chartTemplate":
		options("theme:gridTheme ink:chartInk contrast:chartContrast compact:chartCompact academic:chartAcademic", "")
	case "gridStyle":
		options("theme:gridTheme plain:gridPlain noBorders:gridNoBorders threeLine bandRows:gridBandRows bandColumns:gridBandCols", "")
	case "gridMember":
		options("addRow:gridAddRow addColumn:gridAddColumn prevRow:gridRowUp nextRow:gridRowDown prevColumn:gridColLeft nextColumn:gridColRight deleteRow:gridDelRow deleteColumn:gridDelColumn", "")
	case "gridSize":
		options("fitColumn:gridFitColumn fitRow:gridFitRow sameColumn:gridEvenColumn sameRow:gridEvenRow", "")
	case "gridNote":
		options("title:grid.title note:grid.note source:grid.source", "")
	case "gridLayout":
		options("auto:gridFlexible fixed:gridFixed", "")
	case "gridPaste":
		options("values:gridOnlyValues keep:gridPasteFormats", "")
	case "panelNumbering":
		options("letter:panelLetters number:panelNumbers none", "")
	case "captionPosition":
		options("top:alignTop bottom:alignBottom hidden:hide", cmp.Or(store.Str(t.style["captionPosition"]), "bottom"))
	case "imageColumns":
		return t.numberChoices(k, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
	case "imageSpace":
		return t.numberChoices(k, 0, 4, 8, 10, 12, 14, 16, 18, 20, 24, 32, 40)
	case "cropRatio":
		options("free:cropFree source:cropSource square:ratio1 standard:ratio4 wide:ratio16", "")
	case "mask":
		options("none rounded circle diamond hexagon", cmp.Or(store.Str(t.item["x-mask"]), "none"))
	case "styleBrush", "motionBrush":
		active := ""
		if b := t.brush; b != nil && b.kind == k {
			active = "once"
			if b.sticky {
				active = "many"
			}
		}
		options("once:brushOnce many:brushMany", active)
	case "scope":
		options("global from-step step-only", t.cv.Scope)
		for i := range out {
			out[i].Disabled = t.cv.ReadOnly || t.cv.Index == 0 && i > 0
		}
	case "boxMode":
		options("grow:boxMode.grow wrap:boxMode.wrap fixed:boxMode.fixed shrink:boxMode.shrink", t.mode())
	case "textStyles":
		options("Title:role.Title Subtitle:role.Subtitle Heading:role.Heading Body:role.Body Citation:role.Citation Emphasis:role.Emphasis Caption:role.Caption Label:role.Label Annotation:role.Annotation", store.Str(t.item["x-role"]))
	case "lineRoute":
		options("direct:geo.line curved:geo.curved elbow:geo.elbow elbowV:wireVertical", "")
	case "arrowHeads":
		options("none arrow:geo.arrow double:geo.doubleArrow", "")
	case "paragraphAlign":
		options("left:alignLeft center:alignCenter right:alignRight", store.Str(t.style["textAlign"]))
	case "verticalAlign":
		options("top:alignTop middle:alignMiddle bottom:alignBottom", cmp.Or(store.Str(t.style["verticalAlign"]), "middle"))
	case "codeTheme":
		options("light:codeDay dark:codeNight plain:codePlain", store.Str(t.style["codeTheme"]))
	case "mirrorObject":
		options("x:mirrorX y:mirrorY", "")
	case "shadowLevel":
		choice := "none"
		if t.style["shadow"] == "lg" {
			choice = "lg"
		} else if t.style["shadow"] == true || t.style["shadow"] == "sm" {
			choice = "sm"
		}
		options("none sm:shadowSoft lg:shadowDeep", choice)
	case "shapeStyle":
		options("tint:shapeTint filled:shapeFilled outline:shapeOutline quiet:shapeQuiet", "")
	case "linePattern":
		dash := store.Num(t.style["borderDash"], 0)
		if t.kind == "edge" {
			dash = store.Num(store.Obj(t.item["x-appearance"])["dash"], 0)
		}
		sel := "solid"
		if dash > 0 {
			sel = "dash"
			if dash <= 3 {
				sel = "dot"
			}
		}
		options("solid:borderSolid dash:borderDash dot:borderDot", sel)
	case "opacityMenu":
		for _, i := range []int{100, 90, 75, 50, 25, 10, 0} {
			v := strconv.Itoa(i)
			out = append(out, desktop.Choice{ID: k + "=" + v, Label: v + "%", Selected: math.Abs(store.Num(t.item["opacity"], 1)*100-float64(i)) < .01})
		}
	case "borderWidth", "lineWeight":
		return t.numberChoices(k, 1, 1.5, 2, 3, 4, 5, 6, 8, 12)
	case "bend":
		return t.numberChoices(k, -160, -80, -30, 0, 30, 80, 160)
	case "linkTools":
		if len(t.ids) == 1 {
			options("followPick", "")
			if t.kind == "text" || t.kind == "equation" || t.kind == "shape" || len(store.List(t.sourceScene()["diagrams"])) > 0 {
				options("diagramEditor", "")
			}
			if t.followRule(t.ids[0]) != nil {
				options("followOffset followClear", "")
			}
		} else {
			options("pinAlignX pinAlignY", "")
			if len(t.ids) >= 3 {
				options("pinSpaceX pinSpaceY", "")
			}
		}
		options("linksNav dataBindings eventsEditor relationEditor", "")
	case "alignTools":
		if len(t.ids) >= 2 {
			options("pinAlignX pinAlignY", "")
		}
		if len(t.ids) >= 3 {
			options("pinSpaceX pinSpaceY", "")
		}
		options(alignmentModes+" alignObjects", "")
		if len(t.ids) > 1 {
			var keys []desktop.Choice
			for _, id := range t.ids {
				keys = append(keys, desktop.Choice{ID: "key=" + id, Label: t.objectName(id), Selected: t.keyObject == id})
			}
			keys = append(keys, desktop.Choice{ID: "key=", Label: t.T("forgetKey")})
			out = append(out, desktop.Choice{Label: t.T("chooseKey"), Children: keys})
		}
	case "rotate":
		options("90:turnRight -90:turnLeft 180:turnHalf 0:turnReset", "")
	case "frameOrder":
		options("moveFront moveUpOne moveDownOne moveBack", "")
	}
	return out
}
func (t *contextTarget) toolChoices(keys []string) []desktop.Choice {
	var items []desktop.Choice
	for _, k := range keys {
		children := t.childTools(k)
		switch k {
		case "bg", "color", "highlight", "stroke", "border":
			for _, v := range contextPalette {
				children = append(children, desktop.Choice{ID: k + "=" + v, Label: v})
			}
			children = append(children, desktop.Choice{ID: k + "=", Label: t.T("resetColor")})
		case "fontSize":
			children = t.numberChoices(k, 10, 12, 14, 16, 18, 20, 22, 24, 28, 32, 36, 40, 48, 54, 64, 72, 96)
		}
		items = append(items, desktop.Choice{ID: k, Label: t.title(k), Selected: t.activeTool(k), Disabled: t.disable(k), Children: children})
	}
	return items
}
func (t *contextTarget) overflow(keys []string) []desktop.Choice {
	items := t.toolChoices(keys)
	items = append(items, desktop.Choice{Label: t.T("toolsMenu"), Children: []desktop.Choice{
		{ID: "pinContext", Label: t.T("pinContext"), Selected: t.activeTool("pinContext")},
		{ID: "hideContext", Label: t.T("hideContext") + "    F8"},
		{ID: "fontUnit", Label: t.T("fontUnit") + " · " + t.SizeUnit()},
	}})
	return items
}

func (t *contextTarget) patchAll(patches map[string]O) error {
	if !t.valid() {
		return errors.New("CONFLICT")
	}
	if t.blocked {
		return errors.New(t.T("unlockFirst"))
	}
	if len(patches) == 0 {
		return nil
	}
	return t.h.act("patch", jsonText(O{"revision": t.revision, "patches": patches}))
}
func (t *contextTarget) setAll(key string, value any) {
	patches := map[string]O{}
	for _, id := range t.ids {
		patches[id] = O{key: value}
	}
	t.fail(t.patchAll(patches))
}
func (t *contextTarget) setStyle(key string, value any) { t.setAll("style", O{key: value}) }
func (t *contextTarget) reorder(move string) {
	scene := store.Find(t.h.doc.Read().Doc, "scenes", t.cv.Navigator.Scene)
	var order []string
	for _, v := range store.List(store.Obj(scene["base"])["elements"]) {
		order = append(order, recID(store.Obj(v)))
	}
	for _, id := range t.ids {
		if !slices.Contains(order, id) {
			t.notify(t.T("baseOrder"))
			return
		}
	}
	cmd := O{"type": "reorder_elements", "scene_id": t.cv.Navigator.Scene, "element_ids": reorderSelection(order, t.ids, move)}
	t.do("page.commands", jsonText(O{"revision": t.revision, "scene": t.cv.Navigator.Scene, "commands": []any{cmd}}))
}
func (t *contextTarget) runTool(id string) {
	if !t.valid() {
		t.notify(t.T("CONFLICT"))
		return
	}
	k, v, _ := strings.Cut(id, "=")
	if t.disable(k) {
		return
	}
	e := t.nativeEditor
	if k == "gridData" {
		t.showData(t.frame.ByID(t.id), gridAnchor{})
		return
	}
	if e.part != nil && e.text == nil && e.crop == nil {
		if k == "partBack" {
			e.backPart()
			e.plane.Focus()
			return
		}
		if e.part.command != nil && e.part.command(t, k, v) {
			return
		}
	}
	if t.kind == "chart" && strings.HasPrefix(k, "chart") && t.chartTool(k, v) {
		return
	}
	if t.kind == "table" && strings.HasPrefix(k, "grid") && t.tableTool(k, v) {
		return
	}
	if t.boundTool(k, v) {
		return
	}
	if t.kind == "mediaClip" && strings.HasPrefix(k, "clip") {
		t.fail(t.filmTool(k, v))
		return
	}
	switch k {
	case "inlineSyntax":
		if v == "typst" || v == "latex" {
			t.setStyle("mathSyntax", v)
		}
	case "inlineEquation":
		t.insertInlineEquation(v)
	case "styleBrush", "motionBrush":
		t.fail(t.startBrush(k, v == "many"))
	case "pinContext":
		w := t.h.shell
		w.ToolsPinned.Set(!w.ToolsPinned.Peek())
	case "hideContext":
		t.h.shell.ToolsOff.Set(true)
		t.notify(t.T("toolsRecall"))
		t.plane.Focus()
	case "fontUnit":
		next := "pt"
		if t.SizeUnit() == "pt" {
			next = "px"
		}
		t.do("fontUnit", next)
	case "scope":
		t.do("scope", v)
	case "key":
		t.setKey(v)
	case "apply":
		t.fail(t.commitText())
		if e.text == nil {
			t.plane.Focus()
		}
	case "cancel":
		t.cancelText()
	case "localZoom":
		if t.x != nil {
			t.x.zoom()
			t.x.element.Focus()
			t.toolsChanged()
		}
	case "panelAdd", "imageColumns", "imageSpace", "panelNumbering", "captionPosition":
		t.fail(t.figureCommand(k, v))
	case "crop", "cropApply", "cropCancel", "cropNumbers", "cropOriginal", "cropReset", "cropRatio", "zoomOut", "zoomIn", "cropDiscard", "photoFit", "photoFill", "photoReset", "photoFrame", "photoStretch", "photoAspect", "mask", "correction", "relink", "captionOptions", "trimTransparent":
		t.fail(t.pictureCommand(k, v))
	case "editContent":
		if t.kind == "image" || t.kind == "svg" {
			t.tool("editContent")
		} else {
			t.editObject(t.id)
		}
	case "enterGroup":
		t.enterGroup(t.id)
	case "preview":
		e.preview()
	case "linkTools":
		e.runLink(v, t.ids)
	case "addMotion":
		t.tool("motionEditor")
	case "codeWrap":
		t.setStyle("noWrap", t.style["noWrap"] != true)
	case "codeTheme":
		if st := codeThemeStyle(v); st != nil {
			t.setAll("style", st)
		}
	case "mathOriginal":
		t.fail(t.restoreEquationBox())
	case "copySource":
		src := store.Str(t.item["x-source"])
		t.ctx.Clipboard().SetData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(src)))))
		t.notify(t.T("sourceCopied"))
	case "fontFamily", "precision", "runLink", "lineLabel":
		t.fieldDialog(k)
	case "color", "bg", "highlight", "stroke", "border":
		t.setColor(k, v)
	case "fontSize":
		t.do("style.fontSize", v)
	case "fontUp", "fontDown":
		f, _, _ := t.bodyFormat()
		delta := float64(2)
		if k == "fontDown" {
			delta = -2
		}
		if f.MixedSize {
			t.adjustType(delta)
		} else {
			t.do("style.fontSize", numStr(max(1, min(2048, f.Size+delta))))
		}
	case "bold":
		value := "700"
		if t.activeTool(k) {
			value = "400"
		}
		if t.x != nil {
			t.modifyText(func(x *inlineEdit) { x.doc.ToggleBold() })
		} else {
			t.do("style.fontWeight", value)
		}
	case "italic", "underline", "strike", "superscript", "subscript", "bullets", "numbering", "indentIn", "indentOut", "clearFormat":
		t.modifyText(func(x *inlineEdit) { t.changeRuns(x, k) })
	case "pasteKeep", "pasteMatch", "pasteBare":
		if t.x != nil {
			t.x.paste(map[string]string{"pasteKeep": "source", "pasteMatch": "match", "pasteBare": "plain"}[k])
			t.x.element.Focus()
		}
	case "boxMode":
		p := O{"boxMode": v}
		if v == "wrap" {
			p["noWrap"] = false
		}
		t.fail(t.editBox(p))
	case "textOptions":
		t.textOptions()
	case "boxDefault", "boxClearDefault":
		t.defaultBox(k == "boxClearDefault")
	case "paragraphAlign":
		t.fail(t.editBox(O{"textAlign": v}))
	case "verticalAlign":
		t.fail(t.editBox(O{k: v}))
	case "shapeMenu":
		t.fail(t.shapePicker(true))
	case "shapeTrack":
		t.openShapeTrack(t.id)
	case "pathEdit":
		t.beginPathEdit(0)
	case "lineReverse", "lineRoute", "arrowHeads", "lineFromFree", "lineToFree":
		t.fail(t.wireAction(k, v))
	case "textStyles":
		t.applyRole(v)
	case "mirrorObject", "shapeStyle", "linePattern", "shadowLevel", "borderWidth", "opacityMenu":
		t.fail(t.objectLook(k, v))
	case "lineWeight":
		n, _ := strconv.ParseFloat(v, 64)
		t.setStyle("strokeWidth", n)
	case "bend", "resetBend":
		t.fail(t.wireAction(k, v))
	case "rotate":
		delta, _ := strconv.ParseFloat(v, 64)
		changes := map[string]O{}
		for _, o := range t.items {
			if o["type"] == "edge" {
				continue
			}
			n := 0.
			if delta != 0 {
				n = math.Mod(store.Num(o["rotateZ"], 0)+delta, 360)
			}
			changes[recID(o)] = O{"rotateZ": n}
		}
		t.fail(t.applyCanvasEdits(changes))
	case "alignTools":
		if strings.HasPrefix(v, "pin") {
			e.runLink(v, t.ids)
			return
		}
		t.fail(t.arrangeNow(v))
	case "frameOrder":
		t.reorder(v)
	case "equalHeight", "equalWidth", "equalBoth", "exchangeXY", "packRows":
		t.fail(t.arrangeNow(k))
	case "ratioLock":
		t.setAll("lockAspect", !t.activeTool(k))
	case "duplicate", "copy", "copyStyle", "pasteStyle", "delete", "group", "ungroup", "visible", "lockObject", "findText", "replaceText":
		t.do(k, "")
	default:
		t.tool(k)
	}
}
func (t *contextTarget) applyRole(key string) {
	if t.cv.Scope != "global" && t.cv.Index != 0 {
		t.notify(t.T("roleGlobal"))
		return
	}
	scene := t.cv.Navigator.Scene
	cmds := []any{patchObject(scene, t.id, O{"role": key})}
	for _, k := range strings.Fields(roleResetKeys) {
		if store.Has(t.style, k) && (t.item["x-styleSources"] == nil || store.Obj(t.item["x-styleSources"])[k] == "object") {
			cmds = append(cmds, O{"type": "reset_style", "scene_id": scene, "element_id": t.id, "key": k})
		}
	}
	t.do("page.commands", jsonText(O{"revision": t.revision, "scene": scene, "commands": cmds}))
}
func (t *contextTarget) fieldDialog(k string) {
	d := t.newDialog(k, 425)
	var input *inputValue
	fields := map[string]*inputValue{}
	d.build = func() {
		switch k {
		case "fontFamily":
			_, name, _ := t.bodyFormat()
			input = ui.NewSignal(name)
			if len(t.h.fonts) > 0 {
				t.FontPicker(input, t.h.fonts)
			} else {
				t.Field(t.T(k), input).AutoFocus()
			}
		case "runLink":
			input = d.field(k, t.x.doc.Formatting().Link)
		case "lineLabel":
			input = d.field(k, store.Str(t.item["label"]))
		case "precision":
			for _, keys := range [][2]string{{"x", "y"}, {"w", "h"}, {"rotateZ", "opacity"}} {
				show := func(key string) {
					if !store.Editable(store.Str(t.item["type"]), key) {
						return
					}
					fb := 0.
					if key == "opacity" {
						fb = 1
					}
					start := store.Num(t.item[key], fb)
					mixed := false
					for _, o := range t.items[1:] {
						if !store.Editable(store.Str(o["type"]), key) {
							return
						}
						if store.Num(o[key], fb) != start {
							mixed = true
						}
					}
					init := numStr(start)
					if mixed {
						init = ""
					}
					fields[key] = d.field(key, init)
				}
				d.pair(func() { show(keys[0]) }, func() { show(keys[1]) })
			}
		}
	}
	d.apply = func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		switch k {
		case "fontFamily":
			if strings.TrimSpace(input.Peek()) == "" {
				return errors.New(t.T("invalid"))
			}
			if t.part != nil && t.x == nil {
				t.do("style.fontFamily", input.Peek())
				return nil
			}
			return t.h.act("style.fontFamily", input.Peek())
		case "runLink":
			link := strings.TrimSpace(input.Peek())
			if link != "" && !safeTextLink(link) {
				return fmt.Errorf("%s", t.T("invalidLinkTarget"))
			}
			t.x.doc.SetLink(link)
			t.x.element.Focus()
		case "lineLabel":
			return t.patchAll(map[string]O{t.id: {"label": input.Peek()}})
		case "precision":
			changes := map[string]O{}
			for key, field := range fields {
				if field.Peek() == "" {
					continue
				}
				lo, hi, fb := -1.e6, 1.e6, 0.
				if key == "w" || key == "h" {
					lo = 1
				}
				if key == "opacity" {
					lo, hi, fb = 0, 1, 1
				}
				v, err := numberField(field, lo, hi)
				if err != nil {
					return err
				}
				for _, o := range t.items {
					if store.Num(o[key], fb) != v {
						if changes[recID(o)] == nil {
							changes[recID(o)] = O{}
						}
						changes[recID(o)][key] = v
					}
				}
			}
			return t.applyCanvasEdits(changes)
		}
		return nil
	}
	d.show()
}
func safeTextLink(v string) bool {
	s := strings.ToLower(v)
	return !strings.ContainsAny(v, "\x00\r\n\t") && (strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "mailto:") || strings.HasPrefix(s, "#"))
}
