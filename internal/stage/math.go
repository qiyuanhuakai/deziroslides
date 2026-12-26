package stage

import (
	"cmp"
	_ "embed"
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/jsruntime"
)

//go:embed math.js
var mathProgram string
var mathModule = jsruntime.Bundle("math.js", mathProgram)
var mathVM = sync.OnceValues(func() (*jsruntime.Instance, error) { return mathModule.Bind(nil) })
var mathLock sync.Mutex

type mathNode struct {
	XMLName  xml.Name
	Text     string      `xml:",chardata"`
	Children []*mathNode `xml:",any"`
	Width    string      `xml:"width,attr"`
	Variant  string      `xml:"mathvariant,attr"`
	Color    string      `xml:"mathcolor,attr"`
}

func parseMath(source string, display bool) (*mathNode, error) {
	if len(source) > 32768 {
		return nil, errors.New("MATH_LIMIT")
	}
	mathLock.Lock()
	defer mathLock.Unlock()
	vm, err := mathVM()
	if err != nil {
		return nil, err
	}
	markup, err := vm.Call(moejs.String(source), engine.Bool(display))
	if err != nil {
		return nil, err
	}
	if len(markup) > 4<<20 {
		return nil, errors.New("MATH_LIMIT")
	}
	var root mathNode
	if err = xml.Unmarshal(markup, &root); err != nil {
		return nil, err
	}
	return &root, nil
}

type formulaKey struct {
	text    string
	display bool
	size    float32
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

func mathAtom(text string, size float32, italic, bold bool) formulaBox {
	if text == "" {
		return formulaBox{}
	}
	weight := s.Weight(400)
	if bold {
		weight = s.Bold
	}
	look := s.Of(s.Font("Cambria Math"), s.FontSize(size), s.FontWeight(weight), s.Italic(italic), s.LineHeight(1))
	l := ui.ShapeText(text, look, 0)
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
	if m == nil || depth > 96 {
		return formulaBox{}
	}
	size = max(2, size)
	tag := m.XMLName.Local
	child := func(i int, factor float32) formulaBox {
		if i >= len(m.Children) {
			return formulaBox{}
		}
		return m.Children[i].layout(size*factor, depth+1)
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
		box := mathAtom(m.Text, size, (tag == "mi" && m.Variant != "normal") || m.Variant == "italic", strings.Contains(m.Variant, "bold"))
		if tag == "mo" && m.Text != "" && !strings.Contains("()[]{}|!", m.Text) {
			box = combineMath([]formulaBox{{}, box, {}}, size*.13)
		}
		return box
	case "mfrac":
		u, d := child(0, .88), child(1, .88)
		width := max(u.width, d.width) + size*.34
		mid := -size * .25
		gap := size * .13
		return formulaBox{width, u.above + u.below + gap - mid, d.above + d.below + gap + mid, func(p *ui.Painter, x, y float32, c s.Color) {
			p.Line(x, y+mid, x+width, y+mid, max(.75, size*.045), c)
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
		return formulaBox{main.width + max(u.width, d.width) + size*.07, max(main.above, u.above+up), max(main.below, d.below+down), func(p *ui.Painter, x, y float32, c s.Color) {
			main.paint(p, x, y, c)
			u.paint(p, x+main.width, y-up, c)
			d.paint(p, x+main.width, y+down, c)
		}}
	case "munder", "mover", "munderover":
		main := child(0, 1)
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
		return formulaBox{width, main.above + u.above + u.below, main.below + d.above + d.below, func(p *ui.Painter, x, y float32, c s.Color) {
			main.paint(p, x+(width-main.width)/2, y, c)
			u.paint(p, x+(width-u.width)/2, y-main.above-u.below, c)
			d.paint(p, x+(width-d.width)/2, y+main.below+d.above, c)
		}}
	case "msqrt", "mroot":
		body := child(0, 1)
		rad := mathAtom("√", max(size, (body.above+body.below)*1.12), false, false)
		ix := child(1, .5)
		return formulaBox{rad.width + body.width + size*.08, max(rad.above, body.above+size*.12), max(rad.below, body.below), func(p *ui.Painter, x, y float32, c s.Color) {
			rad.paint(p, x, y, c)
			body.paint(p, x+rad.width, y, c)
			ix.paint(p, x, y-rad.above*.6, c)
			top := y - body.above - size*.095
			p.Line(x+rad.width*.9, top, x+rad.width+body.width, top, max(.75, size*.045), c)
		}}
	case "mtable":
		var rows [][]formulaBox
		var widths, asc, desc []float32
		var width, height float32
		for _, line := range m.Children {
			var cells []formulaBox
			var top, bottom float32
			for j, item := range line.Children {
				v := item.layout(size*.94, depth+2)
				if j >= len(widths) {
					widths = append(widths, 0)
				}
				widths[j] = max(widths[j], v.width+.65*size)
				cells = append(cells, v)
				top = max(top, v.above)
				bottom = max(bottom, v.below)
			}
			rows = append(rows, cells)
			asc = append(asc, top)
			desc = append(desc, bottom)
			height += top + bottom + size*.19
		}
		for _, v := range widths {
			width += v
		}
		base := height*.5 + size*.25
		return formulaBox{width, base, height - base, func(p *ui.Painter, x, y float32, c s.Color) {
			top := y - base
			for i, row := range rows {
				left := x
				for j, v := range row {
					v.paint(p, left+(widths[j]-v.width)/2, top+asc[i], c)
					left += widths[j]
				}
				top += asc[i] + desc[i] + size*.19
			}
		}}
	}
	parts := make([]formulaBox, 0, len(m.Children))
	for i := range m.Children {
		parts = append(parts, child(i, 1))
	}
	res := combineMath(parts, 0)
	if m.Color != "" {
		draw := res.draw
		res.draw = func(p *ui.Painter, x, y float32, c s.Color) {
			draw(p, x, y, colorOf(m.Color, "#17223b", float32(c.A)/255))
		}
	}
	return res
}

func (r *Renderer) formula(p *ui.Painter, n *Node, rect ui.Rect) {
	key := formulaKey{cmp.Or(n.SourceText, n.Text), n.Data["display"] != false, value(n.Style, "fontSize", 26)}
	box, ok := r.formulas[key]
	if !ok {
		if r.formulas == nil || len(r.formulas) > 256 {
			r.formulas = map[formulaKey]formulaBox{}
		}
		ast, err := parseMath(key.text, key.display)
		if err == nil {
			box = ast.layout(key.size, 0)
		} else {
			box = mathAtom(key.text, key.size, false, false)
		}
		r.formulas[key] = box
	}
	h := box.above + box.below
	k := min(1, rect.W/max(1, box.width), rect.H/max(1, h))
	p.Transform(ui.Matrix{A: k, D: k, X: rect.X + (rect.W-box.width*k)/2, Y: rect.Y + (rect.H-h*k)/2}, func() {
		box.paint(p, 0, box.above, colorOf(n.Style["color"], "#17223b", n.Alpha))
	})
}

// CheckMath validates editor input with exactly the parser used for playback.
func CheckMath(source string, display bool) error {
	_, err := parseMath(source, display)
	return err
}
