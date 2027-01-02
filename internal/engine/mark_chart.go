package engine

import (
	"math"
	"reflect"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/marks"
)

// A chart may sit behind hundreds of consecutive animation samples. Keep
// one rendering per visible immutable chart, indexed by the data that
// actually affects the drawing. No cache outlives the deck.
type chartKeyData struct {
	dataset, config, style, palette reflect.Value
	width, height                   float64
	accessible                      bool
	cursor                          string
}
type chartMemo struct {
	key        chartKeyData
	svg        string
	generation uint64
	index      *marks.Replay
}

func (d *Deck) chart(o Object, m []Object, accessible bool) string {
	if len(m) > 0 {
		return chartSVG(o, m, accessible)
	}
	id := str(o["id"])
	k := chartKeyData{reflect.ValueOf(o["x-dataset"]), reflect.ValueOf(o["x-data"]), reflect.ValueOf(o["style"]), reflect.ValueOf(o["x-chartColors"]), num(o["w"], 0), num(o["h"], 0), accessible, str(o["x-gridCursor"])}
	a := d.charts[id]
	if a.svg == "" || a.key != k {
		cfg := obj(o["x-data"])
		if a.key.config != k.config {
			a.index = nil
			if cfg["chartType"] == "matrix" || cfg["chartType"] == "marks" {
				a.index, _ = marks.Open(cfg)
			}
		}
		a.key = k
		a.svg = renderChart(o, obj(o["x-dataset"]), cfg, nil, false, accessible, a.index).SVG
		if d.charts == nil {
			d.charts = map[string]chartMemo{}
		}
	}
	a.generation = d.paintGeneration
	d.charts[id] = a
	return a.svg
}
func (d *Deck) expireCharts() {
	for id, s := range d.charts {
		if s.generation != d.paintGeneration {
			delete(d.charts, id)
		}
	}
}

func (b *chart) marks(l *marks.Replay, cursor string) {
	ix, err := l.AtCursor(cursor)
	if err != nil {
		b.warn("invalid_marks")
		return
	}
	sx, sy := b.w/numeric(b.cfg["viewWidth"], b.w, 1, 1e6), b.h/numeric(b.cfg["viewHeight"], b.h, 1, 1e6)
	var buf strings.Builder
	last := ""
	n := 0
	flush := func() {
		if n == 0 {
			return
		}
		// Separate subpaths retain direction and row order. Limit path lengths
		// for renderers with a bounded tessellation buffer.
		b.root.put("path", Object{"d": buf.String(), "fill": last, "fill-rule": "nonzero"})
		buf.Reset()
		n = 0
	}
	for j := range l.Count {
		m := ix.At(j)
		if m.Opacity <= 0 {
			continue
		}
		x, y := m.X*sx, m.Y*sy
		w, h := m.Width*sx, m.Height*sy
		color := ink(m.Fill, b.ink)
		var st Object
		if b.cfg["partStyles"] != nil || b.hits {
			st = b.part("point", l.ID, m.Key)
			color = ink(st["bg"], color)
		}
		if b.hits {
			if st == nil {
				st = Object{"bg": color}
			}
			part := chartPart("point", l.ID, m.Key, "", l.Kind, x-w*.5, y-h*.5, w, h, st)
			if l.Kind == "label" {
				part.Shape = "text"
				part.Text = m.Label
				part.Auto = m.Label
			} else if l.Kind == "line" {
				ex, ey := m.EndX*sx, m.EndY*sy
				part = chartPart("point", l.ID, m.Key, "", "lines", min(x, ex), min(y, ey), math.Abs(ex-x), math.Abs(ey-y), st, x, y, ex, ey)
			}
			b.Parts = append(b.Parts, part)
			if b.hide == part.Key {
				continue
			}
		}
		if l.Count > 1024 && m.Opacity == 1 && len(color) == 7 && (l.Kind == "circle" || l.Kind == "rect") && !m.Missing {
			if last != color || n >= 256 {
				flush()
			}
			last = color
			n++
			if l.Kind == "circle" {
				arcs := "a" + coords(w/2, h/2) + " 0 1 0 "
				buf.WriteString("M" + coords(x-w/2, y) + arcs + coords(w, 0) + arcs + coords(-w, 0) + "Z")
			} else {
				buf.WriteString("M" + coords(x-w/2, y-h/2) + "h" + numberText(w) + "v" + numberText(h) + "h" + numberText(-w) + "Z")
			}
			continue
		}
		flush()
		attrs := Object{"fill": color, "opacity": m.Opacity}
		if b.accessible {
			attrs["data-item"] = m.Key
			attrs["data-series"] = l.ID
		}
		if m.Missing {
			attrs["fill"] = "none"
			attrs["stroke"] = color
			attrs["stroke-dasharray"] = "2 2"
		}
		switch l.Kind {
		case "circle":
			attrs["cx"], attrs["cy"], attrs["rx"], attrs["ry"] = x, y, w*.5, h*.5
			b.root.put("ellipse", attrs)
		case "rect":
			attrs["x"], attrs["y"], attrs["width"], attrs["height"] = x-w*.5, y-h*.5, w, h
			b.root.put("rect", attrs)
		case "label":
			attrs["x"], attrs["y"], attrs["font-size"], attrs["text-anchor"] = x, y+.32*h, h, "middle"
			attrs["font-family"] = str(or(b.style["fontFamily"], "Segoe UI"))
			b.root.put("text", attrs).label = m.Label
		case "line":
			attrs["stroke"], attrs["stroke-width"] = color, w
			attrs["x1"], attrs["y1"], attrs["x2"], attrs["y2"] = x, y, m.EndX*sx, m.EndY*sy
			b.root.put("line", attrs)
		}
	}
	flush()
}
