package stage

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strconv"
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
	Scale                        float32 `json:"-"`
	Family                       string
	Width, Height                float32
	Fallback, Missing, Truncated bool
	Lines                        []Line
}
type layoutKey struct {
	text, family, align, vertical             string
	size, weight, line, letter, width, height float32
	italic, underline                         bool
	kind, language, marked                    string
	numbers, fit                              bool
	ratio                                     float32
}
type textLayout struct {
	parts   []paragraphPart
	text    string
	metrics TextMetrics
	bounds  func(int, int) []ui.Rect
	draw    func(*ui.Painter, float32, float32, s.Color)
}

func value(o store.O, k string, d float32) float32 { return float32(store.Num(o[k], float64(d))) }

// FontWeight also accepts the CSS names and numeric strings used by older decks.
func FontWeight(style store.O) int {
	raw := style["fontWeight"]
	weight := int(store.Num(raw, 400))
	if str := store.Str(raw); str != "" {
		switch strings.ToLower(strings.TrimSpace(str)) {
		case "bold", "bolder":
			return 700
		case "normal":
			return 400
		default:
			if n, err := strconv.Atoi(strings.TrimSpace(str)); err == nil {
				weight = n
			}
		}
	}
	return max(1, min(1000, weight))
}

func textKey(n *Node, w, h float32) layoutKey {
	st := n.Style
	align := store.Str(st["textAlign"])
	if align == "" && (n.Kind == "shape" || n.Kind == "edge") {
		align = "center"
	}
	family := fontName(store.Str(st["fontFamily"]))
	if family == "" || family == "system-ui" || family == "sans-serif" {
		family = ""
		if runtime.GOOS == "windows" {
			family = "Segoe UI"
		}
	}
	size := float32(26)
	raw := n.Text
	kind := n.Kind
	if n.Kind == "edge" {
		size = 19
	}
	if n.SourceText != "" {
		raw = n.SourceText
	}
	code := ""
	if n.CodeLines != nil {
		if v, ok := n.CodeLines.(string); ok {
			code = v
		} else {
			b, _ := json.Marshal(n.CodeLines)
			code = strings.Trim(fmt.Sprint(string(b)), "[]")
		}
	}
	if kind != "code" && kind != "markdown" && (kind == "edge" || !strings.ContainsAny(raw, "<&")) {
		kind = ""
	}
	return layoutKey{text: raw, family: family, align: align, vertical: store.Str(st["verticalAlign"]), size: max(.1, min(2048, value(st, "fontSize", size))), weight: float32(FontWeight(st)), line: value(st, "lineHeight", 1.2), letter: value(st, "letterSpacing", 0), width: w, height: h, italic: st["italic"] == true, underline: st["underline"] == true, kind: kind, language: n.Language, marked: code, numbers: n.Data["numbers"] != false, fit: n.AutoFit, ratio: 1}
}
func shape(k layoutKey) *textLayout {
	align := s.Start
	if k.align == "center" {
		align = s.Center
	} else if k.align == "right" || k.align == "end" {
		align = s.End
	}
	attrs := s.Of(s.Font(k.family), s.FontSize(k.size), s.FontWeight(s.Weight(k.weight)), s.TextAlign(align), s.LineHeight(k.line), s.Italic(k.italic), s.LetterSpacing(k.letter))
	var spans []ui.Span
	plain := k.text
	if k.kind != "" {
		spans, plain = spanRows(k)
	}
	src := ui.ShapeRichText(spans, attrs, max(1, k.width))
	if len(spans) == 0 {
		src = ui.ShapeText(plain, attrs, max(1, k.width))
	}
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
	metrics := TextMetrics{Scale: k.ratio, Family: k.family, Width: l.Width, Height: l.Height, Truncated: l.Truncated}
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
	return &textLayout{text: plain, metrics: metrics, bounds: func(start, end int) []ui.Rect {
		var out []ui.Rect
		for _, q := range l.Selection(start, end) {
			out = append(out, ui.Rect{X: q.X, Y: q.Y + y, W: q.W, H: q.H})
		}
		return out
	}, draw: func(p *ui.Painter, x, top float32, color s.Color) {
		if len(spans) > 0 {
			p.TextSpans(l, spans, x, top+y, color)
		} else {
			p.Text(l, x, top+y, color)
		}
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
	if name := r.fonts[k.family]; name != "" {
		k.family = name
	}
	if row := r.layouts[k]; row != nil {
		return row
	}
	row := shape(k)
	if k.fit && (row.metrics.Height > k.height+.2 || row.metrics.Width > k.width+.2) {
		lo, hi := float32(.25), float32(1)
		for i := 0; i < 7; i++ {
			v := k
			ratio := (lo + hi) * .5
			if i == 0 {
				ratio = lo
			}
			v.ratio = ratio
			v.size *= ratio
			next := shape(v)
			if next.metrics.Height > k.height+.2 || next.metrics.Width > k.width+.2 {
				if i == 0 {
					row = next
					break
				}
				hi = ratio
			} else {
				row = next
				lo = ratio
			}
		}
	}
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
	row := r.layout(n, rect)
	return row.text, row.metrics, [4]float64{float64(rect.X), float64(rect.Y), float64(n.Width - rect.W - rect.X), float64(n.Height - rect.H - rect.Y)}
}
