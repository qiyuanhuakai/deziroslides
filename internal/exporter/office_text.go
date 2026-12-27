package exporter

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"math"
	"strings"
)

func xmlSafe(raw string) string {
	var s bytes.Buffer
	_ = xml.EscapeText(&s, []byte(raw))
	return s.String()
}
func (s *officeSlide) px(n float64) int64    { return int64(math.Round(n * s.ratio)) }
func (s *officeSlide) point(n float64) int64 { return int64(math.Round(n * s.ratio / 127)) }
func typeface(raw string) (string, string) {
	name, _, _ := strings.Cut(raw, ",")
	name = strings.Trim(strings.TrimSpace(name), "'\"")
	switch name {
	case "", "system-ui", "sans-serif", "Segoe UI", "Arial", "ui-sans-serif":
		return "Segoe UI", "Microsoft YaHei UI"
	case "monospace", "ui-monospace":
		return "Consolas", "Microsoft YaHei UI"
	case "serif":
		return "Times New Roman", "SimSun"
	}
	return xmlSafe(name), xmlSafe(name)
}
func (s *officeSlide) run(run OfficeRun, scale, alpha float64) string {
	if run.Break {
		return "<a:br/>"
	}
	if run.Text == "" {
		return ""
	}
	var b strings.Builder
	size := run.Size
	if size <= 0 {
		size = 26
	}
	closeTag := "</a:r>"
	switch run.Field {
	case "datetime1", "datetime10", "datetime11":
		s.fieldID++
		fmt.Fprintf(&b, `<a:fld id="{%08X-0400-4000-8000-%012X}" type="%s">`, s.n, s.fieldID, run.Field)
		closeTag = "</a:fld>"
	default:
		b.WriteString("<a:r>")
	}
	fmt.Fprintf(&b, `<a:rPr lang="en-US" altLang="zh-CN" sz="%d"`, max(100, min(400000, s.point(size*scale))))
	if run.Bold {
		b.WriteString(` b="1"`)
	}
	if run.Italic {
		b.WriteString(` i="1"`)
	}
	if run.Underline {
		b.WriteString(` u="sng"`)
	}
	if run.Strike {
		b.WriteString(` strike="sngStrike"`)
	}
	if run.Spacing != 0 {
		fmt.Fprintf(&b, ` spc="%d"`, min(400000, max(-400000, s.point(run.Spacing*scale))))
	}
	if run.Baseline != 0 {
		fmt.Fprintf(&b, ` baseline="%d"`, int64(math.Round(run.Baseline*100000)))
	}
	b.WriteString(">")
	b.WriteString(solid(cmp.Or(run.Color, "#17223b"), alpha))
	latin, east := typeface(run.Family)
	fmt.Fprintf(&b, `<a:latin typeface="%s"/><a:ea typeface="%s"/><a:cs typeface="%s"/></a:rPr><a:t>%s</a:t>%s`, latin, east, latin, xmlSafe(run.Text), closeTag)
	return b.String()
}
func (s *officeSlide) textBox(box *OfficeText, scale, alpha float64, cell bool) string {
	if box == nil || len(box.Paragraphs) == 0 {
		if cell {
			return "<a:txBody><a:bodyPr/><a:lstStyle/><a:p/></a:txBody>"
		}
		return ""
	}
	var b strings.Builder
	tag := "p:txBody"
	if cell {
		tag = "a:txBody"
	}
	b.WriteString("<" + tag + ">")
	wrap := "square"
	if box.NoWrap {
		wrap = "none"
	}
	inset := box.Insets
	fmt.Fprintf(&b, `<a:bodyPr wrap="%s" anchor="%s" lIns="%d" tIns="%d" rIns="%d" bIns="%d"><a:noAutofit/></a:bodyPr><a:lstStyle/>`, wrap, anchor(box.Vertical), s.px(inset[0]*scale), s.px(inset[1]*scale), s.px(inset[2]*scale), s.px(inset[3]*scale))
	for _, p := range box.Paragraphs {
		aligns := map[string]string{"right": "r", "end": "r", "center": "ctr", "justify": "just", "left": "l", "start": "l"}
		fmt.Fprintf(&b, `<a:p><a:pPr algn="%s" lvl="%d"`, cmp.Or(aligns[p.Align], "l"), max(0, min(8, p.Level)))
		if p.Bullet != "" {
			bulletWidth := float64(p.Level+1) * 24 * scale
			fmt.Fprintf(&b, ` marL="%d" indent="%d"`, s.px(bulletWidth), -s.px(18*scale))
		}
		b.WriteString(">")
		if p.LineHeight > 0 {
			// Office's "single" line includes font leading. CSS lineHeight
			// is relative to the em square. Use the measured logical line pitch.
			var maxSize float64
			for _, r := range p.Runs {
				maxSize = max(maxSize, r.Size)
			}
			if maxSize > 0 {
				fmt.Fprintf(&b, `<a:lnSpc><a:spcPts val="%d"/></a:lnSpc>`, min(158400, max(1, s.point(maxSize*p.LineHeight*scale))))
			}
		}
		fmt.Fprintf(&b, `<a:spcBef><a:spcPts val="%d"/></a:spcBef><a:spcAft><a:spcPts val="%d"/></a:spcAft>`, min(158400, max(0, s.point(p.Before*scale))), min(158400, max(0, s.point(p.After*scale))))
		switch p.Bullet {
		case "":
			b.WriteString("<a:buNone/>")
		case "number":
			b.WriteString(`<a:buAutoNum type="arabicPeriod"/>`)
		default:
			b.WriteString(`<a:buChar char="•"/>`)
		}
		b.WriteString("</a:pPr>")
		for _, run := range p.Runs {
			b.WriteString(s.run(run, scale, alpha))
		}
		b.WriteString("</a:p>")
	}
	return b.String() + "</" + tag + ">"
}
func anchor(key string) string {
	switch key {
	case "top", "flex-start":
		return "t"
	case "bottom", "flex-end":
		return "b"
	}
	return "ctr"
}
