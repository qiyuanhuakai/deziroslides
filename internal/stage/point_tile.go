package stage

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

// The original translucent point uses a padded canvas in local coordinates.
// Its opaque coverage is independent of the slide position and the fade.
// Keep that exact coverage, including subpixel dimensions, across transforms.
type pointTileKey struct {
	width, height, scale float32
	device               bool
}

type pointTiles struct {
	images resource.Table[pointTileKey, *ui.Bitmap]
	used   map[pointTileKey]uint64
}

func (c *pointTiles) sweep(frame uint64) {
	// Keep the other window's recent sizes, without accumulating all radii
	// sampled in a continuously growing or shrinking animation.
	for k, seen := range c.used {
		if seen+3 < frame {
			c.images.Drop(k)
			delete(c.used, k)
		}
	}
}

func (r *Renderer) paintSmallPoint(p *ui.Painter, n *Node, w, h int, pad float32) bool {
	if (n.Shape != "ellipse" && n.Shape != "circle") || len(n.Motion) != 0 ||
		!(n.Width > 0 && n.Height > 0) || !plainShapeFace(n) {
		return false
	}
	st := n.Style
	fill := st["bg"]
	if fill == nil {
		fill = st["fill"]
	}
	ink := colorOf(fill, "#e6edff", n.Alpha)
	if ink.A == 0 {
		return true
	}
	c := &r.points
	if c.used == nil {
		c.used = make(map[pointTileKey]uint64)
		c.images = resource.Table[pointTileKey, *ui.Bitmap]{Owner: r.scope, Kind: resource.Surfaces}
	}
	key := pointTileKey{n.Width, n.Height, p.Scale(), p.Accelerated()}
	bmp, ok := c.images.Get(key)
	if !ok {
		surface := ui.NewCanvas(w, h)
		surface.Draw(p, func(cp *ui.Painter) {
			cp.Transform(ui.Matrix{A: 1, D: 1, X: pad, Y: pad}, func() { cp.FillPath(outline(key.width, key.height, "ellipse"), s.RGB(255, 255, 255)) })
		})
		bmp = surface.Bitmap()
		c.images.Put(key, bmp, int64(w*h)*8+512)
		r.used += w * h
		r.strokes.stats.PointBuilds++
	} else {
		r.strokes.stats.PointHits++
	}
	c.used[key] = r.frameID
	src := ui.Rect{W: float32(w), H: float32(h)}
	dst := src
	dst.X, dst.Y = -pad, -pad
	p.ImageRegion(bmp, src, dst, ui.ImageOptions{Tint: ink})
	return true
}
