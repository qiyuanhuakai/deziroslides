package exporter

import (
	"cmp"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
)

func nativeOfficeTable(n *stage.Node, r *stage.Renderer, layout bool, hints *[]string) *OfficeTable {
	g := stage.TableGrid(n)
	if g.Columns == 0 || g.Rows <= g.First || len(g.Notes) > 0 || uint64(g.Columns)*uint64(g.Rows-g.First) > 50000 {
		return nil
	}
	fade := func(color string, a float32) string {
		if a == 1 {
			return color
		}
		rgb, opacity := colorValue(color, float64(a))
		if rgb == "" {
			return ""
		}
		return fmt.Sprintf("#%s%02x", rgb, int(math.Round(float64(opacity)*.00255)))
	}
	t := &OfficeTable{}
	for j := range g.Columns {
		t.Widths = append(t.Widths, float64(g.X[j+1]-g.X[j]))
	}
	overflow := false
	for i := g.First; i < g.Rows; i++ {
		t.Heights = append(t.Heights, float64(g.Y[i+1]-g.Y[i]))
		for j := range g.Columns {
			span := g.Span(i, j)
			if span.R != i || span.C != j {
				continue
			}
			st := g.Style(i, j)
			label := g.CellLabel(span, st)
			child := label.Node()
			cell := g.Region(span)
			text, met, _ := r.MeasuredText(&child)
			if met.Truncated || met.Width > child.Width+1 || met.Height > child.Height+1 {
				overflow = true
			}
			dx, dy := max(0, float64(label.Box.X-cell.X)), max(0, float64(label.Box.Y-cell.Y))
			block := nativeOfficeText(&child, text, met, [4]float64{dx, dy, dx, dy}, layout)
			block.NoWrap = block.NoWrap || label.Style["noWrap"] == true
			fill := g.Background(i, j, st)
			if fill == "" {
				fill = fade(cmp.Or(store.Str(n.Style["color"]), "#17223b"), .07)
			}
			entry := OfficeCell{Row: i - g.First, Column: j, Rows: span.LastR - i + 1, Cols: span.LastC - j + 1, Text: *block, Fill: fill}
			for side := range stage.TableSides {
				edge := g.Border(i, j, side, st)
				entry.Borders[side] = fade(edge.Color, edge.Fade)
				entry.Weights[side] = float64(edge.Width)
			}
			t.Cells = append(t.Cells, entry)
		}
	}
	if overflow {
		*hints = append(*hints, "CONTENT_OVERFLOW")
	}
	return t
}
