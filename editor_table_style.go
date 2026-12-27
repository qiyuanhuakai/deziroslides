package main

import (
	"cmp"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"maps"
	"math"
	"slices"
	"strings"
)

func styleDelta(old, patch O) O { return store.CellStyleDelta(old, patch) }
func nestedStyles(src O, key string) (O, O) {
	rows := maps.Clone(store.Obj(src[key]))
	if rows == nil {
		rows = O{}
	}
	return store.With(src, O{key: rows}), rows
}
func cellStyles(g stage.TableLayout, sel *tableChoice, patch O, expand bool) O {
	cfg := g.Node.Data
	if sel == nil || sel.scope == "table" {
		return store.With(cfg, O{"cellStyle": styleDelta(store.Obj(cfg["cellStyle"]), patch)})
	}
	if sel.scope == "header" {
		return store.With(cfg, O{"headerStyle": styleDelta(store.Obj(cfg["headerStyle"]), patch)})
	}
	if sel.scope == "column" || sel.scope == "row" {
		key, id := "columnStyles", sel.anchor.col
		if sel.scope == "row" {
			key, id = "rowStyles", sel.anchor.row
		}
		out, m := nestedStyles(cfg, key)
		m[id] = styleDelta(store.Obj(m[id]), patch)
		return out
	}
	a, ok := sel.area(g)
	if !ok {
		return nil
	}
	if !expand {
		a.LastR = a.R
		a.LastC = a.C
	}
	out, m := nestedStyles(cfg, "cellStyles")
	for r := a.R; r <= a.LastR; r++ {
		for c := a.C; c <= a.LastC; c++ {
			row, col := g.Keys(r, c)
			key := store.CellKey(row, col)
			m[key] = styleDelta(store.Obj(m[key]), patch)
		}
	}
	return out
}

func (t *contextTarget) cellStyleTool(k, v string) bool {
	if k == "fontFamily" && v == "" || k == "fontSize" && v == "" {
		return false
	}
	vals := t.partStyle(k, v)
	if len(vals) == 0 {
		return false
	}
	g := stage.TableGrid(t.frame.ByID(t.id))
	sel := t.activeCell()
	if a, ok := sel.area(g); !ok || a.Count() > 50000 && sel != nil && sel.scope == "cell" {
		t.notify(t.T("LIMIT_EXCEEDED"))
		return true
	}
	t.fail(t.localData(t.id, O{"data": cellStyles(g, sel, vals, true)}))
	return true
}

func tableMerge(g stage.TableLayout, a stage.CellRange, split bool) (O, error) {
	var merges []any
	for _, raw := range store.List(g.Node.Data["merges"]) {
		rec := store.Obj(raw)
		m := g.Span(int(store.Num(rec["row"], 0)), int(store.Num(rec["column"], 0)))
		if !m.Intersects(a) {
			merges = append(merges, raw)
		}
	}
	if !split {
		if a.One() || a.R == 0 && a.LastR != 0 {
			return nil, errors.New("INVALID_GRID_MERGE")
		}
		merges = append(merges, O{"row": a.R, "column": a.C, "rows": a.LastR - a.R + 1, "cols": a.LastC - a.C + 1, "combine": true})
	}
	if merges == nil {
		merges = []any{}
	}
	return store.With(g.Node.Data, O{"merges": merges}), nil
}

// Mirror shared edges onto both cells so deleting or hiding a neighbour
// keeps the selected rule. The painter emits each interior segment once.
func tableBorders(g stage.TableLayout, a stage.CellRange, which string, edge O) O {
	cfg, styles := nestedStyles(g.Node.Data, "cellStyles")
	put := func(r, c, side int) {
		if r < g.First || c < 0 || r >= g.Rows || c >= g.Columns {
			return
		}
		m := g.Span(r, c)
		row, col := g.Keys(m.R, m.C)
		key := store.CellKey(row, col)
		cell, edges := nestedStyles(store.Obj(styles[key]), "edges")
		edges[stage.TableSides[side]] = edge
		styles[key] = cell
	}
	for r := a.R; r <= a.LastR; r++ {
		for c := a.C; c <= a.LastC; c++ {
			for side, offset := range [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
				y, x := r+offset[0], c+offset[1]
				inside := a.Contains(y, x)
				if inside && (side == 0 || side == 2 || g.Span(r, c).Contains(y, x)) {
					continue
				}
				if which == "all" || which == "clear" || inside && which == "inside" || !inside && (which == "outside" || stage.TableSides[side] == which) {
					put(r, c, side)
					put(y, x, side^1)
				}
			}
		}
	}
	return cfg
}

func (t *contextTarget) tableTool(k, v string) bool {
	n := t.frame.ByID(t.id)
	if n == nil || n.Kind != "table" {
		return false
	}
	g := stage.TableGrid(n)
	sel := t.activeCell()
	a, ok := sel.area(g)
	if !ok {
		t.clearPart()
		return true
	}
	var data O
	var err error
	switch k {
	case "gridCell":
		t.selectCell(g, a.R, a.C, "cell")
		return true
	case "gridPaste":
		t.fail(t.pasteGrid(n, a.R, a.C, v == "values"))
		return true
	case "gridCopy":
		t.copyGrid(n, a)
		return true
	case "gridStyle":
		patch := O{"noBorders": false, "threeLine": false, "bandRows": false, "bandColumns": false, "headerColor": nil, "gridColor": nil}
		switch v {
		case "threeLine", "bandRows", "bandColumns", "noBorders":
			patch[v] = true
		case "theme":
			patch["headerColor"] = "#4386ef38"
			patch["gridColor"] = "#7d9db880"
			patch["bandRows"] = true
		}
		data = store.With(n.Data, patch)
	case "gridHeader":
		data = store.With(n.Data, O{"header": n.Data["header"] == false})
	case "gridLayout":
		data = store.With(n.Data, O{"fixed": v == "fixed"})
	case "gridMerge", "gridSplit":
		data, err = tableMerge(g, a, k == "gridSplit")
	case "gridMember":
		r, c := a.R, a.C
		if sel != nil {
			r, c = sel.anchor.index(g)
		}
		err = t.memberEdit(g, r, c, v)
		if err == nil && strings.HasPrefix(v, "delete") {
			t.clearPart()
		}
		t.fail(err)
		return true
	case "gridSize":
		axis, start, end := "widths", a.C, a.LastC
		if strings.HasSuffix(v, "Row") {
			axis, start, end = "heights", a.R, a.LastR
		}
		if strings.HasPrefix(v, "fit") {
			err = t.fitGrid(g, axis, start, end)
		} else {
			sizes, first := tableSizes(g, axis)
			if start == end {
				start = first
				end = len(sizes) - 1
			}
			var sum float32
			for _, x := range sizes[start : end+1] {
				sum += x
			}
			for i := start; i <= end; i++ {
				sizes[i] = sum / float32(end-start+1)
			}
			data = gridDimensions(g, axis, sizes)
		}
	case "gridNote":
		t.tableNote(n, v, nil)
		return true
	case "gridNumber", "gridBorders":
		t.tableOptions(k, g, a)
		return true
	case "gridWrap":
		data = cellStyles(g, sel, O{"wrap": g.Style(a.R, a.C)["wrap"] == false}, true)
	case "gridReset":
		data = store.With(n.Data, O{})
		if sel == nil || sel.scope == "table" {
			for _, key := range []string{"cellStyle", "cellStyles", "rowStyles", "columnStyles", "headerStyle"} {
				delete(data, key)
			}
		} else {
			data = cellStyles(g, sel, O{"fontFamily": nil, "bold": nil, "fontWeight": nil, "fontSize": nil, "color": nil, "bg": nil, "italic": nil, "underline": nil, "edges": nil, "align": nil, "verticalAlign": nil, "precision": nil, "unit": nil, "percent": nil, "wrap": nil, "rich": nil, "plain": nil, "paddingX": nil, "paddingY": nil}, true)
		}
	default:
		return false
	}
	if err == nil && data != nil {
		err = t.localData(n.ID, O{"data": data})
	}
	t.fail(err)
	return true
}
func (e *nativeEditor) memberEdit(g stage.TableLayout, r, c int, action string) error {
	isCol := strings.HasSuffix(action, "Column")
	axis := "row"
	if isCol {
		axis = "column"
	}
	row, col := g.Keys(r, c)
	edit := O{"column_id": col, "row_id": row}
	item := gridBatch{edits: []any{edit}}
	switch {
	case strings.HasPrefix(action, "add"):
		edit["kind"] = "insert_" + axis
	case strings.HasPrefix(action, "delete"):
		edit["kind"] = "delete_" + axis
		item.confirm = true
		item.summary = fmt.Sprintf(e.h.prefs.T("gridWillDelete"), cmp.Or(map[bool]string{true: col}[isCol], store.Str(row)))
	case strings.HasPrefix(action, "next"), strings.HasPrefix(action, "prev"):
		d := 1
		if strings.HasPrefix(action, "prev") {
			d = -1
		}
		if isCol {
			edit["to_id"] = store.GridColumn(g.Node.Dataset, c+d)["id"]
		} else {
			edit["to_id"] = store.GridRow(g.Node.Dataset, r+d)["id"]
		}
		if edit["to_id"] == nil {
			return nil
		}
		edit["kind"] = "move_" + axis
	default:
		return errors.New("INVALID_COMMAND")
	}
	return e.gridEdit(g.Node, item)
}
func (t *contextTarget) tableOptions(key string, g stage.TableLayout, a stage.CellRange) {
	d := t.newDialog(key, 438)
	st := g.Style(a.R, a.C)
	var where, pattern, weight, color, x, y, precision, unit *inputValue
	var percent *ui.Signal[bool]
	d.build = func() {
		d.hint(d.T("gridPrecedence"))
		d.hint(gridCellName(a.R, a.C) + " – " + gridCellName(a.LastR, a.LastC))
		if key == "gridBorders" {
			where = d.selectEnum("gridBorderPlace", "all", "all=gridAll outside=gridOutside inside=gridInside top=alignTop bottom=alignBottom left=alignLeft right=alignRight clear=gridErase")
			d.pair(func() { pattern = d.selectEnum("gridLine", "solid", "solid=gridSolid dash=gridDash dot=gridDot") }, func() { weight = d.num("lineWeight", 1) })
			color = d.field("color", cmp.Or(store.Str(g.Node.Data["gridColor"]), "#8190A7"))
			return
		}
		d.pair(func() { precision = d.num("gridPrecision", store.Num(st["precision"], -1)) }, func() { unit = d.field("gridUnit", store.Str(st["unit"])) })
		percent = d.flag("gridPercent", st["percent"] == true)
		size := store.Num(st["fontSize"], store.Num(g.Node.Style["fontSize"], 24))
		d.pair(func() { x = d.num("gridPadX", store.Num(st["paddingX"], store.Num(g.Node.Data["paddingX"], size*.52))) }, func() { y = d.num("gridPadY", store.Num(st["paddingY"], store.Num(g.Node.Data["paddingY"], size*.22))) })
	}
	d.apply = func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		var data O
		if key == "gridBorders" {
			if a.Count() > 50000 {
				return errors.New("LIMIT_EXCEEDED")
			}
			w, err := numberField(weight, 0, 64)
			if err != nil {
				return err
			}
			if _, err = s.ParseHex(color.Peek()); err != nil {
				return err
			}
			if where.Peek() == "clear" {
				w = 0
			}
			data = tableBorders(g, a, where.Peek(), O{"pattern": pattern.Peek(), "width": w, "color": color.Peek()})
		} else {
			i, err := d.integer(precision, -1, 12)
			if err != nil {
				return err
			}
			dx, err := numberField(x, 0, 1000)
			if err != nil {
				return err
			}
			dy, err := numberField(y, 0, 1000)
			if err != nil {
				return err
			}
			st := O{"precision": i, "unit": unit.Peek(), "percent": percent.Peek(), "paddingX": dx, "paddingY": dy}
			data = cellStyles(g, t.activeCell(), st, true)
		}
		return t.localData(g.Node.ID, O{"data": data})
	}
	d.show()
}
func tableSizes(g stage.TableLayout, axis string) ([]float32, int) {
	raw, first := g.X, 0
	if axis == "heights" {
		raw, first = g.Y, g.First
	}
	out := make([]float32, len(raw)-1)
	for i := first; i < len(out); i++ {
		out[i] = raw[i+1] - raw[i]
	}
	return out, first
}
func gridDimensions(g stage.TableLayout, axis string, sizes []float32) O {
	out := make([]any, len(sizes))
	total := float32(0)
	for _, v := range sizes {
		total += v
	}
	for i, v := range sizes {
		out[i] = roundCoord(100 * float64(v/max(.0001, total)))
	}
	return store.With(g.Node.Data, O{axis: out})
}
func (e *nativeEditor) startGridResize(g stage.TableLayout, pt ui.Point, axis string, j int, cur s.CursorShape) {
	sizes, _ := tableSizes(g, axis)
	orig := slices.Clone(sizes)
	t := e.targetTools()
	t.toolDrag(true)
	cancel := func() { t.endPreview(); e.hint.Set("") }
	e.newPartDrag(func(ev ui.PointerEvent) error {
		now := partPoint(g.Node, e.tr(), ev.X, ev.Y)
		diff := now.X - pt.X
		if axis == "heights" {
			diff = now.Y - pt.Y
		}
		floor := min(6, orig[j]*.5, orig[j+1]*.5)
		diff = max(floor-orig[j], min(orig[j+1]-floor, diff))
		sizes[j] = orig[j] + diff
		sizes[j+1] = orig[j+1] - diff
		cfg := gridDimensions(g, axis, sizes)
		if ev.Kind == ui.PointerRelease {
			cancel()
			if math.Abs(float64(diff)) < .05 {
				return nil
			}
			return e.localData(g.Node.ID, O{"data": cfg})
		}
		e.hint.Set(fmt.Sprintf("%.1f px  │  %.1f px", sizes[j], sizes[j+1]))
		t.previewNodes(func(n *stage.Node) { n.Data = cfg })
		return nil
	}, cancel, cur)
}
func (e *nativeEditor) fitGrid(g stage.TableLayout, axis string, start, end int) error {
	if (end-start+1)*map[bool]int{true: g.Columns, false: g.Rows}[axis == "heights"] > 50000 {
		return errors.New("LIMIT_EXCEEDED")
	}
	sizes, first := tableSizes(g, axis)
	var delta float32
	fixed := g.Node.Data["fixed"] == true
	for i := start; i <= end; i++ {
		length := float32(12)
		n := g.Rows
		from := g.First
		if axis == "heights" {
			n = g.Columns
			from = 0
		}
		for j := from; j < n; j++ {
			r, c := j, i
			if axis == "heights" {
				r, c = i, j
			}
			m := g.Span(r, c)
			if m.R != r || m.C != c {
				continue
			}
			l := g.Label(r, c)
			box := g.Region(m)
			node := l.Node()
			if axis == "widths" {
				l.Style["noWrap"] = true
				node.Width = 100000
			}
			met := e.renderer.Metrics(&node)
			if axis == "widths" {
				length = max(length, (met.Width+box.W-l.Box.W+2)/float32(m.LastC-m.C+1))
			} else {
				length = max(length, (met.Height+box.H-l.Box.H+2)/float32(m.LastR-m.R+1))
			}
		}
		delta += length - sizes[i]
		sizes[i] = length
	}
	patch := O{"data": gridDimensions(g, axis, sizes)}
	if !fixed {
		if axis == "widths" {
			patch["w"] = max(10, float64(g.Node.Width+delta))
		} else {
			patch["h"] = max(10, float64(g.Node.Height+delta))
		}
	} else if start == first && end == len(sizes)-1 && delta > 1 {
		e.notify(e.h.prefs.T("gridTight"))
	}
	return e.localData(g.Node.ID, patch)
}
