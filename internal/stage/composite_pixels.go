package stage

import (
	"image"
	"image/draw"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

// In a stack the halo is a pending underlay. An effect-only mask or blur
// does not touch the original stroke. Any full-layer pass first resolves
// that underlay with ordinary source-over.
func (r *Renderer) applyLayer(img *image.RGBA, b layerBox, run *CompositeRun, prior []preparedLayer) {
	var halo *image.RGBA
	merge := func() {
		if halo == nil {
			return
		}
		draw.Draw(halo, halo.Bounds(), img, image.Point{}, draw.Over)
		copy(img.Pix, halo.Pix)
		halo = nil
	}
	for _, e := range run.Effects {
		dst := img
		if e["scope"] == "effect" {
			if halo == nil {
				continue
			}
			dst = halo
		} else {
			merge()
		}
		switch e["kind"] {
		case "glow":
			halo = cloneRGBA(dst)
			soften(halo, b.scale*value(e, "radius", 8))
			ink := colorOf(e["color"], "#65E6F4", 1)
			amount := value(e, "strength", 1.45)
			for i := 0; i < len(halo.Pix); i += 4 {
				c := halo.Pix[i:][:4]
				a := min(255, int(float32(c[3])*amount+.5))
				c[0], c[1], c[2], c[3] = byte((int(ink.R)*a+127)/255), byte((int(ink.G)*a+127)/255), byte((int(ink.B)*a+127)/255), byte(a)
			}
		case "blur":
			soften(dst, b.scale*value(e, "radius", 8))
		case "motionBlur":
			dx, dy := value(e, "dx", 0)*b.scale, value(e, "dy", 0)*b.scale
			if math.Hypot(float64(dx), float64(dy)) >= .5 {
				blurTrail(dst, dx, dy, max(2, min(16, int(value(e, "samples", 8)))))
			}
		case "mask":
			mask := transparentStage(b.w, b.h, func(p *ui.Painter) { r.drawMask(p, b, run, e) })
			soften(mask, value(e, "feather", 0)*b.scale)
			for i := 0; i < len(dst.Pix); i += 4 {
				a := mask.Pix[i+3]
				if e["invert"] == true {
					a = 255 - a
				}
				applyCover(dst.Pix[i:], float32(a)/255)
			}
		case "texture":
			addPattern(dst, b, e)
		case "blend":
			var background *image.RGBA
			if e["mode"] != "normal" {
				background = ui.RenderDraw(b.w, b.h, 1, func(p *ui.Painter, box ui.Rect) {
					p.Fill(box, colorOf(run.Frame.Background, "#FFFFFF", 1), 0)
					mat := b.transform()
					p.Transform(mat, func() { r.paintBacking(p, run, prior, mat) })
				})
			}
			mixBacking(dst, background, e)
		}
	}
	merge()
}
func (r *Renderer) drawMask(cp *ui.Painter, b layerBox, run *CompositeRun, e store.O) {
	if id := store.Str(e["maskId"]); id != "" {
		if n := run.Masks[id]; n != nil && n.Alpha > 0 {
			cp.Transform(n.Matrix().Then(b.transform()), func() { q := *n; r.layer(cp, &q) })
		}
		return
	}
	box := b.maskRect(e)
	white := s.RGB(255, 255, 255)
	if e["shape"] == "ellipse" {
		cp.Transform(ui.Matrix{A: 1, D: 1, X: box.X, Y: box.Y}, func() { cp.FillPath(outline(box.W, box.H, "ellipse"), white) })
	} else {
		cp.Fill(box, white, 0)
	}
}

// Integrate premultiplied samples, including the uncovered part of the
// shutter. Offsets come from two projected positions on the scene clock.
func blurTrail(dst *image.RGBA, dx, dy float32, n int) {
	src := cloneRGBA(dst)
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	var shift [16][2]int
	for i := range n {
		u := float64(i) / float64(n-1)
		shift[i] = [2]int{int(math.Round(float64(dx) * u)), int(math.Round(float64(dy) * u))}
	}
	for y := range h {
		for x := range w {
			var sum [4]int
			for _, off := range shift[:n] {
				u, v := x-off[0], y-off[1]
				if u < 0 || u >= w || v < 0 || v >= h {
					continue
				}
				q := src.Pix[(v*w+u)*4:][:4]
				for k := range 4 {
					sum[k] += int(q[k])
				}
			}
			pixel := dst.Pix[(y*w+x)*4:][:4]
			for k := range 4 {
				pixel[k] = byte((sum[k] + n/2) / n)
			}
		}
	}
}
func patternCode(e store.O) int {
	switch e["pattern"] {
	case "grain":
		return 1
	case "checks":
		return 2
	}
	return 0
}
func patternPhase(x, y float32, mode int, seed float32) float32 {
	switch mode {
	case 1:
		// Small integer coefficients keep this deterministic in float shaders.
		q := float32(math.Floor(float64(x)))*37 + float32(math.Floor(float64(y)))*101 + seed
		q -= 251 * float32(math.Floor(float64(q/251)))
		return float32(math.Mod(float64(q*q+17*q), 251)) / 251
	case 2:
		return float32(math.Mod(math.Floor(float64(x))+math.Floor(float64(y)), 2))
	}
	q := (x + y) * .5
	return clamp(1 - 4*float32(math.Abs(float64(q-float32(math.Floor(float64(q)))-.5))))
}
func addPattern(dst *image.RGBA, b layerBox, e store.O) {
	k := 1 / (b.scale * value(e, "period", 10))
	opacity := value(e, "opacity", .4)
	mode, seed := patternCode(e), value(e, "seed", 1)
	col := colorOf(e["color"], "#FFFFFF", 1)
	for y := range b.h {
		for x := range b.w {
			p := dst.Pix[(y*b.w+x)*4:][:4]
			if p[3] == 0 {
				continue
			}
			strength := opacity * patternPhase((float32(x)+.5)*k, (float32(y)+.5)*k, mode, seed)
			mix := func(v, ink byte) byte {
				return byte(float32(v)*(1-strength) + float32(ink)*float32(p[3])/255*strength + .5)
			}
			p[0], p[1], p[2] = mix(p[0], col.R), mix(p[1], col.G), mix(p[2], col.B)
		}
	}
}

// Store the blended foreground only, preserving its own coverage. Neither
// the background nor unrelated elements become part of a PPTX picture.
func mixBacking(dst, bg *image.RGBA, e store.O) {
	alpha := value(e, "opacity", 1)
	for i := 0; i < len(dst.Pix); i += 4 {
		p := dst.Pix[i:][:4]
		if p[3] == 0 {
			continue
		}
		if bg != nil {
			for k := range 3 {
				a := float32(p[3])
				x, y := float32(p[k])/a, float32(bg.Pix[i+k])/255
				switch e["mode"] {
				case "screen":
					x = 1 - (1-x)*(1-y)
				case "multiply":
					x = x * y
				case "overlay":
					if y < .5 {
						x = 2 * x * y
					} else {
						x = 1 - 2*(1-y)*(1-x)
					}
				}
				p[k] = byte(clamp(x)*a + .5)
			}
		}
		if alpha != 1 {
			applyCover(p, alpha)
		}
	}
}
