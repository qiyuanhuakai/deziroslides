package stage

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/jsruntime"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

//go:embed math.js
var mathProgram string
var mathModule = jsruntime.Bundle("math.js", mathProgram)

// Only the compiled program is permanent. The idle-sweep policy reclaims
// the parser after the last formula, as it does other inactive scenes.
var mathVM = resource.Table[bool, *jsruntime.Instance]{Owner: resource.NewScope(), Kind: resource.Scenes}

type mathSource struct {
	source         string
	display, typst bool
}

var parsed = resource.Table[mathSource, *mathNode]{Kind: resource.Layouts}
var mathLock sync.Mutex

type mathNode struct {
	XMLName     xml.Name
	Fence       bool   `xml:"fence,attr"`
	Stretchy    string `xml:"stretchy,attr"`
	AccentUnder bool   `xml:"accentunder,attr"`
	Accent      bool   `xml:"accent,attr"`
	ColumnAlign string `xml:"columnalign,attr"`
	ColumnSpace string `xml:"columnspacing,attr"`
	RowSpace    string `xml:"rowspacing,attr"`
	Linebreak   string `xml:"linebreak,attr"`
	Thickness   string `xml:"linethickness,attr"`
	Display     string `xml:"displaystyle,attr"`
	display     bool
	Text        string      `xml:",chardata"`
	Children    []*mathNode `xml:",any"`
	Width       string      `xml:"width,attr"`
	Variant     string      `xml:"mathvariant,attr"`
	Color       string      `xml:"mathcolor,attr"`
}

type MathError struct {
	Syntax string `json:"-"`
	Offset int    `json:"offset"`
	Token  string `json:"token"`
	Reason string `json:"reason"`
}

func (e *MathError) Error() string {
	return fmt.Sprintf("%s [%d] %s", cmp.Or(e.Syntax, "LaTeX"), 1+e.Offset, e.Reason)
}
func (m *mathNode) prepare(display bool, depth int) (int, error) {
	if depth > 96 {
		return 0, errors.New("MATH_LIMIT")
	}
	if m.Display != "" {
		display = m.Display == "true"
	}
	m.display = display
	if m.XMLName.Local == "semantics" && len(m.Children) > 0 {
		m.Children = m.Children[:1:1]
	}
	count := 1
	for _, child := range m.Children {
		n, err := child.prepare(display, depth+1)
		if err != nil {
			return 0, err
		}
		count += n
		if count > 32768 {
			return 0, errors.New("MATH_LIMIT")
		}
	}
	return count, nil
}
func parseMath(source string, display bool) (*mathNode, error) {
	return parseFormula(source, display, true)
}
func parseFormula(source string, display, retain bool) (*mathNode, error) {
	return parseSyntax(source, display, retain, false)
}

func parseSyntax(source string, display, retain, typst bool) (*mathNode, error) {
	if len(source) > 32768 {
		return nil, errors.New("MATH_LIMIT")
	}
	mathLock.Lock()
	defer mathLock.Unlock()
	id := mathSource{source, display, typst}
	if cached, ok := parsed.Get(id); ok {
		return cached, nil
	}
	vm, ok := mathVM.Get(true)
	if !ok {
		var err error
		vm, err = mathModule.Bind(nil)
		if err != nil {
			return nil, err
		}
		// Approximate mutable interpreter storage separately from the shared
		// program. Call data is released by jsruntime.Instance.Call.
		mathVM.Put(true, vm, int64(len(mathProgram))*4+(2<<20))
	}
	markup, err := vm.Call(moejs.String(source), engine.Bool(display), engine.Bool(typst))
	if err != nil {
		return nil, err
	}
	if len(markup) > 4<<20 {
		return nil, errors.New("MATH_LIMIT")
	}
	if len(markup) > 0 && markup[0] == '{' {
		var problem MathError
		if json.Unmarshal(markup, &problem) == nil {
			if typst {
				problem.Syntax = "Typst"
			}
			return nil, &problem
		}
	}
	var root mathNode
	if err = xml.Unmarshal(markup, &root); err != nil {
		return nil, err
	}
	count, err := root.prepare(display, 0)
	if err != nil {
		return nil, err
	}
	if retain {
		parsed.Put(id, &root, int64(2*len(source)+count*272))
	}
	return &root, nil
}

type formulaKey struct {
	text    string
	display bool
	size    float32
	typst   bool
}
type formulaBox struct {
	width, above, below float32
	draw                func(*ui.Painter, float32, float32, s.Color)
}

func (b formulaBox) paint(p *ui.Painter, x, y float32, c s.Color) {
	if b.draw != nil {
		b.draw(p, x, y, c)
	}
}

func mathAtom(painter *ui.Painter, text string, size float32, italic, bold bool) formulaBox {
	if text == "" {
		return formulaBox{}
	}
	weight := s.Weight(400)
	if bold {
		weight = s.Bold
	}
	look := s.Of(s.Font("Cambria Math"), s.FontSize(size), s.FontWeight(weight), s.Italic(italic), s.LineHeight(1))
	l := shapeLine(painter, text, look, 0)
	if len(l.Lines) == 0 {
		return formulaBox{}
	}
	base := l.Lines[0].Baseline
	return formulaBox{l.Width, base, max(l.Height-base, size*.18), func(p *ui.Painter, x, y float32, c s.Color) { p.Text(l, x, y-base, c) }}
}
func combineMath(boxes []formulaBox, sep float32) formulaBox {
	b := formulaBox{}
	for i, v := range boxes {
		b.above = max(b.above, v.above)
		b.below = max(b.below, v.below)
		b.width += v.width
		if i > 0 {
			b.width += sep
		}
	}
	b.draw = func(p *ui.Painter, x, y float32, c s.Color) {
		for _, v := range boxes {
			v.paint(p, x, y, c)
			x += v.width + sep
		}
	}
	return b
}
func (m *mathNode) layout(size float32, depth int) formulaBox {
	return m.layoutFor(nil, size, depth)
}
func (m *mathNode) layoutFor(painter *ui.Painter, size float32, depth int) formulaBox {
	if m == nil || depth > 96 {
		return formulaBox{}
	}
	size = max(2, size)
	tag := m.XMLName.Local
	child := func(i int, factor float32) formulaBox {
		if i >= len(m.Children) {
			return formulaBox{}
		}
		return m.Children[i].layoutFor(painter, size*factor, depth+1)
	}
	switch tag {
	case "annotation", "annotation-xml", "mphantom":
		return formulaBox{}
	case "semantics":
		return child(0, 1)
	case "mspace":
		n, _ := strconv.ParseFloat(strings.TrimSuffix(m.Width, "em"), 32)
		return formulaBox{width: float32(n) * size}
	case "mi", "mo", "mn", "mtext", "ms":
		if tag == "mo" && m.display && strings.Contains("∑∏∫∮⋃⋂∬∭∐", m.Text) {
			size *= 1.37
		}
		box := mathAtom(painter, m.Text, size, (tag == "mi" && utf8.RuneCountInString(m.Text) == 1 && m.Variant == "") || strings.Contains(m.Variant, "italic"), strings.Contains(m.Variant, "bold"))
		if tag == "mo" && m.Text != "" && !strings.Contains("()[]{}|!,.;:∫∑∏∮⋃⋂∬∭", m.Text) {
			box = combineMath([]formulaBox{{}, box, {}}, size*.19)
		}
		return box
	case "mfrac":
		u, d := child(0, .88), child(1, .88)
		width := max(u.width, d.width) + size*.34
		mid := -size * .25
		gap := size * .13
		return formulaBox{width, u.above + u.below + gap - mid, d.above + d.below + gap + mid, func(p *ui.Painter, x, y float32, c s.Color) {
			if m.Thickness != "0px" && m.Thickness != "0em" && m.Thickness != "0" {
				p.Line(x, y+mid, x+width, y+mid, max(.75, size*.045), c)
			}
			u.paint(p, x+(width-u.width)/2, y+mid-gap-u.below, c)
			d.paint(p, x+(width-d.width)/2, y+mid+gap+d.above, c)
		}}
	case "msup", "msub", "msubsup":
		main := child(0, 1)
		var u, d formulaBox
		if tag != "msup" {
			d = child(1, .69)
		}
		if tag == "msup" {
			u = child(1, .69)
		} else if tag == "msubsup" {
			u = child(2, .69)
		}
		up, down := max(size*.48, main.above*.67), max(size*.31, main.below*.85)
		if u.draw != nil && d.draw != nil {
			extra := max(0, (u.below+d.above+size*.1-up-down)*.5)
			up += extra
			down += extra
		}
		return formulaBox{main.width + max(u.width, d.width) + size*.07, max(main.above, u.above+up), max(main.below, d.below+down), func(p *ui.Painter, x, y float32, c s.Color) {
			main.paint(p, x, y, c)
			u.paint(p, x+main.width, y-up, c)
			d.paint(p, x+main.width, y+down, c)
		}}
	case "munder", "mover", "munderover":
		main := child(0, 1)
		if (m.Accent || m.AccentUnder) && len(m.Children) > 1 {
			if b, ok := mathAccent(main, m.Children[0], m.Children[1].Text, size, m.AccentUnder); ok {
				return b
			}
		}
		var u, d formulaBox
		if tag != "mover" {
			d = child(1, .68)
		}
		if tag == "mover" {
			u = child(1, .68)
		} else if tag == "munderover" {
			u = child(2, .68)
		}
		width := max(main.width, u.width, d.width)
		gap := size * .1
		top, bottom := main.above, main.below
		if u.draw != nil {
			top += gap + u.above + u.below
		}
		if d.draw != nil {
			bottom += gap + d.above + d.below
		}
		return formulaBox{width, top, bottom, func(p *ui.Painter, x, y float32, c s.Color) {
			main.paint(p, x+(width-main.width)/2, y, c)
			u.paint(p, x+(width-u.width)/2, y-main.above-u.below-gap, c)
			d.paint(p, x+(width-d.width)/2, y+main.below+d.above+gap, c)
		}}
	case "msqrt", "mroot":
		body := child(0, 1)
		index := child(1, .5)
		rad := size*.68 + max(0, index.width-size*.32)
		above := max(body.above+size*.16, index.above+index.below+size*.34)
		below := max(size*.17, body.below)
		width := rad + body.width + .13*size
		weight := max(.7, size*.046)
		return formulaBox{width, above, below, func(p *ui.Painter, x, y float32, c s.Color) {
			top := y - above + weight*.7
			bottom := y + below - weight
			leg := x + rad - size*.68
			// One continuous radical. Its overbar meets the rising diagonal at
			// any body height, including a tall fraction or a nested matrix.
			line := new(ui.Path).MoveTo(leg+size*.02, y-.19*size).LineTo(leg+size*.16, y-.26*size).LineTo(leg+size*.32, bottom).LineTo(x+rad-size*.045, top).LineTo(x+width, top)
			p.StrokePath(line, weight, c)
			index.paint(p, x, y-.37*size-index.below, c)
			body.paint(p, x+rad+.05*size, y, c)
		}}
	case "mtable":
		rows := make([][]formulaBox, 0, len(m.Children))
		for _, line := range m.Children {
			var cells []formulaBox
			for _, item := range line.Children {
				cells = append(cells, item.layoutFor(painter, size*.97, depth+2))
			}
			rows = append(rows, cells)
		}
		return arrayBox(rows, size, m.ColumnAlign, m.ColumnSpace, m.RowSpace)
	}
	var parts []formulaBox
	var rows [][]formulaBox
	begin := 0
	finish := func(end int) formulaBox {
		var high, low float32
		for _, v := range parts {
			high = max(high, v.above)
			low = max(low, v.below)
		}
		for i, v := range parts {
			o := m.Children[begin+i]
			if o.XMLName.Local == "mo" && (o.Fence || o.Stretchy == "true") && o.Stretchy != "false" && v.draw != nil && strings.Contains("()[]{}|‖⌈⌉⌊⌋⟨⟩", o.Text) {
				parts[i] = mathFence(v, high, low, size)
			}
		}
		return combineMath(parts, 0)
	}
	for i, v := range m.Children {
		if v.Linebreak == "newline" {
			rows = append(rows, []formulaBox{finish(i)})
			parts = nil
			begin = i + 1
			continue
		}
		parts = append(parts, child(i, 1))
	}
	res := finish(len(m.Children))
	if len(rows) > 0 {
		return arrayBox(append(rows, []formulaBox{res}), size, "left", "", "0.28em")
	}
	if m.Color != "" {
		draw := res.draw
		res.draw = func(p *ui.Painter, x, y float32, c s.Color) {
			draw(p, x, y, colorOf(m.Color, "#17223b", float32(c.A)/255))
		}
	}
	return res
}

func mathFence(src formulaBox, above, below, size float32) formulaBox {
	height := above + below
	if height <= 1.07*(src.above+src.below) {
		return src
	}
	scale := height / max(1, src.above+src.below)
	// Stretch a vector glyph vertically. Grow the stem more slowly than the
	// enclosed expression so that a tall matrix retains narrow brackets.
	sx := min(1.48, float32(math.Sqrt(float64(scale))))
	return formulaBox{src.width * sx, above, below, func(p *ui.Painter, x, y float32, c s.Color) {
		p.Transform(ui.Matrix{A: sx, D: scale, X: x, Y: y - above}, func() { src.paint(p, 0, src.above, c) })
	}}
}
func arrayBox(rows [][]formulaBox, size float32, alignment, spacing, rowspace string) formulaBox {
	var widths, asc, desc []float32
	var width, height float32
	aligns, cols, lines := strings.Fields(alignment), strings.Fields(spacing), strings.Fields(rowspace)
	gap := func(fields []string, i int, fallback float32) float32 {
		if len(fields) > 0 {
			if f, err := strconv.ParseFloat(strings.TrimSuffix(fields[min(i, len(fields)-1)], "em"), 32); err == nil {
				return max(0, min(4, float32(f))) * size
			}
		}
		return size * fallback
	}
	for i, row := range rows {
		var a, b float32
		for j, cell := range row {
			if j >= len(widths) {
				widths = append(widths, 0)
			}
			widths[j] = max(widths[j], cell.width)
			a = max(a, cell.above)
			b = max(b, cell.below)
		}
		if a+b == 0 {
			a, b = size*.74, size*.26
		}
		if i < len(rows)-1 {
			b += gap(lines, i, .2)
		}
		asc = append(asc, a)
		desc = append(desc, b)
		height += a + b
	}
	for j, w := range widths {
		if j > 0 {
			width += gap(cols, j-1, .6)
		}
		width += w
	}
	base := min(height, height*.5+size*.25)
	return formulaBox{width, base, height - base, func(p *ui.Painter, x, y float32, c s.Color) {
		top := y - base
		for i, row := range rows {
			left := x
			for j, cell := range row {
				if j > 0 {
					left += gap(cols, j-1, .6)
				}
				align := float32(.5)
				if j < len(aligns) {
					switch aligns[j] {
					case "left":
						align = 0
					case "right":
						align = 1
					}
				}
				cell.paint(p, left+(widths[j]-cell.width)*align, top+asc[i], c)
				left += widths[j]
			}
			top += asc[i] + desc[i]
		}
	}}
}

type Equation struct {
	key  formulaKey
	tree *mathNode
	box  formulaBox
}

func equationKey(n *Node) formulaKey {
	return formulaKey{cmp.Or(n.SourceText, n.Text), n.Data["display"] != false, max(2, min(2048, value(n.Style, "fontSize", 26))), n.Data["syntax"] == "typst"}
}
func equationCost(k formulaKey) int64 { return int64(640 + len(k.text)*168) }

// ParseEquation handles the interpreter and XML work without accessing fonts.
// Only DraftEquation on the rendering thread measures glyphs.
func ParseEquation(text string, display bool) (*Equation, error) {
	return ParseMathSource(text, display, "latex")
}

// ParseMathSource keeps the author's source verbatim. Syntax is a part of
// both parse and layout cache identity, including in previews.
func ParseMathSource(text string, display bool, syntax string) (*Equation, error) {
	typst := syntax == "typst"
	tree, err := parseSyntax(text, display, false, typst)
	if err != nil {
		return nil, err
	}
	return &Equation{key: formulaKey{text, display, 0, typst}, tree: tree}, nil
}

// Drafts own a single immutable layout. Intermediate keystrokes never enter
// the shared cache. Accept moves that layout into the renderer without a
// second parse; other views may reuse the immutable tree.
func (r *Renderer) DraftEquation(n *Node) error {
	key := equationKey(n)
	if strings.TrimSpace(key.text) == "" {
		return errors.New("MATH_EMPTY")
	}
	if f := n.Equation; f != nil && f.key == key {
		return nil
	}
	var tree *mathNode
	if f := n.Equation; f != nil && f.key.text == key.text && f.key.display == key.display && f.key.typst == key.typst {
		tree = f.tree
	}
	if tree == nil {
		var err error
		tree, err = parseSyntax(key.text, key.display, false, key.typst)
		if err != nil {
			return err
		}
	}
	box := tree.layout(key.size, 0)
	if box.width <= 0 || box.above+box.below <= 0 {
		return errors.New("MATH_EMPTY")
	}
	n.Equation = &Equation{key, tree, box}
	return nil
}
func (r *Renderer) AcceptEquation(n *Node) {
	if d := n.Equation; d != nil && d.key == equationKey(n) {
		parsed.Put(mathSource{d.key.text, d.key.display, d.key.typst}, d.tree, int64(384+len(d.key.text)*130))
		r.formulas.Put(d.key, d.box, equationCost(d.key))
	}
}
func (r *Renderer) mathLayout(n *Node) formulaBox {
	key := equationKey(n)
	if d := n.Equation; r.textPainter == nil && d != nil && d.key == key {
		return d.box
	}
	if box, ok := r.formulas.Get(key); ok {
		return box
	}
	ast, err := parseSyntax(key.text, key.display, true, key.typst)
	var box formulaBox
	if err == nil {
		box = ast.layoutFor(r.textPainter, key.size, 0)
	} else {
		box = mathAtom(r.textPainter, "⚠ "+key.text, key.size, false, false)
	}
	if n.draftLayout == nil {
		r.formulas.Put(key, box, equationCost(key))
	}
	return box
}
func (r *Renderer) equationParts(n *Node) (formulaBox, formulaBox, float32) {
	box := r.mathLayout(n)
	var number formulaBox
	size := equationKey(n).size
	gap := float32(0)
	if text := store.Str(n.Data["number"]); text != "" && n.Data["display"] != false {
		number = mathAtom(r.textPainter, "("+text+")", size*.72, false, false)
		gap = number.width + size*.65
	}
	return box, number, gap
}
func (r *Renderer) EquationSize(n *Node) (float32, float32) {
	b, num, space := r.equationParts(n)
	return b.width + space, max(b.above+b.below, num.above+num.below)
}
func (r *Renderer) formula(p *ui.Painter, n *Node, rect ui.Rect) {
	b, num, space := r.equationParts(n)
	height := max(b.above+b.below, num.above+num.below)
	k := min(1, rect.W/max(1, b.width+space), rect.H/max(1, height))
	spare := rect.W - (b.width+space)*k
	left := spare * .5
	switch n.Style["textAlign"] {
	case "left", "start":
		left = 0
	case "right", "end":
		left = spare
	}
	ink := colorOf(n.Style["color"], "#17223b", n.Alpha)
	p.Transform(ui.Matrix{A: k, D: k, X: rect.X + left, Y: rect.Y + rect.H*.5}, func() {
		b.paint(p, 0, (b.above-b.below)*.5, ink)
		num.paint(p, (rect.W-left)/k-num.width, (num.above-num.below)*.5, ink)
	})
}

// PaintEquation draws the same vector runs into a zoomed inspection pane.
func (r *Renderer) PaintEquation(p *ui.Painter, n *Node, rect ui.Rect, zoom float32) {
	p.Clip(rect, 0, func() {
		p.Transform(ui.Matrix{A: zoom, D: zoom, X: rect.X, Y: rect.Y}, func() { r.formula(p, n, ui.Rect{W: rect.W / zoom, H: rect.H / zoom}) })
	})
}

// CheckMath validates input with the exact parser used for playback.
func CheckMath(source string, display bool) error {
	if strings.TrimSpace(source) == "" {
		return errors.New("MATH_EMPTY")
	}
	_, err := parseMath(source, display)
	return err
}

func mathAccent(body formulaBox, inner *mathNode, mark string, size float32, below bool) (formulaBox, bool) {
	switch mark {
	case "‾", "ˉ", "^", "⃗", "~", "¨", "˙":
	default:
		return body, false
	}
	high := body.above
	if inner.XMLName.Local == "mi" && len(inner.Text) == 1 && strings.Contains("acegimnopqrsuvwxyz", inner.Text) {
		high = .51 * size
	}
	tall := size * .145
	if mark == "‾" || mark == "ˉ" {
		tall = size * .045
	}
	if mark == "˙" || mark == "¨" {
		tall = size * .1
	}
	pos := -high - size*.105
	above, depth := max(body.above, -pos+tall), body.below
	if below {
		pos = body.below + size*.06
		above = body.above
		depth = pos + tall
	}
	return formulaBox{body.width, above, depth, func(p *ui.Painter, x, y float32, c s.Color) {
		body.paint(p, x, y, c)
		h := y + pos
		left, right := x, x+body.width
		mid := (left + right) / 2
		if mark == "ˉ" {
			left += body.width * .095
			right -= body.width * .095
		}
		wt := max(.75, size*.044)
		switch mark {
		case "˙", "¨":
			dot := func(a float32) { p.Fill(ui.Rect{X: a - tall/2, Y: h - tall, W: tall, H: tall}, c, tall*.5) }
			if mark == "˙" {
				dot(mid)
			} else {
				dot(mid - tall)
				dot(mid + tall)
			}
		case "^":
			p.StrokePath(new(ui.Path).MoveTo(left, h).LineTo(mid, h-tall).LineTo(right, h), wt, c)
		case "⃗":
			p.StrokePath(new(ui.Path).MoveTo(left, h).LineTo(right, h).MoveTo(right-tall, h-tall).LineTo(right, h).LineTo(right-tall, h+tall), wt, c)
		case "~":
			p.StrokePath(new(ui.Path).MoveTo(left, h).CubeTo(mid, h-tall*2, mid, h+tall, right, h-tall), wt, c)
		default:
			p.Line(left, h, right, h, wt, c)
		}
	}}, true
}
