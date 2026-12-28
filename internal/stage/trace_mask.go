package stage

import (
	"image"
	"math"
	"sort"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Dense motion strokes can be much wider than the portion carrying ink.
// A mask page contains only touched tiles of ONE path, in path coordinates.
// Its apron supplies the adjacent texels for bilinear sampling. Only the core
// is composited, once, including where a path crosses itself or doubles back.
const (
	// Larger cells limit draw instances and upload pressure on long strokes.
	// The rasterizer still samples at the original device resolution.
	traceTile      = 40
	traceStride    = traceTile + 2
	maxTraceTiles  = 2048
	maxTracePoints = 1 << 16
)

type traceKey struct {
	digest uint64
	count  int
	width  float32
	scale  float32
	device bool
}
type traceVertex struct {
	pos ui.Point
	at  float32
}
type traceCurve struct {
	key    traceKey
	pts    []traceVertex
	length float32
	tiles  []traceTileRef
}
type traceTileRef struct {
	x, y        int
	first, last int // inclusive indices of segment endpoints
}
type traceBox struct {
	x, y, w, h uint8
	u, v       uint16
	channel    uint8
}

func inkBounds(v []byte) traceBox {
	x0, y0, x1, y1 := traceStride, traceStride, -1, -1
	for y := 0; y < traceStride; y++ {
		row := v[y*traceStride:][:traceStride]
		left := 0
		for left < traceStride && row[left] == 0 {
			left++
		}
		if left == traceStride {
			continue
		}
		right := traceStride - 1
		for row[right] == 0 {
			right--
		}
		x0 = min(x0, max(0, left-2))
		y0 = min(y0, max(0, y-2))
		x1 = max(x1, min(traceTile, right+1))
		y1 = min(traceTile, y+1)
	}
	if x1 < 0 {
		return traceBox{}
	}
	return traceBox{x: uint8(x0), y: uint8(y0), w: uint8(x1 - x0), h: uint8(y1 - y0)}
}

type traceSheet struct {
	boxes []traceBox
	mask  *ui.Bitmap
	alpha []byte
	bytes int64
}

func traceSnap(x float32) float32 { return float32(math.Floor(float64(x*4)+.501)) * .25 }

// Distances are accumulated before snapping, as in Path.Trim. A changed
// progress never shortens the shared path.
func traceGeometry(key traceKey, coords []ui.Point) *traceCurve {
	curve := &traceCurve{key: key, pts: make([]traceVertex, 0, len(coords))}
	for _, pt := range coords {
		pt.X *= key.scale
		pt.Y *= key.scale
		if math.Abs(float64(pt.X)) > 1<<21 || math.Abs(float64(pt.Y)) > 1<<21 || math.IsNaN(float64(pt.X+pt.Y)) {
			return nil
		}
		if n := len(curve.pts); n != 0 {
			prev := curve.pts[n-1].pos
			next := curve.length + float32(math.Hypot(float64(pt.X-prev.X), float64(pt.Y-prev.Y)))
			if next <= curve.length {
				continue
			}
			curve.length = next
		}
		curve.pts = append(curve.pts, traceVertex{pt, curve.length})
	}
	if len(curve.pts) < 2 {
		return nil
	}
	// Bin the expanded centreline. A join outside a tile cannot reach it.
	// Subdivide long diagonal segments for binning only, never for painting.
	radius := float64(key.width*key.scale/2) + 1.5
	bin := func(x float64) int { return int(math.Floor(x / traceTile)) }
	index := make(map[[2]int]int)
	work := 0
	for i := 1; i < len(curve.pts); i++ {
		a, b := curve.pts[i-1].pos, curve.pts[i].pos
		x, y := float64(a.X), float64(a.Y)
		dx, dy := float64(b.X)-x, float64(b.Y)-y
		count := 1 + int(max(math.Abs(dx), math.Abs(dy))/(2*traceTile))
		if count > maxTraceTiles {
			return nil
		}
		dx /= float64(count)
		dy /= float64(count)
		for range count {
			x0, x1 := bin(min(x, x+dx)-radius), bin(max(x, x+dx)+radius)
			y0, y1 := bin(min(y, y+dy)-radius), bin(max(y, y+dy)+radius)
			for ty := y0; ty <= y1; ty++ {
				for tx := x0; tx <= x1; tx++ {
					k := [2]int{tx, ty}
					if j, ok := index[k]; ok {
						work += i - curve.tiles[j].last
						curve.tiles[j].last = i
					} else {
						if len(curve.tiles) >= maxTraceTiles {
							return nil
						}
						index[k] = len(curve.tiles)
						curve.tiles = append(curve.tiles, traceTileRef{tx * traceTile, ty * traceTile, i, i})
					}
					if work > 400000 {
						return nil
					}
				}
			}
			x += dx
			y += dy
		}
	}
	return curve
}

type traceCut struct {
	at     int
	tip    ui.Point
	length float32
}

func (c *traceCurve) cut(f float32) traceCut {
	total := c.length
	if f >= 1 {
		return traceCut{len(c.pts), c.pts[len(c.pts)-1].pos, total}
	}
	stop := max(0, f*total)
	i := max(1, sort.Search(len(c.pts), func(i int) bool { return c.pts[i].at >= stop }))
	if i >= len(c.pts) {
		return c.cut(1)
	}
	a, b := c.pts[i-1], c.pts[i]
	u := (stop - a.at) / (b.at - a.at)
	return traceCut{i, ui.Point{X: a.pos.X + (b.pos.X-a.pos.X)*u, Y: a.pos.Y + (b.pos.Y-a.pos.Y)*u}, stop}
}

// Signed area increments are kept in floating point even on small tiles.
// A low precision fixed-point rasterizer changes the brightness of nearly
// horizontal hairlines. Accumulating once per row also covers self crossings.
type traceRaster struct {
	path       []ui.Point
	start, pen ui.Point
	area       [traceStride * traceStride]float32
	alpha      [traceStride * traceStride]byte
	scratch    []byte
	order      []int
}

func (r *traceRaster) move(x, y float32) {
	r.start = ui.Point{X: x, Y: y}
	r.pen = r.start
}

func (r *traceRaster) line(x, y float32) {
	a, b := r.pen, ui.Point{X: x, Y: y}
	r.pen = b
	dir := float32(1)
	if a.Y > b.Y {
		a, b = b, a
		dir = -1
	}
	if a.Y == b.Y || a.Y >= traceStride || b.Y <= 0 {
		return
	}
	slope := (b.X - a.X) / (b.Y - a.Y)
	left := a.X + max(0, -a.Y)*slope
	for j := max(0, int(a.Y)); j < traceStride && float32(j) < b.Y; j++ {
		dy := min(b.Y, float32(j+1)) - max(a.Y, float32(j))
		right := left + slope*dy
		lo, hi := min(left, right), max(left, right)
		left = right
		if lo >= traceStride {
			continue
		}
		row := r.area[j*traceStride:][:traceStride]
		h := dir * dy
		if hi <= 0 {
			row[0] += h
			continue
		}
		col := max(0, int(lo))
		if lo >= 0 && hi <= float32(col+1) {
			part := h * ((lo+hi)*.5 - float32(col))
			row[col] += h - part
			if col+1 < traceStride {
				row[col+1] += part
			}
			continue
		}
		// Integrate the covered trapezoid in each crossed column. Any
		// portion to the left of the tile contributes to its first column.
		prev := float32(0)
		factor := h / (hi - lo)
		for ; col < traceStride; col++ {
			x := float32(col)
			if hi <= x {
				row[col] += h - prev
				break
			}
			l, u := max(lo, x), min(hi, x+1)
			v := factor * ((l - lo) + (u-l)*(x+1-(l+u)*.5))
			row[col] += v - prev
			prev = v
		}
	}
}

var traceRasters = sync.Pool{New: func() any { return new(traceRaster) }}

func (r *traceRaster) tile(c *traceCurve, t traceTileRef, cut traceCut) []byte {
	clear(r.area[:])
	r.path = r.path[:0]
	// Keep an extra neighbour for the tangent on either side.
	first, last := max(0, t.first-2), min(len(c.pts)-1, t.last+1, cut.at)
	for j := first; j <= last; j++ {
		pos := c.pts[j].pos
		if j == cut.at {
			pos = cut.tip
		}
		pt := ui.Point{X: traceSnap(pos.X) - float32(t.x-1), Y: traceSnap(pos.Y) - float32(t.y-1)}
		if len(r.path) == 0 || pt != r.path[len(r.path)-1] {
			r.path = append(r.path, pt)
		}
	}
	r.outline(c.key.width * c.key.scale * .5)
	for j := 0; j < len(r.area); j += traceStride {
		sum := float32(0)
		for x, v := range r.area[j:][:traceStride] {
			sum += v
			r.alpha[j+x] = byte(min(255, max(sum, -sum)*255+.5))
		}
	}
	return r.alpha[:]
}

// Trace one closed, non-zero-winding outline. Round the outer turns and
// run the inner edge through the corner. The same 0.02 px sagitta tolerance
// as the ordinary renderer is important on a bright, translucent halo.
func (r *traceRaster) outline(radius float32) {
	pts := r.path
	if len(pts) < 1 {
		return
	}

	step := 2 * math.Acos(max(-1, 1-.02/float64(radius)))
	arc := func(center ui.Point, nx, ny, mx, my float32, theta float64) {
		count := max(1, int(math.Ceil(math.Abs(theta)/step)))
		for j := 1; j < count; j++ {
			sn, cs := math.Sincos(theta * float64(j) / float64(count))
			r.line(center.X+float32(cs*float64(nx)-sn*float64(ny)), center.Y+float32(sn*float64(nx)+cs*float64(ny)))
		}
		r.line(center.X+mx, center.Y+my)
	}
	if len(pts) == 1 {
		r.move(pts[0].X+radius, pts[0].Y)
		arc(pts[0], radius, 0, radius, 0, -2*math.Pi)
		r.line(r.start.X, r.start.Y)
		return
	}
	normal := func(a, b ui.Point) (float32, float32) {
		dx, dy := b.X-a.X, b.Y-a.Y
		length := float32(math.Sqrt(float64(dx)*float64(dx) + float64(dy)*float64(dy)))
		return -dy / length * radius, dx / length * radius
	}
	nx, ny := normal(pts[0], pts[1])
	r.move(pts[0].X+nx, pts[0].Y+ny)
	for _, dir := range []int{1, -1} {
		i := 1
		if dir < 0 {
			i = len(pts) - 2
		}
		for ; i >= 0 && i < len(pts); i += dir {
			pt := pts[i]
			r.line(pt.X+nx, pt.Y+ny)
			if i == 0 || i == len(pts)-1 {
				arc(pt, nx, ny, -nx, -ny, -math.Pi)
				nx, ny = -nx, -ny
				break
			}
			mx, my := normal(pt, pts[i+dir])
			cross := float32(nx*my) - float32(ny*mx)
			dot := float32(nx*mx) + float32(ny*my)
			if cross > 0 {
				r.line(pt.X, pt.Y)
				r.line(pt.X+mx, pt.Y+my)
			} else if cross < 0 || dot < 0 {
				arc(pt, nx, ny, mx, my, -math.Atan2(math.Abs(float64(cross)), float64(dot)))
			}
			nx, ny = mx, my
		}
	}
	r.line(r.start.X, r.start.Y)
}

// pack returns immutable coverage. For hardware, use the three RGB
// channels of one opaque bitmap as independent pages without any
// premultiplication loss. On software keep just the alpha bytes.
func (c *traceCurve) pack(tiles []traceTileRef, cut traceCut) traceSheet {
	return packTraceSheet(c.key.device, tiles, func(r *traceRaster, i int) []byte { return r.tile(c, tiles[i], cut) })
}

func packTraceSheet(device bool, tiles []traceTileRef, sample func(*traceRaster, int) []byte) traceSheet {
	if len(tiles) == 0 {
		return traceSheet{}
	}
	r := traceRasters.Get().(*traceRaster)
	defer func() {
		if cap(r.path) > 4096 {
			r.path = nil
		}
		traceRasters.Put(r)
	}()
	boxes := make([]traceBox, len(tiles))
	n := len(tiles) * traceStride * traceStride
	var alpha []byte
	if device {
		if cap(r.scratch) < n {
			r.scratch = make([]byte, n)
		}
		alpha = r.scratch[:n]
	} else {
		alpha = make([]byte, n)
	}
	area := 0
	var counts [traceTile + 1]int
	for i := range tiles {
		pix := sample(r, i)
		b := inkBounds(pix)
		boxes[i] = b
		if b.w == 0 {
			continue
		}
		counts[b.h]++
		area += (int(b.w) + 2) * (int(b.h) + 2)
		copy(alpha[i*traceStride*traceStride:], pix)
	}
	if !device {
		return traceSheet{boxes: boxes, alpha: alpha, bytes: int64(n)}
	}
	if area == 0 {
		return traceSheet{boxes: boxes}
	}
	// Counting-sort by height. Pack cropped blocks on shelves in each
	// plane independently, keeping a one-pixel apron on every side.
	for i := traceTile - 1; i >= 1; i-- {
		counts[i] += counts[i+1]
	}
	if cap(r.order) < len(tiles) {
		r.order = make([]int, len(tiles))
	}
	order := r.order[:counts[1]]
	for i, b := range boxes {
		if b.h != 0 {
			counts[b.h]--
			order[counts[b.h]] = i
		}
	}
	w := max(traceStride, min(1024, int(math.Sqrt(float64(area)/3))))
	var x, y, height [3]int
	for _, idx := range order {
		b := &boxes[idx]
		bw, bh := int(b.w)+2, int(b.h)+2
		best, top := 0, math.MaxInt
		for k := 0; k < 3; k++ {
			start := y[k]
			if x[k]+bw > w {
				start = height[k]
			}
			if start < top {
				best, top = k, start
			}
		}
		if top != y[best] {
			x[best], y[best] = 0, top
		}
		b.u, b.v, b.channel = uint16(x[best]), uint16(top), uint8(best)
		x[best] += bw
		height[best] = max(height[best], top+bh)
	}
	h := max(height[0], height[1], height[2])
	// NewBitmap can keep contiguous input storage. Own it even on a tip
	// until the last renderer and all replayable commands have let it go.
	pixels := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 3; i < len(pixels.Pix); i += 4 {
		pixels.Pix[i] = 255
	}
	for _, i := range order {
		b := boxes[i]
		for j := 0; j < int(b.h)+2; j++ {
			offset := (i*traceStride+int(b.y)+j)*traceStride + int(b.x)
			start := (int(b.u)+(int(b.v)+j)*w)*4 + int(b.channel)
			for x, v := range alpha[offset:][:int(b.w)+2] {
				pixels.Pix[start+4*x] = v
			}
		}
	}
	return traceSheet{boxes: boxes, mask: ui.NewBitmap(pixels), bytes: int64(w * h * 8)}
}

// Match the leading edge of a single unbroken StrokePath mask. The last
// row and column already have a transparent border. At the first row and
// column the painter clamps to the first texel and samples the mask bounds.
func (d *traceDraw) edge() ui.Point {
	c := d.page.curve
	cut := c.cut(d.fraction)
	x, y := cut.tip.X, cut.tip.Y
	for _, pt := range c.pts[:cut.at] {
		x = min(x, pt.pos.X)
		y = min(y, pt.pos.Y)
	}
	hw := d.key.width * d.key.scale * .5
	return ui.Point{X: float32(math.Floor(float64(x - hw))), Y: float32(math.Floor(float64(y - hw)))}
}
