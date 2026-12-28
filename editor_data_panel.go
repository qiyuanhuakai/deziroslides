package main

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// The sheet has a single input and paints only visible rows and columns.
// No widget tree, decoded image or text controller per dataset member.
type dataDock struct {
	*nativeEditor
	id, scene, dataset             string
	cell, other                    gridAnchor
	r, c                           int
	startRow, startCol             int
	original                       string
	input, status, caption, source *inputValue
	bad                            *ui.Signal[bool]
	body, field                    ui.Element
	previewer                      *contextTarget
	timer                          func()
	writing, dragging              bool
	cols, rows                     int
}

func (e *nativeEditor) showData(n *stage.Node, anchor gridAnchor) {
	if n == nil || n.Dataset == nil {
		return
	}
	if old := e.sheet.Peek(); old != nil {
		if err := old.commit(); err != nil {
			e.fail(err)
			return
		}
		old.cancel()
		e.sheet.Set(nil)
		if old.id == n.ID && anchor.col == "" {
			e.plane.Focus()
			return
		}
	}
	d := &dataDock{nativeEditor: e, id: n.ID, scene: e.h.sceneID, input: ui.NewSignal(""), status: ui.NewSignal(""), caption: ui.NewSignal(""), source: ui.NewSignal(""), bad: ui.NewSignal(false)}
	if anchor.col == "" {
		if cell := e.activeCell(); cell != nil {
			anchor = cell.anchor
		} else if row, col, ok := e.chartPart(n).BoundCell(n); ok {
			anchor = gridAnchor{row, col}
		}
	}
	if anchor.col == "" {
		anchor = anchorAt(stage.TableGrid(n), 1, 0)
	}
	d.cell = anchor
	d.other = anchor
	e.sheet.Set(d)
	d.refresh()
}
func (d *dataDock) node() *stage.Node {
	if d.frame == nil || d.id == "" || len(d.selection) != 1 || d.id != d.selection[0] || d.scene != d.h.sceneID {
		return nil
	}
	return d.frame.ByID(d.id)
}
func (d *dataDock) cancel() {
	if d.timer != nil {
		d.timer()
		d.timer = nil
	}
	if d.previewer != nil {
		d.previewer.endPreview()
		d.previewer = nil
	}
}
func (d *dataDock) refresh() {
	n := d.node()
	if n == nil || n.Dataset == nil {
		d.close()
		return
	}
	d.cancel()
	d.rows, d.cols = len(store.List(n.Dataset["rows"]))+1, len(store.List(n.Dataset["columns"]))
	if d.cols == 0 {
		d.close()
		return
	}
	r, c := store.GridIndex(n.Dataset, d.cell.row, d.cell.col)
	if r < 0 || c < 0 {
		r, c = min(d.rows-1, d.r), min(d.cols-1, d.c)
	}
	id := store.Str(n.Dataset["id"])
	d.dataset = id
	d.source.Set(fmt.Sprintf(d.h.prefs.T("gridSource"), cmp.Or(store.Str(n.Dataset["title"]), id), len(store.GridBindings(d.h.doc.Read().Doc, id))))
	d.reset(r, c, false)
}

// Follow row and column identities across switches. Sampling a new frame
// with the same dataset must not recreate the dock or interrupt typing.
func (e *nativeEditor) syncClockGrid() {
	if e.sheet == nil {
		return
	}
	d := e.sheet.Peek()
	if d == nil || d.writing {
		return
	}
	n := d.node()
	if n != nil && d.dataset == store.Str(n.Dataset["id"]) {
		return
	}
	if d.input.Peek() != d.original {
		d.reportGrid(errors.New("CONFLICT"))
		return
	}
	if n != nil && n.Dataset != nil {
		if r, c := store.GridIndex(n.Dataset, d.cell.row, d.cell.col); r >= 0 && c >= 0 {
			d.refresh()
			return
		}
		e.notify(e.h.prefs.T("gridMissingKey"))
	}
	d.cancel()
	e.sheet.Set(nil)
}
func (d *dataDock) close() {
	d.cancel()
	d.sheet.Set(nil)
	d.plane.Focus()
}
func (d *dataDock) reset(r, c int, extend bool) {
	n := d.node()
	if n == nil {
		return
	}
	d.cancel()
	d.r, d.c = max(0, min(r, d.rows-1)), max(0, min(c, d.cols-1))
	d.cell = gridAnchor{store.Str(store.GridRow(n.Dataset, d.r)["id"]), store.Str(store.GridColumn(n.Dataset, d.c)["id"])}
	if !extend {
		d.other = d.cell
	}
	d.original = store.GridString(store.GridValue(n.Dataset, d.r, d.c))
	d.input.Set(d.original)
	d.caption.Set(gridCellName(d.r, d.c))
	d.bad.Set(false)
	d.status.Set("")
	if store.GridReadOnly(store.GridColumn(n.Dataset, d.c)) || store.GridReadOnly(store.GridRow(n.Dataset, d.r)) {
		d.status.Set(d.h.prefs.T("gridReadOnly"))
	}
	d.startRow = max(0, min(max(0, d.r-1), max(d.startRow, d.r-4)))
	d.startCol = max(0, min(d.c, max(d.startCol, d.c-3)))
	if d.sheet.Peek() == d {
		d.repaint()
	}
}
func (d *dataDock) change() (O, O, error) {
	n := d.node()
	if n == nil || d.dataset != store.Str(n.Dataset["id"]) {
		return nil, nil, errors.New("CONFLICT")
	}
	if d.input.Peek() == d.original {
		return nil, n.Dataset, nil
	}
	v := d.input.Peek()
	if n.Kind == "chart" && d.r > 0 && strings.TrimSpace(v) != "" {
		x := cmp.Or(store.Str(n.Data["x"]), store.Str(store.GridColumn(n.Dataset, 0)["id"]))
		keys := store.List(n.Data["series"])
		numeric := (d.cell.col != x && (len(keys) == 0 || slices.Contains(keys, any(d.cell.col)))) || (d.cell.col == x && n.Data["chartType"] == "scatter")
		if numeric {
			if number, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
				return nil, nil, errors.New(d.h.prefs.T("INVALID_CELL"))
			}
		}
	}
	edit := d.cell.set(n.Dataset, v)
	if store.GridString(edit["expected"]) != d.original {
		return nil, nil, errors.New("CONFLICT")
	}
	data, err := store.EditGrid(n.Dataset, []any{edit})
	return edit, data, err
}
func (d *dataDock) reportGrid(err error) {
	if err == nil || err == errDataDialog {
		d.bad.Set(false)
		d.status.Set("")
		return
	}
	d.bad.Set(true)
	d.status.Set(d.caption.Peek() + " · " + d.h.fileError(err))
}
func (d *dataDock) preview() {
	if d.sheet.Peek() != d {
		return
	}
	n := d.node()
	edit, data, err := d.change()
	d.reportGrid(err)
	if err != nil {
		return
	} // retain the last valid draft
	if edit == nil {
		d.cancel()
		return
	}
	t := d.targetTools()
	if t == nil {
		return
	}
	d.previewer = t
	if n.Kind == "chart" {
		d.reportGrid(t.previewChart(n, n.Data, data))
	} else {
		t.previewNodes(func(node *stage.Node) { node.Dataset = data })
	}
}
func (d *dataDock) schedule() {
	if d.timer != nil {
		d.timer()
		d.timer = nil
	}
	if d.input.Peek() == d.original {
		d.cancel()
		d.reportGrid(nil)
		return
	}
	d.timer = d.ctx.After(36*time.Millisecond, func() { d.timer = nil; d.preview() })
}
func (d *dataDock) commit() error {
	if d == nil || d.writing || d.input.Peek() == d.original {
		return nil
	}
	edit, _, err := d.change()
	if err != nil {
		d.reportGrid(err)
		return err
	}
	if edit == nil {
		return nil
	}
	d.writing = true
	defer func() { d.writing = false }()
	err = d.gridEdit(d.node(), gridBatch{edits: []any{edit}})
	if err == nil {
		d.cancel()
		d.original = d.input.Peek()
	}
	d.reportGrid(err)
	return err
}
func (d *dataDock) selectIndex(r, c int, extend bool) {
	if err := d.commit(); err != nil {
		return
	}
	d.reset(r, c, extend)
	d.body.Repaint()
}
func (d *dataDock) region() stage.CellRange {
	n := d.node()
	if n == nil {
		return stage.CellRange{}
	}
	r, c := store.GridIndex(n.Dataset, d.other.row, d.other.col)
	if r < 0 || c < 0 {
		r, c = d.r, d.c
	}
	return stage.CellRange{R: min(d.r, r), C: min(d.c, c), LastR: max(d.r, r), LastC: max(d.c, c)}
}
func (d *dataDock) run(k string) {
	if k == "cancel" {
		d.reset(d.r, d.c, false)
		d.body.Repaint()
		return
	}
	if err := d.commit(); err != nil {
		return
	}
	n := d.node()
	if n == nil {
		return
	}
	a := d.region()
	switch k {
	case "close":
		d.close()
	case "commit":
		d.reset(d.r+1, d.c, false)
		d.body.Repaint()
	case "gridPaste":
		d.fail(d.pasteGrid(n, a.R, a.C, false))
	case "gridCopy":
		d.copyGrid(n, a)
	case "advanced":
		d.clearPart()
		d.editObject(n.ID)
	case "chartTranspose":
		d.fail(d.localData(n.ID, O{"data": store.With(n.Data, O{"transpose": n.Data["transpose"] != true})}))
	case "gridClearRange":
		d.fail(d.localData(n.ID, O{"data": store.With(n.Data, O{"filter": nil, "series": []any{}, "x": store.GridColumn(n.Dataset, 0)["id"]})}))
	case "gridRange":
		if a.LastC == a.C || a.LastR == 0 {
			d.reportGrid(errors.New(d.h.prefs.T("gridNeedRange")))
			return
		}
		var cols, rows []any
		for i := a.C + 1; i <= a.LastC; i++ {
			cols = append(cols, store.GridColumn(n.Dataset, i)["id"])
		}
		for i := max(a.R, 1); i <= a.LastR; i++ {
			rows = append(rows, store.GridRow(n.Dataset, i)["id"])
		}
		d.fail(d.localData(n.ID, O{"data": store.With(n.Data, O{"filter": rows, "series": cols, "x": store.GridColumn(n.Dataset, a.C)["id"]})}))
	default:
		d.fail(d.memberEdit(stage.TableGrid(n), d.r, d.c, k))
	}
}
func (d *dataDock) key(ev ui.KeyEvent) bool {
	shift := ev.Mods&ui.Shift != 0
	if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		switch ev.Key {
		case ui.KeyV:
			d.run("gridPaste")
			return true
		case ui.KeyC:
			d.run("gridCopy")
			return true
		}
	}
	r, c := d.r, d.c
	switch ev.Key {
	case ui.KeyUp:
		r--
	case ui.KeyDown:
		r++
	case ui.KeyLeft:
		c--
	case ui.KeyRight:
		c++
	case ui.KeyEnter, ui.KeyF2:
		d.field.Focus()
		return true
	case ui.KeyEscape:
		d.run("cancel")
		d.plane.Focus()
		return true
	default:
		return false
	}
	d.selectIndex(r, c, shift)
	return true
}

const (
	gridH    = float32(27)
	gridW    = float32(124)
	gridLead = float32(56)
)

func (d *dataDock) paint(p *ui.Painter, b ui.Rect) {
	n := d.node()
	if n == nil {
		return
	}
	palette := d.cv.Theme
	muted, ink, accent, stroke, fill := s.Hex(palette.Muted), s.Hex(palette.Text), s.Hex(palette.Accent), s.Hex(palette.Border), s.Hex(palette.Selected)
	p.Fill(b, s.Hex(palette.Background), 0)
	a := d.region()
	p.Clip(b, 0, func() {
		for i := 0; float32(i)*gridH < b.H; i++ {
			r := i
			if i > 0 {
				r += d.startRow
			}
			if r >= d.rows {
				break
			}
			y := b.Y + float32(i)*gridH
			block := ui.Rect{X: b.X, Y: y, W: gridLead, H: gridH}
			d.renderer.Label(p, block, fmt.Sprint(r+1), 11, 550, muted, "center")
			for c := d.startCol; c < d.cols; c++ {
				x := b.X + gridLead + gridW*float32(c-d.startCol)
				if x >= b.X+b.W {
					break
				}
				cell := ui.Rect{X: x, Y: y, W: gridW, H: gridH}
				if a.Contains(r, c) {
					p.Fill(cell, fill, 0)
				}
				weight := float32(400)
				val := store.GridString(store.GridValue(n.Dataset, r, c))
				if r == 0 {
					weight = 650
					val = strings.TrimSuffix(gridCellName(0, c), "1") + "  ·  " + val
				}
				if len(val) > 150 {
					rs := []rune(val)
					val = string(rs[:min(36, len(rs))]) + "…"
				}
				p.Line(x, y, x, y+gridH, 1, stroke)
				rect := ui.Rect{X: x + 7, Y: y + 2, W: gridW - 14, H: gridH - 4}
				p.Clip(rect, 0, func() {
					d.renderer.Label(p, ui.Rect{X: rect.X, Y: rect.Y, W: 1400, H: rect.H}, html.EscapeString(strings.ReplaceAll(val, "\n", " ↵ ")), 13, weight, ink, "left")
				})
				if d.r == r && d.c == c {
					p.Border(cell, accent, 1.5, 2)
				}
			}
			p.Line(b.X, y+gridH, b.X+b.W, y+gridH, 1, stroke)
		}
	})
}
func (e *nativeEditor) dataPanel() {
	ui.Dynamic(func() {
		d := e.sheet.Get()
		if d == nil || e.sort.Get() || e.h.shell.FocusMode.Get() {
			return
		}
		prefs := e.h.prefs
		t := prefs.T
		ui.Column().Style(prefs.Chrome(), s.Height(234), s.MaxHeight(s.Percent(43)), s.NoShrink(true), s.Align(s.Stretch), s.Padding(6, 10), s.Gap(4), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(centeredRow, s.Overflow(s.ScrollX)).Children(func() {
				ui.Dynamic(func() {
					ui.Text(d.source.Get()).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold), s.MaxWidth(215)).Tooltip(d.source.Get())
				})
				prefs.ToolMenu(t("gridMember"), e.targetTools().childTools("gridMember"), func(k string) { _, v, _ := strings.Cut(k, "="); d.run(v) })
				choices := []desktop.Choice{{ID: "gridCopy", Label: t("gridCopy")}, {ID: "gridPaste", Label: t("gridPaste")}, {ID: "advanced", Label: t("gridAdvanced")}}
				if n := d.node(); n != nil && n.Kind == "chart" {
					prefs.ToolKey(t("gridRange"), false, func() { d.run("gridRange") }).Tooltip(t("gridNeedRange"))
					prefs.ToolKey(t("chartTranspose"), false, func() { d.run("chartTranspose") })
					choices = append(choices, desktop.Choice{ID: "gridClearRange", Label: t("gridClearRange")})
				}
				prefs.ToolMenu(t("more"), choices, d.run)
				ui.Box().Style(fillRest)
				prefs.ToolIcon("closeWindow", t("close"), false, false, func() { d.run("close") })
			})
			ui.Row().Style(centeredRow).Children(func() {
				ui.Dynamic(func() {
					ui.Text(d.caption.Get()).Style(s.Width(gridLead), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold))
				})
				d.field = prefs.Field(t("gridValue"), d.input).OnSubmit(func() { d.run("commit") }).Style(fillRest)
				ui.Watch(d.input.Get, func(next, prev string) {
					if next != prev {
						d.schedule()
					}
				})
				prefs.ToolIcon("check", t("apply"), false, false, func() { d.run("commit") })
				prefs.ToolIcon("undo", t("cancel"), false, false, func() { d.run("cancel") })
				ui.Dynamic(func() {
					if text := d.status.Get(); text != "" {
						ink := s.Hex(e.cv.Theme.Muted)
						if d.bad.Get() {
							ink = s.Hex("#c65432")
							text = "!  " + text
						}
						ui.Text(text).Style(s.MaxWidth(238), s.SingleLine(true), s.FontSize(12), s.TextColor(ink)).Tooltip(text)
					}
				})
			})
			d.body = ui.Box().Style(fillRest, s.Width(s.Fill), s.Cursor(s.CursorPointer)).Focusable().FocusRing(false).Label(t("gridData")).Draw(d.paint).OnKey(d.key)
			d.body.OnScroll(func(ev ui.ScrollEvent) bool {
				dx, dy := ev.DX, ev.DY
				if ev.Mods&ui.Shift != 0 && dx == 0 {
					dx, dy = dy, 0
				}
				if dy != 0 {
					d.startRow = max(0, min(d.rows-2, d.startRow+int(math.Copysign(1, float64(dy)))))
				}
				if dx != 0 {
					d.startCol = max(0, min(d.cols-1, d.startCol+int(math.Copysign(1, float64(dx)))))
				}
				d.body.Repaint()
				return true
			}).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerCancel || ev.Kind == ui.PointerRelease {
					d.dragging = false
					return
				}
				if ev.Kind == ui.PointerPress {
					d.dragging = true
				}
				if !d.dragging || ev.Kind != ui.PointerPress && ev.Kind != ui.PointerMove {
					return
				}
				r, c := int(ev.Y/gridH), int((ev.X-gridLead)/gridW)+d.startCol
				if r > 0 {
					r += d.startRow
				}
				if c < 0 || c >= d.cols || r < 0 || r >= d.rows {
					return
				}
				if ev.Kind == ui.PointerPress {
					d.body.Focus()
					d.selectIndex(r, c, ev.Mods&ui.Shift != 0)
					if ev.Clicks >= 2 {
						d.field.Focus()
					}
				} else if ev.Kind == ui.PointerMove && (d.r != r || d.c != c) {
					d.selectIndex(r, c, true)
				}
			})
		})
	})
}
