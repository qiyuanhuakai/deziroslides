package stage

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// SplitCaption is shared by rendering, crop handles and caption hit testing.
func SplitCaption(b ui.Rect, caption string, st store.O, panel bool) (ui.Rect, ui.Rect) {
	if caption == "" || st["captionPosition"] == "hidden" {
		return b, ui.Rect{}
	}
	height := min(b.H*.36, value(st, "fontSize", 26)*1.85)
	if panel {
		height = min(b.H*.35, value(st, "fontSize", 26)*1.55)
	}
	if st["captionSize"] != nil {
		height = min(b.H*.7, value(st, "captionSize", 20)*1.55)
	}
	gap := min(max(0, value(st, "captionGap", 0)), max(0, b.H-height-1))
	b.H = max(1, b.H-height-gap)
	label := ui.Rect{X: b.X, Y: b.Y + b.H + gap, W: b.W, H: height}
	if st["captionPosition"] == "top" {
		label.Y = b.Y
		b.Y += height + gap
	}
	return b, label
}
func ImageBounds(n *Node) (ui.Rect, ui.Rect) {
	return SplitCaption(content(n), n.Caption, n.Style, false)
}

func (r *Renderer) PictureSize(id string) (float32, float32) {
	if v, ok := r.cache.images[id]; ok && v.lease != nil {
		if raw, ok := v.lease.Value().(pixels); ok {
			return float32(raw.w), float32(raw.h)
		}
	}
	if v := r.vectors[id]; v != nil {
		return v.Size()
	}
	if a := store.Obj(r.resources[id]); a != nil {
		if w, h := value(a, "width", 0), value(a, "height", 0); w > 0 && h > 0 {
			return w, h
		}
		if r.ensureSize(id, pixelBuckets[0]) == nil {
			if v := r.vectors[id]; v != nil {
				return v.Size()
			}
			if v := r.cache.images[id]; v.lease != nil {
				px := v.lease.Value().(pixels)
				return float32(px.w), float32(px.h)
			}
		}
	}
	return 0, 0
}

// Source-space crops always name a rectangle in the original, oriented
// raster. Decks with older viewport crops keep their original transform.
func PictureGeometry(box ui.Rect, w, h float32, fit string, crop store.O) (full, visible ui.Rect) {
	if w <= 0 || h <= 0 || box.W <= 0 || box.H <= 0 {
		return
	}
	source := crop["space"] == "source"
	low := float32(.01)
	if source {
		low = .00001
	}
	x := max(0, min(1-low, value(crop, "x", 0)))
	y := max(0, min(1-low, value(crop, "y", 0)))
	cw := min(1-x, max(low, value(crop, "width", 1)))
	ch := min(1-y, max(low, value(crop, "height", 1)))
	viewport := ui.Rect{X: box.X - box.W*x/cw, Y: box.Y - box.H*y/ch, W: box.W / cw, H: box.H / ch}
	full = viewport
	if fit != "stretch" {
		k := min(viewport.W/w, viewport.H/h)
		if fit == "cover" {
			k = max(viewport.W/w, viewport.H/h)
		}
		full.W, full.H = w*k, h*k
		if source {
			full.X = box.X + (box.W-full.W*cw)*.5 - full.W*x
			full.Y = box.Y + (box.H-full.H*ch)*.5 - full.H*y
		} else {
			full.X += (viewport.W - full.W) * .5
			full.Y += (viewport.H - full.H) * .5
		}
	}
	bounds := full
	if source {
		bounds = ui.Rect{X: full.X + x*full.W, Y: full.Y + y*full.H, W: full.W * cw, H: full.H * ch}
	}
	visible.X = max(box.X, bounds.X)
	visible.Y = max(box.Y, bounds.Y)
	visible.W = max(0, min(box.X+box.W, bounds.X+bounds.W)-visible.X)
	visible.H = max(0, min(box.Y+box.H, bounds.Y+bounds.H)-visible.Y)
	return
}

// MirrorRect maps the source geometry into the displayed orientation.
// It is also its own inverse. Crop rectangles remain in source coordinates.
func MirrorRect(r, box ui.Rect, style store.O) ui.Rect {
	if style["flipX"] == true {
		r.X = 2*box.X + box.W - r.X - r.W
	}
	if style["flipY"] == true {
		r.Y = 2*box.Y + box.H - r.Y - r.H
	}
	return r
}
func (r *Renderer) PictureRects(n *Node) (full, visible, caption ui.Rect) {
	w, h := r.PictureSize(n.Asset)
	box, cap := ImageBounds(n)
	full, visible = PictureGeometry(box, w, h, n.Fit, n.CropRect)
	return MirrorRect(full, box, n.Style), MirrorRect(visible, box, n.Style), cap
}

// VisiblePNG is the explicit destructive derivative path. No other editing
// operation rewrites or resamples the original asset.
func VisiblePNG(a, src store.O) ([]byte, error) {
	if a == nil || a["mediaType"] == "image/svg+xml" {
		return nil, errors.New("IMAGE_FORMAT")
	}
	key := resource.Key{Kind: resource.Pixels, ID: pixelKey{store.RenderIdentity(a), 0, store.Orientation(a), "sRGB"}}
	if key.ID.(pixelKey).Digest == "" {
		return nil, errors.New("IMAGE_FORMAT")
	}
	pin, err := borrowPixels(key, a, 0)
	if err != nil {
		return nil, err
	}
	defer pin.Release()
	img := pin.Value().(pixels).rgba
	bounds := img.Bounds()
	unit := func(k string, n int, fb float64) int { return int(math.Round(store.Num(src[k], fb) * float64(n))) }
	x, y := unit("x", bounds.Dx(), 0), unit("y", bounds.Dy(), 0)
	endX := int(math.Round((store.Num(src["x"], 0) + store.Num(src["width"], 1)) * float64(bounds.Dx())))
	endY := int(math.Round((store.Num(src["y"], 0) + store.Num(src["height"], 1)) * float64(bounds.Dy())))
	area := image.Rect(x, y, endX, endY).Intersect(bounds)
	if area.Empty() {
		return nil, errors.New("EMPTY_IMAGE")
	}
	if src["trimAlpha"] == true {
		x0, y0, x1, y1 := area.Max.X, area.Max.Y, area.Min.X, area.Min.Y
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				if img.Pix[img.PixOffset(x, y)+3] == 0 {
					continue
				}
				x0 = min(x0, x)
				x1 = max(x1, x+1)
				y0 = min(y0, y)
				y1 = max(y1, y+1)
			}
		}
		if x0 >= x1 || y0 >= y1 {
			return nil, errors.New("EMPTY_IMAGE")
		}
		area = image.Rect(x0, y0, x1, y1)
	}
	var out bytes.Buffer
	if err = png.Encode(&out, img.SubImage(area)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Overlay reuses an existing bitmap and its scale bucket. No readback or
// additional source decode is needed while the author moves the crop window.
func (r *Renderer) CropOverlay(p *ui.Painter, n *Node, dst, window ui.Rect, original bool) {
	copy := *n
	copy.CropRect = nil
	copy.Fit = "stretch"
	copy.Mask = ""
	copy.Motion = nil
	if original {
		copy.Style = store.O{}
		copy.Alpha = 1
	}
	r.picture(p, &copy, dst)
	if original {
		return
	}
	shade := s.RGBA(6, 13, 30, .61)
	for _, r := range []ui.Rect{
		{X: dst.X, Y: dst.Y, W: dst.W, H: window.Y - dst.Y},
		{X: dst.X, Y: window.Y + window.H, W: dst.W, H: dst.Y + dst.H - window.Y - window.H},
		{X: dst.X, Y: window.Y, W: window.X - dst.X, H: window.H},
		{X: window.X + window.W, Y: window.Y, W: dst.X + dst.W - window.X - window.W, H: window.H},
	} {
		if r.W > 0 && r.H > 0 {
			p.Fill(r, shade, 0)
		}
	}
}
