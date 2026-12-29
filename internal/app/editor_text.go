package app

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type inlineEdit struct {
	part                     *canvasPart
	partKey                  string
	chartHidden              *stage.ChartScene
	chartLabel               stage.LabelPart
	styleDraft               O
	pending                  O
	fresh                    *stage.Node
	summary                  inlineSummary
	view, sourceFrame        *stage.Delta
	baseModel, shownModel    *desktop.Model
	e                        *nativeEditor
	ime                      string
	imeFrom, imeTo, imeCaret int
	dragging                 bool
	remembered               editorZoom
	zoomed                   bool
	shown                    *stage.Node
	laidOut                  uint64
	base                     *stage.Node
	shape                    stage.TextGeometry
	blink                    time.Time
	id, scene, property, raw string
	rev, initial             uint64
	when                     editMoment
	origin                   store.TimedField
	doc                      *rt.Document
	element                  ui.Element
	box                      [4]float32
	style, initialStyle      O
}

func (e *nativeEditor) beforeAction(k, v string) (bool, error) {
	if c := &e.clock; c.typing && c.field != nil && e.cv != nil {
		switch k {
		case "editTime", "seek", "page.goto", "page.scene", "selection", "select", "preview", "play", "current":
			if c.field.Composing() {
				return true, errors.New(e.h.prefs.T("imeFinish"))
			}
			if _, ok := readMilliseconds(c.input.Peek(), e.cv.Plan.At(clockIndex(e.cv)).Duration); !ok {
				return true, errors.New(e.h.prefs.T("timeInvalid"))
			}
		}
	}
	if k != "editTime" {
		e.clock.pause()
		e.clock.cancelSeek()
	}
	if t := e.seq; t != nil && t.pose != nil && !t.writing {
		switch k {
		case "undo":
			t.leave()
			return true, nil
		case "select", "selection":
			if !t.isNextPose() && !t.finishPose() {
				return true, errors.New(t.notice.Peek())
			}
		case "placeText", "shapeLibrary", "delete":
			if !t.isNextPose() && !t.finishPose() {
				return true, errors.New(t.notice.Peek())
			}
		case "wideDialog", "fontUnit", "copy", "patch", "visible":
		default:
			if !slices.Contains(poseKeys, k) && !slices.Contains(poseKeys, strings.TrimPrefix(k, "prop.")) && !t.finishPose() {
				return true, errors.New(t.notice.Peek())
			}
		}
	}
	if d := e.editingSource(); d != nil && !d.writing && k != "fontUnit" && k != "wideDialog" {
		if k == "undo" {
			d.finish()
			return true, nil
		}
		if err := d.confirm(false); err != nil {
			return true, err
		}
	}
	if e.sheet != nil && k != "fontUnit" && k != "wideDialog" {
		if d := e.sheet.Peek(); d != nil && !d.writing && d.input.Peek() != d.original {
			if k == "undo" {
				d.run("cancel")
				return true, nil
			}
			if err := d.commit(); err != nil {
				return true, err
			}
		}
	}
	if err := e.endNudge(true); err != nil {
		return true, err
	}
	if e.crop != nil && k != "wideDialog" && k != "fontUnit" {
		if err := e.finishCrop(k != "undo"); err != nil {
			return true, err
		}
		if k == "undo" {
			return true, nil
		}
	}
	if e.text == nil {
		return false, nil
	}
	x := e.text
	switch k {
	case "undo":
		if x.doc.CanUndo() {
			x.doc.Undo()
			return true, nil
		}
	case "redo":
		if x.doc.CanRedo() {
			x.doc.Redo()
			return true, nil
		}
	case "style.fontSize", "style.fontFamily", "style.fontWeight", "style.color":
		size, err := strconv.ParseFloat(v, 32)
		color, ce := s.ParseHex(v)
		if k == "style.fontSize" && (err != nil || !(size > 0 && size < 10000)) || k == "style.color" && v != "" && ce != nil {
			return true, errors.New(e.h.prefs.T("invalid"))
		}
		x.doc.Format(func(a *rt.Attributes) {
			switch k {
			case "style.fontFamily":
				a.Font = v
			case "style.fontSize":
				a.Size = float32(size)
			case "style.fontWeight":
				a.Weight, _ = strconv.Atoi(v)
			case "style.color":
				a.Color = color
			}
		})
		x.element.Focus()
		return true, nil
	case "fontUnit", "wideDialog":
		return false, nil
	}
	if err := e.commitText(); err != nil {
		return true, err
	}
	return false, nil
}

// richtext.Document tracks formatting on runs. The scene can instead put
// weight and decorations on the containing shape or text box. Supply those
// defaults while editing so the menu, shortcuts and inspector agree.
func inlineContent(raw string, style O) rt.Text {
	text := stage.ParseText(raw, float32(store.Num(style["fontSize"], 26)))
	weight := stage.FontWeight(style)
	italic, underline := style["italic"] == true, style["underline"] == true
	if weight == 400 && !italic && !underline {
		return text
	}
	return text.Format(0, text.Len(), func(a *rt.Attributes) {
		if a.Weight == 0 && weight != 400 {
			a.Weight = weight
		}
		a.Italic = a.Italic || italic
		a.Underline = a.Underline || underline
	})
}

func (x *inlineEdit) patch() O { return x.applyDraft(x.patchText(x.doc.Text())) }
func (x *inlineEdit) patchText(text rt.Text) O {
	weight := stage.FontWeight(x.style)
	italic, underline := x.style["italic"] == true, x.style["underline"] == true
	if weight == 400 && !italic && !underline {
		return O{x.property: stage.EncodeText(text)}
	}
	// MyGo serializes normal weight and disabled decorations by omitting
	// the tag. If the author clears an inherited format, move that format
	// to the remaining runs so the cleared range really stays clear.
	reset := O{}
	for _, para := range text.Paragraphs() {
		for _, run := range para.Runs {
			a := run.Attributes
			if weight != 400 && (a.Weight == 0 || a.Weight == 400) {
				reset["fontWeight"] = 400
			}
			if italic && !a.Italic {
				reset["italic"] = false
			}
			if underline && !a.Underline {
				reset["underline"] = false
			}
		}
	}
	text = text.Format(0, text.Len(), func(a *rt.Attributes) {
		if reset["fontWeight"] == nil && a.Weight == weight {
			a.Weight = 0
		}
		if italic && reset["italic"] == nil {
			a.Italic = false
		}
		if underline && reset["underline"] == nil {
			a.Underline = false
		}
	})
	patch := O{x.property: stage.EncodeText(text)}
	if len(reset) > 0 {
		patch["style"] = reset
	}
	return patch
}

func (e *nativeEditor) textOnNode(n *stage.Node, obj O, prop string) *inlineEdit {
	raw := store.Str(obj[prop])
	doc := rt.NewDocument(inlineContent(raw, n.Style))
	x := &inlineEdit{e: e, blink: time.Now(), id: n.ID, scene: e.h.sceneID, rev: e.cv.Revision, doc: doc, property: prop, raw: raw, initial: doc.Version(), style: n.Style, initialStyle: store.Obj(obj["style"]), box: n.Box}
	if e.inTime() {
		x.when = e.clock.clone()
		x.origin = e.clockSource(n.ID, prop)
	}
	return x
}

func (e *nativeEditor) editObject(id string) { e.editAt(id, nil) }
func (e *nativeEditor) editAt(id string, where *ui.Point) {
	if t := e.seq; t != nil && !t.finishPose() {
		return
	}
	if e.cv.ReadOnly || e.frame == nil {
		return
	}
	obj := e.stateAt().Elements[id]
	if obj == nil || obj["x-locked"] == true {
		return
	}
	if e.midTransform(id) {
		e.editTransformPair(id)
		return
	}
	if obj["type"] == "group" {
		e.enterGroup(id)
		return
	}
	e.choose([]string{id})
	for _, k := range []string{"content", "text", "label"} {
		if d, ok := e.controlFor(id, k); ok {
			e.showDriver(d)
			return
		}
	}
	if e.part != nil && e.part.owner == id && e.showPartText(where, false) {
		return
	}
	if (obj["x-kind"] == "image" || obj["x-kind"] == "svg") && store.Str(store.Obj(obj["x-data"])["videoAssetId"]) == "" {
		e.fail(e.beginCrop(id))
		return
	}
	if obj["x-timeFields"] == true && store.TimeInterval(store.Str(obj["content"])) > 0 {
		e.fail(e.h.author("dateTime", O{"id": id}))
		return
	}
	if referenceText(obj) {
		e.notify(e.h.prefs.T("refCustomHint"))
	} else if store.Str(obj["x-kind"]) != "" {
		e.tool("editContent")
		return
	}
	prop := "content"
	switch obj["type"] {
	case "text":
	case "shape":
		prop = "text"
	default:
		return
	}
	for _, n := range e.frame.Nodes {
		if n.ID != id || n.Master {
			continue
		}
		x := e.textOnNode(n, obj, prop)
		doc := x.doc
		caret := doc.Text().Len()
		if e.carets != nil {
			if i, ok := e.carets[x.key()]; ok {
				caret = min(i, caret)
			}
		}
		if where != nil {
			caret = x.hit(*where)
			x.dragging = true
		}
		doc.SetSelection(caret, caret)
		e.text = x
		e.inline.Set(x)
		e.repaint()
		return
	}
}
func (e *nativeEditor) rememberText(x *inlineEdit) {
	if x == nil {
		return
	}
	if x.zoomed {
		e.setPan(x.remembered)
		x.zoomed = false
	}
	if e.carets == nil {
		e.carets = map[[2]string]int{}
	}
	_, caret := x.doc.Selection()
	e.carets[x.key()] = caret
}
func (e *nativeEditor) cancelText() {
	e.rememberText(e.text)
	e.text = nil
	e.inline.Set(nil)
	e.plane.Focus()
	e.repaint()
	e.h.shell.Model.Set(e.h.model())
}
func (e *nativeEditor) commitText() error {
	if d := e.editingSource(); d != nil && !d.writing {
		if err := d.confirm(false); err != nil {
			return err
		}
	}
	if err := e.endNudge(true); err != nil {
		return err
	}
	x := e.text
	if x == nil {
		return nil
	}
	if x.ime != "" {
		return errors.New(e.h.prefs.T("imeFinish"))
	}
	if x.pending != nil {
		return e.commitNewText(x)
	}
	if x.doc.Version() == x.initial && len(x.styleDraft) == 0 {
		e.cancelText()
		return nil
	}
	if x.part != nil {
		return e.commitPart(x)
	}
	if x.when.enabled && (!e.inTime() || x.when.address != e.clock.address || x.when.ms != e.clock.ms || !reflect.DeepEqual(x.origin, e.clockSource(x.id, x.property))) {
		return errors.New(e.h.prefs.T("editConflict"))
	}
	patch := x.patch()
	if n := x.node(); n != nil && x.base != nil && (n.Width != x.base.Width || n.Height != x.base.Height) {
		patch["w"] = float64(n.Width)
		patch["h"] = float64(n.Height)
	}
	if e.h.sceneID != x.scene || e.h.doc.Read().Revision != x.rev {
		// Non-overlapping MCP edits are safe. A conflict must keep typed
		// content on screen and never silently overwrite an external edit.
		o := e.stateAt().Elements[x.id]
		if e.h.sceneID != x.scene || o == nil || store.Str(o[x.property]) != x.raw {
			return errors.New(e.h.prefs.T("editConflict"))
		}
		for key := range store.Obj(patch["style"]) {
			if !reflect.DeepEqual(store.Obj(o["style"])[key], x.initialStyle[key]) {
				return errors.New(e.h.prefs.T("editConflict"))
			}
		}
	}
	if o := e.stateAt().Elements[x.id]; referenceText(o) {
		patch["data"] = store.With(store.Obj(o["x-data"]), O{"displayLabel": patch["content"]})
	}
	e.text = nil
	e.inline.Set(nil)
	err := e.h.act("patch", jsonText(O{"revision": e.h.doc.Read().Revision, "patches": O{x.id: patch}}))
	if err != nil {
		e.text = x
		e.inline.Set(x)
	} else {
		e.rememberText(x)
	}
	e.repaint()
	return err
}
func (e *nativeEditor) inlineView() {
	t := e.h.prefs.T
	size := e.plane.Size()
	ui.Dynamic(func() {
		x := e.inline.Get()
		if x == nil {
			return
		}
		doc := x.doc
		// The transparent element only owns focus, IME and pointer capture.
		// Stage paints the draft in the original layer and transform.
		placement := func() s.Attr {
			bounds := size.Get()
			e.display.Get()
			e.state.Get()
			tr := e.transform(bounds.Width, bounds.Height)
			b := tr.rect(x.box)
			if n := x.node(); n != nil {
				b = tr.rect(n.Box)
			}
			return s.Of(s.Width(s.Length(max(8, b.W+6))), s.Height(s.Length(max(8, b.H+6))), s.Left(s.Length(b.X-3)), s.Top(s.Length(b.Y-3)))
		}
		x.element = ui.Box().Label(t("editContent")).Focusable().FocusRing(false).TextClient(x).AutoFocus().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr { return placement() }), s.Cursor(s.CursorText)).OnPointer(x.pointer).OnKey(x.keyEvent).OnFocus(func(bool) { e.repaint() })
		x.element.ContextMenu(func(m *ui.Menu) {
			m.EditItems()
			m.Item(t("pasteKeep")).OnClick(func() { x.paste("source") })
			m.Item(t("pasteMatch")).OnClick(func() { x.paste("match") })
			m.Item(t("pasteBare")).OnClick(func() { x.paste("plain") })
			m.Separator()
			m.Item(t("bold")).OnClick(doc.ToggleBold)
			m.Item(t("italic")).OnClick(doc.ToggleItalic)
			m.Item(t("underline")).OnClick(doc.ToggleUnderline)
		})
		// Only the apply callback updates the shell. The dependency read may
		// run while laying out the editor or changing an IME selection.
		type currentStyle struct {
			version     uint64
			left, right int
			attrs       rt.Attributes
		}
		ui.Watch(func() currentStyle {
			left, right := doc.Selection()
			return currentStyle{doc.Version(), left, right, doc.Formatting().Attributes}
		}, func(_, _ currentStyle) {
			if e.text != x {
				return
			}
			x.blink = time.Now()
			e.repaint()
			x.refreshFormatting()
		})
	})
}

type inlineSummary struct {
	width, height                   float32
	appearance                      store.TextFormat
	bold, italic, underline, strike rt.FormatState
	list                            rt.ListKind
	background                      s.Color
	tag                             string
	hasRange, undo, redo, dirty     bool
}

func (x *inlineEdit) summarize() inlineSummary {
	a, b := x.span()
	base := store.TextFormatting([]O{{"style": x.style}})
	doc := x.doc
	f := doc.Formatting()
	s := inlineSummary{bold: f.Bold, italic: f.Italic, underline: f.Underline, strike: f.Strikethrough, list: f.Paragraph.List, background: f.Attributes.Background, tag: f.Attributes.Tag, hasRange: a != b, dirty: doc.Version() != x.initial || len(x.styleDraft) > 0, undo: doc.CanUndo(), redo: doc.CanRedo()}
	sample := func(attr rt.Attributes) store.TextFormat {
		v := base
		if attr.Font != "" {
			v.Family = attr.Font
		}
		if attr.Size > 0 {
			v.Size = float64(attr.Size)
		}
		if attr.Color.A > 0 {
			v.Color = hexColorTool(attr.Color)
		}
		return v
	}
	v := sample(f.Attributes)
	if a != b {
		for _, p := range doc.Text().Slice(a, b).Paragraphs() {
			for _, run := range p.Runs {
				val := sample(run.Attributes)
				v.MixedFamily = v.MixedFamily || v.Family != val.Family
				v.MixedSize = v.MixedSize || v.Size != val.Size
				v.MixedColor = v.MixedColor || v.Color != val.Color
			}
		}
	}
	if n := x.node(); n != nil {
		s.width, s.height = n.Width, n.Height
	}
	s.appearance = v
	return s
}
func (x *inlineEdit) refreshFormatting() {
	e := x.e
	next := x.summarize()
	base := e.h.shell.Model.Peek()
	if base == x.shownModel {
		if next == x.summary {
			return
		}
		base = x.baseModel
	}
	if base == nil {
		return
	}
	x.summary = next
	x.baseModel = base
	v := *base
	draft := func(o O) O {
		o = maps.Clone(o)
		if len(x.styleDraft) > 0 {
			o["style"] = x.style
		}
		if next.width > 0 && next.height > 0 {
			o["w"], o["h"] = float64(next.width), float64(next.height)
		}
		return o
	}
	if x.pending != nil {
		v.Objects = append(v.Objects[:len(v.Objects):len(v.Objects)], draft(x.pending))
		v.Selected = []string{x.id}
	} else if x.part == nil {
		for i, o := range v.Objects {
			if o["id"] == x.id && (len(x.styleDraft) > 0 || store.Num(o["w"], 0) != float64(next.width) || store.Num(o["h"], 0) != float64(next.height)) {
				v.Objects = slices.Clone(v.Objects)
				v.Objects[i] = draft(o)
				break
			}
		}
	}
	appearance := next.appearance
	v.InlineText = &appearance
	v.InlineBold = next.bold == rt.FormatOn
	v.InlineMixedBold = next.bold == rt.FormatMixed
	v.Dirty = v.Dirty || next.dirty
	v.Undo = v.Undo || next.undo
	v.Redo = v.Redo || next.redo
	x.shownModel = &v
	e.h.shell.Model.Set(&v)
	e.toolsChanged()
}
