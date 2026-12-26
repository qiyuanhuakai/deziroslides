package stage

import (
	"html"
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Each row carries exactly the chart pose sampled by the shared motion
// engine. The native table supplies measured cell centers during a morph.
type DataPlot struct {
	Ink, Title, Metric, KeyID, ValueID, MaxLabel string
	Highlight                                    float32
	Domain                                       struct{ Min, Max, Unit, Span float64 }
	Pos                                          plotPose
	Items                                        []plotRow
}
type plotPose struct {
	X, Y, BW, Height, Angle, TX, TY, KX, KY                    float32
	Wheel, P, Base, Scale, Inner, CX, CY, Step, Table, Summary float32
}
type plotRow struct {
	ID, Label, Content, Color string
	Present, Focus            bool
	Q                         plotPose
	Size                      float32
}
type plotCells struct{ key, value ui.Rect }

func (r *Renderer) morphChart(p *ui.Painter, n *Node, b ui.Rect) {
	g := n.Plot
	q := g.Pos
	ink := colorOf(g.Ink, "#334155", n.Alpha)
	w, h := b.W, b.H
	count := len(g.Items)
	if count == 0 || w <= 0 || h <= 0 {
		return
	}
	cells := map[string]*plotCells{}
	if n.Kind == "table" && q.Table > 0 {
		for _, it := range g.Items {
			cells[it.ID] = new(plotCells)
		}
		if q.Summary > 0 && n.Data["header"] != false {
			cells[""] = new(plotCells)
		}
		original := *n
		original.Alpha *= clamp(q.Table)
		r.table(p, &original, b, cells)
	}
	label := func(x, y, width, size, weight float32, raw string, c s.Color) {
		if size < .2 || c.A == 0 {
			return
		}
		r.Label(p, ui.Rect{X: b.X + x - .5*width, Y: b.Y + y - size*.84, W: width, H: size * 1.68}, html.EscapeString(raw), size, weight, c, "center")
	}
	band := h * .94 / float32(count+1)
	if fade := q.P * (1 - q.Wheel) * (1 - q.Summary); fade > 0 && g.Domain.Unit > 0 {
		for i := 0; i <= 12; i++ {
			tick := g.Domain.Min + float64(i)*g.Domain.Unit
			if tick > g.Domain.Max+g.Domain.Unit*.0001 || tick == g.Domain.Max && g.Domain.Min == 0 && i > 3 {
				break
			}
			y := (q.Base - float32(tick)*q.Scale) * h / n.Height
			a, sw := float32(.22), float32(1)
			if tick == 0 {
				a = .5
				sw = 2
			}
			p.Line(b.X+w*.082, b.Y+y, b.X+w*.918, b.Y+y, sw, tint(ink, a*fade))
			label(w*.056, y, w*.095, h*.03051, 400, strconv.FormatFloat(tick, 'g', 5, 64), tint(ink, .74*fade))
		}
	}
	tabular := q.Summary
	if n.Kind != "table" {
		tabular += q.Table
	}
	if tabular > 0 {
		grid := tint(ink, .24*tabular)
		for i := 0; i <= count; i++ {
			y := b.Y + h*.03 + float32(i+1)*band
			p.Line(b.X+w*.024, y, b.X+w*.976, y, 1, grid)
		}
		a, z, zero := w*.133, w*.862, w*float32(.255-.49*g.Domain.Min/max(.00001, g.Domain.Span))
		if q.Table > q.Summary && n.Kind != "table" {
			a, z, zero = w*.27, w*.73, .5*w
		}
		p.Line(b.X+zero, b.Y+h*.03+band, b.X+zero, b.Y+h*.97, 1, grid)
		for i, val := range []string{g.Title, g.Metric} {
			x, y, opacity := []float32{a, z}[i], h*.03+.5*band, tabular
			if header := cells[""]; header != nil {
				cell := []ui.Rect{header.key, header.value}[i]
				if cell.W > 0 {
					x += q.Table * (cell.X + .5*cell.W - b.X - x)
					y += q.Table * (cell.Y + .5*cell.H - b.Y - y)
					opacity = 1
				}
			}
			label(x, y, .238*w, min(band*.46, h*.05), 600, val, tint(ink, opacity))
		}
	}
	if q.Wheel > 0 {
		cx, cy := q.CX*w/n.Width, q.CY*h/n.Height
		for _, radius := range []float32{0, h * .095, h * .19} {
			p.StrokePath(new(ui.Path).Circle(b.X+cx, b.Y+cy, q.Inner*h/n.Height+radius), 1, tint(ink, .3*q.Wheel))
		}
		label(cx, cy, w*.2, h*.04, 500, strconv.Itoa(count), tint(ink, q.Wheel))
	}
	drawn := false
	for i, row := range g.Items {
		v := row.Q
		fg := colorOf(row.Color, "#2373b9", n.Alpha)
		if pair := cells[row.ID]; pair != nil && pair.value.W > 0 {
			// The invisible bar ends at this actual cell too. Otherwise it
			// briefly crosses the next column as it fades into the table.
			v.X += v.Table * ((pair.value.X+.5*pair.value.W-b.X)*n.Width/w - n.Width*.73)
			v.Y += v.Table * ((pair.value.Y+.5*pair.value.H-b.Y)*n.Height/h - n.Height*(.03+.94*(1.5+float32(i))/float32(count+1)))
			v.BW += v.Table * (pair.value.W*n.Width/w*.93 - n.Width*.39)
		}
		c, si := float32(math.Cos(float64(v.Angle))), float32(math.Sin(float64(v.Angle)))
		length := max(0, float32(math.Abs(float64(v.Height))))
		if row.Present && length > .01 && v.Table < 1 {
			sw := min(length, 3)
			color := tint(fg, 1-v.Table)
			box := ui.Rect{X: -v.BW / 2, Y: min(0, -v.Height), W: v.BW, H: length}
			p.Transform(ui.Matrix{A: c * w / n.Width, B: si * h / n.Height, C: -si * w / n.Width, D: c * h / n.Height, X: b.X + v.X*w/n.Width, Y: b.Y + v.Y*h/n.Height}, func() {
				p.FillGradient(box, ui.LinearGradient{From: tint(color, .86), To: tint(color, .22), Angle: 180}, min(h*.02, length/4, v.BW/3))
				if v.Height < 0 {
					box.Y += length - sw
				}
				box.H = sw
				p.Fill(box, color, 1.5)
			})
		}
		tx, ty, kx, ky := v.TX*w/n.Width, v.TY*h/n.Height, v.KX*w/n.Width, v.KY*h/n.Height
		valueW, keyW := max(v.Step*.99, w*.12), v.Step*.98
		if v.Wheel > .1 {
			keyW = max(keyW, w*.21)
		}
		table := v.Summary + v.Table
		if table > 0 {
			keyW += table * (w*.241 - keyW)
			valueW += table * (w*.241 - valueW)
		}
		if pair := cells[row.ID]; pair != nil && v.Table > 0 {
			if cell := pair.key; cell.W > 0 {
				kx += v.Table * (cell.X + .5*cell.W - b.X - w*.27)
				ky += v.Table * (cell.Y + .5*cell.H - b.Y - h*.03 - band*1.5 - band*float32(i))
				keyW += v.Table * (cell.W*.94 - keyW)
			}
			if cell := pair.value; cell.W > 0 {
				tx += v.Table * (cell.X + .5*cell.W - b.X - w*.73)
				ty += v.Table * (cell.Y + .5*cell.H - b.Y - h*.03 - band*1.5 - band*float32(i))
				valueW += v.Table * (cell.W*.94 - valueW)
			}
		}
		if v.Table > .35 || !row.Present {
			fg = ink
		} else if v.P < .7 {
			fg = colorOf(nil, "#092335", n.Alpha)
		}
		size := row.Size * h / n.Height
		label(tx, ty, valueW, size, 700, row.Content, fg)
		labelSize := min(h*(.0407-.0102*v.Wheel), v.Step*.24)
		labelSize += table * (min(band*.49, h*.055) - labelSize)
		if v.Height < 0 && v.P > 0 {
			ky += (-v.Height + .061*n.Height) * h / n.Height * (1 - table) * (1 - v.Wheel) * v.P
		}
		label(kx, ky, keyW, labelSize, 400, row.Label, tint(ink, 1-3.95*v.Wheel*(1-v.Wheel)))
		if !drawn && row.Focus && g.Highlight > 0 {
			drawn = true
			label(tx, ty-size*1.22, valueW, h*.032, 600, g.MaxLabel, tint(fg, g.Highlight*(1-v.Wheel)*(1-table)))
		}
	}
}
