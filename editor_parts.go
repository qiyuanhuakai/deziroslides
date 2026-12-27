package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A cell, image, chart point or caption is a local rectangle in the same
// projective transform as its parent. Shift the origin before projecting.
func partNode(parent *stage.Node, rect ui.Rect) *stage.Node {
	n := *parent
	n.Width, n.Height = rect.W, rect.H
	a := parent.Transform
	z := 1 + a[6]*rect.X + a[7]*rect.Y
	if math.Abs(float64(z)) < 1e-5 {
		return parent
	}
	for i, v := range a {
		n.Transform[i] = v / z
	}
	n.Transform[4], n.Transform[5] = parent.Point(rect.X, rect.Y)
	var left, top, right, bottom float32
	for i, pt := range [4][2]float32{{0, 0}, {rect.W, 0}, {rect.W, rect.H}, {0, rect.H}} {
		x, y := n.Point(pt[0], pt[1])
		n.Quad[i] = [2]float32{x, y}
		if i == 0 {
			left, right, top, bottom = x, x, y, y
		}
		left, top, right, bottom = min(left, x), min(top, y), max(right, x), max(bottom, y)
	}
	n.Box = [4]float32{left, top, right - left, bottom - top}
	return &n
}
func partBorder(p *ui.Painter, tr canvasTransform, n *stage.Node, box ui.Rect, color s.Color, dash bool) {
	sub := partNode(n, box)
	for i, v := range sub.Quad {
		u := sub.Quad[(i+1)%4]
		a, b := tr.point(v[0], v[1]), tr.point(u[0], u[1])
		if dash {
			dashed(p, a, b, color, 1)
		} else {
			drawSegment(p, a.X, a.Y, b.X, b.Y, 1.6, color)
		}
	}
}
func partPoint(n *stage.Node, tr canvasTransform, x, y float32) ui.Point {
	at := tr.local(x, y)
	u, v, _ := n.Local(at.X, at.Y)
	return ui.Point{X: u, Y: v}
}
func partTransform(n *stage.Node, tr canvasTransform) ui.Matrix {
	m := n.Transform
	return ui.Matrix{A: m[0]*tr.k + tr.x*m[6], B: m[1]*tr.k + tr.y*m[6], C: m[2]*tr.k + tr.x*m[7], D: m[3]*tr.k + tr.y*m[7], X: tr.x + m[4]*tr.k, Y: tr.y + m[5]*tr.k, G: m[6], H: m[7]}
}

// Resize around a selected region, keeping the center of that region in
// place even if the image is rotated inside a scaled group.
func (e *nativeEditor) localRectPatch(n *stage.Node, rect ui.Rect) O {
	o := e.stateAt().Elements[n.ID]
	ox, oy := store.Num(o["x"], 0), store.Num(o["y"], 0)
	u, v := n.Point(n.Width/2, n.Height/2)
	x, y := n.Point(rect.X+rect.W/2, rect.Y+rect.H/2)
	dx, dy := float64(x-u), float64(y-v)
	if m, ok := e.frame.DragSpace[n.ID]; ok {
		dx, dy = m[0]*dx+m[2]*dy, m[1]*dx+m[3]*dy
	}
	return O{"x": roundCoord(ox + dx + float64(n.Width-rect.W)/2), "y": roundCoord(oy + dy + float64(n.Height-rect.H)/2), "w": roundCoord(float64(rect.W)), "h": roundCoord(float64(rect.H))}
}
