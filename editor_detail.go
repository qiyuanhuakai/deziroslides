package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Child selection stores stable keys only. Recompute bounds from each new
// sample so it follows zoom, data sorting, edits and slide transforms.
type canvasPart struct {
	owner, kind, key, label string
	bounds                  func(*stage.Node) ui.Rect
	input                   func(*stage.Node) stage.LabelPart
	save                    func(*inlineEdit) error
	command                 func(*contextTarget, string, string) bool
	keyEvent                func(ui.KeyEvent) bool
	decorate                func(*ui.Painter, canvasTransform, *stage.Node, s.Color)
	context                 func(*contextTarget)
	state                   any
}
type partGesture struct {
	rev    uint64
	move   func(ui.PointerEvent) error
	cancel func()
	cursor s.CursorShape
}

func (e *nativeEditor) clearPart() {
	if e.partDrag != nil {
		if e.partDrag.cancel != nil {
			e.partDrag.cancel()
		}
		e.partDrag = nil
		e.toolDrag(false)
	}
	if e.part == nil {
		return
	}
	e.part = nil
	e.toolsChanged()
	e.repaint()
}
func (e *nativeEditor) selectPart(part *canvasPart) {
	e.part = part
	e.plane.Focus()
	e.toolsChanged()
	e.repaint()
}
func (e *nativeEditor) paintPart(p *ui.Painter, tr canvasTransform, accent s.Color) {
	child := e.part
	n := e.frame.ByID(child.owner)
	if n == nil {
		return
	}
	partBorder(p, tr, n, ui.Rect{W: n.Width, H: n.Height}, s.RGBA(118, 145, 180, .8), true)
	if child.decorate != nil {
		child.decorate(p, tr, n, accent)
		return
	}
	if child.bounds == nil {
		return
	}
	box := child.bounds(n)
	if box.W > 0 && box.H > 0 {
		p.Transform(partTransform(n, tr), func() { v := accent; v.A = 23; p.Fill(box, v, 0) })
		partBorder(p, tr, n, box, accent, false)
	}
}
func (e *nativeEditor) showPartText(where *ui.Point, replace bool) bool {
	part := e.part
	if part == nil || part.input == nil || part.save == nil || e.cv.ReadOnly || e.frame == nil {
		return false
	}
	n := e.frame.ByID(part.owner)
	if n == nil || e.stateAt().Elements[part.owner]["x-locked"] == true {
		return false
	}
	entry := part.input(n)
	if entry.Box.W <= 0 || entry.Box.H <= 0 {
		return false
	}
	label := entry.Node()
	sub := partNode(n, entry.Box)
	label.ID, label.Box, label.Quad, label.Transform = part.owner, sub.Box, sub.Quad, sub.Transform
	doc := rt.NewDocument(inlineContent(entry.Raw, label.Style))
	x := &inlineEdit{part: part, partKey: entry.Key, e: e, id: part.owner, doc: doc, raw: entry.Raw, style: label.Style, initialStyle: label.Style, fresh: &label, initial: doc.Version(), property: "content", scene: e.h.sceneID, rev: e.cv.Revision, box: label.Box, blink: time.Now()}
	pos := doc.Text().Len()
	if where != nil {
		pos = x.hit(*where)
		x.dragging = true
	}
	if replace {
		doc.SetSelection(0, pos)
	} else {
		doc.SetSelection(pos, pos)
	}
	if n.Kind == "chart" {
		x.chartHidden, _ = e.eval.ChartScene(n, true, false, entry.Key)
		x.chartLabel = entry
	}
	e.text = x
	e.inline.Set(x)
	e.repaint()
	return true
}
func (e *nativeEditor) commitPart(x *inlineEdit) error {
	if e.h.sceneID != x.scene || e.part != x.part {
		return errors.New(e.h.prefs.T("editConflict"))
	}
	if e.cv.Revision != x.rev {
		n := e.frame.ByID(x.id)
		if n == nil || x.part.input(n).Raw != x.raw {
			return errors.New(e.h.prefs.T("editConflict"))
		}
	}
	e.text = nil
	e.inline.Set(nil)
	if err := x.part.save(x); err != nil {
		e.text = x
		e.inline.Set(x)
		e.repaint()
		return err
	}
	e.rememberText(x)
	e.plane.Focus()
	e.repaint()
	return nil
}
func (e *nativeEditor) newPartDrag(move func(ui.PointerEvent) error, cancel func(), cursor s.CursorShape) {
	e.partDrag = &partGesture{rev: e.cv.Revision, move: move, cancel: cancel, cursor: cursor}
	e.cursor.Set(cursor)
}
func (e *nativeEditor) partPointer(ev ui.PointerEvent) bool {
	if d := e.partDrag; d != nil {
		if ev.Kind == ui.PointerPress {
			return true
		}
		if ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel || d.rev != e.cv.Revision {
			e.partDrag = nil
			e.toolDrag(false)
			e.cursor.Set(s.CursorDefault)
		}
		if d.rev != e.cv.Revision || ev.Kind == ui.PointerCancel {
			if d.cancel != nil {
				d.cancel()
			}
			e.repaint()
			return true
		}
		e.fail(d.move(ev))
		e.repaint()
		return true
	}
	return false
}
func (e *nativeEditor) clickPart(ev ui.PointerEvent) bool {
	if e.cv.ReadOnly || e.frame == nil || ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		return false
	}
	if e.hitChartAdd(ev.X, ev.Y, true) || e.tableGutterAt(ev.X, ev.Y, true) {
		return true
	}
	_, id := e.hit(ev.X, ev.Y)
	selected := len(e.selection) == 1 && e.selection[0] == id
	if !selected && ev.Clicks < 2 {
		return false
	}
	if id == "" || e.stateAt().Elements[id]["x-locked"] == true {
		return false
	}
	n := e.frame.ByID(id)
	if n == nil {
		return false
	}
	pt := partPoint(n, e.tr(), ev.X, ev.Y)
	if !selected && ev.Clicks >= 2 {
		e.choose([]string{id})
	}
	if n.Caption != "" {
		_, cap := stage.ImageBounds(n)
		if cap.H > 0 && insideRect(cap, pt.X, pt.Y) {
			e.selectCaption(n, "")
			if ev.Clicks >= 2 {
				e.showPartText(&ui.Point{X: ev.X, Y: ev.Y}, false)
			}
			return true
		}
	}
	switch n.Kind {
	case "chart":
		return e.clickChart(n, pt, ev)
	case "table":
		return e.clickTable(n, pt, ev)
	case "figure":
		return e.clickPanel(n, pt, ev)
	}
	return false
}
func (e *nativeEditor) seriesParent() (*stage.Node, *stage.ChartPart) {
	if e.part == nil || e.frame == nil {
		return nil, nil
	}
	n := e.frame.ByID(e.part.owner)
	if n == nil || n.Kind != "chart" {
		return nil, nil
	}
	p := e.chartPart(n)
	if p == nil || p.Series == "" || p.Kind != "point" && p.Kind != "value" && p.Kind != "errorBar" {
		return nil, nil
	}
	return n, e.chartScene(n).Series(p.Series)
}
func (e *nativeEditor) backPart() {
	if n, p := e.seriesParent(); p != nil && e.selectChartPart(n, p.Key) {
		return
	}
	e.clearPart()
}
func (e *nativeEditor) partKey(ev ui.KeyEvent) bool {
	if e.partDrag != nil && ev.Key == ui.KeyEscape {
		e.partPointer(ui.PointerEvent{Kind: ui.PointerCancel})
		return true
	}
	if e.part == nil {
		return false
	}
	if ev.Key == ui.KeyEscape {
		e.backPart()
		return true
	}
	if e.part.keyEvent != nil && e.part.keyEvent(ev) {
		return true
	}
	if ev.Key == ui.KeyEnter || ev.Key == ui.KeyF2 {
		return e.showPartText(nil, false)
	}
	if ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace {
		return true
	}
	return false
}
func (e *nativeEditor) localData(id string, patch O) error {
	return e.h.act("patch", jsonText(O{"revision": e.cv.Revision, "patches": O{id: patch}}))
}

func (e *nativeEditor) showChildFrame(x *inlineEdit, current *stage.Node, v *stage.Delta) {
	for i, n := range v.Nodes {
		if n.ID == x.id && !n.Master {
			parent := *n
			parent.EditKey = x.partKey
			parent.EditText = current
			if n.Kind == "chart" && x.chartHidden != nil {
				parent.ChartEdit = x.chartHidden
				parent.EditLabel = &x.chartLabel
			}
			v.Nodes = slices.Clone(v.Nodes)
			v.Nodes[i] = &parent
			return
		}
	}
}

func (t *contextTarget) useTextStyle(st O) {
	t.style = st
	f := store.TextFormatting([]O{{"style": st}})
	t.cached = &f
}
func (t *contextTarget) do(k, v string) {
	if t.x == nil && t.part != nil && t.part.command != nil && strings.HasPrefix(k, "style.") && t.part.command(t, strings.TrimPrefix(k, "style."), v) {
		return
	}
	t.nativeEditor.do(k, v)
}
func (t *contextTarget) partStyle(k, v string) O {
	switch k {
	case "fontSize", "fontWeight":
		if v != "" {
			if n, err := strconv.ParseFloat(v, 64); err == nil && n > 0 && n <= 4096 {
				return O{k: n}
			}
		}
	case "bold":
		return O{"fontWeight": map[bool]int{true: 400, false: 700}[t.activeTool(k)]}
	case "italic", "underline":
		return O{k: !t.activeTool(k)}
	case "fontFamily":
		if v != "" {
			return O{k: v}
		}
	case "color", "border", "bg":
		if v == "" {
			return O{k: nil}
		}
		return O{k: v}
	case "paragraphAlign":
		return O{"textAlign": v}
	case "verticalAlign":
		return O{k: v}
	}
	return nil
}
