package stage

import (
	"bytes"
	"errors"
	"image"
	"math"
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Pixel buffers may be shared. MyGo bitmaps own mutable mip levels and
// device handles, so each renderer wraps a buffer independently.
type pixelKey struct {
	Digest      string
	Side        int
	Orientation int
	Space       string
}
type pixels struct {
	rgba *image.RGBA
	w, h int
}
type bitmapView struct {
	bitmap  *ui.Bitmap
	lease   *resource.Lease
	side    int
	digest  string
	frame   uint64
	pending *warmBatch
}
type bitmapViews struct {
	software softwareFrame
	primer   tracePrimer
	ahead    *warmBatch
	owner    resource.Scope
	images   map[string]bitmapView
}

func (c *bitmapViews) release(id string) {
	if v, ok := c.images[id]; ok {
		v.lease.Release()
		delete(c.images, id)
	}
}
func (c *bitmapViews) releaseAll() {
	c.software.next = 0
	c.software.finish()
	c.primer.stop()
	c.cancelPictures()
	for id := range c.images {
		c.release(id)
	}
	resource.Shared.Forget(c.owner)
}
func (r *Renderer) finishFrame() {
	for id, v := range r.cache.images {
		// The toolbar and speaker can repaint the resting slide any
		// number of times. Only navigation ends a preparation batch.
		// Allow the opening paint to show the old slide at 0% progress.
		if v.pending != nil {
			if v.pending != r.cache.ahead {
				v.pending = nil
				v.frame = r.frameID
				r.cache.images[id] = v
			}
			continue
		}
		if v.frame != r.frameID {
			r.cache.release(id)
		}
	}
	// A cleanup must not run while the in-flight commands use this scope.
	runtime.KeepAlive(r)
}
func (r *Renderer) CheckPreview(f *Frame, w, h int) *Reason {
	if f.Width <= 0 || f.Height <= 0 {
		return r.Check(f)
	}
	r.renderScale = min(float32(w)/f.Width, float32(h)/f.Height)
	return r.Check(f)
}

var pixelBuckets = [...]int{256, 384, 512, 768, 1024, 1536, 2048, 3072, 4096, 6144, 8192}

func (r *Renderer) pictureLimit(n *Node, b ui.Rect) int {
	if r.full {
		return 0
	}
	return pictureScale(n, b, r.renderScale)
}

func pictureScale(n *Node, b ui.Rect, scale float32) int {
	if scale <= 0 {
		return 0
	}
	cropW := max(.01, value(n.CropRect, "width", 1))
	cropH := max(.01, value(n.CropRect, "height", 1))
	side := max(max(n.Box[2], b.W)/cropW, max(n.Box[3], b.H)/cropH) * scale
	// Extra detail for magnification and high-frequency illustrations.
	for _, m := range n.Motion {
		if m["kind"] == "magnify" {
			side *= max(1, value(m, "amount", 4))
		}
	}
	desired := int(math.Ceil(float64(side) * 1.16))
	for _, bucket := range pixelBuckets {
		if desired <= bucket {
			return bucket
		}
	}
	return 0
}
func (r *Renderer) identity(id string, a store.O) string {
	if digest, ok := r.identities[id]; ok {
		return digest
	}
	if r.identities == nil {
		r.identities = map[string]string{}
	}

	key := store.RenderIdentity(a)
	r.identities[id] = key
	return key
}
func (r *Renderer) Load(id string, a store.O) error {
	delete(r.identities, id)
	if v := r.cache.images[id]; v.bitmap != nil && v.digest != r.identity(id, a) {
		r.cache.release(id)
	}
	delete(r.vectors, id)
	return r.loadSize(id, a, 0)
}
func imageLimit(a store.O, limit int) int {
	if maxSide := int(max(store.Num(a["width"], 0), store.Num(a["height"], 0))); maxSide > 0 && maxSide <= limit {
		return 0
	}
	return limit
}

func (r *Renderer) loadSize(id string, a store.O, limit int) error {
	if a["mediaType"] == "image/svg+xml" {
		raw, done, err := store.RenderBytes(a)
		if err != nil {
			return err
		}
		defer done()
		svg, err := ui.ParseSVG(raw)
		if err == nil {
			r.identity(id, a)
			r.vectors[id] = svg
		}
		return err
	}
	digest := r.identity(id, a)
	limit = imageLimit(a, limit)
	if v, ok := r.cache.images[id]; ok && v.digest == digest {
		if v.side == limit || v.side == 0 || limit != 0 && v.side > limit {
			v.pending = nil
			v.frame = r.frameID
			r.cache.images[id] = v
			return nil
		}
	}
	// Legacy assets with no digest are isolated to the current renderer.
	key := resource.Key{Kind: resource.Pixels, ID: pixelKey{digest, limit, store.Orientation(a), "sRGB"}}
	if digest == "" {
		key.Owner = r.scope
		key.ID = pixelKey{id, limit, store.Orientation(a), "sRGB"}
	}
	if r.Trace != nil {
		defer elapsed(&r.Trace.Image)()
	}
	lease, err := borrowPixels(key, a, limit)
	if err != nil {
		return err
	}
	r.cache.release(id)
	r.cache.images[id] = wrapPixels(lease, digest, r.frameID)
	return nil
}

func wrapPixels(lease *resource.Lease, digest string, frame uint64) bitmapView {
	raw := lease.Value().(pixels)
	side := max(raw.rgba.Rect.Dx(), raw.rgba.Rect.Dy())
	if max(raw.w, raw.h) <= side {
		side = 0
	}
	return bitmapView{bitmap: ui.NewBitmap(raw.rgba), lease: lease, side: side, digest: digest, frame: frame}
}

func existingPixels(key resource.Key, limit int) (*resource.Lease, resource.Key) {
	if limit > 0 {
		// A neighboring bucket, zoomed canvas or export may already own
		// more pixels than we need. Reuse those bytes across renderers.
		k := key.ID.(pixelKey)
		for _, side := range pixelBuckets {
			if side < limit {
				continue
			}
			k.Side = side
			other := resource.Key{Kind: key.Kind, Owner: key.Owner, ID: k}
			if pin := resource.Shared.TryLease(other); pin != nil {
				return pin, other
			}
		}
		k.Side = 0
		key.ID = k
		if pin := resource.Shared.TryLease(key); pin != nil {
			return pin, key
		}
	}
	return nil, resource.Key{}
}

func borrowPixels(key resource.Key, a store.O, limit int) (*resource.Lease, error) {
	if pin, _ := existingPixels(key, limit); pin != nil {
		return pin, nil
	}
	return resource.Shared.Acquire(key, 0, func() (any, int64, error) { return decodeImage(a, limit) })
}

// The standard decoders may allocate the entire image. Bound simultaneous
// source decodes even across multiple presentations, previews and exports.
var decodeSlot = make(chan struct{}, 1)

func decodeImage(a store.O, limit int) (any, int64, error) {
	decodeSlot <- struct{}{}
	defer func() { <-decodeSlot }()
	raw, done, err := store.RenderBytes(a)
	if err != nil {
		return nil, 0, err
	}
	defer done()
	return decodePixels(a, limit, raw)
}
func decodePixels(a store.O, limit int, raw []byte) (any, int64, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	w, h := cfg.Width, cfg.Height
	n := int64(w) * int64(h)
	if w < 1 || h < 1 || w > 16384 || h > 16384 || n > 32<<20 {
		return nil, 0, errors.New("IMAGE_LIMIT")
	}
	if limit > 0 && max(w, h) > limit {
		longest := max(w, h)
		w = max(1, (w*limit+longest/2)/longest)
		h = max(1, (h*limit+longest/2)/longest)
	}
	cost := int64(w*h) * 4
	end := resource.Shared.Reserve(resource.Pixels, 4*n+cost)
	defer end()
	img, err := store.DecodeRaster(raw)
	if err != nil {
		return nil, 0, err
	}
	if o := store.Orientation(a); o > 1 {
		sx, sy := float64(w)/float64(cfg.Width), float64(h)/float64(cfg.Height)
		nw, nh := float64(w), float64(h)
		m := f64.Aff3{sx, 0, 0, 0, sy, 0}
		switch o {
		case 2:
			m = f64.Aff3{-sx, 0, nw, 0, sy, 0}
		case 3:
			m = f64.Aff3{-sx, 0, nw, 0, -sy, nh}
		case 4:
			m = f64.Aff3{sx, 0, 0, 0, -sy, nh}
		case 5:
			m = f64.Aff3{0, sy, 0, sx, 0, 0}
		case 6:
			m = f64.Aff3{0, -sy, nh, sx, 0, 0}
		case 7:
			m = f64.Aff3{0, -sy, nh, -sx, 0, nw}
		case 8:
			m = f64.Aff3{0, sy, 0, -sx, 0, nw}
		}
		if o >= 5 {
			w, h = h, w
			cfg.Width, cfg.Height = cfg.Height, cfg.Width
		}
		oriented := image.NewRGBA(image.Rect(0, 0, w, h))
		interpolator := draw.ApproxBiLinear
		if w == cfg.Width && h == cfg.Height {
			interpolator = draw.NearestNeighbor
		}
		interpolator.Transform(oriented, m, img, img.Bounds(), draw.Src, nil)
		return pixels{oriented, cfg.Width, cfg.Height}, cost, nil
	}
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba.Bounds() != image.Rect(0, 0, w, h) || rgba.Stride != 4*w {
		rgba = image.NewRGBA(image.Rect(0, 0, w, h))
		if w == cfg.Width && h == cfg.Height {
			draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		} else {
			draw.ApproxBiLinear.Scale(rgba, rgba.Bounds(), img, img.Bounds(), draw.Src, nil)
		}
	}
	return pixels{rgba, cfg.Width, cfg.Height}, cost, nil
}
