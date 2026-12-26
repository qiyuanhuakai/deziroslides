package main

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// The master lives in a 100-unit square. Render directly from these paths
// for each desktop scale instead of downsampling a small icon repeatedly.
var logoSizes = []int{256, 128, 96, 64, 48, 40, 32, 24, 20, 16}

func rgb(a, b uint32, t float64) color.RGBA {
	t = min(1, max(0, t))
	v := func(n uint) uint8 { return uint8(float64(a>>n&255)*(1-t) + float64(b>>n&255)*t + .5) }
	return color.RGBA{v(16), v(8), v(0), 255}
}
func logo(size int) image.Image {
	n := size * 4
	if size < 128 {
		n = size * 8
	}
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for j := range n {
		for i := range n {
			x, y := (float64(i)+.5)*100/float64(n), (float64(j)+.5)*100/float64(n)
			box := func(left, top, right, bottom, r float64) bool {
				dx := max(left+r-x, x-right+r, 0)
				dy := max(top+r-y, y-bottom+r, 0)
				return dx*dx+dy*dy <= r*r
			}
			pill := func(a, b, c, d, r float64) bool {
				u, v := c-a, d-b
				t := min(1, max(0, ((x-a)*u+(y-b)*v)/(u*u+v*v)))
				dx, dy := x-a-t*u, y-b-t*v
				return dx*dx+dy*dy <= r*r
			}
			play := func(left, mid, right, h, r float64) bool {
				return x >= left && math.Abs(y-mid) < (right-x)*h/(right-left) || pill(left, mid-h, left, mid+h, r) || pill(left, mid-h, right, mid, r) || pill(left, mid+h, right, mid, r)
			}
			if !box(3, 3, 97, 97, 23) {
				continue
			}
			v := (x*.48 + y*.78 - 13) / 100
			c := rgb(0x8784cd, 0x434577, v)
			if box(4.15, 4.15, 95.85, 95.85, 22) {
				c = rgb(0x4c459e, 0x191c48, v)
			}
			shadow := rgb(0x302975, 0x0f1336, v)
			paper := rgb(0xfffeff, 0xc1bdff, (y*.66+x*.58-31)/56)
			mint := rgb(0xa2f4df, 0x45c8c0, (x*.65+y*.45-40)/39)
			violet := rgb(0xb4aaff, 0x8069dc, (y+x*.4-38)/52)
			ink := rgb(0x5145a4, 0x362574, (x+y-71)/39)

			// Projection screen, two feet and a small offset under the screen.
			if box(19, 26, 81, 70, 7) || pill(50, 62, 35, 81, 3.5) || pill(50, 62, 65, 81, 3.5) {
				c = shadow
			}
			foot := 3.3
			if size <= 24 {
				foot = 4
			}
			if pill(50, 59, 35, 78, foot) || pill(50, 59, 65, 78, foot) {
				c = violet
			}
			if box(19, 24, 81, 66, 7) {
				c = violet
			}
			if box(19, 22, 81, 62, 7) {
				c = paper
			}
			if box(16, 20, 84, 28, 4) {
				c = mint
			}
			// At shell sizes the gap between the triangle and the chevron
			// would be less than a pixel. Keep a larger, centered play mark.
			if size <= 24 {
				if play(44.2, 45, 59.4, 9.3, 2.6) {
					c = ink
				}
			} else {
				if play(39, 45, 53.5, 9.3, 2.25) {
					c = ink
				}
				if pill(54.5, 35.9, 67.4, 45, 2.4) || pill(54.5, 54.1, 67.4, 45, 2.4) {
					c = violet
				}
			}
			img.SetRGBA(i, j, c)
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out
}
