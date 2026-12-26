package exporter

import (
	"fmt"
	"strings"
)

type cellSlot struct {
	cell   *OfficeCell
	dx, dy int
}

func tableSlots(t *OfficeTable) [][]cellSlot {
	w, h := len(t.Widths), len(t.Heights)
	if w < 1 || h < 1 || w*h > 50000 {
		return nil
	}
	slots := make([][]cellSlot, h)
	for j := range slots {
		slots[j] = make([]cellSlot, w)
	}
	for i := range t.Cells {
		c := &t.Cells[i]
		if c.Column < 0 || c.Row < 0 || c.Cols <= 0 || c.Rows <= 0 || c.Column+c.Cols > w || c.Row+c.Rows > h {
			return nil
		}
		for dy := range c.Rows {
			for dx := range c.Cols {
				spot := &slots[c.Row+dy][c.Column+dx]
				if spot.cell != nil {
					return nil
				}
				*spot = cellSlot{c, dx, dy}
			}
		}
	}
	for _, row := range slots {
		for _, slot := range row {
			if slot.cell == nil {
				return nil
			}
		}
	}
	return slots
}
func validTable(t *OfficeTable) bool {
	for _, n := range t.Widths {
		if n <= 0 {
			return false
		}
	}
	for _, n := range t.Heights {
		if n <= 0 {
			return false
		}
	}
	return tableSlots(t) != nil
}
func (s *officeSlide) table(o *OfficeObject) string {
	var b strings.Builder
	t, alpha := o.Table, float64(o.Node.Alpha)
	x, y, cx, cy := s.rect(o.Box)
	fmt.Fprintf(&b, `<p:graphicFrame><p:nvGraphicFramePr>%s<p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></p:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr firstRow="1"/><a:tblGrid>`, s.nv(o), x, y, cx, cy)
	var w, h float64
	for _, n := range t.Widths {
		w += n
	}
	for _, n := range t.Heights {
		h += n
	}
	for _, n := range t.Widths {
		fmt.Fprintf(&b, `<a:gridCol w="%d"/>`, max(1, int64(n/w*float64(cx))))
	}
	b.WriteString("</a:tblGrid>")
	for j, row := range tableSlots(t) {
		fmt.Fprintf(&b, `<a:tr h="%d">`, max(1, int64(t.Heights[j]/h*float64(cy))))
		for _, slot := range row {
			c := slot.cell
			b.WriteString("<a:tc")
			if slot.dy == 0 && c.Rows > 1 {
				fmt.Fprintf(&b, ` rowSpan="%d"`, c.Rows)
			}
			if slot.dx == 0 && c.Cols > 1 {
				fmt.Fprintf(&b, ` gridSpan="%d"`, c.Cols)
			}
			if slot.dy > 0 {
				b.WriteString(` vMerge="1"`)
			}
			if slot.dx > 0 {
				b.WriteString(` hMerge="1"`)
			}
			b.WriteString(">")
			var text *OfficeText
			if slot.dx == 0 && slot.dy == 0 {
				text = &c.Text
			}
			b.WriteString(s.textBox(text, o.Scale, alpha, true))
			in := c.Text.Insets
			fmt.Fprintf(&b, `<a:tcPr marL="%d" marT="%d" marR="%d" marB="%d" anchor="%s">`, s.px(in[0]*o.Scale), s.px(in[1]*o.Scale), s.px(in[2]*o.Scale), s.px(in[3]*o.Scale), anchor(c.Text.Vertical))
			for i, k := range []string{"lnL", "lnR", "lnT", "lnB"} {
				b.WriteString(s.line(k, c.Borders[i], c.Weights[i]*o.Scale, alpha, false))
			}
			b.WriteString(solid(c.Fill, alpha) + "</a:tcPr></a:tc>")
		}
		b.WriteString("</a:tr>")
	}
	s.tables++
	return b.String() + "</a:tbl></a:graphicData></a:graphic></p:graphicFrame>"
}
