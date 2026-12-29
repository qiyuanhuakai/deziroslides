package app

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type canvasTools struct {
	tableTab, cellTab *ui.Signal[string]
	preview           *toolPreview
	generation        *ui.Signal[uint64]
	dragging          *ui.Signal[bool]
	anchor            ui.Rect
	row               ui.Element
}

func newCanvasTools() *canvasTools {
	return &canvasTools{tableTab: ui.NewSignal("gridDesign"), cellTab: ui.NewSignal("tableCell"), generation: ui.NewSignal(uint64(0)), dragging: ui.NewSignal(false)}
}
func (e *nativeEditor) toolsChanged() {
	if t := e.context; t != nil {
		t.preview = nil
		t.generation.Set(t.generation.Peek() + 1)
	}
}
func (e *nativeEditor) toolDrag(active bool) {
	if e.context != nil {
		e.context.dragging.Set(active)
	}
}
func (e *nativeEditor) recallTools() {
	e.h.shell.ToolsOff.Set(false)
	if len(e.selection) == 0 {
		e.notify(e.h.prefs.T("toolbarMissing"))
	}
	e.toolsChanged()
}

type contextTarget struct {
	instance, definition, control O
	hotspot                       bool
	*nativeEditor
	desktop.Prefs
	kind, label, id string
	ids             []string
	items           []O
	item, style     O
	blocked, locked bool
	x               *inlineEdit
	revision        uint64
	cached          *store.TextFormat
	child           *canvasPart
	cropping        *cropSession
}

func contextKind(o O) string {
	if store.Str(store.Obj(o["x-data"])["videoAssetId"]) != "" && (o["x-kind"] == "image" || o["x-kind"] == "svg") {
		return "mediaClip"
	}
	if o["x-timeFields"] == true {
		return "dateTime"
	}
	if o["x-plane"] == true {
		return "spacePlanes"
	}
	return cmp.Or(store.Str(o["x-kind"]), store.Str(o["type"]), "semanticObject")
}

func (e *nativeEditor) targetTools() *contextTarget {
	if e.text != nil && e.text.pending != nil {
		x := e.text
		t := &contextTarget{nativeEditor: e, child: e.part, cropping: e.crop, Prefs: e.h.prefs, revision: e.cv.Revision, ids: []string{x.id}, id: x.id, x: x, item: x.pending, items: []O{x.pending}, style: x.style, kind: "run"}
		t.label = t.T("toolType")
		if x.summary.hasRange {
			t.label = t.T("toolRange")
		}
		t.label = t.scopeLabel(t.label)
		return t
	}
	if len(e.selection) == 0 || e.frame == nil {
		return nil
	}
	state := e.stateAt()
	t := &contextTarget{nativeEditor: e, child: e.part, cropping: e.crop, Prefs: e.h.prefs, revision: e.cv.Revision, ids: slices.Clone(e.selection), id: e.selection[0], x: e.text}
	for _, id := range t.ids {
		o := state.Elements[id]
		if o == nil {
			return nil
		}
		t.items = append(t.items, o)
		if o["x-locked"] == true {
			t.locked = true
		}
	}
	t.item = t.items[0]
	t.style = store.Obj(t.item["style"])
	t.kind = contextKind(t.item)
	if e.crop != nil {
		t.kind = "cropping"
		t.label = t.scopeLabel(t.T("crop") + " " + e.crop.label.Get())
		return t
	}
	t.blocked = e.cv.ReadOnly || t.locked || e.cv.Navigator.Indexing
	t.label = t.T(t.kind)
	if t.kind == "svg" {
		t.label = "SVG"
	}
	if len(t.items) > 1 {
		t.kind = "multi"
		t.label = fmt.Sprintf(t.T("toolsMulti"), len(t.items))
	}
	if t.x == nil && e.part == nil {
		t.bindContext()
	}
	if child := e.part; child != nil && child.owner == t.id && !t.blocked {
		t.kind = child.kind
		t.label = child.label
		if child.context != nil {
			child.context(t)
		}
		if t.x == nil {
			return t
		}
	}
	if t.x != nil {
		t.style = t.x.style
		t.kind = "run"
		t.label = t.T("toolType")
		if t.x.summary.hasRange {
			t.label = t.T("toolRange")
		}
		t.label = t.scopeLabel(t.label)
	}
	return t
}
func (t *contextTarget) scopeLabel(label string) string {
	if !t.cv.Navigator.Indexing && len(t.cv.Plan.Steps) > 0 {
		return t.title("scope") + " · " + label
	}
	return label
}
func (t *contextTarget) valid() bool {
	return t.revision == t.cv.Revision && t.part == t.child && t.cropping == t.crop && (slices.Equal(t.ids, t.selection) || t.x != nil && t.x.pending != nil) && t.x == t.text
}

type contextSet struct{ primary, secondary string }

var contextSets = map[string]contextSet{
	"run":            {"styleBrush fontFamily fontSize inlineEquation bold italic underline color highlight fontUp fontDown localZoom apply", "strike superscript subscript bullets numbering indentIn indentOut clearFormat runLink pasteKeep pasteMatch pasteBare cancel textOptions paragraphAlign verticalAlign"},
	"text":           {"styleBrush fontFamily fontSize inlineEquation color bold paragraphAlign verticalAlign textStyles bg border boxMode editContent", "italic underline fontUp fontDown highlight textOptions shadowLevel borderWidth linePattern boxDefault boxClearDefault styleOrigin findText replaceText"},
	"dateTime":       {"editContent fontFamily fontSize color bold paragraphAlign bg border", "fontUp fontDown verticalAlign textOptions"},
	"pathPoints":     {"shapeTrack pathAdd pathDelete pathSmooth pathCorner pathClosed", "shapeMenu border"},
	"shape":          {"shapeMenu shapeStyle bg border linePattern editContent fontSize color paragraphAlign verticalAlign", "inlineEquation mirrorObject shadowLevel borderWidth opacityMenu fontFamily bold italic underline fontUp fontDown textOptions"},
	"edge":           {"stroke lineWeight linePattern lineRoute lineReverse arrowHeads lineLabel bend", "resetBend lineFromFree lineToFree opacityMenu"},
	"image":          {"relink crop photoFit photoFill ratioLock photoReset mask", "mirrorObject photoFrame photoAspect photoStretch correction captionOptions border borderWidth shadowLevel opacityMenu textOptions trimTransparent styleOrigin editContent"},
	"svg":            {"relink crop photoFit photoFill ratioLock photoReset color", "mirrorObject photoFrame photoAspect photoStretch mask captionOptions border borderWidth shadowLevel opacityMenu styleOrigin editContent"},
	"cropping":       {"cropApply cropCancel cropRatio zoomOut zoomIn cropOriginal cropReset cropNumbers", "photoFit photoFill cropDiscard"},
	"figure":         {"panelAdd imageColumns imageSpace panelNumbering captionPosition editContent", "fontSize color styleOrigin"},
	"figurePanel":    {"relink crop photoFit photoFill panelPrevious panelNext captionOptions", "mask panelAdd panelRemove panelSync panelSeparate photoReset"},
	"caption":        {"editContent fontFamily fontSize bold color paragraphAlign captionPosition", "italic underline fontUp fontDown"},
	"table":          {"gridData gridCell gridStyle gridHeader gridMember gridSize fontFamily fontSize color bg gridNote", "editContent gridNumber gridBorders gridLayout gridReset dataBindings"},
	"tableCell":      {"fontFamily fontSize bold color bg paragraphAlign gridBorders gridMerge gridMember gridSize", "gridData editContent italic underline verticalAlign gridSplit gridWrap gridNumber gridLayout gridStyle gridHeader gridNote gridCopy gridPaste gridReset"},
	"gridCaption":    {"editContent fontSize bold color paragraphAlign gridHide gridRestore", "fontFamily italic underline"},
	"chart":          {"gridData chartCurrent chartElements chartSwitch chartTemplate chartAxis chartOptions", "editContent chartTranspose chartReset dataBindings color bg border fontSize"},
	"chartMark":      {"chartCurrent bg border chartOptions chartHighlight chartSource chartElements", "gridData chartAxis chartTemplate chartReset chartSwitch chartTranspose"},
	"chartShape":     {"chartCurrent bg border chartAxis chartOptions chartElements", "chartSwitch chartTemplate chartReset"},
	"chartLabel":     {"chartCurrent editContent fontFamily fontSize bold color paragraphAlign chartSource chartAuto", "italic underline chartOptions chartMoveBack chartElements chartReset"},
	"mediaClip":      {"clipToggle clipSeek clipMute clipGain clipLoop clipRange clipStop", "editContent relink clipReset captionOptions"},
	"equation":       {"editContent fontSize color paragraphAlign mathOriginal", "copySource"},
	"code":           {"editContent fontSize fontFamily codeTheme codeWrap color bg", "copySource"},
	"markdown":       {"editContent fontSize fontFamily color bg codeWrap", "copySource"},
	"citation":       {"labelType labelLink labelAuto fontSize color", "fontFamily"},
	"reference":      {"labelType labelLink labelAuto fontSize color", "fontFamily"},
	"instance":       {"instanceParams instanceItems instanceFields instanceRefs", "componentEditor paramDetach alignTools"},
	"group":          {"enterGroup ungroup alignTools frameOrder", "componentEditor subsceneLibrary"},
	"spacePlanes":    {"spacePlanes spaceLayers spaceMotion", "spaceMap"},
	"multi":          {"alignTools group equalWidth equalHeight exchangeXY bg color frameOrder", "equalBoth packRows motionArrange"},
	"semanticObject": {"semanticObject styleOrigin", "eventsEditor"},
}

func (t *contextTarget) layout() ([]string, []string) {
	def, ok := contextSets[t.kind]
	if !ok {
		def = contextSets["semanticObject"]
	}
	p := strings.Fields(def.primary)
	more := strings.Fields(def.secondary)
	if t.kind == "reference" || t.kind == "citation" {
		if !referenceText(t.item) {
			p = []string{"labelLink", "fontSize", "color"}
		} else if _, ok := store.Obj(t.item["x-data"])["displayLabel"].(string); !ok {
			p = slices.DeleteFunc(p, func(s string) bool { return s == "labelAuto" })
		}
	}
	if t.kind != "instance" && t.instance != nil {
		p = append([]string{"instanceParams", "instanceItems"}, p...)
		more = append([]string{"instanceFields", "instanceRefs", "componentEditor", "paramDetach"}, more...)
	}
	if t.hotspot || t.control != nil {
		first := []string{"tryControl", "eventsEditor"}
		if t.control != nil {
			first = append(first, "controlProps", "controlOrder")
		}
		p = append(first, p...)
	}
	if t.kind == "run" && t.x != nil && t.x.part != nil {
		p = slices.DeleteFunc(p, func(s string) bool { return s == "inlineEquation" })
	}
	if t.kind == "shape" && pathShape(store.Str(t.item["shape"])) {
		if !t.generatedPath(t.id) {
			p = append([]string{"pathEdit", "shapeTrack"}, p...)
		}
	}
	if t.part != nil && t.kind != "cropping" && t.kind != "run" && !t.blocked {
		if !t.cv.Navigator.Indexing && len(t.cv.Plan.Steps) > 0 {
			p = append([]string{"scope"}, p...)
		}
		p = append([]string{"partBack"}, p...)
		return p, more
	}
	if t.kind == "cropping" {
		if t.item["x-kind"] == "svg" || t.crop.panel >= 0 {
			more = slices.DeleteFunc(more, func(k string) bool { return k == "cropDiscard" })
		}
		return p, more
	}
	if t.kind == "multi" {
		allText, allBox := true, true
		for _, o := range t.items {
			k := contextKind(o)
			allText = allText && (k == "text" || k == "shape")
			allBox = allBox && o["type"] != "group" && o["type"] != "edge"
		}
		if !allText {
			p = slices.DeleteFunc(p, func(k string) bool { return k == "color" })
		} else {
			p = append(p, "fontSize", "bold")
		}
		if !allBox {
			p = slices.DeleteFunc(p, func(k string) bool { return k == "bg" || k == "equalHeight" || k == "equalWidth" })
		}
		if len(t.items) != 2 {
			p = slices.DeleteFunc(p, func(k string) bool { return k == "exchangeXY" })
		}
	}
	if t.kind != "run" {
		if len(t.ids) == 1 {
			if t.kind != "group" {
				p = append(p, "styleBrush")
			}
			if t.cv.Navigator.Scene != "" {
				more = append(more, "motionBrush")
			}
		}
		if t.cv.Navigator.Scene != "" {
			p = append([]string{"addMotion", "linkTools"}, p...)
		}
		p = append(p, "duplicate")
		more = append(more, "copy", "copyStyle", "pasteStyle", "lockObject", "visible", "frameOrder", "alignTools", "rotate", "precision", "relationEditor", "eventsEditor", "motionEditor", "preview", "delete")
	}
	if t.blocked {
		p = []string{"copy"}
		if t.locked && !t.cv.ReadOnly {
			p = append(p, "lockObject")
		}
		more = []string{"styleOrigin"}
	}
	if !t.cv.Navigator.Indexing && len(t.cv.Plan.Steps) > 0 && t.x == nil {
		p = append([]string{"scope"}, p...)
	}
	// One entry per command, including combinations of controls and instances.
	seen := map[string]bool{}
	repeat := func(k string) bool {
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	}
	p = slices.DeleteFunc(p, repeat)
	more = slices.DeleteFunc(more, repeat)
	return p, more
}
func (t *contextTarget) toolDriver(key string) string {
	if t.child != nil || t.cropping != nil || t.kind == "table" || t.kind == "chart" {
		return ""
	}
	switch key {
	case "fontUp", "fontDown":
		key = "fontSize"
	case "bold":
		key = "fontWeight"
	case "stroke":
		if lock := t.drivenField("style.stroke", t.ids); lock != "" {
			return lock
		}
		key = "color"
	case "visible":
		return t.drivenField(key, t.ids)
	case "fontSize", "fontFamily", "bg", "color", "border":
	default:
		return ""
	}
	return t.drivenField("style."+key, t.ids)
}
func (t *contextTarget) disable(key string) bool {
	if t.toolDriver(key) != "" {
		return true
	}
	if t.blocked && key != "copy" && key != "lockObject" && key != "styleOrigin" && key != "scope" {
		return true
	}
	switch key {
	case "instanceParams":
		return len(store.List(t.definition["parameters"])) == 0
	case "instanceFields":
		return len(t.overrides(nil)) == 0
	case "boxDefault", "boxClearDefault", "textStyles":
		return t.cv.Navigator.Scene == ""
	case "group", "ungroup", "duplicate":
		return t.cv.Scope == "step-only"
	case "pasteStyle":
		return len(t.h.format) == 0
	case "copyStyle":
		return len(t.items) != 1 || t.item["type"] == "group"
	case "chartSource", "chartAuto", "chartHighlight":
		n := t.frame.ByID(t.id)
		p := t.chartPart(n)
		if p == nil {
			return true
		}
		if key == "chartAuto" {
			return store.Obj(n.Data["labelOverrides"])[p.Key] == nil
		}
		if key == "chartHighlight" {
			return p.Kind != "point"
		}
		_, _, ok := p.BoundCell(n)
		return !ok
	case "preview":
		return t.cv.Index <= 0
	case "motionEditor", "addMotion", "alignTools", "frameOrder", "eventsEditor", "relationEditor", "styleOrigin", "componentEditor", "subsceneLibrary", "dataBindings":
		return t.cv.Navigator.Scene == ""
	}
	return false
}
func (t *contextTarget) title(key string) string {
	switch key {
	case "clipToggle":
		if t.film != nil && t.film.playing {
			return t.T("clipPause")
		}
	case "clipMute":
		if readClip(store.Obj(t.item["x-data"])).muted {
			return t.T("clipSound")
		}
	case "boxMode":
		return t.T("boxMode." + t.mode())
	case "scope":
		return t.T(cmp.Or(t.cv.Scope, "global"))
	case "visible":
		if t.item["visible"] == false {
			return t.T("show")
		}
		return t.T("hide")
	case "lockObject":
		if t.locked {
			return t.T("unlockSel")
		}
		return t.T("lockSel")
	case "localZoom":
		if t.x != nil && t.x.zoomed {
			return t.T("exitLocalZoom")
		}
	}
	return t.T(key)
}

var contextualIcons = map[string]string{
	"styleBrush":     "styleBrush",
	"inlineEquation": "equation",
	"bold":           "bold", "underline": "underline", "italic": "italic", "strike": "strike", "fontUp": "fontUp", "fontDown": "fontDown",
	"cropApply": "check", "cropCancel": "closeWindow", "zoomOut": "zoomOut", "zoomIn": "zoomIn", "partBack": "prev", "editContent": "pen", "paragraphAlign": "alignLeft", "verticalAlign": "verticalAlign", "ratioLock": "ratioLock", "crop": "crop", "relink": "relink", "apply": "check", "cancel": "closeWindow", "localZoom": "zoomIn",
	"linkTools": "relationEditor", "addMotion": "addMotion", "preview": "preview", "duplicate": "duplicate", "group": "group", "ungroup": "ungroup", "alignTools": "alignCenter", "exchangeXY": "swap", "copySource": "duplicate", "lockObject": "ratioLock",
}

func (t *contextTarget) measure(k string, room float32) float32 {
	m := t.Metrics()
	switch k {
	case "fontFamily":
		return min(140, max(90, room*.19))
	case "fontSize":
		return max(73, m.Control+34)
	case "bg", "stroke", "border", "color", "highlight":
		return m.Control
	}
	if contextualIcons[k] != "" {
		return m.Control
	}
	w := ui.ShapeText(t.title(k), s.Of(s.FontSize(13), s.FontWeight(s.Bold)), 0).Width
	return min(146, max(m.Control, w+21))
}

// Keep the whole row inside the canvas. Reserve the turn grip above and
// resize handles below. Prefer a free side to covering a full-height object.
func placeContext(view, box ui.Rect, w, h, top, bottom float32, pinned bool) ui.Rect {
	left, right := float32(7), max(float32(7), view.W-w-7)
	low := max(top, view.H-bottom-h)
	x, y := min(right, max(left, box.X)), top
	if pinned {
		x = (left + right) / 2
	} else {
		switch {
		case box.Y-h-41 >= top:
			y = box.Y - h - 41
		case box.Y+box.H+14 <= low:
			y = box.Y + box.H + 14
		case box.X-w-15 >= left:
			x = box.X - w - 15
			y = box.Y
		case box.X+box.W+15 <= right:
			x = box.X + box.W + 15
			y = box.Y
		case box.Y+box.H/2 < view.H/2:
			y = low
		}
	}
	return ui.Rect{X: float32(math.Round(float64(x))), Y: min(low, max(top, float32(math.Round(float64(y))))), W: w, H: h}
}

// Keep the normal anchor unless it covers a text label. Prefer the opposite
// side of the selection, then a free margin. This uses projected bounds, so
// playhead samples and the proposed end frame get the same treatment.
func (e *nativeEditor) clearLabelSpace(tr canvasTransform, bar, selection ui.Rect, top, bottom float32) ui.Rect {
	if e.frame == nil {
		return bar
	}
	clear := func(candidate ui.Rect) bool {
		if candidate.Y < top || candidate.Y+candidate.H > bottom {
			return false
		}
		for _, node := range e.frame.Nodes {
			if node.Alpha <= .002 || (node.Text == "" && node.Caption == "" && node.Equation == nil) {
				continue
			}
			if overlaps(candidate, tr.rect(node.Box)) {
				return false
			}
		}
		return true
	}
	if clear(bar) {
		return bar
	}
	above, below := selection.Y-bar.H-41, selection.Y+selection.H+14
	for _, y := range []float32{below, above, top, bottom - bar.H} {
		if y > above && y < below {
			continue
		}
		other := bar
		other.Y = float32(math.Round(float64(y)))
		if clear(other) {
			return other
		}
	}
	return bar
}

type fittedTool struct {
	k string
	w float32
}

func (t *contextTarget) fit(room float32) (float32, float32, []fittedTool, []string) {
	m := t.Metrics()
	p, more := t.layout()
	label := min(room*.32, min(152, max(36, ui.ShapeText(t.label, s.Of(s.FontSize(12), s.FontWeight(s.Bold)), 0).Width+17)))
	if t.kind == "cropping" {
		label = min(room*.39, ui.ShapeText(t.label, s.Of(s.FontSize(12), s.FontWeight(s.Bold)), 0).Width+18)
	}
	if room < 166 {
		label = 0
	}
	taken := 16 + label + m.Control + 3
	var row []fittedTool
	var extra []string
	for _, key := range p {
		w := t.measure(key, room)
		if taken+w+3 <= room {
			row = append(row, fittedTool{key, w})
			taken += w + 3
		} else {
			extra = append(extra, key)
		}
	}
	for _, key := range more {
		if !slices.Contains(p, key) && !slices.Contains(extra, key) {
			extra = append(extra, key)
		}
	}
	return label, min(room, taken), row, extra
}
func (e *nativeEditor) contextBar() {
	size := e.plane.Size()
	t := e.context
	w := e.h.shell
	ui.Dynamic(func() {
		t.row = ui.Element{}
		if q := e.seq; q != nil {
			q.change.Get()
			if q.active() && q.pose == nil {
				return
			}
		}
		if w.ToolsOff.Get() || e.previewing.Get() || t.dragging.Get() || (e.sourceBar != nil && e.sourceBar.Get() != nil) {
			return
		}
		t.generation.Get()
		e.state.Get()
		e.inline.Get()
		target := e.targetTools()
		if target == nil {
			return
		}
		view := size.Get()
		if view.Width < 84 || view.Height < 116 {
			return
		}
		target.textStatus()
		m := target.Metrics()
		space := min(view.Width-32, float32(910))
		label, width, row, more := target.fit(space)
		height := m.Control + 12
		top := float32(8)
		if e.rulers.Get() {
			top += 20
		}
		if e.group.Get() != "" {
			top += 48
		}
		if q := e.seq; q != nil && q.isNextPose() {
			top += 48
		}
		pinned := w.ToolsPinned.Get()
		position := func() s.Attr {
			e.display.Get()
			tr := e.transform(view.Width, view.Height)
			box, _ := e.selectedBox(tr, target.ids)
			if child := e.part; child != nil && child.bounds != nil && e.crop == nil {
				if n := e.frame.ByID(child.owner); n != nil {
					box = tr.rect(partNode(n, child.bounds(n)).Box)
				}
			}
			if target.x != nil {
				box = tr.rect(target.x.box)
			}
			// Keep the header strip, add handles and chart element switch accessible.
			if child := e.part; child != nil && e.crop == nil {
				if n := e.frame.ByID(child.owner); n != nil && (n.Kind == "table" || n.Kind == "chart") {
					full := tr.rect(n.Box)
					if full.Y >= top+height+41 || full.Y+full.H+height+43 < view.Height-e.barInset() {
						box = full
						box.H += 25
					}
				}
			}
			pt := placeContext(ui.Rect{W: view.Width, H: view.Height}, box, width, height, top, e.barInset()+10, pinned)
			if !pinned {
				pt = e.clearLabelSpace(tr, pt, box, top, view.Height-e.barInset()-10)
			}
			return s.Of(s.Left(pt.X), s.Top(pt.Y))
		}
		shell := ui.Row().Label(target.T("contextBar")).Style(s.Position(s.Absolute), s.Dynamic(position), s.Height(height), s.Width(width), s.Padding(5, 6), s.Gap(3), s.Align(s.Center), s.Radius(11), s.BorderWidth(1), s.BorderColor(s.Palette.Border), target.FloatingBar())
		t.row = shell
		shell.Children(func() {
			if label > 0 {
				ui.Text(target.label).Style(s.NoShrink(true), s.Width(label), s.Padding(0, 5), s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(target.labelTip())
			}
			for _, slot := range row {
				target.drawTool(slot)
			}
			items := target.overflow(more)
			target.ToolMenu("⋯", items, target.runTool).Label(target.T("more")).Tooltip(target.T("more")).Style(s.Width(m.Control), s.Padding(0), s.FontWeight(s.Bold), s.FontSize(17), s.Justify(s.Center))
		})
	})
}
