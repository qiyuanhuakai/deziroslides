package formula

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMathOnly(t *testing.T) {
	for _, s := range []string{`$ (a+b)/c $`, `sqrt(x^2 + y^2)`, `lr((a/b))`, `sum_(i=1)^n i`,
		`mat(a,b; c,d)`, `cases(x & x>=0, -x & x<0)`, `x + "a & b_1"`, `"温度" = 20`, `op("argmax")`,
		`"a # b % c"`, `"a \" b"`, `"<script>"`} {
		out, err := MathML(s, true, true)
		if err != nil || !strings.Contains(string(out), "<math ") || strings.Contains(string(out), "<script>") {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"sqrt(", "a /", "a ^", "a / / b", "/ x", `#read("test")`, `"no end`, "a /* b */", "a $ b", strings.Repeat("a", 8193), strings.Repeat("(", 49) + strings.Repeat(")", 49), strings.Repeat("a_i + ", 401) + "b"} {
		var issue *Error
		if _, err := MathML(s, false, true); !errors.As(err, &issue) {
			t.Errorf("missing error for %.50s", s)
		}
	}
	raw := `  $ "𐀀" + sqrt($`
	var issue *Error
	if _, err := MathML(raw, true, true); !errors.As(err, &issue) || issue.Offset != utf8.RuneCountInString(raw)-2 || issue.Token != "(" {
		t.Fatal(err, issue)
	}
	if b, err := MathML(`\text{中文}\,x`, true, false); err != nil || !strings.Contains(string(b), `width="0.166667em"`) {
		t.Fatalf("%s %v", b, err)
	}
}
