package stage

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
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
	InlineMath                   bool `json:"inlineMath,omitempty"`
	Lines                        []Line
}
type layoutKey struct {
	text, family, align, vertical             string
	size, weight, line, letter, width, height float32
	italic, underline                         bool
	kind, language, marked, codeTheme         string
	numbers, fit, nowrap, inlineMath, typst   bool
	minSize, paragraphGap, tabSize            float32
	ratio                                     float32
}
type textLayout struct {
	shaped  *ui.TextLayout
	top     float32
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
	if n.Kind == "code" && (family == "" || family == "system-ui" || family == "sans-serif") {
		family = "monospace"
	}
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
	if n.TimeFields {
		raw = store.FormatTimeFields(raw, time.Now())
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
	return layoutKey{text: raw, typst: st["mathSyntax"] == "typst", inlineMath: !n.EditingSource && (n.Kind == "text" || n.Kind == "shape" || n.Kind == "markdown") && strings.Contains(raw, "$"), family: family, align: align, vertical: store.Str(st["verticalAlign"]), size: max(.1, min(2048, value(st, "fontSize", size))), weight: float32(FontWeight(st)), line: value(st, "lineHeight", 1.2), letter: value(st, "letterSpacing", 0), width: w, height: h, italic: st["italic"] == true, underline: st["underline"] == true, kind: kind, language: n.Language, codeTheme: store.Str(st["codeTheme"]), marked: code, numbers: n.Data["numbers"] != false, fit: st["boxMode"] == "shrink" || n.AutoFit && store.Str(st["boxMode"]) == "", nowrap: st["boxMode"] == "grow" || st["noWrap"] == true, tabSize: value(st, "tabSize", 0), minSize: value(st, "minFontSize", 0), paragraphGap: max(0, value(st, "paragraphGap", 0)), ratio: 1}
}
func shapeLine(p *ui.Painter, raw string, look s.Attr, width float32) *ui.TextLayout {
	if p != nil {
		return p.ShapeText(raw, look, width)
	}
	return ui.ShapeText(raw, look, width)
}

func shape(k layoutKey, painter *ui.Painter) *textLayout {
	align := s.Start
	if k.align == "center" {
		align = s.Center
	} else if k.align == "right" || k.align == "end" {
		align = s.End
	}
	attrs := s.Of(s.Font(k.family), s.FontSize(k.size), s.FontWeight(s.Weight(k.weight)), s.TextAlign(align), s.LineHeight(k.line), s.Italic(k.italic), s.LetterSpacing(k.letter))
	if k.tabSize > 0 {
		attrs = s.Of(attrs, s.TabSize(k.tabSize))
	}
	var spans []ui.Span
	plain := k.text
	var formulas *mathRuns
	if k.inlineMath {
		formulas = &mathRuns{typst: k.typst}
	}
	if k.kind != "" || formulas != nil {
		spans, plain = spanRows(k, formulas, painter)
	}
	width := max(1, k.width)
	if k.nowrap {
		width = 0
	}
	var src *ui.TextLayout
	if len(spans) == 0 {
		src = shapeLine(painter, plain, attrs, width)
	} else if painter != nil {
		src = painter.ShapeRichText(spans, attrs, width)
	} else {
		src = ui.ShapeRichText(spans, attrs, width)
	}
	// ShapeText positions glyphs within their line. The element normally
	// positions lines in its box. A Painter is not an element. Place each
	// line explicitly without touching the shared system layout cache.
	layout := *src
	layout.Lines = slices.Clone(src.Lines)
	gap := float32(0)
	for i := range layout.Lines {
		line := &layout.Lines[i]
		if i > 0 && k.paragraphGap > 0 && line.Start > 0 && line.Start <= len(layout.Runes) && layout.Runes[line.Start-1] == '\n' {
			gap += k.paragraphGap
		}
		if gap > 0 {
			line.Y += gap
			line.Baseline += gap
			line.Glyphs = slices.Clone(line.Glyphs)
			for j := range line.Glyphs {
				line.Glyphs[j].Y += gap
			}
		}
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
	layout.Height += gap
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
			if g.Object && formulas != nil {
				if item, ok := formulas.runs[g.Cluster]; ok {
					item.at = ui.Point{X: g.X, Y: g.Y}
					formulas.draw = append(formulas.draw, item)
					metrics.InlineMath = true
				}
			}
			if !g.Object && g.ID == 0 && g.Cluster >= 0 && g.Cluster < len(l.Runes) && !unicode.IsSpace(l.Runes[g.Cluster]) && !unicode.IsControl(l.Runes[g.Cluster]) {
				metrics.Missing = true
			}
			row.Glyphs = append(row.Glyphs, Cluster{g.Cluster, g.Cluster + g.Runes, g.X, g.Y + y, g.Advance, g.ID, faces[g.Font]})
		}
		metrics.Lines = append(metrics.Lines, row)
	}
	metrics.Fallback = len(faces) > 1
	return &textLayout{shaped: l, top: y, text: plain, metrics: metrics, bounds: func(start, end int) []ui.Rect {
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
		if formulas != nil {
			formulas.paint(p, x, top+y, color)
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
	if g := n.Geometry; g != nil {
		q := g.Insets
		l += q[0]
		t += q[1]
		r += q[2]
		b += q[3]
	}
	return ui.Rect{X: l, Y: t, W: max(1, n.Width-l-r), H: max(1, n.Height-t-b)}
}

// A live keystroke, resize, or swatch should not fill the shared LRU with
// intermediate drafts. Only keep the current shape for caret, paint and hit tests.
type draftLayout struct {
	key   layoutKey
	value *textLayout
}

func (n *Node) DraftText() { n.draftLayout = &draftLayout{} }

func (r *Renderer) layout(n *Node, box ui.Rect) *textLayout {
	k := textKey(n, box.W, box.H)
	if name := r.fonts[k.family]; name != "" {
		k.family = name
	}
	if d := n.draftLayout; r.textPainter == nil && d != nil && d.key == k && d.value != nil {
		return d.value
	}
	if row, ok := r.layouts.Get(k); ok {
		return row
	}
	if r.Trace != nil {
		defer elapsed(&r.Trace.Layout)()
	}
	row := shape(k, r.textPainter)
	if k.fit && (row.metrics.Height > k.height+.2 || row.metrics.Width > k.width+.2) {
		lo, hi := float32(.25), float32(1)
		if k.minSize > 0 {
			lo = min(1, k.minSize/k.size)
		}
		for i := 0; i < 7; i++ {
			v := k
			ratio := (lo + hi) * .5
			if i == 0 {
				ratio = lo
			}
			v.ratio = ratio
			v.size *= ratio
			next := shape(v, r.textPainter)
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
	if d := n.draftLayout; r.textPainter == nil && d != nil {
		d.key, d.value = k, row
		return row
	}
	// Count the source, resolved line runs and glyph clusters. Font faces
	// belong to MyGo and are not duplicated in this estimate.
	cost := int64(512 + len(k.family) + len(k.text) + len(k.marked) + len(row.metrics.Lines)*144)
	for _, line := range row.metrics.Lines {
		cost += int64(len(line.Glyphs)) * 96
	}
	if row.metrics.InlineMath {
		cost += int64(len(k.text)) * 112
	}
	r.layouts.Put(k, row, cost)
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

func (f *Frame) ClockInterval() time.Duration {
	if f == nil {
		return 0
	}
	var best time.Duration
	for _, n := range f.Nodes {
		if !n.TimeFields {
			continue
		}
		if v := store.TimeInterval(n.Text); v > 0 && (best == 0 || v < best) {
			best = v
		}
	}
	for _, p := range f.Panes {
		if v := p.Frame.ClockInterval(); v > 0 && (best == 0 || v < best) {
			best = v
		}
	}
	return best
}

// Growth is an explicit authoring operation. Persist the resolved dimensions
// with the text so other machines can replay the same camera and hit bounds.
func (r *Renderer) Growth(n *Node) (float32, float32) {
	w, h := n.Width, n.Height
	mode := store.Str(n.Style["boxMode"])
	if mode != "wrap" && mode != "grow" {
		return w, h
	}
	rect := content(n)
	row := r.layout(n, rect)
	insetY := h - rect.H
	if mode == "grow" {
		w = max(12, min(1e5, float32(math.Ceil(float64(row.metrics.Width+w-rect.W)))+1))
	}
	line := max(1, value(n.Style, "lineHeight", 1.2)) * value(n.Style, "fontSize", 26)
	h = max(10, min(1e5, float32(math.Ceil(float64(max(row.metrics.Height, line)+insetY)))+1))
	return w, h
}
func (r *Renderer) Overflow(n *Node) bool {
	rect := content(n)
	row := r.layout(n, rect)
	return row.metrics.Truncated || row.metrics.Height > rect.H+.5 || row.metrics.Width > rect.W+.5
}
