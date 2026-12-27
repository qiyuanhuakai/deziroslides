package stage

import (
	"errors"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTypstFormula(t *testing.T) {
	var has func(*mathNode, string) bool
	has = func(n *mathNode, kind string) bool {
		if n.XMLName.Local == kind {
			return true
		}
		for _, sub := range n.Children {
			if has(sub, kind) {
				return true
			}
		}
		return false
	}
	for src, tag := range map[string]string{
		"a / b": "mfrac", "frac(a, b)": "mfrac", "x_i^2": "msubsup",
		"$ sqrt(x^2 + y^2) $": "msqrt", "mat(1, 2; 3, 4)": "mtable",
		"sum_(i=1)^n i = (n (n+1)) / 2": "munderover",
		"cases(x & x >= 0, -x & x < 0)": "mtable", "alpha + beta <= pi": "mi",
	} {
		ast, err := parseSyntax(src, true, true, true)
		if err != nil {
			t.Error(src, err)
			continue
		}
		if !has(ast, tag) {
			t.Errorf("%s: missing %s", src, tag)
		}
	}
	a, err := parseMath("a / b", true)
	if err != nil || has(a, "mfrac") {
		t.Fatal("cross-syntax cache", err)
	}
	src := Node{SourceText: "a / b", Data: store.O{"syntax": "typst"}}
	if !equationKey(&src).typst {
		t.Fatal("syntax lost")
	}
	for _, s := range []string{"sqrt(", "x /", "#read(\"p\")", "x^", strings.Repeat("(", 49) + "a" + strings.Repeat(")", 49)} {
		var issue *MathError
		if _, err := ParseMathSource(s, true, "typst"); !errors.As(err, &issue) || issue.Syntax != "Typst" {
			t.Error("invalid formula", s, err)
		}
	}
}
