package stage

import (
	"bytes"
	"image"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The decode worker only populates the ordinary pixel and SVG pools. It
// cannot create MyGo bitmaps, start a video or mark an asset as failed.
// Each renderer admits at most one batch and never queues behind a seek.
type pictureRequest struct {
	asset store.O
	side  int
	id    string
	key   resource.Key
	box   ui.Rect
}

// CancelTransition stops speculative work before a seek or a new playback
// segment. The next visible frame may still borrow any completed pixels.
func (r *Renderer) CancelTransition() {
	if r != nil && r.cache != nil {
		r.cache.cancelPictures()
	}
}

func (c *bitmapViews) cancelPictures() {
	if w := c.ahead; w != nil {
		select {
		case <-w.done:
			c.ahead = nil
		default:
			w.cancel()
		}
	}
}

func (r *Renderer) primePictures(nodes []*Node, width, height float32, view PlaybackViewport) *pictureBatch {
	r.cache.cancelPictures()
	if r.cache.ahead != nil || width <= 0 || height <= 0 || view.bounds.W <= 0 || view.bounds.H <= 0 || !resource.Shared.PrefetchOK() {
		return nil
	}
	scale := min(view.bounds.W/width, view.bounds.H/height) * max(1, view.scale)
	var batch []pictureRequest
	for _, n := range nodes {
		if n.Chart != "" {
			if view.hardware && r.PrepareBitmap != nil {
				if q, ok := r.chartRequest(n); ok {
					batch = append(batch, q)
				}
			}
			continue
		}
		a := store.Obj(r.resources[n.Asset])
		switch a["mediaType"] {
		case "image/jpeg", "image/png", "image/webp", "image/gif":
		default:
			continue
		}
		if size := store.RenderSize(a); size <= 0 || size > 8*resource.MiB || !resource.Shared.CanRetain(resource.Encoded, size) {
			continue
		}
		limit := imageLimit(a, pictureScale(n, content(n), scale))
		batch = append(batch, pictureRequest{asset: a, side: limit, id: n.Asset})
	}
	if len(batch) == 0 {
		return nil
	}
	w := &warmBatch{done: make(chan struct{})}
	r.cache.ahead = w
	go w.runPictures(batch)
	return &pictureBatch{w, batch}
}

// The chart source has already been resolved by the engine, including
// its current data. Use the exact same SVG identity, ink and box as the
// visible draw. An edit produces a different key. Limit speculative work
// to small static plots and leave room for other incoming pictures.
func (r *Renderer) chartRequest(n *Node) (pictureRequest, bool) {
	if n.Kind != "chart" || n.Plot != nil || n.ChartEdit != nil || n.Caption != "" ||
		len(n.Motion) != 0 || len(n.Chart) > 64<<10 {
		return pictureRequest{}, false
	}
	svg := r.chartSVG(n.Chart)
	if svg == nil {
		return pictureRequest{}, false
	}
	box := content(n)
	k := svgRasterKey(svg, box, colorOf(n.Style["color"], "#17223b", 1))
	if k.w*k.h > 1<<20 {
		return pictureRequest{}, false
	}
	return pictureRequest{key: resource.Key{Kind: resource.SVG, Owner: r.scope, ID: k}, box: box}, true
}

type pictureBatch struct {
	worker   *warmBatch
	requests []pictureRequest
}

// Publish only on the window thread, at most one upload per idle turn.
// A matching bitmap must come from an existing cache entry. A canceled,
// missed or evicted request never causes foreground decoding here.
func (b *pictureBatch) next(r *Renderer) bool {
	if r.PrepareBitmap == nil || r.cache == nil || r.cache.ahead != b.worker || b.worker.canceled() || !resource.Shared.PrefetchOK() {
		return false
	}
	select {
	case <-b.worker.done:
	default:
		return true
	}
	for len(b.requests) > 0 {
		q := b.requests[0]
		b.requests = b.requests[1:]
		if q.key.ID == nil {
			continue
		}
		if q.key.Kind == resource.SVG {
			v, ok := r.rasterized.Get(q.key.ID.(svgKey))
			if !ok {
				continue
			}
			img := v.bitmap()
			if l, ok := any(img).(interface{ SlideLayerLevel(ui.Rect) *ui.Bitmap }); ok {
				img = l.SlideLayerLevel(q.box)
			}
			return r.PrepareBitmap(img) && len(b.requests) > 0
		}
		if v := r.cache.images[q.id]; v.bitmap != nil {
			v.pending = b.worker
			r.cache.images[q.id] = v
			continue
		}
		pin := resource.Shared.TryLease(q.key)
		if pin == nil {
			continue
		}
		// Use the normal renderer view. The batch holds no pixels of its own.
		v := wrapPixels(pin, q.key.ID.(pixelKey).Digest, r.frameID)
		v.pending = b.worker
		if !r.PrepareBitmap(v.bitmap) {
			pin.Release()
			return false
		}
		r.cache.images[q.id] = v
		return len(b.requests) > 0
	}
	return false
}

// Bound speculative decoding by the verified dimensions, even when
// authoring metadata is missing or inaccurate. Leave headroom for both the decoder and the resulting RGBA.
func (w *warmBatch) runPictures(batch []pictureRequest) {
	defer close(w.done)
	remaining := int64(4 << 20)
	for i := range batch {
		if w.canceled() || len(decodeSlot) > 0 || !resource.Shared.PrefetchOK() {
			return
		}
		remaining -= w.primePicture(&batch[i], remaining)
	}
}

func (w *warmBatch) primePicture(q *pictureRequest, remaining int64) int64 {
	if q.key.Kind == resource.SVG {
		k := q.key.ID.(svgKey)
		count := int64(k.w * k.h)
		if resource.Shared.Contains(q.key) {
			return 0
		}
		if count > remaining || !resource.Shared.CanRetain(resource.SVG, count*8) {
			q.key = resource.Key{}
			return 0
		}
		loadSVG(q.key.Owner, k, w)
		return count
	}
	digest := store.RenderIdentity(q.asset)
	if digest == "" {
		return 0
	}
	key := resource.Key{Kind: resource.Pixels, ID: pixelKey{digest, q.side, store.Orientation(q.asset), "sRGB"}}
	if resource.Shared.Contains(key) {
		q.key = key
		return 0
	}
	if hit, found := existingPixels(key, q.side); hit != nil {
		q.key = found
		hit.Release()
		return 0
	}
	raw, done, err := store.RenderBytes(q.asset)
	if err != nil {
		return 0
	}
	defer done()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width) > remaining/int64(cfg.Height) {
		return 0
	}
	count := int64(cfg.Width) * int64(cfg.Height)
	if w.canceled() || len(decodeSlot) > 0 || !resource.Shared.CanRetain(resource.Pixels, count*8) {
		return 0
	}
	// Finish an admitted decode even on cancellation. A visible frame may
	// have joined its single flight and must receive the same result.
	pin, _ := resource.Shared.Acquire(key, 0, func() (any, int64, error) {
		decodeSlot <- struct{}{}
		defer func() { <-decodeSlot }()
		return decodePixels(q.asset, q.side, raw)
	})
	if pin != nil {
		q.key = key
		pin.Release()
	}
	return count
}
