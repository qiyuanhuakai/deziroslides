package main

import (
	"cmp"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"html"
	"math"
	"strings"
)

type gridAnchor struct{ row, col string }
type tableChoice struct {
	anchor, tail gridAnchor
	scope        string
}

func anchorAt(g stage.TableLayout, r, c int) gridAnchor {
	row, col := g.Keys(r, c)
	return gridAnchor{store.Str(row), col}
}
func (a gridAnchor) index(g stage.TableLayout) (int, int) {
	return store.GridIndex(g.Node.Dataset, a.row, a.col)
}
func (a gridAnchor) set(data O, v any) O {
	r, c := store.GridIndex(data, a.row, a.col)
	return O{"kind": "set", "row_id": a.row, "column_id": a.col, "expected": store.GridValue(data, r, c), "value": v}
}
func (sel *tableChoice) area(g stage.TableLayout) (stage.CellRange, bool) {
	var a = stage.CellRange{R: g.First, C: 0, LastR: g.Rows - 1, LastC: g.Columns - 1}
	if g.First >= g.Rows || g.Columns == 0 {
		return a, false
	}
	if sel == nil || sel.scope == "table" {
		return a, true
	}
	r, c := sel.anchor.index(g)
	y, x := sel.tail.index(g)
	if y < g.First || x < 0 || r < g.First || c < 0 {
		return a, false
	}
	if sel.scope != "column" {
		a.R = min(r, y)
		a.LastR = max(r, y)
	}
	if sel.scope != "row" && sel.scope != "header" {
		a.C = min(c, x)
		a.LastC = max(c, x)
	}
	return g.Expand(a), true
}
func (e *nativeEditor) activeCell() *tableChoice {
	if e.part == nil {
		return nil
	}
	t, _ := e.part.state.(*tableChoice)
	return t
}
func (e *nativeEditor) selectCell(g stage.TableLayout, r, c int, scope string) {
	m := g.Span(r, c)
	pos := anchorAt(g, m.R, m.C)
	sel := &tableChoice{anchor: pos, tail: pos, scope: scope}
	id := g.Node.ID
	child := &canvasPart{owner: id, kind: "tableCell", key: store.CellKey(store.GridRow(g.Node.Dataset, m.R)["id"], pos.col), state: sel, label: e.h.prefs.T("tableCell")}
	child.bounds = func(n *stage.Node) ui.Rect {
		g := stage.TableGrid(n)
		a, ok := sel.area(g)
		if !ok {
			return ui.Rect{}
		}
		return g.Region(a)
	}
	child.decorate = e.paintTableSelection
	child.input = func(n *stage.Node) stage.LabelPart {
		g := stage.TableGrid(n)
		r, c := sel.anchor.index(g)
		if r < g.First || c < 0 {
			return stage.LabelPart{}
		}
		label := g.Label(r, c)
		raw := store.GridString(store.GridValue(n.Dataset, r, c))
		st := g.Style(r, c)
		label.Raw = html.EscapeString(raw)
		if store.Str(st["rich"]) != "" && st["plain"] == raw {
			label.Raw = store.Str(st["rich"])
		}
		if label.Box.W < 5 || label.Box.H < 5 {
			label.Box = g.Region(g.Span(r, c))
		}
		return label
	}
	child.context = func(t *contextTarget) {
		n := t.frame.ByID(id)
		if n == nil {
			return
		}
		g := stage.TableGrid(n)
		a, ok := sel.area(g)
		if !ok {
			return
		}
		t.label = gridCellName(a.R, a.C)
		if !a.One() {
			t.label += " – " + gridCellName(a.LastR, a.LastC)
		}
		style := child.input(n).Style
		if bg := g.Style(a.R, a.C)["bg"]; bg != nil {
			style["bg"] = bg
		}
		t.useTextStyle(style)
	}
	child.save = func(x *inlineEdit) error {
		n := e.frame.ByID(id)
		if n == nil {
			return errors.New("CONFLICT")
		}
		g := stage.TableGrid(n)
		r, c := sel.anchor.index(g)
		if r < g.First || c < 0 || child.input(n).Raw != x.raw {
			return errors.New("CONFLICT")
		}
		plain := x.doc.Text().PlainText()
		patch := x.patch()
		st := store.Obj(patch["style"])
		content := store.Str(patch["content"])
		if st == nil {
			st = O{}
		}
		var change gridBatch
		if raw := store.GridString(store.GridValue(n.Dataset, r, c)); plain != raw {
			change.edits = []any{sel.anchor.set(n.Dataset, plain)}
		}
		old := g.Style(r, c)
		if content != html.EscapeString(plain) || old["rich"] != nil {
			st["plain"] = plain
			st["rich"] = content
			if content == html.EscapeString(plain) {
				st["plain"] = nil
				st["rich"] = nil
			}
		}
		if len(st) > 0 {
			change.patch = cellStyles(g, &tableChoice{anchor: sel.anchor, tail: sel.anchor}, st, false)
		}
		if change.patch == nil && len(change.edits) == 0 {
			return nil
		}
		change.input = x
		return e.gridEdit(n, change)
	}
	child.keyEvent = e.tableKey
	child.command = func(t *contextTarget, k, v string) bool {
		if k == "editContent" {
			e.showPartText(nil, false)
			return true
		}
		if strings.HasPrefix(k, "grid") {
			return t.tableTool(k, v)
		}
		return t.cellStyleTool(k, v)
	}
	e.selectPart(child)
}
func (e *nativeEditor) tableKey(ev ui.KeyEvent) bool {
	sel := e.activeCell()
	if sel == nil || e.frame == nil {
		return false
	}
	n := e.frame.ByID(e.part.owner)
	if n == nil {
		return false
	}
	g := stage.TableGrid(n)
	a, ok := sel.area(g)
	if !ok {
		e.clearPart()
		return true
	}
	shift := ev.Mods&ui.Shift != 0
	ctrl := ev.Mods&(ui.Ctrl|ui.Cmd) != 0
	if ctrl {
		switch ev.Key {
		case ui.KeyA:
			e.selectCell(g, g.First, 0, "table")
			return true
		case ui.KeyC:
			e.copyGrid(n, a)
			return true
		case ui.KeyX:
			e.copyGrid(n, a)
			e.fail(e.clearCells(g, a))
			return true
		case ui.KeyV:
			e.fail(e.pasteGrid(n, a.R, a.C, shift))
			return true
		}
	}
	if ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace {
		e.fail(e.clearCells(g, a))
		return true
	}
	r, c := sel.tail.index(g)
	m := g.Span(r, c)
	dr, dc := 0, 0
	extend := shift
	switch ev.Key {
	case ui.KeyRight:
		dc = 1
	case ui.KeyLeft:
		dc = -1
	case ui.KeyUp:
		dr = -1
	case ui.KeyDown:
		dr = 1
	case ui.KeyTab:
		dc = 1
		if shift {
			dc = -1
		}
		extend = false
	case ui.KeyEnter:
		if ev.Mods&ui.Alt != 0 {
			if e.showPartText(nil, false) {
				e.text.doc.InsertText("\n")
			}
			return true
		}
		dr = 1
		if shift {
			dr = -1
		}
		extend = false
	default:
		return false
	}
	if dr > 0 {
		r = m.LastR + 1
	} else if dr < 0 {
		r = m.R - 1
	}
	if dc > 0 {
		c = m.LastC + 1
	} else if dc < 0 {
		c = m.C - 1
	}
	if ev.Key == ui.KeyTab {
		if c >= g.Columns {
			r++
			c = 0
		} else if c < 0 {
			r--
			c = g.Columns - 1
		}
	}
	if r < g.First || c < 0 || c >= g.Columns || r >= g.Rows {
		return true
	}
	if extend {
		sel.tail = anchorAt(g, r, c)
		e.toolsChanged()
		e.repaint()
	} else {
		e.selectCell(g, r, c, "cell")
	}
	return true
}
func (e *nativeEditor) clearCells(g stage.TableLayout, a stage.CellRange) error {
	if a.Count() > 2000000 {
		return errors.New("LIMIT_EXCEEDED")
	}
	line := make([]any, a.LastC-a.C+1)
	for i := range line {
		line[i] = ""
	}
	m := make([]any, a.LastR-a.R+1)
	for i := range m {
		m[i] = line
	}
	row, col := g.Keys(a.R, a.C)
	return e.gridEdit(g.Node, gridBatch{edits: []any{O{"kind": "paste", "row_id": row, "column_id": col, "values": m}}, confirm: a.Count() >= 12, summary: fmt.Sprintf(e.h.prefs.T("gridWillClear"), a.Count())})
}
func (e *nativeEditor) clickTable(n *stage.Node, pt ui.Point, ev ui.PointerEvent) bool {
	g := stage.TableGrid(n)
	r, c, ok := g.At(pt)
	if !ok {
		for _, part := range g.Notes {
			if insideRect(part.Box, pt.X, pt.Y) {
				e.tableNote(n, part.Key, &ev)
				return true
			}
		}
		return false
	}
	if axis, j, cur := tableDivider(g, pt, e.tr()); axis != "" {
		if ev.Clicks >= 2 {
			e.fail(e.fitGrid(g, axis, j, j))
		} else {
			e.startGridResize(g, pt, axis, j, cur)
		}
		return true
	}
	if ev.Mods&ui.Shift != 0 && e.activeCell() != nil {
		sel := e.activeCell()
		sel.tail = anchorAt(g, r, c)
		sel.scope = "cell"
		e.toolsChanged()
		e.repaint()
		return true
	}
	e.selectCell(g, r, c, "cell")
	if ev.Clicks >= 2 {
		e.showPartText(&ui.Point{X: ev.X, Y: ev.Y}, false)
		return true
	}
	sel := e.activeCell()
	e.newPartDrag(func(ev ui.PointerEvent) error {
		p := partPoint(n, e.tr(), ev.X, ev.Y)
		p.X = min(g.Box.X+g.Box.W-.01, max(g.Box.X, p.X))
		p.Y = min(g.Box.Y+g.Box.H-.01, max(g.Box.Y, p.Y))
		if r, c, ok := g.At(p); ok {
			next := anchorAt(g, r, c)
			if sel.tail != next {
				sel.tail = next
				e.toolsChanged()
			}
		}
		return nil
	}, func() { sel.tail = sel.anchor }, s.CursorCrosshair)
	return true
}

type tableGutter struct {
	box          ui.Rect
	label, scope string
	r, c         int
}

func gridScale(n *stage.Node, tr canvasTransform) float32 {
	return max(.02, tr.k*float32(math.Hypot(float64(n.Transform[0]), float64(n.Transform[1]))))
}
func tableGutters(g stage.TableLayout, tr canvasTransform, visit func(tableGutter) bool) {
	if g.Columns == 0 || g.Rows <= g.First {
		return
	}
	b := g.Box
	size := 19 / gridScale(g.Node, tr)
	if visit(tableGutter{ui.Rect{X: b.X - size, Y: b.Y - size, W: size, H: size}, "•", "table", g.First, 0}) {
		return
	}
	if visit(tableGutter{ui.Rect{X: b.X + b.W + size*.22, Y: b.Y + b.H/2 - size*.5, W: size, H: size}, "+", "addColumn", g.First, g.Columns - 1}) {
		return
	}
	if visit(tableGutter{ui.Rect{X: b.X + b.W/2 - size*.5, Y: b.Y + b.H + size*.22, W: size, H: size}, "+", "addRow", g.Rows - 1, 0}) {
		return
	}
	for i := g.First; i < g.Rows; i++ {
		if g.Y[i+1]-g.Y[i] < size*.7 {
			continue
		}
		key := "row"
		if i == 0 {
			key = "header"
		}
		if visit(tableGutter{ui.Rect{X: b.X - size, Y: g.Y[i], W: size, H: g.Y[i+1] - g.Y[i]}, fmt.Sprint(i + 1), key, i, 0}) {
			return
		}
	}
	for j := 0; j < g.Columns; j++ {
		if g.X[j+1]-g.X[j] < size*.7 {
			continue
		}
		if visit(tableGutter{ui.Rect{X: g.X[j], Y: b.Y - size, W: g.X[j+1] - g.X[j], H: size}, strings.TrimSuffix(gridCellName(0, j), "1"), "column", g.First, j}) {
			return
		}
	}
}
func (e *nativeEditor) tableGutterAt(x, y float32, press bool) bool {
	if e.activeCell() == nil || e.frame == nil {
		return false
	}
	n := e.frame.ByID(e.part.owner)
	if n == nil {
		return false
	}
	tr := e.tr()
	p := partPoint(n, tr, x, y)
	g := stage.TableGrid(n)
	hit := false
	tableGutters(g, tr, func(v tableGutter) bool {
		if !insideRect(v.box, p.X, p.Y) {
			return false
		}
		hit = true
		if press {
			switch v.scope {
			case "addColumn", "addRow":
				e.fail(e.memberEdit(g, v.r, v.c, v.scope))
			default:
				e.selectCell(g, v.r, v.c, v.scope)
			}
		}
		return true
	})
	return hit
}
func (e *nativeEditor) paintTableSelection(p *ui.Painter, tr canvasTransform, n *stage.Node, accent s.Color) {
	if shown := e.liveFrame().ByID(n.ID); shown != nil {
		n = shown
	}
	g := stage.TableGrid(n)
	a, ok := e.activeCell().area(g)
	if !ok {
		return
	}
	b := g.Region(a)
	scale := gridScale(n, tr)
	p.Transform(partTransform(n, tr), func() {
		fill := accent
		fill.A = 30
		p.Fill(b, fill, 0)
		tableGutters(g, tr, func(v tableGutter) bool {
			col := s.RGB(45, 63, 89)
			fg := s.RGB(254, 254, 254)
			if strings.HasPrefix(v.scope, "add") || ((v.scope == "row" || v.scope == "header") && v.r >= a.R && v.r <= a.LastR || v.scope == "column" && v.c >= a.C && v.c <= a.LastC) {
				col = accent
			}
			p.Fill(v.box, col, 3/scale)
			size := float32(11)
			if v.label == "+" {
				size = 16
			}
			e.renderer.Label(p, v.box, v.label, size/scale, 600, fg, "center")
			return false
		})
	})
	partBorder(p, tr, n, b, s.RGBA(255, 255, 255, .85), false)
	partBorder(p, tr, n, b, accent, false)
}
func tableDivider(g stage.TableLayout, pt ui.Point, tr canvasTransform) (string, int, s.CursorShape) {
	r, c, ok := g.At(pt)
	if !ok {
		return "", 0, s.CursorDefault
	}
	m := g.Span(r, c)
	close := func(v, at float32) bool { return math.Abs(float64(v-at)) <= 3.8/float64(gridScale(g.Node, tr)) }
	for _, j := range []int{m.LastC + 1, m.C} {
		if j > 0 && j < g.Columns && close(g.X[j], pt.X) {
			return "widths", j - 1, s.CursorResizeEW
		}
	}
	for _, i := range []int{m.LastR + 1, m.R} {
		if i > g.First && i < g.Rows && close(g.Y[i], pt.Y) {
			return "heights", i - 1, s.CursorResizeNS
		}
	}
	return "", 0, s.CursorDefault
}

func (e *nativeEditor) tableNote(n *stage.Node, key string, ev *ui.PointerEvent) {
	id := n.ID
	label := e.h.prefs.T("grid." + key)
	show := "show" + strings.ToUpper(key[:1]) + key[1:]
	added := false
	if ev == nil && (store.Str(n.Data[key]) == "" || n.Data[show] == false) {
		err := e.localData(id, O{"data": store.With(n.Data, O{key: cmp.Or(store.Str(n.Data[key]), label), show: true})})
		if err != nil {
			e.fail(err)
			return
		}
		added = true
	}
	child := &canvasPart{owner: id, key: key, label: label, kind: "gridCaption"}
	child.input = func(n *stage.Node) stage.LabelPart {
		for _, part := range stage.TableGrid(n).Notes {
			if part.Key == key {
				return part
			}
		}
		return stage.LabelPart{}
	}
	child.bounds = func(n *stage.Node) ui.Rect { return child.input(n).Box }
	child.context = func(t *contextTarget) { t.useTextStyle(child.input(t.frame.ByID(id)).Style) }
	patch := func(st O, vals O) error {
		n := e.frame.ByID(id)
		if n == nil {
			return errors.New("CONFLICT")
		}
		if st != nil {
			vals[key+"Style"] = store.With(store.Obj(n.Data[key+"Style"]), st)
		}
		return e.localData(id, O{"data": store.With(n.Data, vals)})
	}
	child.save = func(x *inlineEdit) error {
		text := x.doc.Text().PlainText()
		draft := x.patch()
		err := patch(store.With(store.Obj(draft["style"]), O{"rich": draft["content"], "plain": text}), O{key: text})
		if err == nil && text == "" {
			e.clearPart()
		}
		return err
	}
	child.command = func(t *contextTarget, k, v string) bool {
		switch k {
		case "gridHide":
			e.fail(patch(nil, O{show: false}))
			e.clearPart()
		case "gridRestore":
			e.fail(patch(O{"dx": 0., "dy": 0.}, O{}))
		case "editContent":
			e.showPartText(nil, false)
		default:
			if k == "fontFamily" && v == "" {
				return false
			}
			st := t.partStyle(k, v)
			if len(st) == 0 {
				return false
			}
			e.fail(patch(st, O{}))
		}
		return true
	}
	e.selectPart(child)
	if ev == nil {
		e.ctx.Post(func() {
			if e.part == child {
				e.showPartText(nil, added)
			}
		})
		return
	}
	if ev.Clicks >= 2 {
		e.showPartText(&ui.Point{X: ev.X, Y: ev.Y}, false)
		return
	}
	t := e.targetTools()
	start := partPoint(n, e.tr(), ev.X, ev.Y)
	st := store.Obj(n.Data[key+"Style"])
	e.newPartDrag(func(move ui.PointerEvent) error {
		at := partPoint(n, e.tr(), move.X, move.Y)
		d := O{"dx": store.Num(st["dx"], 0) + float64(at.X-start.X), "dy": store.Num(st["dy"], 0) + float64(at.Y-start.Y)}
		if move.Kind == ui.PointerRelease {
			t.endPreview()
			if math.Hypot(float64(at.X-start.X), float64(at.Y-start.Y)) > 1 {
				return patch(d, O{})
			}
			return nil
		}
		t.previewNodes(func(n *stage.Node) { n.Data = store.With(n.Data, O{key + "Style": store.With(st, d)}) })
		return nil
	}, t.endPreview, s.CursorGrab)
}
