package stage

import (
	"cmp"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"html"
	"math"
	"slices"
	"strings"
)

// Indices include header row zero even when it is hidden. The grid is a
// pair of coordinate arrays, not a second copy of every cell in the source.
type TableLayout struct {
	Node                 *Node
	Box                  ui.Rect
	Notes                []LabelPart
	First, Rows, Columns int
	X, Y                 []float32
	Merges               []CellRange
}
type CellRange struct{ R, C, LastR, LastC int }

func (a CellRange) Contains(r, c int) bool {
	return r >= a.R && r <= a.LastR && c >= a.C && c <= a.LastC
}
func (a CellRange) Intersects(b CellRange) bool {
	return a.R <= b.LastR && a.C <= b.LastC && b.R <= a.LastR && b.C <= a.LastC
}
func (a CellRange) One() bool  { return a.R == a.LastR && a.C == a.LastC }
func (a CellRange) Count() int { return (a.LastR - a.R + 1) * (a.LastC - a.C + 1) }
func (a CellRange) Join(b CellRange) CellRange {
	return CellRange{min(a.R, b.R), min(a.C, b.C), max(a.LastR, b.LastR), max(a.LastC, b.LastC)}
}
func (g TableLayout) Region(a CellRange) ui.Rect {
	if a.R < g.First || a.C < 0 || a.LastR >= g.Rows || a.LastC >= g.Columns || a.LastR < a.R || a.LastC < a.C {
		return ui.Rect{}
	}
	return ui.Rect{X: g.X[a.C], Y: g.Y[a.R], W: g.X[a.LastC+1] - g.X[a.C], H: g.Y[a.LastR+1] - g.Y[a.R]}
}
func (g TableLayout) Span(r, c int) CellRange {
	for _, m := range g.Merges {
		if m.Contains(r, c) {
			return m
		}
	}
	return CellRange{r, c, r, c}
}
func (g TableLayout) Expand(a CellRange) CellRange {
	for {
		old := a
		for _, m := range g.Merges {
			if a.Intersects(m) {
				a = a.Join(m)
			}
		}
		if a == old {
			return a
		}
	}
}
func (g TableLayout) At(pt ui.Point) (int, int, bool) {
	if pt.X < g.Box.X || pt.X >= g.Box.X+g.Box.W || pt.Y < g.Box.Y || pt.Y >= g.Box.Y+g.Box.H || g.Columns == 0 || g.Rows <= g.First {
		return 0, 0, false
	}
	at := func(l []float32, v float32) int {
		j, _ := slices.BinarySearch(l, v)
		if j >= len(l) || l[j] != v {
			j--
		}
		return min(len(l)-2, max(0, j))
	}
	pos := g.Span(max(g.First, at(g.Y, pt.Y)), at(g.X, pt.X))
	return pos.R, pos.C, true
}
func TableStops(pos, length float32, n, first int, sizes []any) []float32 {
	result := make([]float32, n+1)
	free := 0
	assigned := float32(0)
	for i := first; i < n; i++ {
		if i < len(sizes) {
			result[i+1] = max(0, min(1e6, float32(store.Num(sizes[i], 0))))
		}
		if result[i+1] == 0 {
			free++
		} else {
			assigned += result[i+1]
		}
	}
	part := max(.01, (100-assigned)/float32(max(1, free)))
	factor := length / max(.00001, assigned+part*float32(free))
	for i := 0; i <= first && i <= n; i++ {
		result[i] = pos
	}
	for i := first; i < n; i++ {
		result[i+1] = result[i] + factor*cmp.Or(result[i+1], part)
	}
	result[n] = pos + length
	return result
}
func TableGrid(n *Node) TableLayout { b, _ := ImageBounds(n); return tableGrid(n, b) }
func tableGrid(n *Node, b ui.Rect) TableLayout {
	cfg := n.Data
	g := TableLayout{Node: n, Rows: len(store.List(n.Dataset["rows"])) + 1, Columns: len(store.List(n.Dataset["columns"]))}
	if cfg["header"] == false {
		g.First = 1
	}
	for _, key := range []string{"title", "source", "note"} {
		name := store.Str(cfg[key])
		if name == "" || cfg["show"+strings.ToUpper(key[:1])+key[1:]] == false {
			continue
		}
		size := value(n.Style, "fontSize", 24) * .8
		weight := 400.
		if key == "title" {
			size *= 1.4
			weight = 650
		}
		st := store.With(store.O{"fontSize": float64(size), "fontFamily": n.Style["fontFamily"], "textAlign": "left", "fontWeight": weight, "color": n.Style["color"]}, store.Obj(cfg[key+"Style"]))
		box := b
		box.H = min(b.H*.36, value(st, "fontSize", size)*1.6)
		if key == "title" {
			b.Y += box.H
		} else {
			box.Y += b.H - box.H
		}
		b.H -= box.H
		box.X += value(st, "dx", 0)
		box.Y += value(st, "dy", 0)
		raw := html.EscapeString(name)
		if st["plain"] == name && store.Str(st["rich"]) != "" {
			raw = store.Str(st["rich"])
		}
		g.Notes = append(g.Notes, LabelPart{key, raw, box, st, false})
	}
	g.Box = b
	g.X = TableStops(b.X, b.W, g.Columns, 0, store.List(cfg["widths"]))
	g.Y = TableStops(b.Y, b.H, g.Rows, g.First, store.List(cfg["heights"]))
	for _, raw := range store.List(cfg["merges"]) {
		m := store.Obj(raw)
		i, j := int(value(m, "row", 0)), int(value(m, "column", 0))
		a := CellRange{i, j, min(g.Rows-1, i+max(0, int(value(m, "rows", 1))-1)), min(g.Columns-1, j+max(0, int(value(m, "cols", 1))-1))}
		if i >= g.First && i < g.Rows && j >= 0 && j < g.Columns && !a.One() {
			g.Merges = append(g.Merges, a)
		}
	}
	return g
}
func (g TableLayout) Keys(r, c int) (any, string) {
	return store.GridRow(g.Node.Dataset, r)["id"], store.Str(store.GridColumn(g.Node.Dataset, c)["id"])
}
func (g TableLayout) Style(r, c int) store.O {
	row, col := g.Keys(r, c)
	return store.GridStyle(g.Node.Data, row, col)
}
func (g TableLayout) Label(r, c int) LabelPart {
	m := g.Span(r, c)
	return g.CellLabel(m, g.Style(m.R, m.C))
}

// Older slides deliberately displayed only the first cell of a merge.
func (g TableLayout) Combined(m CellRange) bool {
	for _, raw := range store.List(g.Node.Data["merges"]) {
		a := store.Obj(raw)
		if int(value(a, "row", 0)) == m.R && int(value(a, "column", 0)) == m.C {
			return a["combine"] == true
		}
	}
	return false
}
func (g TableLayout) CellLabel(m CellRange, st store.O) LabelPart {
	n := g.Node
	cfg := n.Data
	box := g.Region(m)
	text := store.GridLabel(store.GridValue(n.Dataset, m.R, m.C), st)
	if !m.One() && g.Combined(m) {
		parts := []string{}
		for i := m.R; i <= m.LastR; i++ {
			for j := m.C; j <= m.LastC; j++ {
				if t := store.GridLabel(store.GridValue(n.Dataset, i, j), g.Style(i, j)); t != "" {
					parts = append(parts, t)
				}
			}
		}
		text = strings.Join(parts, "\n")
	}
	raw := html.EscapeString(text)
	if st["plain"] == text && store.Str(st["rich"]) != "" {
		raw = store.Str(st["rich"])
	}
	size := value(st, "fontSize", value(n.Style, "fontSize", 24))
	weight := value(st, "fontWeight", value(n.Style, "fontWeight", 400))
	if m.R == 0 && st["fontWeight"] == nil || st["bold"] == true {
		weight = 650
	}
	if st["bold"] == false {
		weight = 400
	}
	px := max(0, value(st, "paddingX", value(cfg, "paddingX", size*.52)))
	py := max(0, value(st, "paddingY", value(cfg, "paddingY", size*.22)))
	box.X += px
	box.Y += py
	box.W -= 2 * px
	box.H -= 2 * py
	look := store.O{"fontSize": float64(size), "fontWeight": float64(weight), "textAlign": cmp.Or(store.Str(st["align"]), store.Str(n.Style["textAlign"]), "center"), "noWrap": st["wrap"] == false}
	for _, k := range []string{"color", "fontFamily", "lineHeight", "italic", "underline", "verticalAlign", "letterSpacing"} {
		if v := st[k]; v != nil {
			look[k] = v
		} else if n.Style[k] != nil {
			look[k] = n.Style[k]
		}
	}
	row, col := g.Keys(m.R, m.C)
	return LabelPart{cellKey(row, col), raw, box, look, false}
}
func cellKey(row any, col string) string { return store.CellKey(row, col) }
func (g TableLayout) Background(r, c int, st store.O) string {
	if st["bg"] != nil {
		return store.Str(st["bg"])
	}
	cfg := g.Node.Data
	if r == 0 && cfg["threeLine"] != true {
		return cmp.Or(store.Str(cfg["headerColor"]), "")
	}
	if r > 0 && (cfg["bandRows"] == true && r%2 == 0 || cfg["bandColumns"] == true && c%2 == 1) {
		return cmp.Or(store.Str(cfg["bandColor"]), "#7299d226")
	}
	return "transparent"
}

var TableSides = [4]string{"left", "right", "top", "bottom"}

type TableLine struct {
	Color, Pattern string
	Width          float32
	Fade           float32
}

func (g TableLayout) Border(r, c, side int, st store.O) TableLine {
	cfg := g.Node.Data
	b := TableLine{cmp.Or(store.Str(cfg["gridColor"]), store.Str(g.Node.Style["color"]), "#17223b"), "solid", .9, 1}
	if cfg["gridColor"] == nil {
		b.Fade = .42
	}
	if cfg["threeLine"] == true {
		b.Width, b.Fade = 0, 1
		if side == 2 && r == g.First || side == 3 && r == g.Rows-1 {
			b.Width = 2
		} else if side == 2 && r == 1 && g.First == 0 || side == 3 && r == 0 {
			b.Width = 1.4
		}
	}
	if cfg["noBorders"] == true {
		b.Width = 0
	}
	edge := store.Obj(store.Obj(st["edges"])[TableSides[side]])
	if edge != nil {
		b.Fade = 1
		b.Width = max(0, min(64, value(edge, "width", 1)))
		b.Color = cmp.Or(store.Str(edge["color"]), b.Color)
		b.Pattern = cmp.Or(store.Str(edge["pattern"]), "solid")
		if b.Pattern == "none" {
			b.Width = 0
		}
	}
	return b
}
func (b TableLine) draw(p *ui.Painter, x, y, length float32, horizontal bool, alpha float32) {
	if b.Width <= 0 || length <= 0 || alpha <= 0 {
		return
	}
	ink := colorOf(b.Color, "#17223b", alpha*b.Fade)
	dash := length
	if b.Pattern == "dash" {
		dash = max(4, b.Width*4)
	} else if b.Pattern == "dot" {
		dash = max(1.4, b.Width)
	}
	for start := float32(0); start < length; start += dash + max(dash*.5, 2) {
		end := min(length, start+dash)
		if horizontal {
			p.Line(x+start, y, x+end, y, b.Width, ink)
		} else {
			p.Line(x, y+start, x, y+end, b.Width, ink)
		}
	}
}
func (r *Renderer) table(p *ui.Painter, n *Node, b ui.Rect, cells map[string]*plotCells) {
	g := tableGrid(n, b)
	for _, part := range g.Notes {
		r.partLabel(p, n, part, n.Alpha)
	}
	if g.Rows <= g.First || g.Columns == 0 {
		return
	}
	cfg := n.Data
	cols := store.List(n.Dataset["columns"])
	ink := colorOf(n.Style["color"], "#17223b", n.Alpha)
	// The same column mask is shared by every row in this frame.
	var columnAlpha []float32
	for _, m := range n.Motion {
		if m["kind"] != "columns" {
			continue
		}
		if columnAlpha == nil {
			columnAlpha = make([]float32, len(cols))
			for j := range columnAlpha {
				columnAlpha[j] = 1
			}
		}
		for j, v := range cols {
			id := store.Str(store.Obj(v)["id"])
			if matchPart(m, j, id) {
				columnAlpha[j] *= orderedAlpha(m, j, len(cols), id)
			}
		}
	}
	// Draw shared edges after painting the right or lower neighbour.
	for i := g.First; i < g.Rows; i++ {
		id := store.GridRow(n.Dataset, i)["id"]
		rowAlpha := n.Alpha
		if i > 0 {
			rowAlpha *= itemAlpha(n, i-1, g.Rows-1, store.Str(id))
		}
		for j, v := range cols {
			m := g.Span(i, j)
			if m.R != i || m.C != j {
				continue
			}
			col := store.Obj(v)
			cid := store.Str(col["id"])
			a := rowAlpha
			if columnAlpha != nil {
				a *= columnAlpha[j]
			}
			var hi s.Color
			for _, motion := range n.Motion {
				switch motion["kind"] {
				case "rowHighlight":
					if i == 0 || !matchPart(motion, i-1, store.Str(id)) || motion["index"] == nil && motion["rowId"] == nil && i != 1 {
						continue
					}
					strength := value(motion, "r", 0)
					if motion["hold"] != true {
						strength = float32(math.Sin(math.Pi * float64(strength)))
					}
					hi = colorOf(motion["color"], "#ffd265", .46*strength)
				}
			}
			st := g.Style(i, j)
			cell := g.Region(m)
			if cells != nil {
				if pair := cells[store.Str(id)]; pair != nil {
					if cid == n.Plot.KeyID {
						pair.key = cell
					}
					if cid == n.Plot.ValueID {
						pair.value = cell
					}
				}
			}
			if a <= 0 {
				continue
			}
			bg := colorOf(g.Background(i, j, st), "transparent", a)
			if i == 0 && st["bg"] == nil && cfg["threeLine"] != true && cfg["headerColor"] == nil {
				bg = tint(ink, .07)
			}
			if i > 0 && slices.Contains(store.List(cfg["emphasis"]), id) {
				bg = s.RGBA(255, 199, 63, a*.28)
			}
			if bg.A > 0 {
				p.Fill(cell, bg, 0)
			}
			if hi.A > 0 {
				p.Fill(cell, tint(hi, a), 0)
			}
			if cell.W > 0 && cell.H > 0 {
				for side := 0; side < 4; side++ {
					if side == 1 && m.LastC < g.Columns-1 || side == 3 && m.LastR < g.Rows-1 {
						continue
					}
					edge := g.Border(i, j, side, st)
					if edge.Width <= 0 {
						continue
					}
					x, y, length := cell.X, cell.Y, cell.H
					if side >= 2 {
						length = cell.W
					}
					if side == 1 {
						x += cell.W
					}
					if side == 3 {
						y += cell.H
					}
					edge.draw(p, x, y, length, side >= 2, a)
				}
			}
			if cells[store.Str(id)] != nil && (cid == n.Plot.KeyID || cid == n.Plot.ValueID) {
				continue
			}
			if cell.W < 1 || cell.H < 1 {
				continue
			}
			label := g.CellLabel(m, st)
			if first, more, ok := strings.Cut(label.Raw, "\n"); ok && st["secondarySize"] != nil && n.EditKey != label.Key && st["rich"] == nil {
				size := value(label.Style, "fontSize", 24)
				cap := label.Box
				cap.H *= .54
				clr := colorOf(label.Style["color"], "#17223b", a)
				align := store.Str(label.Style["textAlign"])
				r.Label(p, cap, first, size, value(label.Style, "fontWeight", 400), clr, align)
				cap.Y += cap.H
				cap.H = label.Box.H - cap.H
				if st["secondaryColor"] != nil {
					clr = colorOf(st["secondaryColor"], "#8493a5", a)
				}
				r.Label(p, cap, more, value(st, "secondarySize", size*.84), 400, clr, align)
			} else if label.Raw != "" || n.EditKey == label.Key {
				r.partLabel(p, n, label, a)
			}
		}
	}

}
