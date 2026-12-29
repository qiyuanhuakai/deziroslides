package stage

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// TextGeometry holds a reference to the exact positioned glyphs used by Paint.
// All points are object-local. Source positions omit generated list markers.
type TextGeometry struct {
	shaped              *ui.TextLayout
	left, top, fallback float32
	sourceLen           int
	prefixes            []textPrefix
}
type textPrefix struct{ start, extra int }

func (r *Renderer) TextGeometry(n *Node, source string) TextGeometry {
	b := content(n)
	row := r.layout(n, b)
	g := TextGeometry{shaped: row.shaped, left: b.X, top: b.Y + row.top, fallback: value(n.Style, "fontSize", 26) * row.metrics.Scale, sourceLen: utf8.RuneCountInString(source)}
	if row.text != source && len(row.shaped.Runes) > g.sourceLen {
		text := strings.Split(row.text, "\n")
		offset := 0
		for i, s := range strings.Split(source, "\n") {
			if i >= len(text) {
				break
			}
			count := utf8.RuneCountInString(s)
			extra := utf8.RuneCountInString(text[i]) - count
			if extra > 0 && strings.HasSuffix(text[i], s) {
				g.prefixes = append(g.prefixes, textPrefix{offset, extra})
			}
			offset += count + 1
		}
	}
	return g
}
func (g TextGeometry) glyph(i int) int {
	j := max(0, min(g.sourceLen, i))
	for _, m := range g.prefixes {
		if i < m.start {
			break
		}
		j += m.extra
	}
	return j
}
func (g TextGeometry) index(j int) int {
	for _, m := range g.prefixes {
		if j <= m.start {
			break
		}
		j = max(m.start, j-m.extra)
	}
	return max(0, min(g.sourceLen, j))
}
func (g TextGeometry) At(x, y float32) int {
	if g.shaped == nil {
		return 0
	}
	return g.index(g.shaped.IndexAt(x-g.left, y-g.top))
}
func (g TextGeometry) Caret(i int) ui.Rect {
	if g.shaped == nil {
		return ui.Rect{}
	}
	x, y, h := g.shaped.Caret(g.glyph(i))
	if h <= 0 {
		h = max(1, g.fallback*1.2)
	}
	return ui.Rect{X: g.left + x, Y: g.top + y, W: 1, H: h}
}
func (g TextGeometry) Span(a, b int) []ui.Rect {
	if g.shaped == nil || a == b {
		return nil
	}
	var out []ui.Rect
	// One layout contains the entire text box, including its internal
	// newlines. SelectionVisual's final argument extends a selection
	// beyond the paragraph, discarding the supplied end when true.
	for _, q := range g.shaped.SelectionVisual(g.glyph(min(a, b)), g.glyph(max(a, b)), false) {
		out = append(out, ui.Rect{X: g.left + q.X, Y: g.top + q.Y, W: q.W, H: q.H})
	}
	return out
}
func (g TextGeometry) Boundary(i, dir int) int {
	if g.shaped == nil {
		return 0
	}
	j := g.glyph(i)
	if dir < 0 {
		for j > 0 {
			j = g.shaped.PreviousBoundary(j)
			if k := g.index(j); k < i {
				return k
			}
		}
		return 0
	}
	return g.index(g.shaped.NextBoundary(j))
}
func (g TextGeometry) Visual(i, dir int) int {
	if g.shaped == nil {
		return 0
	}
	j := g.shaped.MoveCaret(ui.TextCaretPosition{Index: g.glyph(i)}, dir)
	k := g.index(j.Index)
	if k == i && j.Index != g.glyph(i) {
		return g.Boundary(i, dir)
	}
	return k
}
func (g TextGeometry) Line(i int) (int, int) {
	if g.shaped == nil || len(g.shaped.Lines) == 0 {
		return 0, 0
	}
	l := g.shaped.Lines[g.shaped.LineAt(g.glyph(i))]
	return g.index(l.Start), g.index(l.End)
}
