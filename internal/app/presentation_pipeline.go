package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/graphics"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

const (
	// Keep foreground work within one 120 Hz frame. Delivery cadence is
	// independent and continues to follow playbackInterval.
	liveBudget    = time.Second / 120
	monitorBudget = time.Second / 30
)

type sampleJob struct {
	slot           *playbackSlot
	videoMS        float64
	base           *stage.Delta
	key            sampleKey
	options        O
	epoch, request uint64
	at, input      time.Time
	preview        bool
	trace          *liveTrace // only the main thread reads or writes its fields
}

type liveSample struct {
	gpu *graphics.Frame
	sampleJob
	frame                     *stage.Delta
	err                       error
	began, finished, accepted time.Time
	stats                     stage.SampleStats
	allocated, collections    uint64
}

// The leader clock owns the target. A continuous run may deliver an
// intermediate sample while a newer time is queued. A stop, reverse, seek
// or new interaction always closes the run, even on the very same step.
type livePlayback struct {
	viewports                          [2]stage.PlaybackViewport
	slots                              [5]playbackSlot
	metrics                            *liveTrace
	epoch, request, committed          uint64
	visible                            sampleKey
	ready                              *liveSample
	interrupted                        bool
	input                              time.Time
	monitor                            *stage.Delta
	monitorAt                          time.Time
	monitorTime, paintTime, sampleTime time.Duration
	skipMonitor                        bool
	lastAudience, priorityUntil        time.Time
}

// The GUI thread owns reservations. At most the audience, the monitor,
// a pending paint, a running job and a queued job need separate storage.
// Only the one serial sample worker can write to a reserved buffer.
type playbackSlot struct {
	buffer stage.PlaybackBuffer
	busy   bool
}

func (s *livePlayback) reserve(current *stage.Delta) *playbackSlot {
	for i := range s.slots {
		slot := &s.slots[i]
		if slot.busy || s.ready != nil && s.ready.slot == slot || slot.buffer.Uses(current) || slot.buffer.Uses(s.monitor) {
			continue
		}
		slot.busy = true
		return slot
	}
	return nil
}

func (j sampleJob) release() {
	if j.slot != nil {
		j.slot.busy = false
	}
}

func (k sampleKey) follows(old sampleKey) bool {
	if k.layout < old.layout {
		return false
	}
	if k.ms != old.ms && (k.status != "playing" || k.hold || (k.ms < old.ms) != (k.direction == "reverse")) {
		return false
	}
	k.ms, k.layout = old.ms, old.layout
	return k == old
}

func (a *audienceSurface) inputAt(in presenter.Input) {
	if x := a.live; x != nil {
		switch {
		case in.Type == "seek" || in.Event["type"] == "seek":
			x.barrier = "seek"
		case in.Event["type"] == "resetControls":
			x.barrier = "resetAll"
		case in.Type == "jump" || in.Type == "goto" || in.Event["type"] == "goto" || in.Event["type"] == "jump":
			x.barrier = "visit"
		}
	}
	switch in.Type {
	case "jump", "hold", "pause", "next", "prev", "goto", "seek", "resume":
		a.play.interrupted = true
	case "event":
		// The exploration serial invalidates changes to content or layout.
		switch in.Event["type"] {
		case "seek", "goto", "jump", "hold", "pause", "resume", "togglePause":
			a.play.interrupted = true
		}
	default:
		return
	}
	a.play.input = time.Now()
}

func (a *audienceSurface) request(job sampleJob) {
	s := &a.play
	cut := s.interrupted
	s.interrupted = false
	input := s.input
	s.input = time.Time{}
	if a.sampled && a.last == job.key {
		// Recorded pauses advance video time while the committed source geometry holds.
		if s.committed != 0 && s.visible == job.key {
			a.commitReplayTime(job)
		}
		a.offerPreview()
		return
	}
	deferReclaim()
	if !a.sampled || cut || !job.key.follows(a.last) {
		a.renderer.CancelTransition()
		s.epoch++
		if s.ready != nil {
			s.ready.drop("invalidated")
			s.ready = nil
		}
	}
	if !a.sampled || a.last.index != job.key.index {
		a.next = nil
		a.poster.clear()
		a.nextAt = -1
		if a.show.speaker != nil {
			a.nextPlane.Repaint()
		}
	}
	a.sampled = true
	a.last = job.key
	s.request++
	job.request, job.epoch = s.request, s.epoch
	job.at = time.Now()
	job.trace = a.liveMetrics()
	if job.trace != nil {
		job.trace.Requested++
		job.input = input
	}
	// The base is the frame that finished the audience callback. No frame
	// pending a repaint or sampled for the speaker can be acknowledged here.
	if a.current != nil {
		v := *a.current
		job.base = &v
	}
	select {
	case old := <-a.jobs:
		old.release()
		if old.preview {
			a.scheduledNext = false
		} else {
			old.drop("superseded")
			if job.input.IsZero() && old.epoch == s.epoch {
				job.input = old.input
			}
		}
	default:
	}
	job.slot = s.reserve(a.current)
	a.jobs <- job
}

// The same worker can use otherwise idle time for a preview. A new live
// request evicts a queued preview. Never evaluate the next page before
// committing the current one or create another evaluator for the speaker.
func (a *audienceSurface) offerPreview() {
	s := &a.play
	if a.show.speaker == nil || a.nextAt == a.last.index || a.scheduledNext || a.current == nil || s.committed == 0 || s.committed != s.request || s.ready != nil {
		return
	}
	if a.last.index >= len(a.show.public.Steps) {
		a.nextAt = a.last.index
		return
	}
	if a.moving() && s.sampleTime+s.paintTime+s.monitorTime > liveBudget {
		return
	}
	job := sampleJob{preview: true, key: a.last, request: s.committed, epoch: s.epoch, trace: a.liveMetrics(), at: time.Now()}
	select {
	case a.jobs <- job:
		a.scheduledNext = true
	default:
	}
}

func (a *audienceSurface) run() {
	sh := a.show
	var warm <-chan time.Time
	var pictures <-chan struct{}
	var boundary int
	var ahead *stage.TransitionAhead
	for {
		select {
		case <-sh.stop:
			return
		case <-pictures:
			pictures = nil
			warm = time.After(0)
		case <-warm:
			warm = nil
			if len(a.jobs) != 0 {
				// A queued speaker preview may run first. A live job below
				// will replace or cancel the pending boundary.
				warm = time.After(5 * time.Millisecond)
				continue
			}
			if ahead == nil {
				a.eval.PrepareTransition(boundary)
				ahead = a.eval.IncomingContent(boundary)
			}
			if ahead != nil && len(a.jobs) != 0 {
				warm = time.After(5 * time.Millisecond)
				continue
			}
			if ahead != nil {
				select {
				case <-sh.stop:
					return
				default:
				}
				mygo.RunOnMain(func() {
					if sh.host.show == sh && a.last.index+1 == boundary && a.last.status == "idle" && !a.moving() &&
						ahead.Prime(a.renderer, a.play.viewports) {
						pictures = ahead.Waiting()
						if pictures == nil {
							warm = time.After(5 * time.Millisecond)
						}
					}
				})
				if warm == nil && pictures == nil {
					ahead = nil
				}
			}
		case job := <-a.jobs:
			select {
			case <-sh.stop:
				return
			default:
			}
			v := a.evaluate(job)
			if !job.preview {
				pictures = nil
				warm = nil
				ahead = nil
				// Keep preparation on the serial sampler. A new live request cancels
				// the quiet period. Never run a second evaluator in parallel with playback.
				if v.err == nil && job.key.status == "idle" && job.key.index >= 0 && sh.public != nil && job.key.index < len(sh.public.Steps) && sh.public.Steps[job.key.index].Transition != nil {
					boundary = job.key.index + 1
					warm = time.After(35 * time.Millisecond)
				}
			}
			select {
			case <-sh.stop:
				return
			default:
			}
			// MyGo RunOnMain is synchronous. One result may wait for the GUI,
			// and only one complete candidate can wait for the actual paint.
			mygo.RunOnMain(func() {
				if sh.host.show == sh {
					a.receive(v)
				}
			})
		}
	}
}

func (a *audienceSurface) evaluate(job sampleJob) *liveSample {
	v := &liveSample{sampleJob: job}
	a.eval.Profile = job.trace != nil
	if job.trace != nil {
		v.allocated, v.collections = runtimeCounters()
	}
	v.began = time.Now()
	if job.preview {
		next, err := a.eval.Sample(job.key.index+1, math.Inf(1), nil)
		v.err = err
		if next != nil {
			v.frame = &stage.Delta{Frame: *next}
		}
	} else {
		var b *stage.PlaybackBuffer
		if job.slot != nil {
			b = &job.slot.buffer
		}
		v.frame, v.err = a.eval.SamplePlayback(job.key.index, job.key.ms, job.options, job.base, b)
	}
	v.finished = time.Now()
	if v.err == nil {
		v.stats = a.eval.LastSample()
	}
	if job.trace != nil {
		alloc, gc := runtimeCounters()
		v.allocated = alloc - min(alloc, v.allocated)
		v.collections = gc - min(gc, v.collections)
	}
	return v
}

func (a *audienceSurface) receive(v *liveSample) {
	s := &a.play
	v.release()
	v.accepted = time.Now()
	if v.preview {
		a.scheduledNext = false
		if v.trace != nil {
			v.trace.preview(v)
		}
		if a.show.speaker != nil && a.last.index == v.key.index && a.last.revision == v.key.revision {
			a.nextAt = v.key.index
			a.next = v.frame
			a.nextPlane.Repaint()
		} else {
			a.offerPreview()
		}
		return
	}
	if v.epoch != s.epoch || v.request <= s.committed || s.ready != nil && v.request <= s.ready.request {
		v.drop("stale")
		return
	}
	if v.err != nil || v.frame == nil {
		v.drop("error")
		if v.request == s.request && v.err != nil {
			a.warning.Set(a.prefs.T("nativeFrameError") + " · " + v.err.Error())
		}
		return
	}
	if s.ready != nil {
		if v.input.IsZero() {
			v.input = s.ready.input
		}
		s.ready.drop("coalesced")
	}
	s.ready = v
	a.plane.Repaint()
}

func (a *audienceSurface) clearMonitor() {
	a.play.viewports[1] = stage.PlaybackViewport{}
	a.play.monitor = nil
	a.play.monitorAt = time.Time{}
	a.play.monitorTime = 0
	a.play.sampleTime = 0
	a.play.skipMonitor = false
	a.play.priorityUntil = time.Time{}
	a.play.lastAudience = time.Time{}
	a.nextAt = -1
	a.next = nil
	a.poster.clear()
}

func (a *audienceSurface) paintPreview(p *ui.Painter, box ui.Rect, f *stage.Delta) {
	start := time.Now()
	if !a.paintPoster(p, box, f) {
		// Painting at the monitor's scale must not restart audience prewarming.
		warm := a.renderer.PrewarmTraces
		a.renderer.PrewarmTraces = false
		a.renderer.Paint(p, box, f)
		a.renderer.PrewarmTraces = warm
	}
	if tr := a.liveMetrics(); tr != nil {
		tr.NextPaintUS += time.Since(start).Microseconds()
	}
}

func (a *audienceSurface) paintScreen(p *ui.Painter, box ui.Rect, speaker bool) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	s := &a.play
	var v *liveSample
	f := a.current
	if !speaker && s.ready != nil {
		v = s.ready
		if v.epoch != s.epoch {
			v.drop("stale")
			s.ready = nil
			v = nil
		} else {
			f = v.frame
			if s.committed != 0 && s.visible.index != v.key.index {
				a.renderer.ResetDividers()
			}
		}
	}
	if f == nil {
		return
	}
	// Viewport changes are local. Never mutate the acknowledged transport base.
	displayed := *f
	displayed.View.Zoom = float32(a.ink.View.Zoom)
	displayed.View.Center = [2]float32{float32(a.ink.View.Center[0]), float32(a.ink.View.Center[1])}
	if v != nil && v.trace != nil && v.trace == a.liveMetrics() {
		v.gpu = graphics.Observe(p)
	}
	began := time.Now()
	warm := a.renderer.PrewarmTraces
	if speaker {
		a.renderer.PrewarmTraces = false
	}
	if speaker {
		s.viewports[1].Observe(p, box)
		a.renderer.Paint(p, box, &displayed)
	} else {
		s.viewports[0].Observe(p, box)
		a.renderer.PaintAudience(p, box, &displayed, a.moving())
	}
	a.renderer.PrewarmTraces = warm
	a.inkOn(p, box, &displayed)
	end := time.Now()
	if speaker {
		s.monitorAt = end
		s.monitor = &displayed
		s.monitorTime = end.Sub(began)
		if t := a.liveMetrics(); t != nil {
			t.monitor(displayed.Sequence, s.monitorTime)
		}
		return
	}
	s.paintTime = end.Sub(began)
	if v == nil {
		// Repainting ink, chrome or locale does not replace the sampled frame.
		a.current.View = displayed.View
		return
	}
	a.current = &displayed
	if a.show.speaker != nil {
		s.sampleTime = v.finished.Sub(v.began)
		s.observeAudience(v, end, a.moving())
	}
	s.committed = v.request
	s.visible = v.key
	a.commitReplayTime(v.sampleJob)
	s.ready = nil
	a.warning.Set(strings.Join(f.Issues, " · "))
	if v.trace != nil && v.trace == a.liveMetrics() {
		v.trace.painted(v, began, end, box, p.Scale(), p.Accelerated(), a.renderer.TraceStats(), a.renderer.StreamStats(), a.show.speaker != nil)
	}
	if a.show.speaker != nil {
		if s.refreshMonitor(end, a.moving()) {
			a.monitor.Repaint()
		} else if v.trace != nil {
			v.trace.MonitorSkipped++
		}
		a.offerPreview()
	}
}

// Drawing the scene can be cheap even when GPU submission and the
// compositor fall behind. If a continuous run missed a delivery, give the
// audience priority briefly. Seeks, pauses and new runs update both views.
func (s *livePlayback) observeAudience(v *liveSample, end time.Time, moving bool) {
	if !moving || s.committed == 0 || !v.key.follows(s.visible) {
		s.priorityUntil = time.Time{}
	} else if v.request > s.committed+1 || !s.lastAudience.IsZero() && end.Sub(s.lastAudience) > playbackInterval*3/2 {
		s.priorityUntil = end.Add(500 * time.Millisecond)
	}
	s.lastAudience = end
}

func (s *livePlayback) refreshMonitor(now time.Time, moving bool) bool {
	cost := s.sampleTime + s.paintTime + s.monitorTime
	if cost > liveBudget {
		s.skipMonitor = true
	} else if cost < liveBudget*3/4 {
		s.skipMonitor = false
	}
	if !moving || s.monitor == nil || !s.skipMonitor && !now.Before(s.priorityUntil) {
		return true
	}
	// At normal draw cost, skip just one beat while recovering. The
	// monitor callback starts after the audience draw on that beat.
	interval := 3 * playbackInterval / 2
	if cost > monitorBudget {
		interval = monitorBudget * 2
	}
	return now.Sub(s.monitorAt) >= interval
}
