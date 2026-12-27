package stage

import (
	"errors"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func TestEquationLayoutAndInlineBaseline(t *testing.T) {
	r := NewRenderer()
	defer r.Release()
	f := &Frame{Version: Version, Width: 1280, Height: 720, Background: "#ffffff"}
	add := func(id, typ, source string, x, y, w, h float32) *Node {
		n := &Node{ID: id, Kind: typ, Width: w, Height: h, Box: [4]float32{x, y, w, h}, Quad: [4][2]float32{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, Transform: [8]float32{1, 0, 0, 1, x, y}, Alpha: 1, Style: store.O{"fontSize": 40., "color": "#13345f"}, Text: source, SourceText: source}
		f.Nodes = append(f.Nodes, n)
		return n
	}
	for i, v := range []string{
		`\left(\frac{\sum_{i=1}^n x_i}{\sqrt{a^2+b^2}}\right)^2=\int_0^\infty f(x)\,dx`,
		`\left[\begin{matrix}1&-2&3\\4&5&6\\7&8&9\end{matrix}\right] \quad \begin{aligned}x+y&=a\\y&=b\\x&=a-b\end{aligned}`,
		`\text{样本均值}\quad \bar{x}=\frac{1}{n}\sum_{j=1}^n x_j\qquad \sqrt[3]{x^2+\frac{1}{4}}`,
	} {
		q := add(string(rune('a'+i)), "equation", v, 40, 12+float32(i)*168, 1200, 164)
		q.Data = store.O{"number": string(rune('1' + i))}
		if err := r.DraftEquation(q); err != nil {
			t.Fatal(err)
		}
		b := q.Equation.box
		if b.above < 42 || b.below < 20 {
			t.Fatal("missing vertical extent", b.above, b.below)
		}
		r.AcceptEquation(q)
		if _, ok := r.formulas.Get(equationKey(q)); !ok {
			t.Fatal("accepted layout was lost")
		}
	}
	n := add("inline", "text", `均值 $\bar x = \frac{x_1+x_2}{2}$，标准差 $\sigma$。
A formula $a^2+b^2=c^2$ within text.`, 60, 520, 1160, 186)
	layout := r.layout(n, content(n))
	if !layout.metrics.InlineMath || layout.metrics.Missing || len(layout.metrics.Lines) != 2 {
		t.Fatal("inline math", layout.text, len(layout.metrics.Lines), layout.metrics.Missing)
	}
	if layout.metrics.Lines[0].Height < 60 {
		t.Fatal("fraction clipped")
	}
	n.EditingSource = true
	if raw := r.layout(n, content(n)); raw.text != n.Text || raw.metrics.InlineMath {
		t.Fatal("editing should expose delimiters")
	}
	n.EditingSource = false
	outputFrame(t, r, f, "math-layout")
	var problem *MathError
	if err := CheckMath(`\text{解}+\abcxyz{3}`, true); !errors.As(err, &problem) || problem.Offset != 9 || problem.Token != `\abcxyz` {
		t.Fatal("lost error offset", err, problem)
	}
}
