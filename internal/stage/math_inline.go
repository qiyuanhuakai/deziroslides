package stage

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the delimiters editable in the text client. In normal frames MyGo
// reserves the exact width, ascent and descent on the surrounding baseline.
var inlinePattern = regexp.MustCompile(`\$\$[^$]+\$\$|\$[^$\n]+\$`)

var mathPrefix = regexp.MustCompile(`(?i)^\s*(typst|latex)\s*:`)

type mathRun struct {
	box   formulaBox
	color s.Color
	at    ui.Point
}
type mathRuns struct {
	typst bool
	index int
	runs  map[int]mathRun
	draw  []mathRun
}

func (a *mathRuns) split(painter *ui.Painter, src string, size float32, ink s.Color, add func(string), place func(formulaBox)) {
	start := 0
	for _, bounds := range inlinePattern.FindAllStringIndex(src, 256) {
		l, r := bounds[0], bounds[1]
		mark := 1
		if strings.HasPrefix(src[l:r], "$$") {
			mark = 2
		}
		raw := src[l+mark : r-mark]
		if strings.TrimSpace(raw) == "" || len(a.runs) >= 256 {
			continue
		}
		typst := a.typst
		if prefix := mathPrefix.FindStringSubmatch(raw); len(prefix) == 2 {
			typst = strings.EqualFold(prefix[1], "typst")
			raw = raw[len(prefix[0]):]
		}
		tree, err := parseSyntax(raw, mark == 2, true, typst)
		if err != nil {
			continue
		}
		box := tree.layoutFor(painter, size, 0)
		if box.width <= 0 {
			continue
		}
		add(src[start:l])
		if a.runs == nil {
			a.runs = make(map[int]mathRun)
		}
		a.runs[a.index] = mathRun{box: box, color: ink}
		place(box)
		a.index++
		start = r
	}
	add(src[start:])
}
func (a *mathRuns) paint(p *ui.Painter, x, y float32, defaultInk s.Color) {
	for _, r := range a.draw {
		ink := defaultInk
		if r.color.A != 0 {
			ink = tint(r.color, float32(defaultInk.A)/255)
		}
		r.box.paint(p, x+r.at.X, y+r.at.Y, ink)
	}
}
