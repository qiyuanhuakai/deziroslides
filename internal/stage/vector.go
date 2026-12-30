package stage

import (
	"encoding/json"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine/vector"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type vectorKey struct{ from, to, pairs string }

func (r *Renderer) artwork(id string) vector.Artwork {
	if art, ok := r.contours[id]; ok {
		return art
	}
	if r.contours == nil || len(r.contours) >= 32 {
		r.contours = map[string]vector.Artwork{}
		r.blends = nil
	}
	var art vector.Artwork
	if a := store.Obj(r.resources[id]); a != nil && a["mediaType"] == "image/svg+xml" {
		raw, release, err := store.RenderBytes(a)
		if err == nil {
			art = vector.Parse(raw)
			release()
		}
	}
	r.contours[id] = art
	return art
}

func (r *Renderer) program(from, to string, src, dst vector.Artwork, m store.O) vector.Program {
	k := vectorKey{from: from, to: to}
	if v := m["pairs"]; v != nil {
		key, _ := json.Marshal(v)
		k.pairs = string(key)
	}
	if plan, ok := r.blends[k]; ok {
		return plan
	}
	// The cache is local to this renderer and invalidated when either
	// asset changes. An entry now covers the whole artwork.
	if r.blends == nil || len(r.blends) >= 32 {
		r.blends = map[vectorKey]vector.Program{}
	}
	var plan vector.Program
	if to == "" {
		plan = vector.Trace(src)
	} else {
		plan = vector.Morph(src, dst, vector.Pairs(m))
	}
	r.blends[k] = plan
	return plan
}

func vectorInk(c vector.Color, alpha float32) s.Color {
	return tint(s.Color{R: c.R, G: c.G, B: c.B, A: c.A}, alpha)
}

func (r *Renderer) drawVector(p *ui.Painter, box ui.Rect, plan vector.Program, t, alpha float32, trace store.O) {
	if alpha <= 0 {
		return
	}
	fraction := float32(1)
	if trace != nil {
		fraction = traceFraction(trace)
		if fraction <= 0 {
			return
		}
	}
	scale := float32(math.Sqrt(float64(box.W) * float64(box.H)))
	for _, l := range plan {
		look := l.At(t)
		fill, stroke := vectorInk(look.Fill, alpha), vectorInk(look.Stroke, alpha)
		width := min(2048, look.Width*scale)
		if trace != nil {
			if trace["color"] != nil {
				stroke = colorOf(trace["color"], "#519fcf", alpha)
			} else if stroke.A == 0 {
				stroke = fill
			}
			width = max(1, width)
			fill = tint(fill, clamp((fraction-.7)/.3))
		}
		if fill.A == 0 && (stroke.A == 0 || width <= 0) {
			continue
		}
		path := new(ui.Path)
		if l.EvenOdd {
			path.FillRule(ui.EvenOdd)
		} else {
			path.FillRule(ui.NonZero)
		}
		for _, loop := range l.Loops {
			for i := range loop.Left {
				q := loop.At(i, float64(t))
				x, y := box.X+float32(q.X)*box.W, box.Y+float32(q.Y)*box.H
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			if loop.Closed {
				path.Close()
			}
		}
		if fill.A > 0 {
			p.FillPath(path, fill)
		}
		if stroke.A > 0 && width > 0 {
			p.StrokePath(path.Trim(0, fraction), width, stroke)
		}
	}
}

func (r *Renderer) vectorMotion(p *ui.Painter, n *Node, box ui.Rect, svg *ui.SVG, ink s.Color) bool {
	for _, m := range n.Motion {
		if dest := store.Obj(m["destination"]); dest != nil {
			id := store.Str(dest["x-assetId"])
			if id == "" || r.ensure(id) != nil || r.vectors[id] == nil {
				return false
			}
			src, dst := r.artwork(n.Asset), r.artwork(id)
			if len(src) > 0 && len(dst) > 0 {
				r.drawVector(p, box, r.program(n.Asset, id, src, dst, m), clamp(value(m, "r", 0)), n.Alpha, nil)
			} else {
				t := clamp(value(m, "r", 0))
				r.svg(p, svg, box, ink, n.Alpha*(1-t))
				r.svg(p, r.vectors[id], box, ink, n.Alpha*t)
			}
			return true
		}
		if m["kind"] == "trace" || m["kind"] == "write" {
			if m["reverse"] != true && traceFraction(m) >= 1 {
				continue
			}
			src := r.artwork(n.Asset)
			if len(src) == 0 {
				continue
			}
			r.drawVector(p, box, r.program(n.Asset, "", src, nil, nil), 0, n.Alpha, m)
			return true
		}
	}
	return false
}
