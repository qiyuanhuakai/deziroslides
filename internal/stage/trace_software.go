package stage

import (
	"image"
	"math"
	"runtime"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

// The software painter anti-aliases each projected image rectangle. Drawing
// adjacent mask tiles through ImageRegion would attenuate both sides of
// every seam. Instead, assign a pixel center to one core, then sample its
// apron and composite once. The hardware painter does this in the shader.
type traceSpan struct {
	alpha        []byte
	bounds       image.Rectangle
	tileX, tileY float32
	inverse      ui.Matrix
	ink          s.Color
	corner       ui.Point
}

func traceBounds(m ui.Matrix, x, y, w, h float32) image.Rectangle {
	u, v := m.A*x+m.C*y+m.X, m.B*x+m.D*y+m.Y
	x0 := u + min(0, m.A*w) + min(0, m.C*h)
	x1 := u + max(0, m.A*w) + max(0, m.C*h)
	y0 := v + min(0, m.B*w) + min(0, m.D*h)
	y1 := v + max(0, m.B*w) + max(0, m.D*h)
	return image.Rect(int(math.Floor(float64(x0))), int(math.Floor(float64(y0))), int(math.Ceil(float64(x1))), int(math.Ceil(float64(y1))))
}

func (c *traceCache) composite(draws []traceDraw, view ui.Matrix, w, h int) *ui.Bitmap {
	box := image.Rect(0, 0, w, h)
	pixels := image.NewRGBA(box)
	workers := min(6, runtime.GOMAXPROCS(0), h)
	bands := make([][]traceSpan, workers)
	for i := range draws {
		d := &draws[i]
		pose := d.projection(view)
		inv := inverseTrace(pose)
		corner := d.edge()
		c.visit(d, func(sheet traceSheet, tiles []traceTileRef, end int, ink s.Color) {
			for j, t := range tiles {
				if t.last >= end {
					continue
				}
				x, y := float32(t.x), float32(t.y)
				b := sheet.boxes[j]
				if b.w == 0 {
					continue
				}
				region := traceBounds(pose, x+float32(b.x), y+float32(b.y), float32(b.w), float32(b.h)).Intersect(box)
				if region.Empty() {
					continue
				}
				c.stats.Tiles++
				span := traceSpan{sheet.alpha[j*traceStride*traceStride:][:traceStride*traceStride], region, x, y, inv, ink, ui.Point{X: corner.X - x, Y: corner.Y - y}}
				for k := region.Min.Y * workers / h; k < workers && k*h/workers < region.Max.Y; k++ {
					span.bounds.Min.Y = max(region.Min.Y, k*h/workers)
					span.bounds.Max.Y = min(region.Max.Y, (k+1)*h/workers)
					bands[k] = append(bands[k], span)
				}
			}
		})
	}
	var count int64
	for _, spans := range bands {
		count += int64(cap(spans)) * 128
	}
	release := resource.Shared.Reserve(resource.Traces, count+int64(len(pixels.Pix)))
	defer release()
	var wg sync.WaitGroup
	for _, band := range bands {
		if len(band) == 0 {
			continue
		}
		wg.Go(func() {
			for i := range band {
				band[i].over(pixels)
			}
		})
	}
	wg.Wait()
	return ui.NewBitmap(pixels)
}

func (s *traceSpan) over(dst *image.RGBA) {
	m, a, b := s.inverse, s.alpha, s.bounds
	ink := s.ink
	edge := s.corner
	rx := max(float32(.5), .375*(max(m.A, -m.A)+max(m.C, -m.C)))
	ry := max(float32(.5), .375*(max(m.B, -m.B)+max(m.D, -m.D)))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := dst.Pix[y*dst.Stride:][:dst.Stride]
		yf := float32(y) + .5
		for x := b.Min.X; x < b.Max.X; x++ {
			xf := float32(x) + .5
			u, v := (m.A*xf+m.C*yf+m.X)-s.tileX, (m.B*xf+m.D*yf+m.Y)-s.tileY
			if !(u >= 0 && v >= 0 && u < traceTile && v < traceTile) {
				continue
			}
			coverage := float32(1)
			if u < edge.X+rx || v < edge.Y+ry {
				coverage = 0
				for j := range 4 {
					for i := range 4 {
						dx, dy := float32(i)*.25-.375, float32(j)*.25-.375
						if u+dx*m.A+dy*m.C >= edge.X && v+dx*m.B+dy*m.D >= edge.Y {
							coverage += 1.0 / 16
						}
					}
				}
				if coverage == 0 {
					continue
				}
				u = min(traceTile+.5, max(u, edge.X+.5))
				v = min(traceTile+.5, max(v, edge.Y+.5))
			}
			u += .5
			v += .5
			i, j := min(traceTile, int(u)), min(traceTile, int(v))
			fu, fv := u-float32(i), v-float32(j)
			k := i + j*traceStride
			t := float32(a[k])*(1-fu) + float32(a[k+1])*fu
			z := float32(a[k+traceStride])*(1-fu) + float32(a[k+traceStride+1])*fu
			alpha := uint32((t*(1-fv)+z*fv)*coverage*(float32(ink.A)/255) + .5)
			if alpha == 0 {
				continue
			}
			out := row[x*4:][:4]
			other := 255 - alpha
			out[0] = byte((uint32(ink.R)*alpha + uint32(out[0])*other + 127) / 255)
			out[1] = byte((uint32(ink.G)*alpha + uint32(out[1])*other + 127) / 255)
			out[2] = byte((uint32(ink.B)*alpha + uint32(out[2])*other + 127) / 255)
			out[3] = byte(alpha + (uint32(out[3])*other+127)/255)
		}
	}
}
