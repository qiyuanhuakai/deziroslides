package exporter

import (
	"cmp"
	"fmt"
	"regexp"
	"time"

	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Retain character styling even when the caller asks to freeze line wrapping.
// The measurement supplies glyph positions; its plain text is not a substitute
// for the authored runs and their paragraph boundaries.
func nativeOfficeText(n *stage.Node, text string, m stage.TextMetrics, ins [4]float64, layout bool) *OfficeText {
	st := n.Style
	size := 26.
	if n.Kind == "edge" {
		size = 19
		ins = [4]float64{}
	}
	ratio := float64(cmp.Or(m.Scale, 1))
	base := OfficeRun{
		Family:  cmp.Or(m.Family, store.Str(st["fontFamily"]), "Segoe UI"),
		Color:   cmp.Or(store.Str(st["color"]), "#17223b"),
		Size:    store.Num(st["fontSize"], size) * ratio,
		Spacing: store.Num(st["letterSpacing"], 0),
		Bold:    stage.FontWeight(st) >= 600, Italic: st["italic"] == true, Underline: st["underline"] == true,
	}
	block := &OfficeText{Insets: ins, Vertical: store.Str(st["verticalAlign"]), NoWrap: layout}
	align := store.Str(st["textAlign"])
	if align == "" && (n.Kind == "edge" || n.Kind == "shape") {
		align = "center"
	}
	raw := cmp.Or(n.SourceText, n.Text)
	doc := stage.ParseText(raw, float32(base.Size))
	switch n.Kind {
	case "markdown":
		doc = rt.ParseMarkdown(raw)
	case "edge", "code":
		doc = rt.NewText(text)
	}
	// Line offsets in MyGo count Unicode code points, including the rendered
	// list prefixes and hard newlines. Soft breaks stay within a paragraph so
	// PowerPoint can still address the correct paragraph in a build.
	soft := map[int]bool{}
	if n.TimeFields {
		layout = false
		block.NoWrap = false
	}
	if layout {
		for _, line := range m.Lines {
			soft[line.Start] = true
		}
	}
	cursor, number := 0, 0
	for _, p := range doc.Paragraphs() {
		para := OfficeParagraph{Align: align, LineHeight: store.Num(st["lineHeight"], 1.2), Level: p.Style.Indent}
		if p.Style.List != rt.NoList {
			cursor += min(16, p.Style.Indent)*2 + 3
			para.Bullet = "bullet"
			if p.Style.List == rt.Numbers {
				number++
				cursor += len(fmt.Sprint(number)) - 1
				para.Bullet = "number"
			}
		} else {
			number = 0
		}
		if p.Style.Quote {
			q := base
			q.Color, q.Text = "#6a7fa3", "│  "
			para.Runs = append(para.Runs, q)
			cursor += 3
		}
		offset := cursor
		for _, src := range p.Runs {
			a := src.Attributes
			r := base
			if p.Style.Heading > 0 {
				r.Bold = true
				r.Size *= max(1.05, 1.9-float64(p.Style.Heading)*.16)
			}
			if a.Code || p.Style.CodeBlock {
				r.Family = "monospace"
			}
			if a.Link != "" {
				r.Underline = true
				r.Color = "#3786e2"
			}
			if a.Font != "" {
				r.Family = a.Font
			}
			if a.Size > 0 {
				r.Size = float64(a.Size) * ratio
			}
			if a.Weight > 0 {
				r.Bold = a.Weight >= 600
			}
			r.Italic = r.Italic || a.Italic
			r.Underline = r.Underline || a.Underline
			r.Strike = a.Strikethrough
			if a.Color.A > 0 {
				r.Color = fmt.Sprintf("#%02X%02X%02X%02X", a.Color.R, a.Color.G, a.Color.B, a.Color.A)
			}
			if a.Tag == "super" || a.Tag == "sub" {
				r.Size = base.Size * .72
				r.Baseline = .34
				if a.Tag == "sub" {
					r.Baseline = -.19
				}
			}
			start := 0
			if layout {
				for i := range src.Text {
					if cursor > offset && soft[cursor] {
						if i > start {
							r.Text = src.Text[start:i]
							para.Runs = append(para.Runs, r)
						}
						para.Runs = append(para.Runs, OfficeRun{Break: true})
						start = i
					}
					cursor++
				}
			}
			if start < len(src.Text) {
				r.Text = src.Text[start:]
				para.Runs = append(para.Runs, r)
			}
		}
		cursor++
		block.Paragraphs = append(block.Paragraphs, para)
	}
	if n.TimeFields {
		now := time.Now()
		for i := range block.Paragraphs {
			para := &block.Paragraphs[i]
			para.Runs = officeTimeRuns(para.Runs, now)
		}
	}
	return block
}

// Microsoft DrawingML reserves datetime1, datetime10 and datetime11 for
// local date, 24-hour time and 24-hour time with seconds respectively.
var timeRuns = regexp.MustCompile(`\{(datetime|date|time|time:seconds)\}`)

func officeTimeRuns(src []OfficeRun, when time.Time) []OfficeRun {
	var out []OfficeRun
	for _, run := range src {
		start := 0
		add := func(text, field string) { r := run; r.Text = text; r.Field = field; out = append(out, r) }
		for _, rng := range timeRuns.FindAllStringIndex(run.Text, -1) {
			if start < rng[0] {
				add(run.Text[start:rng[0]], "")
			}
			key := run.Text[rng[0]:rng[1]]
			if key == "{date}" || key == "{datetime}" {
				add(when.Format("2006-01-02"), "datetime1")
			}
			if key == "{datetime}" {
				add(" ", "")
			}
			if key == "{time}" || key == "{datetime}" {
				add(when.Format("15:04"), "datetime10")
			}
			if key == "{time:seconds}" {
				add(when.Format("15:04:05"), "datetime11")
			}
			start = rng[1]
		}
		if start == 0 {
			out = append(out, run)
		} else if start < len(run.Text) {
			add(run.Text[start:], "")
		}
	}
	return out
}
