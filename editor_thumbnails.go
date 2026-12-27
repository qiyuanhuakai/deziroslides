package main

import (
	"math"
	"slices"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type thumbnailJob struct {
	page       string
	generation uint64
	ctx        *ui.Context
	revision   uint64
	db         *store.Store
}
type thumbnailEntry struct {
	bitmap     *ui.Bitmap
	generation uint64
	waiting    []ui.Element
	ready      bool
}
type thumbnailBank struct {
	editor     *nativeEditor
	entries    map[string]*thumbnailEntry
	order      []string
	queue      chan thumbnailJob
	stop       chan struct{}
	workspace  string
	generation atomic.Uint64
}

func (b *thumbnailBank) init(e *nativeEditor) {
	b.editor = e
	b.entries = map[string]*thumbnailEntry{}
	b.queue = make(chan thumbnailJob, 128)
	b.stop = make(chan struct{})
	go b.run()
}
func (b *thumbnailBank) close() { b.generation.Add(1); close(b.stop) }
func (b *thumbnailBank) sync(v *CanvasView) {
	if b.workspace != v.Navigator.Workspace {
		clear(b.entries)
		b.order = nil
		b.workspace = v.Navigator.Workspace
	}
	b.generation.Add(1)
}
func (b *thumbnailBank) draw(el ui.Element, id string, p *ui.Painter, r ui.Rect) {
	gen := b.generation.Load()
	entry := b.entries[id]
	if entry == nil {
		entry = &thumbnailEntry{}
		b.entries[id] = entry
	}
	if entry.bitmap != nil {
		p.Image(entry.bitmap, r, ui.Contain)
	}
	if entry.generation == gen {
		if !entry.ready && !slices.Contains(entry.waiting, el) {
			entry.waiting = append(entry.waiting, el)
		}
		return
	}
	job := thumbnailJob{page: id, generation: gen, ctx: b.editor.ctx, revision: b.editor.cv.Revision, db: b.editor.h.doc}
	select {
	case b.queue <- job:
		entry.generation = gen
		entry.waiting = []ui.Element{el}
		entry.ready = false
	default:
		p.RepaintAfter(120000000)
	}
}
func (b *thumbnailBank) run() {
	for {
		select {
		case <-b.stop:
			return
		case item := <-b.queue:
			if item.generation != b.generation.Load() {
				continue
			}
			img := prepareThumbnail(item.db.Visible(), item.page, item.revision)
			if item.generation != b.generation.Load() {
				continue
			}
			// Apply backpressure. A blocked event loop should retain at most
			// one prepared frame, not a full queue of decoded slide assets.
			painted := make(chan struct{})
			item.ctx.Post(func() {
				defer close(painted)
				if item.generation != b.generation.Load() {
					return
				}
				entry := b.entries[item.page]
				if entry == nil {
					return
				}
				entry.bitmap = img.bitmap()
				entry.ready = true
				for _, v := range entry.waiting {
					v.Repaint()
				}
				entry.waiting = nil
				b.order = slices.DeleteFunc(b.order, func(id string) bool { return id == item.page })
				b.order = append(b.order, item.page)
				if len(b.order) > 160 {
					delete(b.entries, b.order[0])
					b.order = b.order[1:]
				}
			})
			select {
			case <-painted:
			case <-b.stop:
				return
			}
		}
	}
}
func prepareThumbnail(r store.Snapshot, page string, rev uint64) preparedPreview {
	if r.Revision != rev {
		return nil
	}
	if data := r.ThumbnailBytes(page); len(data) > 0 {
		if img, err := ui.DecodeBitmap(data); err == nil {
			return readyPreview(img)
		}
	}
	p, err := thumbnailPlan(r, page, rev)
	if err != nil {
		return nil
	}
	ev, err := stage.NewEvaluator(p)
	if err != nil {
		return nil
	}
	frame, err := ev.Sample(0, math.Inf(1), nil)
	if err != nil {
		return nil
	}
	_, render := stage.Select(p, "stageNative")
	k := 384 / max(frame.Width, frame.Height)
	w, h := max(1, int(frame.Width*k+.5)), max(1, int(frame.Height*k+.5))
	// Warm the decoder off-thread, but keep partial previews available for
	// drafts with missing resources and other outstanding layout issues.
	_ = render.Check(frame)
	return stagePreview(func() *ui.Bitmap { return ui.NewBitmap(render.Render(&stage.Delta{Frame: *frame}, w, h)) })
}
