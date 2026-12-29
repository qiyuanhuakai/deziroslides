package app

import (
	"maps"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Accept the first committed character or IME preedit directly on a selected
// label. The client is attached to the plane, so focus need not move first.
type canvasClient struct{ e *nativeEditor }

func (c canvasClient) target() *inlineEdit {
	e := c.e
	if e.text != nil {
		return e.text
	}
	if e.placing != "" || len(e.selection) != 1 || e.cv.ReadOnly || e.drag != nil || e.panKey || e.previewing.Peek() {
		return nil
	}
	if e.part != nil && e.showPartText(nil, true) {
		return e.text
	}
	id := e.selection[0]
	o := e.stateAt().Elements[id]
	if o["type"] != "text" && o["type"] != "shape" || o["x-kind"] != nil {
		return nil
	}
	e.editObject(id)
	return e.text
}
func (c canvasClient) InsertText(v string, replace bool, from, to int) {
	if v == "" || v == " " && c.e.panKey {
		return
	}
	if x := c.target(); x != nil {
		x.InsertText(v, replace, from, to)
	}
}
func (c canvasClient) Compose(v string, i int, replace bool, from, to int) {
	if v == "" && c.e.text == nil {
		return
	}
	if x := c.target(); x != nil {
		x.Compose(v, i, replace, from, to)
	}
}
func (c canvasClient) EndComposition() {}
func (c canvasClient) TextInputState() ui.TextInputState {
	if c.e.text != nil {
		return c.e.text.TextInputState()
	}
	var r ui.Rect
	if c.e.frame != nil && len(c.e.selection) == 1 {
		r, _ = c.e.selectedBox(c.e.tr(), c.e.selection)
		p := c.e.plane.Bounds()
		r.X += p.X
		r.Y += p.Y
	}
	return ui.TextInputState{Caret: r, Multiline: true}
}
func (x *inlineEdit) key() [2]string   { return [2]string{x.scene, x.id} }
func (x *inlineEdit) span() (int, int) { a, b := x.doc.Selection(); return min(a, b), max(a, b) }
func (x *inlineEdit) inputRange(replace bool, from, to int) (int, int) {
	if replace {
		limit := x.doc.Text().Len()
		return max(0, min(from, limit)), max(0, min(to, limit))
	}
	if x.ime != "" {
		return x.imeFrom, x.imeTo
	}
	return x.span()
}
func (x *inlineEdit) InsertText(v string, replace bool, from, to int) {
	if x.e.text != x {
		return
	}
	x.e.traceAction("perfText")
	if replace || x.ime != "" {
		a, b := x.inputRange(replace, from, to)
		x.doc.SetSelection(a, b)
	}
	x.ime = ""
	x.shown = nil
	x.doc.InsertText(v)
	x.e.repaint()
}
func (x *inlineEdit) Compose(v string, caret int, replace bool, from, to int) {
	if x.e.text != x {
		return
	}
	x.imeFrom, x.imeTo = x.inputRange(replace, from, to)
	x.ime = v
	x.imeCaret = x.imeFrom + min(utf8.RuneCountInString(v), max(0, caret))
	x.shown = nil
	x.blink = time.Now()
	x.e.repaint()
}
func (x *inlineEdit) EndComposition() {
	if x.ime != "" {
		x.ime = ""
		x.shown = nil
		x.e.repaint()
	}
}
func (x *inlineEdit) TextInputState() ui.TextInputState {
	a, b := x.doc.Selection()
	v := ui.TextInputState{Text: x.doc.Text().String(), Start: min(a, b), End: max(a, b), Multiline: true}
	n := x.node()
	if n != nil {
		if x.ime != "" {
			b = x.imeCaret
		}
		c := x.shape.Caret(b)
		tr := x.e.tr()
		e := x.e.plane.Bounds()
		u, vv := tr.point(n.Point(c.X, c.Y)), tr.point(n.Point(c.X, c.Y+c.H))
		v.Caret = ui.Rect{X: e.X + min(u.X, vv.X), Y: e.Y + min(u.Y, vv.Y), W: max(1, abs32(vv.X-u.X)), H: max(2, abs32(vv.Y-u.Y))}
	}
	return v
}

// Reuse the sampled node, all transforms and its shaped paragraph until a
// real text or composition change. Moving the selection only repaints ink.
func (x *inlineEdit) node() *stage.Node {
	if x.e.frame == nil || x.scene != x.e.h.sceneID {
		return nil
	}
	n := x.e.frame.ByID(x.id)
	if x.fresh != nil {
		n = x.fresh
	}
	if n == nil || n.Master {
		return nil
	}
	if x.base == n && x.shown != nil && x.laidOut == x.doc.Version() {
		return x.shown
	}
	x.base = n
	x.laidOut = x.doc.Version()
	v := *n
	v.DraftText()
	v.EditingSource = true
	if len(x.styleDraft) > 0 {
		v.Style = store.With(n.Style, x.styleDraft)
	}
	v.TimeFields = false
	text := x.doc.Text()
	if x.ime != "" {
		a := x.doc.TypingAttributes()
		a.Underline = true
		text = text.ReplaceString(x.imeFrom, x.imeTo, x.ime, a)
	}
	if x.laidOut != x.initial || x.ime != "" || x.part == nil && store.Str(x.e.stateAt().Elements[x.id][x.property]) != x.raw {
		patch := x.patchText(text)
		v.SourceText = store.Str(patch[x.property])
		v.Text = v.SourceText
		if overrides := store.Obj(patch["style"]); len(overrides) > 0 {
			v.Style = maps.Clone(v.Style)
			if v.Style == nil {
				v.Style = O{}
			}
			maps.Copy(v.Style, overrides)
		}
	}
	v.Motion = nil
	if x.pending != nil || len(x.styleDraft) > 0 || x.laidOut != x.initial || x.ime != "" {
		x.fitDraft(&v)
	}
	if x.chartHidden != nil {
		x.fitChartLabel(&v)
	}
	x.shown = &v
	x.view = nil
	x.box = v.Box
	x.shape = x.e.renderer.TextGeometry(&v, text.String())
	return x.shown
}
func (e *nativeEditor) liveFrame() *stage.Delta {
	if d := e.drag; d != nil && d.graph != nil && d.graph.sample != nil && !d.graph.reject {
		return d.graph.sample
	}
	if e.seq.isNextPose() && e.seq.pose.next.preview != nil {
		return e.seq.pose.next.preview
	}
	if e.seq != nil {
		if picker := e.seq.browser.picker.Peek(); picker != nil && picker.frame != nil && picker.valid() {
			return picker.frame
		}
	}
	if d := e.editingSource(); d != nil && d.preview != nil && !d.writing && d.rev == e.cv.Revision {
		return d.preview
	}
	if e.crop != nil && e.crop.hidden != nil && e.crop.rev == e.cv.Revision {
		return e.crop.hidden
	}
	if c := e.context; c != nil && c.preview != nil && c.preview.base == e.frame && c.preview.owner.valid() {
		return c.preview.frame
	}
	return e.contentFrame()
}
func (e *nativeEditor) contentFrame() *stage.Delta {
	if e.text == nil {
		return e.frame
	}
	current := e.text.node()
	if current == nil {
		return e.frame
	}
	x := e.text
	if x.view != nil && x.sourceFrame == e.frame {
		return x.view
	}
	if x.pending != nil {
		v := *e.frame
		v.Nodes = append(v.Nodes[:len(v.Nodes):len(v.Nodes)], current)
		x.view, x.sourceFrame = &v, e.frame
		return &v
	}
	v := e.canvasFrame()
	x.view, x.sourceFrame = v, e.frame
	if x.part != nil {
		e.showChildFrame(x, current, v)
		return v
	}
	for i, n := range v.Nodes {
		if n.ID == e.text.id && !n.Master {
			v.Nodes[i] = current
			break
		}
	}
	return v
}
func (x *inlineEdit) hit(at ui.Point) int {
	n := x.node()
	if n == nil {
		return 0
	}
	pt := x.e.tr().local(at.X, at.Y)
	u, v, ok := n.Local(pt.X, pt.Y)
	if !ok {
		return x.doc.Text().Len()
	}
	return x.shape.At(u, v)
}
func (x *inlineEdit) pointer(ev ui.PointerEvent) {
	if ev.Button != 0 || x.e.text != x {
		return
	}
	plane := x.e.plane.Bounds()
	pt := ui.Point{X: ev.Window.X - plane.X, Y: ev.Window.Y - plane.Y}
	if ev.Kind != ui.PointerPress {
		x.drag(ev.Kind, pt)
		return
	}
	n := x.node()
	if n == nil {
		return
	}
	q := x.e.tr().local(pt.X, pt.Y)
	u, v, ok := n.Local(q.X, q.Y)
	if !ok || u < 0 || u > n.Width || v < 0 || v > n.Height {
		ev.X, ev.Y = pt.X, pt.Y
		x.e.pointer(ev)
		return
	}
	x.element.Focus()
	x.EndComposition()
	i := x.hit(pt)
	a, b := i, i
	if ev.Mods&ui.Shift != 0 {
		a, _ = x.doc.Selection()
	} else if ev.Clicks >= 3 {
		a, b = x.doc.Text().ParagraphRange(i)
	} else if ev.Clicks == 2 {
		a, b = x.wordAt(i)
	}
	x.doc.SetSelection(a, b)
	x.dragging = ev.Clicks < 2
}
func (x *inlineEdit) drag(k ui.PointerEventKind, pt ui.Point) {
	if !x.dragging {
		return
	}
	if k == ui.PointerMove || k == ui.PointerRelease {
		a, _ := x.doc.Selection()
		x.doc.SetSelection(a, x.hit(pt))
	}
	if k == ui.PointerCancel || k == ui.PointerRelease {
		x.dragging = false
	}
}
func (x *inlineEdit) wordAt(i int) (int, int) {
	rr := []rune(x.doc.Text().String())
	if len(rr) == 0 {
		return 0, 0
	}
	i = max(0, min(i, len(rr)-1))
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '_' }
	left, right := i, i+1
	if word(rr[i]) {
		for left > 0 && word(rr[left-1]) {
			left--
		}
		for right < len(rr) && word(rr[right]) {
			right++
		}
	}
	return left, right
}
func (x *inlineEdit) paintSelection(p *ui.Painter, tr canvasTransform, accent s.Color) {
	n := x.node()
	if n == nil {
		return
	}
	if x.pending != nil && x.doc.Text().Len() == 0 && x.ime == "" {
		pt := tr.point(n.Point(5, 2))
		c := accent
		c.A = 155
		p.Text(ui.ShapeText(x.e.h.prefs.T("typeHere"), s.Of(s.FontSize(max(11, min(tr.k*16, 18)))), 0), pt.X, pt.Y, c)
	}
	pts := outsetQuad(nodeCorners(tr, n), 1.7)
	for i, v := range pts {
		w := pts[(i+1)%4]
		drawSegment(p, v.X, v.Y, w.X, w.Y, 1.2, accent)
	}
	a, b := x.doc.Selection()
	if x.ime != "" {
		a = x.imeCaret
		b = a
	}
	pos := func(x, y float32) ui.Point { return tr.point(n.Point(x, y)) }
	if a != b {
		ink := accent
		ink.A = 78
		for _, r := range x.shape.Span(a, b) {
			x1, y1, x2, y2 := r.X, r.Y, r.X+max(1, r.W), r.Y+r.H
			if n.Style["clip"] == true {
				x1 = max(0, x1)
				y1 = max(0, y1)
				x2 = min(n.Width, x2)
				y2 = min(n.Height, y2)
			}
			if x2 <= x1 || y2 <= y1 {
				continue
			}
			u := pos(x1, y1)
			path := new(ui.Path).MoveTo(u.X, u.Y)
			for _, point := range []ui.Point{pos(x2, y1), pos(x2, y2), pos(x1, y2)} {
				path.LineTo(point.X, point.Y)
			}
			p.FillPath(path.Close(), ink)
		}
		return
	}
	blink := time.Since(x.blink) % (1060 * time.Millisecond)
	if x.ime == "" {
		p.RepaintAfter(530*time.Millisecond - blink%(530*time.Millisecond))
		if blink >= 530*time.Millisecond {
			return
		}
	}
	r := x.shape.Caret(b)
	u, v := pos(r.X, r.Y), pos(r.X, r.Y+r.H)
	ink, err := s.ParseHex(store.Str(n.Style["color"]))
	if err != nil {
		ink = accent
	}
	drawSegment(p, u.X, u.Y, v.X, v.Y, 1.65, ink)
}
func (x *inlineEdit) paste(mode string) {
	cb := x.e.ctx.Clipboard()
	if mode == "source" {
		d := cb.Data(transfer.HTML, rt.RTF)
		if raw, err := d.Read(transfer.HTML); err == nil && len(raw) > 0 {
			text := stage.ParseText(string(raw), float32(store.Num(x.style["fontSize"], 26)))
			if text.Len() > 0 {
				x.doc.Insert(text)
				return
			}
		}
		if raw, err := d.Read(rt.RTF); err == nil && len(raw) > 0 {
			text := rt.ParseRTF(raw)
			if text.Len() > 0 {
				x.doc.Insert(text)
				return
			}
		}
	}
	if s := cb.Text(); s != "" {
		if mode == "plain" {
			x.doc.Insert(rt.NewText(s))
		} else {
			x.doc.InsertText(s)
		}
	}
}
func (x *inlineEdit) Command(k string, run bool) bool {
	a, b := x.span()
	doc := x.doc
	switch k {
	case "copy", "cut", "delete":
		if a == b {
			return false
		}
		if run {
			if k != "delete" {
				text := doc.Text().Slice(a, b)
				cb := x.e.ctx.Clipboard()
				cb.SetData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(stage.EncodeText(text))), transfer.Bytes(transfer.Text, []byte(text.PlainText())))))
			}
			if k != "copy" {
				doc.InsertText("")
			}
		}
	case "selectAll":
		if run {
			doc.SetSelection(0, doc.Text().Len())
		}
	case "paste", "pasteAndMatchStyle":
		if run {
			if k == "paste" {
				x.paste("source")
			} else {
				x.paste("match")
			}
		}
	case "undo":
		if !doc.CanUndo() {
			return false
		}
		if run {
			doc.Undo()
		}
	case "redo":
		if !doc.CanRedo() {
			return false
		}
		if run {
			doc.Redo()
		}
	case "bold":
		if run {
			doc.ToggleBold()
		}
	case "italic":
		if run {
			doc.ToggleItalic()
		}
	case "underline":
		if run {
			doc.ToggleUnderline()
		}
	case "strikethrough":
		if run {
			doc.ToggleStrikethrough()
		}
	default:
		return false
	}
	return true
}
func (x *inlineEdit) keyEvent(ev ui.KeyEvent) bool {
	if x.ime != "" {
		return false
	}
	k, m := ev.Key, ev.Mods
	if k == ui.KeyF8 {
		x.e.recallTools()
		return true
	}
	ctrl, shift := m&(ui.Ctrl|ui.Cmd) != 0, m&ui.Shift != 0
	if ctrl {
		op := map[ui.Key]string{ui.KeyA: "selectAll", ui.KeyX: "cut", ui.KeyC: "copy", ui.KeyV: "paste", ui.KeyB: "bold", ui.KeyI: "italic", ui.KeyU: "underline", ui.KeyZ: "undo", ui.KeyY: "redo"}[k]
		if shift && k == ui.KeyZ {
			op = "redo"
		}
		if shift && k == ui.KeyV {
			op = "pasteAndMatchStyle"
		}
		if op != "" {
			x.Command(op, true)
			return true
		}
		if k == ui.KeyF || k == ui.KeyH {
			x.e.ctx.Post(func() { x.e.do(searchActionKey(k, shift), "") })
			return true
		}
		if k == ui.KeyS {
			x.e.ctx.Post(func() { x.e.do("save", "") })
			return true
		}
	}
	doc := x.doc
	if k == ui.KeyEscape {
		x.e.ctx.Post(x.e.cancelText)
		return true
	}
	if x.part != nil && x.part.kind == "tableCell" && !ctrl && m&ui.Alt == 0 && (k == ui.KeyTab || k == ui.KeyEnter) {
		x.e.ctx.Post(func() {
			if x.e.text != x {
				return
			}
			if err := x.e.commitText(); err != nil {
				x.e.fail(err)
				return
			}
			x.e.tableKey(ev)
		})
		return true
	}
	if k == ui.KeyEnter {
		if ctrl {
			x.e.ctx.Post(func() {
				if err := x.e.commitText(); err != nil {
					x.e.fail(err)
					return
				}
				x.e.plane.Focus()
			})
		} else {
			doc.InsertText("\n")
		}
		return true
	}
	if k == ui.KeyTab {
		if shift {
			doc.Indent(-1)
		} else {
			doc.InsertText("\t")
		}
		return true
	}
	if !slices.Contains([]ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyBackspace, ui.KeyDelete, ui.KeyHome, ui.KeyEnd}, k) {
		return false
	}
	if x.node() == nil {
		return false
	}
	anchor, i := doc.Selection()
	start, end := x.span()
	step := func(dir int) int {
		if ctrl {
			if dir < 0 && i > 0 {
				a, _ := x.wordAt(i - 1)
				return a
			}
			if dir > 0 && i < doc.Text().Len() {
				_, b := x.wordAt(i)
				return b
			}
		}
		return x.shape.Boundary(i, dir)
	}
	switch k {
	case ui.KeyBackspace, ui.KeyDelete:
		if start == end {
			j := step(1)
			if k == ui.KeyBackspace {
				j = step(-1)
			}
			if i == j {
				return true
			}
			doc.SetSelection(i, j)
		}
		doc.InsertText("")
		return true
	case ui.KeyHome, ui.KeyEnd:
		lo, hi := x.shape.Line(i)
		if ctrl {
			lo = 0
			hi = doc.Text().Len()
		}
		i = lo
		if k == ui.KeyEnd {
			i = hi
		}
	case ui.KeyUp, ui.KeyDown:
		r := x.shape.Caret(i)
		if k == ui.KeyUp {
			i = x.shape.At(r.X, r.Y-2)
		} else {
			i = x.shape.At(r.X, r.Y+r.H+2)
		}
	case ui.KeyLeft, ui.KeyRight:
		dir := 1
		if k == ui.KeyLeft {
			dir = -1
		}
		if !shift && start != end {
			if dir < 0 {
				i = start
			} else {
				i = end
			}
		} else if ctrl {
			i = step(dir)
		} else {
			i = x.shape.Visual(i, dir)
		}
	}
	if !shift {
		anchor = i
	}
	doc.SetSelection(anchor, i)
	return true
}
func (x *inlineEdit) zoom() {
	if x.zoomed {
		x.e.setPan(x.remembered)
		x.zoomed = false
		return
	}
	n := x.node()
	if n == nil {
		return
	}
	x.remembered = x.e.pan
	x.zoomed = true
	r := x.e.plane.Bounds()
	tr := x.e.tr()
	center := tr.rect(n.Box)
	ratio := min((r.W-72)/max(1, center.W), (r.H-135)/max(1, center.H))
	x.e.zoom(max(1, ratio), center.X+center.W/2, center.Y+center.H/2)
	z := x.e.pan
	p := x.e.tr().rect(n.Box)
	z.x += r.W/2 - p.X - p.W/2
	z.y += (r.H-x.e.barInset())/2 - p.Y - p.H/2
	x.e.setPan(z)
	x.element.Focus()
}
