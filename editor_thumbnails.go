package main

import (
	"math"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type thumbnailJob struct {
	page       string
	generation uint64
	ctx        *ui.Context
	revision   uint64
	db         *store.Store
	canceled   *atomic.Bool
	side       int
}
type thumbnailEntry struct {
	pending    *atomic.Bool
	side       int
	generation uint64
	waiting    []ui.Element
	ready      bool
}
type thumbnailBank struct {
	editor     *nativeEditor
	entries    map[string]*thumbnailEntry
	cache      resource.Table[string, *ui.Bitmap]
	baseline   *store.Plan
	queue      chan thumbnailJob
	stop       chan struct{}
	workspace  string
	generation atomic.Uint64
}

func (b *thumbnailBank) init(e *nativeEditor) {
	b.editor = e
	b.entries = map[string]*thumbnailEntry{}
	b.cache = resource.Table[string, *ui.Bitmap]{Owner: resource.NewScope(), Kind: resource.Thumbnails}
	b.queue = make(chan thumbnailJob, 32)
	b.stop = make(chan struct{})
	go b.run()
}
func (b *thumbnailBank) close() {
	b.generation.Add(1)
	b.discardPending()
	b.baseline = nil
	clear(b.entries)
	resource.Shared.Forget(b.cache.Owner)
	close(b.stop)
}

func (b *thumbnailBank) discardPending() {
	for _, e := range b.entries {
		if e.pending != nil {
			e.pending.Store(true)
		}
		e.pending = nil
		e.waiting = nil
	}
	for {
		select {
		case <-b.queue:
		default:
			return
		}
	}
}

// Compare the resolved inputs of the page preview. The immutable local plan
// usually survives an unrelated change. A board also depends on its children,
// datasets and bindings even if its own base did not change.
func sameThumbnail(a, b *store.Plan, id string) bool {
	if a == nil || b == nil || a.Book == nil || b.Book == nil {
		return false
	}
	if a == b {
		return true
	}
	sid := store.Str(a.Book.Get("slides", id)["sceneId"])
	if sid == "" || b.Book.Get("slides", id)["sceneId"] != sid {
		return false
	}
	left, right := a.Book.Scenes[sid], b.Book.Scenes[sid]
	if left == nil || right == nil {
		return false
	}
	for _, p := range []*store.Plan{a, b} {
		scene := p.Book.Get("scenes", sid)
		if len(store.List(scene["views"])) > 0 || len(store.List(scene["bindings"])) > 0 {
			x, err := a.InspectScene(sid)
			if err != nil {
				return false
			}
			y, err := b.InspectScene(sid)
			if err != nil {
				return false
			}
			return reflect.DeepEqual(x.Doc["meta"], y.Doc["meta"]) && reflect.DeepEqual(x.Base, y.Base) && sameFirstPose(x, y)
		}
	}
	return left == right || reflect.DeepEqual(left.Base, right.Base) && reflect.DeepEqual(left.Doc["meta"], right.Doc["meta"]) && sameFirstPose(left, right)
}

func sameFirstPose(a, b *store.Plan) bool {
	entry := func(p *store.Plan) *store.Step {
		if len(p.Steps) > 0 && p.Steps[0].Enter {
			return &p.Steps[0]
		}
		return nil
	}
	return reflect.DeepEqual(entry(a), entry(b))
}
func (b *thumbnailBank) sync(v *CanvasView) {
	gen := b.generation.Add(1)
	b.discardPending()
	plan := b.editor.h.doc.Visible().Plan
	if b.workspace != v.Navigator.Workspace {
		clear(b.entries)
		resource.Shared.Forget(b.cache.Owner)
		b.workspace = v.Navigator.Workspace
	} else {
		for id, e := range b.entries {
			if e.ready && sameThumbnail(b.baseline, plan, id) {
				e.generation = gen
				continue
			}
			b.cache.Drop(id)
			delete(b.entries, id)
		}
	}
	b.baseline = plan
}
func (b *thumbnailBank) forget(el ui.Element, id string) {
	e := b.entries[id]
	if e == nil || e.pending == nil {
		return
	}
	e.waiting = slices.DeleteFunc(e.waiting, func(v ui.Element) bool { return v == el })
	if len(e.waiting) == 0 {
		e.pending.Store(true)
		e.pending = nil
		e.waiting = nil
	}
}
func (b *thumbnailBank) draw(el ui.Element, id string, p *ui.Painter, r ui.Rect) {
	clip := p.Visible()
	if r.X+r.W <= clip.X || r.X >= clip.X+clip.W || r.Y+r.H <= clip.Y || r.Y >= clip.Y+clip.H {
		b.forget(el, id)
		return
	}
	gen := b.generation.Load()
	entry := b.entries[id]
	side := min(384, max(96, 64*int(math.Ceil(float64(max(r.W, r.H)*p.Scale()/64)))))
	if entry != nil {
		if img, ok := b.cache.Get(id); ok {
			p.Image(img, r, ui.Contain)
			if entry.ready && entry.generation == gen && entry.side >= side {
				return
			}
		}
		if entry.pending != nil {
			if !slices.Contains(entry.waiting, el) {
				entry.waiting = append(entry.waiting, el)
			}
			return
		}
	} else {
		entry = &thumbnailEntry{}
	}
	// The queue never owns a page snapshot or an unmounted control.
	ticket := new(atomic.Bool)
	job := thumbnailJob{page: id, generation: gen, ctx: b.editor.ctx, revision: b.editor.cv.Revision, db: b.editor.h.doc, canceled: ticket, side: side}
	select {
	case b.queue <- job:
		entry.generation = gen
		entry.waiting = []ui.Element{el}
		entry.pending = ticket
		entry.ready = false
		b.entries[id] = entry
	default:
		p.RepaintAfter(90 * time.Millisecond)
	}
}
func (b *thumbnailBank) run() {
	for {
		select {
		case <-b.stop:
			return
		case item := <-b.queue:
			if item.canceled.Load() || item.generation != b.generation.Load() {
				continue
			}
			img := prepareThumbnail(item.db.Visible(), item.page, item.revision, item.side)
			if item.canceled.Load() || item.generation != b.generation.Load() {
				continue
			}
			// Apply backpressure. A blocked event loop should retain at most
			// one prepared frame, not a full queue of decoded slide assets.
			painted := make(chan struct{})
			item.ctx.Post(func() {
				defer close(painted)
				if item.canceled.Load() || item.generation != b.generation.Load() {
					return
				}
				entry := b.entries[item.page]
				if entry == nil || entry.pending != item.canceled {
					return
				}
				entry.pending = nil
				bitmap := img.bitmap()
				if bitmap == nil {
					entry.waiting = nil
					return
				}
				w, h := bitmap.Size()
				b.cache.Put(item.page, bitmap, 4*int64(w)*int64(h))
				entry.side = item.side
				entry.ready = true
				for _, v := range entry.waiting {
					v.Repaint()
				}
				entry.waiting = nil
				if len(b.entries) > 96 {
					for id, e := range b.entries {
						if e.pending == nil {
							if !resource.Shared.Contains(resource.Key{Owner: b.cache.Owner, Kind: b.cache.Kind, ID: id}) {
								delete(b.entries, id)
							}
						}
					}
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
func prepareThumbnail(r store.Snapshot, page string, rev uint64, side int) preparedPreview {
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
	index := 0
	if len(p.Steps) > 0 && p.Steps[0].Enter {
		index = 1
	}
	frame, err := ev.Sample(index, math.Inf(1), nil)
	if err != nil {
		return nil
	}
	_, render := stage.Select(p, "stageNative")
	k := float32(side) / max(frame.Width, frame.Height)
	w, h := max(1, int(frame.Width*k+.5)), max(1, int(frame.Height*k+.5))
	// Warm the decoder off-thread, but keep partial previews available for
	// drafts with missing resources and other outstanding layout issues.
	_ = render.CheckPreview(frame, w, h)
	return stagePreview(func() *ui.Bitmap {
		defer render.Release()
		return ui.NewBitmap(render.Render(&stage.Delta{Frame: *frame}, w, h))
	})
}
