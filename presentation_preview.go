package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

// The next step is an immutable end pose, never an audience buffer.
// All scheduling and publication belongs to the window thread. Keep at
// most one raster job running and retain only the latest desired size.
type previewKey struct {
	frame *stage.Delta
	w, h  int
}
type speakerPreview struct {
	wanted previewKey
	bitmap *ui.Bitmap
	busy   bool
}

func (s *speakerPreview) clear() {
	s.wanted = previewKey{}
	s.bitmap = nil
}

func staticPreview(f *stage.Delta) bool {
	if f == nil || len(f.Panes) > 0 || f.ClockInterval() != 0 {
		return false
	}
	for _, n := range f.Nodes {
		if n.Comparison != nil || n.Data["videoAssetId"] != nil {
			return false
		}
	}
	return true
}

// During a resize the previous size can fill the same preview while its
// replacement is in flight. Never substitute a different step.
func (s *speakerPreview) request(k previewKey) bool {
	if k.frame != s.wanted.frame {
		s.bitmap = nil
	}
	s.wanted = k
	if s.busy {
		return false
	}
	if s.bitmap != nil {
		if w, h := s.bitmap.Size(); w == k.w && h == k.h {
			return false
		}
	}
	s.busy = true
	return true
}

func (s *speakerPreview) complete(k previewKey, image *ui.Bitmap) {
	s.busy = false
	if s.wanted == k {
		s.bitmap = image
	}
}

func (k previewKey) render(r stage.Preview) *ui.Bitmap {
	defer resource.Shared.Reserve(resource.Surfaces, int64(k.w*k.h)*4)()
	return ui.NewBitmap(r.Render(k.frame, k.w, k.h))
}

func (a *audienceSurface) paintPoster(p *ui.Painter, box ui.Rect, f *stage.Delta) bool {
	s := &a.poster
	w, h := int(math.Round(float64(box.W*p.Scale()))), int(math.Round(float64(box.H*p.Scale())))
	if w < 1 || h < 1 || w > 4096 || h > 4096 || w*h > 4<<20 || s.wanted.frame != f && !staticPreview(f) {
		s.clear()
		return false
	}
	k := previewKey{f, w, h}
	if s.request(k) {
		r, sh := a.renderer.StaticPreview(), a.show
		go func() {
			started := time.Now()
			bitmap := k.render(r)
			elapsed := time.Since(started)
			select {
			case <-sh.stop:
				return
			default:
			}
			mygo.RunOnMain(func() {
				if sh.host.show != sh {
					return
				}
				s.complete(k, bitmap)
				if sh.speaker == nil || a.next == nil {
					return
				}
				if tr := a.liveMetrics(); tr != nil && a.next == f {
					tr.NextRasterUS += elapsed.Microseconds()
					tr.NextRasters++
				}
				// Even a stale job can have a newer request waiting.
				a.nextPlane.Repaint()
			})
		}()
	}
	if s.bitmap != nil {
		p.ImageRegion(s.bitmap, ui.Rect{}, box)
	}
	return true
}
