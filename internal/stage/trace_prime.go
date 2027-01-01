package stage

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type primeKey struct {
	scene  string
	step   int
	scale  float32
	device bool
}

type tracePrimer struct {
	key    primeKey
	active bool
	batch  *warmBatch
}

// Speculation uses immutable inputs. Canceling stops the next unit of
// work without making presentation or teardown wait for the current one.
type warmBatch struct {
	mu      sync.Mutex
	stopped bool
	done    chan struct{}
}

func (w *warmBatch) canceled() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stopped
}

func (w *warmBatch) cancel() {
	w.mu.Lock()
	w.stopped = true
	w.mu.Unlock()
}

func (pr *tracePrimer) stop() {
	if pr.batch != nil {
		pr.batch.cancel()
	}
	*pr = tracePrimer{}
}

func (r *Renderer) primeTraces(p *ui.Painter, f *Frame) {
	pr := &r.cache.primer
	id := primeKey{f.Scene, f.Step, p.Scale(), p.Accelerated()}
	if pr.active && id == pr.key {
		return
	}
	pr.stop()
	resource.Shared.BeginVisible(r.scope, resource.Traces)
	if !resource.Shared.PrefetchOK() {
		return
	}
	pr.active, pr.key = true, id
	var plan traceCache
	count := 0
	marked := map[traceKey]bool{}
	var scan func(*Frame)
	scan = func(frame *Frame) {
		for _, n := range frame.Nodes {
			if count >= 1<<17 || len(plan.draws) >= 256 {
				return
			}
			if len(n.Motion) == 0 || !traceCandidate(n, frame.Scene, f.Highlights) || n.Motion[0]["kind"] == "particles" || n.ComparisonOnly {
				continue
			}
			m := n.Motion[0]
			if n.Alpha > 0 && traceFraction(m) > 0 {
				continue
			}
			if pointCount(m["controlPoints"])+count > 1<<17 {
				continue
			}
			d := plan.readTrace(m, id.scale)
			count += d.key.count
			d.key.device = id.device
			if marked[d.key] || r.strokes.lookup(d.key) != nil {
				continue
			}
			marked[d.key] = true
			plan.draws = append(plan.draws, d)
		}
		for _, v := range frame.Panes {
			if v != nil && v.Frame != nil {
				scan(v.Frame)
			}
		}
	}
	scan(f)
	if len(plan.draws) == 0 || count < 512 && len(plan.draws) < 12 {
		return
	}
	w := &warmBatch{done: make(chan struct{})}
	pr.batch = w
	release := resource.Shared.Reserve(resource.Traces, int64(count)*24+2*resource.MiB)
	go w.runTraces(r.strokes.pages, plan.draws, release)
}

func (w *warmBatch) runTraces(pages resource.Table[traceKey, *traceStencil], draws []traceDraw, release func()) {
	defer close(w.done)
	defer release()
	for i := range draws {
		if w.canceled() || !resource.Shared.PrefetchOK() {
			return
		}
		d := &draws[i]
		if _, ok := pages.Get(d.key); ok {
			continue
		}
		curve := traceGeometry(d.key, d.coords)
		if curve == nil {
			continue
		}
		q := &traceStencil{curve, curve.fullSheet(true)}
		// Cancellation and publication share a short critical section. No
		// asynchronous result can reinsert a page after scope disposal.
		w.mu.Lock()
		if !w.stopped && resource.Shared.PrefetchOK() {
			if _, ok := pages.Get(d.key); !ok {
				pages.Put(d.key, q, q.cost())
			}
		}
		w.mu.Unlock()
	}
}

// PreparePlayback starts the platform shader compiler before a dense scene
// first reaches the UI thread. No bitmap, scene or device is captured. MyGo
// shares compiled programs across windows and handles the platform cache.
func PreparePlayback(p *store.Plan) {
	traces, paths := playbackShaders(p)
	if traces {
		coverageProgram()
	}
	if paths {
		pathShader()
	}
}

func playbackShaders(p *store.Plan) (traces, paths bool) {
	for _, step := range p.Steps {
		for _, m := range step.Motion {
			switch m.Spec["kind"] {
			case "trace", "write":
				traces = true
			case "shapePath":
				paths = true
			}
			if traces && paths {
				return
			}
		}
	}
	return
}
