package stage

import (
	"html"
	"runtime"
	"slices"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The shaping service owns glyph handles, not Frame IR. Its measurements
// retain source rune offsets (ligatures and bidi clusters need not be 1:1).
type Cluster struct {
	Start, End           int
	X, Baseline, Advance float32
	Glyph                uint32
	Font                 int
}
type Line struct {
	Start, End                    int
	X, Y, Width, Height, Baseline float32
	Glyphs                        []Cluster
}
type TextMetrics struct {
	Family                       string
	Width, Height                float32
	Fallback, Missing, Truncated bool
	Lines                        []Line
}
type layoutKey struct {
	text, family, align, vertical             string
	size, weight, line, letter, width, height float32
	italic, underline                         bool
}
type textLayout struct {
	metrics TextMetrics
	draw    func(*ui.Painter, float32, float32, s.Color)
}

func value(o store.O, k string, d float32) float32 { return float32(store.Num(o[k], float64(d))) }
func textKey(n *Node, w, h float32) layoutKey {
	st := n.Style
	align := store.Str(st["textAlign"])
	if align == "" && (n.Kind == "shape" || n.Kind == "edge") {
		align = "center"
	}
	family := strings.Trim(strings.TrimSpace(store.Str(st["fontFamily"])), "\"'")
	if family == "" || family == "system-ui" || family == "sans-serif" {
		family = ""
		if runtime.GOOS == "windows" {
			family = "Segoe UI"
		}
	}
	size := float32(26)
	raw := n.Text
	if n.Kind == "edge" {
		size = 19
	} else {
		raw = html.UnescapeString(raw)
	}
	return layoutKey{raw, family, align, store.Str(st["verticalAlign"]), value(st, "fontSize", size), value(st, "fontWeight", 400), value(st, "lineHeight", 1.2), value(st, "letterSpacing", 0), w, h, st["italic"] == true, st["underline"] == true}
}
func shape(k layoutKey) *textLayout {
	align := s.Start
	if k.align == "center" {
		align = s.Center
	} else if k.align == "right" || k.align == "end" {
		align = s.End
	}
	attrs := s.Of(s.Font(k.family), s.FontSize(k.size), s.FontWeight(s.Weight(k.weight)), s.TextAlign(align), s.LineHeight(k.line), s.Italic(k.italic), s.LetterSpacing(k.letter))
	src := ui.ShapeText(k.text, attrs, max(1, k.width))
	// ShapeText positions glyphs within their line. The element normally
	// positions lines in its box. A Painter is not an element. Place each
	// line explicitly without touching the shared system layout cache.
	layout := *src
	layout.Lines = slices.Clone(src.Lines)
	for i := range layout.Lines {
		line := &layout.Lines[i]
		want := float32(0)
		if align == s.Center {
			want = (k.width - line.Width) / 2
		} else if align == s.End {
			want = k.width - line.Width
		}
		if delta := want - line.X; delta != 0 {
			line.Glyphs = slices.Clone(line.Glyphs)
			for j := range line.Glyphs {
				line.Glyphs[j].X += delta
			}
			line.X = want
		}
	}
	l := &layout
	y := (k.height - l.Height) / 2
	if k.vertical == "top" {
		y = 0
	} else if k.vertical == "bottom" {
		y = k.height - l.Height
	}
	metrics := TextMetrics{Family: k.family, Width: l.Width, Height: l.Height, Truncated: l.Truncated}
	faces := map[any]int{}
	for _, line := range l.Lines {
		row := Line{Start: line.Start, End: line.End, X: line.X, Y: y + line.Y, Width: line.Width, Height: line.Height, Baseline: y + line.Baseline}
		for _, g := range line.Glyphs {
			if _, ok := faces[g.Font]; !ok {
				faces[g.Font] = len(faces)
			}
			if g.ID == 0 && g.Cluster >= 0 && g.Cluster < len(l.Runes) && !unicode.IsSpace(l.Runes[g.Cluster]) && !unicode.IsControl(l.Runes[g.Cluster]) {
				metrics.Missing = true
			}
			row.Glyphs = append(row.Glyphs, Cluster{g.Cluster, g.Cluster + g.Runes, g.X, g.Y + y, g.Advance, g.ID, faces[g.Font]})
		}
		metrics.Lines = append(metrics.Lines, row)
	}
	metrics.Fallback = len(faces) > 1
	return &textLayout{metrics: metrics, draw: func(p *ui.Painter, x, top float32, color s.Color) {
		p.Text(l, x, top+y, color)
		if k.underline {
			for _, line := range metrics.Lines {
				base := top + line.Baseline + k.size*.09
				p.Line(x+line.X, base, x+line.X+line.Width, base, max(1, k.size*.055), color)
			}
		}
	}}
}
func content(n *Node) ui.Rect {
	st := n.Style
	border := float32(0)
	if store.Str(st["border"]) != "" {
		border = value(st, "borderWidth", 2)
	}
	pad := value(st, "padding", 0)
	l, r := border+value(st, "paddingLeft", pad), border+value(st, "paddingRight", pad)
	t, b := border+value(st, "paddingTop", pad), border+value(st, "paddingBottom", pad)
	return ui.Rect{X: l, Y: t, W: max(1, n.Width-l-r), H: max(1, n.Height-t-b)}
}

func (r *Renderer) layout(n *Node, box ui.Rect) *textLayout {
	k := textKey(n, box.W, box.H)
	if row := r.layouts[k]; row != nil {
		return row
	}
	row := shape(k)
	if len(r.layouts) >= 1024 {
		clear(r.layouts)
	}
	r.layouts[k] = row
	return row
}
func (r *Renderer) Metrics(n *Node) TextMetrics {
	return r.layout(n, content(n)).metrics
}

func (r *Renderer) MeasuredText(n *Node) (string, TextMetrics, [4]float64) {
	rect := content(n)
	if n.Kind == "edge" {
		rect = ui.Rect{W: 4096, H: 100}
	}
	return textKey(n, rect.W, rect.H).text, r.layout(n, rect).metrics, [4]float64{float64(rect.X), float64(rect.Y), float64(n.Width - rect.W - rect.X), float64(n.Height - rect.H - rect.Y)}
}
