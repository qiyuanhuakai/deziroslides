package engine

import (
	"cmp"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"github.com/qiyuanhuakai/deziroslides/internal/marks"
)

func matrixLabel(q core.GridEntry, s core.GridStyle) string {
	if !q.Present {
		return cmp.Or(s.Pending, "·")
	}
	switch v := q.Value.(type) {
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	}
	return cmp.Or(s.Missing, "—")
}

func readable(bg string) string {
	rgba, ok := motion.RGBA(bg)
	if ok && (.299*float64(rgba[0])+.587*float64(rgba[1])+.114*float64(rgba[2])) < 145 {
		return "#ffffff"
	}
	return "#091a2d"
}

// Rendering, accessible HTML, and chart picking all share the same clipped
// tile. Long display strings never change the address or value of a cell.
func (b *chart) matrix(ix *marks.MatrixIndex, cursor string) {
	if ix == nil {
		ix, _ = marks.OpenMatrix(b.cfg)
	}
	if ix == nil {
		b.warn("invalid_matrix")
		return
	}
	t, err := ix.Tile(cursor, nil)
	if err != nil {
		b.warn("invalid_cursor")
		return
	}
	s := t.Style
	fill, fg, header := cmp.Or(s.Fill, "#eef2fa"), cmp.Or(s.Ink, b.ink), cmp.Or(s.Header, b.ink)
	accent, source, trail := cmp.Or(s.Accent, "#2563eb"), cmp.Or(s.Source, "#cf6915"), cmp.Or(s.Trail, "#0a8976")
	nx := len(t.Columns)
	dx, dy := b.w/(float64(nx)+1), b.h/(float64(len(t.Rows))+.8)
	// Wider leading gutter for sequence keys and independent coordinate rows.
	longest := 1.
	for _, r := range t.Rows {
		longest = max(longest, estimatedLength(r.Label, 1))
	}
	gutter := min(b.w*.32, max(min(dx, dy), longest*min(dy*.46, 24)+10))
	dx = (b.w - gutter) / float64(nx)
	top := dy * .8
	d := min(dx, dy)
	pad := min(4., d*.055)
	label := func(v string, x, y, w, h, size float64, fg string, bold bool) {
		if v == "" || w < 3 || h < 3 {
			return
		}
		if utf8.RuneCountInString(v) > 128 {
			v = string([]rune(v)[:127]) + "…"
		}
		size = min(size, w/max(1, estimatedLength(v, 1)+.22), .67*h)
		if size < 3 {
			return
		}
		attrs := Object{"x": x, "y": y + .32*size, "text-anchor": "middle", "fill": fg, "font-size": size, "font-family": cmp.Or(str(b.style["fontFamily"]), "Segoe UI")}
		if bold {
			attrs["font-weight"] = 700
		}
		b.root.put("text", attrs).label = v
	}
	for j, c := range t.Columns {
		label(c.Label, gutter+(float64(j)+.5)*dx, top*.5, dx, top, min(d*.44, 22), header, true)
	}
	for i, r := range t.Rows {
		label(r.Label, gutter*.46, top+(float64(i)+.5)*dy, gutter*.9, dy, min(d*.44, 22), header, true)
	}
	type pt struct{ x, y float64 }
	path := map[int]pt{}
	for j, q := range t.Cells {
		if q.Visit > 0 {
			path[q.Visit] = pt{gutter + (float64(j%nx)+.5)*dx, top + (float64(j/nx)+.5)*dy}
		}
	}
	for _, q := range t.Cells {
		if q.Visit <= 1 {
			continue
		}
		p, ok := path[q.Visit-1]
		if !ok {
			continue
		}
		next := path[q.Visit]
		b.root.put("line", Object{"x1": p.x, "y1": p.y, "x2": next.x, "y2": next.y, "stroke": trail, "stroke-width": min(8., d*.14)})
	}
	for j, q := range t.Cells {
		row, col := t.Rows[j/nx], t.Columns[j%nx]
		x, y := gutter+float64(j%nx)*dx+pad, top+float64(j/nx)*dy+pad
		w, h := dx-2*pad, dy-2*pad
		st := b.part("point", col.Key, row.Key)
		bg := ink(st["bg"], fill)
		text := ink(st["color"], fg)
		if a := s.Scale; a != nil {
			if value, ok := q.Value.(float64); ok && st["bg"] == nil {
				bg = motion.ColorMix(a.Low, a.High, min(1., max(0., (value-a.Min)/(a.Max-a.Min))))
				text = ink(st["color"], readable(bg))
			}
		}
		border := ink(st["border"], "")
		if q.Mark != "" {
			bg = q.Mark
			text = readable(bg)
		}
		if q.Visit > 0 {
			bg = trail
			text = readable(bg)
		}
		if q.Source {
			border = source
		}
		if q.Active {
			bg = accent
			text = readable(bg)
		}
		v := matrixLabel(q, s)
		if b.hits {
			p := chartPart("point", col.Key, row.Key, col.Key, "rect", x, y, w, h, merge(st, Object{"bg": bg, "color": text}))
			p.Auto, p.Text = v, v
			b.Parts = append(b.Parts, p)
			if b.hide == p.Key {
				continue
			}
		}
		a := Object{"x": x, "y": y, "width": w, "height": h, "fill": bg, "rx": min(8., d*.125)}
		if border != "" {
			a["stroke"] = border
			a["stroke-width"] = min(3., pad*.85)
		}
		if !q.Present && !q.Active && q.Mark == "" {
			a["opacity"] = .55
		}
		if b.accessible {
			a["data-item"] = row.Key
			a["data-series"] = col.Key
			state := "value"
			if !q.Present {
				state = "pending"
			} else if q.Value == nil {
				state = "missing"
			}
			a["data-state"] = state
			if q.Active {
				a["data-active"] = "true"
			}
			if q.Visit > 0 {
				a["data-visit"] = q.Visit
			}
		}
		b.root.put("rect", a)
		label(v, x+w*.5, y+h*.5, w, h, math.Min(32, d*.5), text, q.Active || q.Source || q.Visit > 0 || q.Mark != "")
	}
}
