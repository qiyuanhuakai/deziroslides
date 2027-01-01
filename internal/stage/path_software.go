package stage

import (
	"encoding/binary"
	"image"
	"math"
	"runtime"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A software frame consumes the same spans and compositing order as the
// shader. One clipped color surface replaces per-object masks. Retain only
// numeric work lists here. The destination manages the pixel lifetime.
type pathSoftware struct {
	bounds image.Rectangle
	runs   []pathSpan
	lines  []pathLine
}

type pathSpan struct {
	box        image.Rectangle
	ink        pathStyle
	base       float32
	first, end int
}

func (s *pathSoftware) reset() {
	s.bounds = image.Rectangle{}
	s.runs = s.runs[:0]
	s.lines = s.lines[:0]
}

func (s *pathSoftware) emit(b image.Rectangle, ink pathStyle, base float32, edges []pathEdge) {
	s.bounds = s.bounds.Union(b)
	first := len(s.lines)
	for _, e := range edges {
		s.lines = append(s.lines, e.line)
	}
	s.runs = append(s.runs, pathSpan{b, ink, base, first, len(s.lines)})
}

func (c *pathSoftware) paint(p *ui.Painter, view ui.Matrix, frames *softwareFrame) {
	if c.bounds.Empty() {
		return
	}
	b := c.bounds
	bitmap := frames.render(b.Dx(), b.Dy(), c.raster)
	scale := 1 / p.Scale()
	p.Transform(inverseTrace(view), func() {
		p.ImageRegion(bitmap, ui.Rect{W: float32(b.Dx()), H: float32(b.Dy())}, ui.Rect{X: float32(b.Min.X) * scale, Y: float32(b.Min.Y) * scale, W: float32(b.Dx()) * scale, H: float32(b.Dy()) * scale})
	})
}

func (c *pathSoftware) raster(dst *image.RGBA) {
	b := c.bounds
	n := min(runtime.GOMAXPROCS(0), 8, (b.Dy()+31)/32)
	var wg sync.WaitGroup
	for k := range n {
		lo, hi := b.Min.Y+b.Dy()*k/n, b.Min.Y+b.Dy()*(k+1)/n
		draw := func() {
			var coverage []float32
			for _, q := range c.runs {
				y0, y1 := max(lo, q.box.Min.Y), min(hi, q.box.Max.Y)
				if y1 <= y0 {
					continue
				}
				x := q.box.Min.X
				w := q.box.Dx()
				origin := (y0-b.Min.Y)*dst.Stride + (x-b.Min.X)*4
				edges := c.lines[q.first:q.end]
				ink := q.ink.color
				if len(edges) == 0 {
					a := uint32(min(abs32(q.base), 1)*float32(ink.A) + .5)
					for y := y0; y < y1; y++ {
						pathSolid(dst.Pix[origin:origin+4*w], ink, a)
						origin += dst.Stride
					}
					continue
				}
				if cap(coverage) < w {
					coverage = make([]float32, b.Dx())
				}
				for y := y0; y < y1; y++ {
					row := dst.Pix[origin : origin+4*w]
					first, end := 0, w
					if q.ink.radius > 0 {
						first, end = pathStrokeRow(coverage[:w], x, y, q.ink.radius, edges)
					} else {
						pathFillRow(coverage[:w], x, y, q.base, edges)
					}
					row = row[first*4:]
					for j, a := range coverage[first:end] {
						alpha := uint32(min(abs32(a), 1)*float32(ink.A) + .5)
						if alpha > 0 {
							pathOver(row[j*4:], ink, alpha)
						}
					}
					origin += dst.Stride
				}
			}
		}
		if k == n-1 {
			draw()
		} else {
			wg.Go(draw)
		}
	}
	wg.Wait()
}

// Each 16-bit lane holds one complete source-over sum (at most
// 255*255). Divide by 255 with exact rounding, two channels at once.
func pathOver(p []byte, ink s.Color, a uint32) {
	const mask = 0x00ff00ff
	dst := binary.LittleEndian.Uint32(p)
	inv := 255 - a
	rb := (uint32(ink.R)|uint32(ink.B)<<16)*a + (dst&mask)*inv + 0x00800080
	ga := (uint32(ink.G)|0xff0000)*a + (dst>>8&mask)*inv + 0x00800080
	rb += (rb >> 8) & mask
	ga += (ga >> 8) & mask
	binary.LittleEndian.PutUint32(p, (rb>>8&mask)|(ga&0xff00ff00))
}

func pathSolid(row []byte, ink s.Color, a uint32) {
	if a == 255 {
		row[0], row[1], row[2], row[3] = ink.R, ink.G, ink.B, 255
		for filled := 4; filled < len(row); filled *= 2 {
			copy(row[filled:], row[:filled])
		}
	} else if a > 0 {
		for len(row) > 0 {
			pathOver(row, ink, a)
			row = row[4:]
		}
	}
}

// Integrate each directed edge over the scanline. A difference array
// avoids touching the full span to the right for every edge.
func pathFillRow(row []float32, x, y int, base float32, edges []pathLine) {
	clear(row)
	for _, e := range edges {
		dy := e.v - e.y
		a := min(1, max(0, (float32(y)-e.y)/dy))
		b := min(1, max(0, (float32(y+1)-e.y)/dy))
		if a == b {
			continue
		}
		height := (b - a) * abs32(dy)
		p, q := e.x+(e.u-e.x)*a-float32(x), e.x+(e.u-e.x)*b-float32(x)
		lo, hi := min(p, q), max(p, q)
		if hi <= 0 {
			base += height
			continue
		}
		if lo >= float32(len(row)) {
			continue
		}
		last := float32(0)
		stop := min(len(row), pathCeil(hi))
		for j := max(0, pathFloor(lo)); j < stop; j++ {
			left, right := float32(j+1)-hi, float32(j+1)-lo
			v := float32(0)
			if hi-lo < .0001 {
				v = height * min(1, max(0, (left+right)/2))
			} else {
				cut0, cut1 := max(left, 0), min(right, 1)
				v = height * ((cut1-cut0)*(cut1+cut0)*.5 + max(0, right-1)) / (hi - lo)
			}
			row[j] += v - last
			last = v
		}
		if stop < len(row) {
			row[stop] += height - last
		}
	}
	for i, v := range row {
		base += v
		row[i] = base
	}
}

func pathStrokeRow(row []float32, x, y int, radius float32, edges []pathLine) (int, int) {
	// A sloping segment can touch a wide band but only a few pixels of
	// each row. Blend only the range intersected at this height.
	first, end := len(row), 0
	clear(row)
	pad := radius + .5
	maxAlpha := min(1, radius*2)
	for _, e := range edges {
		yf := float32(y) + .5
		if min(e.y, e.v) > yf+pad || max(e.y, e.v) < yf-pad {
			continue
		}
		vx, vy := e.u-e.x, e.v-e.y
		dy := yf - e.y
		a, b := e.x, e.u
		if vy != 0 {
			a = e.x + vx*min(1, max(0, (dy-pad)/vy))
			b = e.x + vx*min(1, max(0, (dy+pad)/vy))
		}
		left := max(0, pathFloor(min(a, b)-pad)-x)
		right := min(len(row), pathCeil(max(a, b)+pad)-x)
		if right <= left {
			continue
		}
		first, end = min(first, left), max(end, right)
		denom := 1 / max(vx*vx+vy*vy, 1e-7)
		for j := left; j < right; j++ {
			dx := float32(x+j) + .5 - e.x
			u := min(1, max(0, (vx*dx+vy*dy)*denom))
			rx, ry := dx-u*vx, dy-u*vy
			d := rx*rx + ry*ry
			if d < pad*pad {
				row[j] = max(row[j], min(maxAlpha, pad-float32(math.Sqrt(float64(d)))))
			}
		}
	}
	return min(first, end), end
}
