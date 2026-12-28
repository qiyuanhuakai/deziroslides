package stage

import (
	"math"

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
	sheets resource.Table[pointSheetID, *pointSheet]
	recent map[pointSheetID]uint64
	// Active references live only inside one paint, including in case the
	// shared cache evicts a sheet while the frame is being recorded.
	active  map[pointTileKey]pointRegion
	pending []pointTileKey
}

func (c *pointTiles) sweep(frame uint64) {
	// Keep the other window's recent sizes, without accumulating all radii
	// sampled in a continuously growing or shrinking animation.
	for id, seen := range c.recent {
		if seen+3 < frame {
			c.sheets.Drop(id)
			delete(c.recent, id)
		}
	}
	for k, seen := range c.used {
		if seen+3 < frame {
			c.images.Drop(k)
			delete(c.used, k)
		}
	}
}

type pointSheetID uint64
type pointSheet struct {
	image *ui.Bitmap
	boxes map[pointTileKey]ui.Rect
}
type pointRegion struct {
	id      pointSheetID
	image   *ui.Bitmap
	box     ui.Rect
	created bool
}

func tilePoint(n *Node) bool {
	return (n.Shape == "ellipse" || n.Shape == "circle") && len(n.Motion) == 0 && n.Width > 0 && n.Height > 0 && plainShapeFace(n)
}

// Share the same device target across many distinct dot sizes. Integer
// offsets preserve the original subpixel geometry and four-pixel apron.
// Retain original color, opacity and order by sampling each region in place.
// Small runs and excess tiles use the individual path.
func (r *Renderer) preparePoints(p *ui.Painter, f *Frame) {
	if len(f.Nodes) < 32 {
		return
	}
	c := &r.points
	if c.active == nil {
		c.active = make(map[pointTileKey]pointRegion)
		c.recent = make(map[pointSheetID]uint64)
		c.sheets = resource.Table[pointSheetID, *pointSheet]{Owner: r.scope, Kind: resource.Surfaces}
	}
	for id := range c.recent {
		sheet, ok := c.sheets.Get(id)
		if !ok {
			delete(c.recent, id)
			continue
		}
		for key, box := range sheet.boxes {
			c.active[key] = pointRegion{id, sheet.image, box, false}
		}
	}
	c.pending = c.pending[:0]
	for _, n := range f.Nodes {
		if n.Alpha <= 0 || n.Alpha >= 1 || n.ComparisonOnly || n.Width > 64 || n.Height > 64 || !tilePoint(n) {
			continue
		}
		key := pointTileKey{n.Width, n.Height, p.Scale(), p.Accelerated()}
		if _, ok := c.active[key]; ok {
			continue
		}
		if _, ok := c.used[key]; ok {
			continue
		}
		c.active[key] = pointRegion{}
		c.pending = append(c.pending, key)
		if len(c.pending) == 1024 {
			break
		}
	}
	if len(c.pending) < 8 {
		return
	}
	const width = 512
	x, y, h := 0, 0, 0
	boxes := make(map[pointTileKey]ui.Rect, len(c.pending))
	for _, k := range c.pending {
		w, s := int(math.Ceil(float64(k.width+8))), int(math.Ceil(float64(k.height+8)))
		if x+w > width {
			x = 0
			y = h
		}
		if y+s > 1024 {
			break
		}
		boxes[k] = ui.Rect{X: float32(x), Y: float32(y), W: float32(w), H: float32(s)}
		x += w
		h = max(h, y+s)
	}
	surf := ui.NewCanvas(width, h)
	surf.Draw(p, func(cp *ui.Painter) {
		for key, b := range boxes {
			cp.Transform(ui.Matrix{A: 1, D: 1, X: b.X + 4, Y: b.Y + 4}, func() { cp.FillPath(outline(key.width, key.height, "ellipse"), s.RGB(255, 255, 255)) })
		}
	})
	id := pointSheetID(r.frameID)
	bmp := surf.Bitmap()
	c.sheets.Put(id, &pointSheet{image: bmp, boxes: boxes}, int64(width*h)*8+int64(len(boxes))*192)
	c.recent[id] = r.frameID
	for key, b := range boxes {
		c.active[key] = pointRegion{id, bmp, b, true}
	}
	r.strokes.stats.PointSheets++
}

func (r *Renderer) paintSmallPoint(p *ui.Painter, n *Node, w, h int, pad float32) bool {
	if !tilePoint(n) {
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
	if tile := c.active[key]; tile.image != nil {
		if tile.created {
			tile.created = false
			c.active[key] = tile
			r.strokes.stats.PointBuilds++
			r.used += w * h
		} else {
			r.strokes.stats.PointHits++
		}
		c.recent[tile.id] = r.frameID
		p.ImageRegion(tile.image, tile.box, ui.Rect{X: -pad, Y: -pad, W: tile.box.W, H: tile.box.H}, ui.ImageOptions{Tint: ink})
		return true
	}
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
