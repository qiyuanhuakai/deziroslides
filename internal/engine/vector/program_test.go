package vector

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSVGShapeParsing(t *testing.T) {
	valid := `<svg viewBox="20 20 100 100"><defs><path d="M0 2 0 5"/></defs><g transform="translate(20,20) rotate(90,50,50)" style="fill:#70b;fill-rule:evenodd"><polygon points="0 0 100 0 100 100 0 100"/></g></svg>`
	a := Parse([]byte(valid))
	if len(a) != 1 || math.Abs(float64(a[0].weight)*480-4.8) > 0.001 || a[0].fill.R != 0x77 || a[0].loops[0].pts[0].sub(Point{1, 0}).length() > .0001 {
		t.Fatal(a)
	}
	for _, input := range []string{`<svg><text x="1">ABC</text></svg>`, `<svg><rect width="20" height="30" fill="url(#ink)"/></svg>`, `<svg><path d="M0 0L3 4" transform="translate(1e999)"/></svg>`, `<svg><rect width="20%" height="100%"/></svg>`} {
		if v := Parse([]byte(input)); len(v) > 0 {
			t.Fatal("expected complete artwork", input)
		}
	}
}

func TestPlanLocalFadesAndHoles(t *testing.T) {
	svg := func(x string) []byte { return []byte(`<svg viewBox="0 0 10 10">` + x + `</svg>`) }
	ring := `<path fill-rule="evenodd" fill="#00ff0000" d="M0 0H10V10H0Z M2 2H8V8H2Z"/>`
	opposite := `<path fill-rule="evenodd" fill="rgba(255 0 0 / 1)" d="M10 10V0H0V10Z M8 8V2H2V8Z"/>`
	a := svg(ring + `<circle cx="5" cy="5" r="4"/>`)
	b := svg(`<line x1="3" x2="8"/>` + opposite)
	p := Compile(a, b, store.O{"pairs": []any{
		store.O{"from": "0", "to": "1"}, store.O{"from": "0", "to": "0"}, store.O{"from": "1", "to": "0"},
	}})
	if len(p) != 3 || p[0].Fade || len(p[0].Loops) != 2 || !p[0].EvenOdd || !p[1].Fade || !p[2].Fade {
		t.Fatal("only the circle/line pair should fade", len(p))
	}
	for _, l := range p[0].Loops {
		for i, a := range l.Left {
			if a.sub(l.At(i, .7)).length() > 1e-6 {
				t.Fatal("winding or seam mismatch", i)
			}
		}
	}
	if ink := p[0].At(.5).Fill; ink != (Color{R: 255, A: 128}) {
		t.Fatal(ink)
	}
	if p[1].At(.75).Fill.A != 64 || p[2].At(.75).Fill.A != 191 {
		t.Fatal("fade order")
	}
	data, e := json.Marshal(p)
	if e != nil || !strings.Contains(string(data), `"fill":"#00ff0000"`) {
		t.Fatal(e)
	}
	trace := Compile(a, nil, nil)
	if len(trace) != 2 || len(trace[0].Loops[0].Left) != 4 || trace[0].Loops[0].Right != nil || trace[0].From != trace[0].To {
		t.Fatal("trace should retain original corners")
	}
	for _, other := range [][]byte{svg(ring + `<text>Preserve</text>`), svg(`<path fill="url(#grad)" d="M1 2L3 4"/>`), svg(`<path d="M1 2L3 4" filter="url(#shadow)"/>`), {}, []byte(`<line x2="1"/>`)} {
		if Compile(a, other, nil) != nil {
			t.Fatal("partial artwork", string(other))
		}
	}
	incompatible := Compile(svg(ring), svg(strings.Replace(opposite, "evenodd", "nonzero", 1)), nil)
	if len(incompatible) != 2 || !incompatible[0].Fade || !incompatible[1].Fade {
		t.Fatal("mixed fill rules must fade")
	}
}

func TestNonzeroWinding(t *testing.T) {
	source := []byte(`<svg><path d="M0 0H10V10H0Z M2 2V8H8V2Z"/></svg>`)
	hole := []byte(`<svg><path d="M0 0V10H10V0Z M2 2H8V8H2Z"/></svg>`)
	solid := []byte(`<svg><path d="M0 0V10H10V0Z M2 2V8H8V2Z"/></svg>`)
	if plan := Compile(source, hole, nil); len(plan) != 1 || plan[0].Fade {
		t.Fatal("reversing both rings keeps a hole")
	}
	if plan := Compile(source, solid, nil); len(plan) != 2 || !plan[0].Fade || !plan[1].Fade {
		t.Fatal("an inner ring cannot reverse independently")
	}
}
