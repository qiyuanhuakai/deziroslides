package stage

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Identity only, never an evaluator reference. Old frames must not keep a
// compiled deck alive, and a rebound plan can restart its sequence at one.
type streamRevision struct{ nonzero byte }

// A shallow copy of Delta is fine (the main thread may change its View).
// Missing/reordered nodes, a recycled sequence, or an unrelated revision are
// not a usable acknowledgement. Keep only one extra slice of pointers.
type streamReceipt struct {
	slot     *streamRevision // no pointer back into the window or its sampler
	revision *streamRevision
	sequence uint64
	scene    string
	nodes    []*Node
	stamps   []*engine.PaintID
	preview  bool
	views    map[[2]string]*Delta
}

func (e *Evaluator) accepts(d *Delta) bool {
	r := d.receipt
	if r == nil || (d.Sequence != e.acknowledged && d.Sequence+1 < e.sequence) || r.revision != e.revision || r.sequence != d.Sequence || d.Sequence < e.acknowledged || d.Scene != r.scene || d.Version != Version || d.Order == nil || len(d.Order) != len(d.Nodes) || !slices.Equal(r.nodes, d.Nodes) {
		return false
	}
	for i, n := range d.Nodes {
		if n == nil || n.ID != d.Order[i] {
			return false
		}
	}
	return true
}

type SampleStats struct {
	Components                                      ComponentStats
	Detailed                                        bool
	Locate, Motion, Projection, Nodes, Diff, Encode time.Duration
	Sequence, Base                                  uint64
	Bytes, Replacements, Changes, Reused            int
	Evaluate, Decode                                time.Duration
	Resynced                                        bool
}

type poseObserver struct {
	start, phase   time.Time
	locate, motion time.Duration
}

func (o *poseObserver) BeginPose() {
	if o.phase.IsZero() {
		o.locate = time.Since(o.start)
	}
	o.phase = time.Now()
}
func (o *poseObserver) EndPose() { o.motion += time.Since(o.phase) }

func (e *Evaluator) LastSample() SampleStats { return e.latest }

// SampleDelta only uses the revision and sequence explicitly acknowledged
// by the caller. A superseded or dropped sample cannot become the base.
// Treat the resolved nodes as immutable. Each returned list is complete.
func (e *Evaluator) SampleDelta(index int, ms float64, options store.O, last *Delta) (*Delta, error) {
	return e.SamplePlayback(index, ms, options, last, nil)
}

// SamplePlayback has the same acknowledgement protocol as SampleDelta.
// A non-nil buffer may be reused only after retiring its previous frame.
func (e *Evaluator) SamplePlayback(index int, ms float64, options store.O, last *Delta, b *PlaybackBuffer) (*Delta, error) {
	if b.Uses(last) {
		return nil, errors.New("FRAME_BUFFER_BUSY")
	}
	reset := last != nil && !e.accepts(last)
	if reset {
		last = nil
	} else if last != nil {
		e.acknowledged = last.Sequence
	}
	e.sequence++
	d, err := e.sample(index, ms, options, e.sequence, last, b)
	if err == nil {
		e.latest.Resynced = reset || last != nil && d.Base == 0
	}
	return d, err
}

func (e *Evaluator) sample(index int, ms float64, options store.O, sequence uint64, last *Delta, b *PlaybackBuffer) (*Delta, error) {
	if index < 0 || index > e.count && options["subplan"] == nil || ms < 0 || math.IsNaN(ms) {
		return nil, errors.New("INVALID_TIME")
	}
	if e.live != nil {
		if options["reactionLayer"] == nil {
			if d := e.tryTransition(index, ms, options, sequence, last, b); d != nil {
				return d, nil
			}
			if d := e.tryPoses(index, ms, options, sequence, last, b); d != nil {
				return d, nil
			}
		}
		// A resolved delta may share unchanged nodes with its base for
		// many frames. Never carry live slot data across this boundary.
		b.bind(nil)
		if last != nil && last.receipt != nil && last.receipt.slot != nil {
			last = nil
		}
		if err := e.bindPage(index, options); err != nil {
			return nil, err
		}
	}

	stat := SampleStats{Detailed: e.Profile, Sequence: sequence}
	t := time.Now()
	options = engine.Options(options)
	if draft := e.draft(index, options); draft != nil {
		return draft, nil
	}
	var result *engine.Surface
	var err error
	if e.Profile {
		observer := &poseObserver{start: t}
		result, err = e.eval.RenderObserved(index, ms, options, observer)
		stat.Locate, stat.Motion = observer.locate, observer.motion
		stat.Projection = time.Since(t) - stat.Locate - stat.Motion
	} else {
		result, err = e.eval.Render(index, ms, options)
	}
	if err != nil {
		if options["preview"] == true {
			return nil, &store.Problem{Code: err.Error(), Path: "/interactions"}
		}
		return nil, err
	}
	stat.Evaluate = time.Since(t)
	t = time.Now()
	d := e.adapt(result, options, sequence, last, &stat)
	e.eval.RetirePaint(result)
	stat.Nodes = time.Since(t) - stat.Diff
	stat.Base = d.Base
	e.latest = stat
	return d, nil
}
