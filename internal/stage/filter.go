package stage

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A filter renders only its object's bounds and works on premultiplied
// samples. Applying the same weights to color and coverage keeps transparent
// exports from acquiring a dark fringe. Sliding sums bound the cost even
// when the projected blur radius covers most of the image.
func blurPass(dst, src []byte, width, height, radius int, vertical bool) {
	inner, outer, step, stride := width, height, 4, width*4
	if vertical {
		inner, outer, step, stride = height, width, width*4, 4
	}
	size := 2*radius + 1
	for j := range outer {
		origin := j * stride
		var sum [4]int
		for k := 0; k < min(inner, radius); k++ {
			s := src[origin+k*step:][:4]
			for c := range 4 {
				sum[c] += int(s[c])
			}
		}
		for i := range inner {
			if i+radius < inner {
				s := src[origin+(i+radius)*step:][:4]
				for c := range 4 {
					sum[c] += int(s[c])
				}
			}
			if i > radius {
				s := src[origin+(i-radius-1)*step:][:4]
				for c := range 4 {
					sum[c] -= int(s[c])
				}
			}
			p := dst[origin+i*step:][:4]
			for c := range 4 {
				p[c] = uint8((sum[c] + radius) / size)
			}
		}
	}
}

func soften(img *image.RGBA, sigma float32) {
	if sigma < .35 {
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	tmp := make([]byte, len(img.Pix))
	// Three box convolutions approximate a Gaussian. Pick the two
	// adjacent odd widths whose combined variance is closest to sigma².
	ideal := float32(math.Sqrt(float64(4*sigma*sigma + 1)))
	r := max(0, int((ideal-1)*.5))
	k := min(3, max(0, int((sigma*sigma-float32(r*(r+1)))*3/float32(2*r+2)+.5)))
	if r == 0 && k == 0 {
		k = 1
	}
	for i := range 3 {
		rad := r
		if i < k {
			rad++
		}
		if rad == 0 {
			continue
		}
		blurPass(tmp, img.Pix, w, h, rad, false)
		blurPass(img.Pix, tmp, w, h, rad, true)
	}
}

func applyCover(pix []byte, x float32) {
	v := int(clamp(x)*255 + .5)
	for c := range 4 {
		pix[c] = byte((int(pix[c])*v + 127) / 255)
	}
}

func maskPath(w, h float32, a store.O) *ui.Path {
	switch a["mask"] {
	case "ellipse", "diamond", "hexagon":
		return outline(w, h, store.Str(a["mask"]))
	case "round":
		return roundedPath(w, h, value(a, "radius", 20))
	}
	return nil
}

func appearanceClip(a store.O, n *Node) *ui.Path {
	path := maskPath(n.Width, n.Height, a)
	if path == nil {
		return nil
	}
	if a["invert"] == true {
		path.MoveTo(0, 0).LineTo(n.Width, 0).LineTo(n.Width, n.Height).LineTo(0, n.Height).Close().FillRule(ui.EvenOdd)
	}
	return path
}

// RenderDraw uses a separate CPU painter. Its work is capped per surface;
// the normal unfiltered path keeps its native vector resolution.
func (r *Renderer) filtered(p *ui.Painter, n *Node, gray bool, feather store.O) bool {
	blur := min(24, max(0, n.Blur))
	if n.Width <= 0 || n.Height <= 0 {
		return false
	}
	px := max(.5, 3*blur)
	w, h := n.Width+2*px, n.Height+2*px
	scale := min(1, 2048/max(w, h), float32(math.Sqrt(390000/float64(w*h))))
	if blur >= 3 {
		scale = min(scale, max(.25, 2.5/blur))
	}
	if scale < .001 {
		return false
	}
	iw, ih := int(math.Ceil(float64(w*scale))), int(math.Ceil(float64(h*scale)))
	if iw < 1 || ih < 1 || r.used+iw*ih > 16<<20 {
		return false
	}
	r.used += iw * ih
	m := ui.Matrix{A: scale, D: scale, X: px * scale, Y: px * scale}
	source := *n
	source.Alpha = 1
	source.Blur = 0
	raster := transparentStage(iw, ih, func(cp *ui.Painter) { cp.Transform(m, func() { r.draw(cp, &source) }) })
	soften(raster, blur*scale)
	var soft *image.RGBA
	if path := appearanceClip(n.Appearance, n); path != nil && value(n.Appearance, "feather", 0) > 0 {
		soft = transparentStage(iw, ih, func(cp *ui.Painter) {
			cp.Transform(m, func() {
				cp.FillPath(path, colorOf(nil, "#ffffff", 1))
			})
		})
		soften(soft, min(48, value(n.Appearance, "feather", 0)*.5)*scale)
	}
	if gray || feather != nil || soft != nil {
		b := maskRect(feather, n.Width, n.Height)
		cx, cy := b.X+b.W/2, b.Y+b.H/2
		rad := float32(math.Hypot(float64(b.W), float64(b.H))) * .5 * traceFraction(feather)
		fuzz := max(.01, min(rad, value(feather, "feather", 0)))
		for j := range ih {
			y := (float32(j)+.5)/scale - px - cy
			for i := range iw {
				idx := j*raster.Stride + 4*i
				q := raster.Pix[idx:][:4]
				if gray {
					v := byte((54*int(q[0]) + 183*int(q[1]) + 19*int(q[2]) + 128) >> 8)
					q[0], q[1], q[2] = v, v, v
				}
				if soft != nil {
					applyCover(q, float32(soft.Pix[idx+3])/255)
				}
				if feather != nil {
					x := (float32(i)+.5)/scale - px - cx
					cover := clamp((rad - float32(math.Sqrt(float64(x*x+y*y)))) / fuzz)
					if feather["invert"] == true {
						cover = 1 - cover
					}
					applyCover(q, cover)
				}
			}
		}
	}
	dst := ui.Rect{X: -px, Y: -px, W: float32(iw) / scale, H: float32(ih) / scale}
	p.ImageRegion(ui.NewBitmap(raster), ui.Rect{W: float32(iw), H: float32(ih)}, dst, ui.ImageOptions{Tint: colorOf(nil, "#ffffff", n.Alpha)})
	return true
}
