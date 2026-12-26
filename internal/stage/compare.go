package stage

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A manually moved divider belongs to this presentation, not the document.
// Scope it by scene and action: authors may reuse an object ID in other scenes.
func (r *Renderer) MoveDivider(hit Hit, x, y float32) bool {
	n := hit.Node
	if n == nil || hit.Frame == nil || n.Comparison == nil || n.Width <= 0 {
		return false
	}
	u, _, _ := n.Local(x, y)
	if r.splits == nil {
		r.splits = map[[3]string]float32{}
	}
	r.splits[[3]string{hit.Frame.Scene, n.ID, n.Comparison.ID}] = clamp(u / n.Width)
	return true
}

func (r *Renderer) ResetDividers() { clear(r.splits) }

func (r *Renderer) compare(p *ui.Painter, f *Frame, n *Node) {
	c := n.Comparison
	portion, ok := r.splits[[3]string{f.Scene, n.ID, c.ID}]
	if !ok {
		portion = clamp(c.Fraction)
	}
	x, w, h := portion*n.Width, n.Width, n.Height
	if w <= 0 || h <= 0 {
		return
	}
	if x < w {
		p.Clip(ui.Rect{X: x, W: w - x, H: h}, 0, func() {
			ref := f.ByID(c.Reference)
			if ref == nil || ref.ID == n.ID {
				if !r.filtered(p, n, true, nil) {
					r.layer(p, n)
				}
				return
			}
			other := *ref
			other.Width, other.Height, other.Alpha = w, h, n.Alpha
			r.layer(p, &other)
		})
	}
	accent := tint(s.RGB(39, 114, 198), n.Alpha)
	white := tint(s.RGB(255, 255, 255), n.Alpha)
	p.Line(x, 0, x, h, 4, tint(accent, .45))
	p.Line(x, 0, x, h, 2, white)
	size := min(18, h*.36, w*.18)
	handle := ui.Rect{X: x - size*.5, Y: h*.5 - size*.83, W: size, H: 1.66 * size}
	p.Shadow(handle, size/2, 0, 1, 6, 1, tint(accent, .33))
	p.Fill(handle, white, size/2)
	p.Border(handle, accent, 2, size/2)
	for _, dx := range []float32{-.1, .1} {
		p.Line(x+dx*size, h*.5-.23*size, x+dx*size, h*.5+.23*size, 1.35, accent)
	}
}
