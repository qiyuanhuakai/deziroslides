package stage

import (
	"image"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

// A software window presents a short sequence of transient layers in
// painter order. Unlike immutable snapshots, they have no identity in
// the document and must never be shared with a second window or a cache.
// Each surface is published at most once per draw. MyGo owns the front
// pixels until Bitmap.Update, so only the back pixels can be cleared.
type softwareFrame struct {
	layers       []pixelPair
	next, budget int
	extent       image.Point
}

type pixelPair struct {
	front, back *image.RGBA
	view        *ui.Bitmap
	release     func()
}

func (s *softwareFrame) finish() {
	for i := s.next; i < len(s.layers); i++ {
		s.layers[i].drop()
	}
	s.layers = s.layers[:s.next]
	s.next, s.budget = 0, 0
}

func (p *pixelPair) drop() {
	if p.release != nil {
		p.release()
	}
	*p = pixelPair{}
}

// Bound the retained storage by the size of the visible output. Round up
// small changes of extent so a translating or growing layer can use the
// same pair. The caller crops to the exact recorded region when painting.
func (s *softwareFrame) render(w, h int, fill func(*image.RGBA)) *ui.Bitmap {
	pw, ph := (w+63)&^63, (h+63)&^63
	if s == nil || pw*ph > s.budget || s.next >= 16 {
		defer resource.Shared.Reserve(resource.Surfaces, int64(w*h)*4)()
		pixels := image.NewRGBA(image.Rect(0, 0, w, h))
		fill(pixels)
		return ui.NewBitmap(pixels)
	}
	if s.next == len(s.layers) {
		s.layers = append(s.layers, pixelPair{})
	}
	slot := &s.layers[s.next]
	s.next++
	// Retain enough space for the next nearby extent, rather than
	// allocating a fresh pair whenever a moving edge crosses a bucket.
	if slot.front != nil {
		size := slot.front.Rect.Size()
		grow := func(want, have, limit int) int {
			if want > have {
				return max(want, min(limit, (have+have/2+63)&^63))
			}
			return max(want, min(have, limit))
		}
		x, y := grow(pw, size.X, s.extent.X), grow(ph, size.Y, s.extent.Y)
		if x*y <= s.budget && x*y <= 8*pw*ph {
			pw, ph = x, y
		}
	}
	s.budget -= pw * ph
	box := image.Rect(0, 0, pw, ph)
	if slot.front == nil || slot.front.Rect != box {
		slot.drop()
		slot.release = resource.Shared.Reserve(resource.Surfaces, int64(pw*ph)*8)
		slot.front = image.NewRGBA(box)
		fill(slot.front)
		slot.view = ui.NewBitmap(slot.front)
		return slot.view
	}
	if slot.back == nil {
		slot.back = image.NewRGBA(box)
	} else {
		clear(slot.back.Pix)
	}
	fill(slot.back)
	slot.view.Update(slot.back)
	slot.front, slot.back = slot.back, slot.front
	return slot.view
}

// PaintAudience runs on the main thread, once per draw in the audience
// window. All other Paint calls, including the speaker's two views, keep
// independent pixels. Idle, resize and device changes drop unused pairs.
func (r *Renderer) PaintAudience(p *ui.Painter, box ui.Rect, f *Delta, moving bool) {
	s := &r.cache.software
	if moving && !p.Accelerated() {
		w, h := pathCeil(box.W*p.Scale()), pathCeil(box.H*p.Scale())
		s.extent = image.Pt((w+63)&^63, (h+63)&^63)
		s.budget = min(8<<20, s.extent.X*s.extent.Y)
		r.software = s
	}
	defer func() {
		r.software = nil
		s.finish()
	}()
	r.Paint(p, box, f)
}
