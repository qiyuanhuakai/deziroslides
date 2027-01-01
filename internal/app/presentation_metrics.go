package app

import (
	"math"
	"runtime/metrics"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/graphics"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

// The capture contains numeric timing and rendering data only. In particular
// it does not keep a plan, scene ID, object text, event payload or pixels.
type liveFrameStats struct {
	Components                                                               stage.ComponentStats
	Step                                                                     int
	Epoch                                                                    uint64
	Graphics                                                                 *graphics.Frame `json:"graphics,omitempty"`
	Run, Request, Sequence, Base                                             uint64
	Phase                                                                    string
	Direction                                                                int
	TargetMS                                                                 float64
	RequestedUS, StartedUS, FinishedUS, AcceptedUS, PaintStartUS, PaintEndUS int64
	InputUS, IntervalUS, MonitorUS                                           int64
	Physical                                                                 [2]int
	PixelRatio                                                               float32
	Accelerated, Speaker, Resync                                             bool
	Bytes, Replacements, Changes, Reused                                     int
	EvaluationUS, DecodeUS                                                   int64
	Detailed                                                                 bool
	LocateUS, MotionUS, ProjectionUS, NodesUS, DiffUS, EncodeUS              int64
	ProcessAllocation, ProcessGC                                             uint64
	Traces                                                                   stage.TraceStats
	Paths                                                                    stage.StreamStats
}

type distribution struct {
	Samples                int
	MedianUS, P95US, MaxUS int64
}
type liveGroup struct {
	Interval, Input, Queue, Sample, MainWait, PaintWait, Paint, RequestToPaint distribution
}
type liveTrace struct {
	Run, Requested, Submitted, Superseded, Invalidated, Stale, Coalesced, Errors, Resynced int
	Prefetched, MonitorPaints, MonitorSkipped                                              int
	NextRasters                                                                            int
	NextRasterUS                                                                           int64
	PrefetchUS, NextPaintUS, MonitorUS                                                     int64
	PrefetchBytes                                                                          int
	frames                                                                                 [360]liveFrameStats
	start, last                                                                            time.Time
	lastEpoch                                                                              uint64
}

func runtimeCounters() (uint64, uint64) {
	s := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}, {Name: "/gc/cycles/total:gc-cycles"}}
	metrics.Read(s)
	return s[0].Value.Uint64(), s[1].Value.Uint64()
}
func (a *audienceSurface) liveMetrics() *liveTrace {
	e := a.show.host.editor
	if e == nil || e.perf == nil || !e.perf.active {
		return nil
	}
	t := e.perf
	if t.playback == nil {
		t.playback = &liveTrace{start: t.began}
	}
	if a.play.metrics != t.playback {
		a.play.metrics = t.playback
		t.playback.Run++
		t.playback.last = time.Time{}
	}
	return t.playback
}

func (j sampleJob) drop(kind string) {
	t := j.trace
	if t == nil {
		return
	}
	switch kind {
	case "superseded":
		t.Superseded++
	case "invalidated":
		t.Invalidated++
	case "stale":
		t.Stale++
	case "coalesced":
		t.Coalesced++
	case "error":
		t.Errors++
	}
}
func (t *liveTrace) preview(v *liveSample) {
	t.Prefetched++
	t.PrefetchUS += v.finished.Sub(v.began).Microseconds()
	t.PrefetchBytes += v.stats.Bytes
}
func (t *liveTrace) monitor(seq uint64, cost time.Duration) {
	t.MonitorPaints++
	t.MonitorUS += cost.Microseconds()
	if t.Submitted > 0 {
		last := &t.frames[(t.Submitted-1)%len(t.frames)]
		if last.Sequence == seq && last.Run == uint64(t.Run) {
			last.MonitorUS += cost.Microseconds()
		}
	}
}
func (t *liveTrace) painted(v *liveSample, began, end time.Time, box ui.Rect, scale float32, acc bool, tr stage.TraceStats, paths stage.StreamStats, dual bool) {
	s := v.stats
	physical := func(x float32) int { return int(math.Round(float64(x * scale))) }
	us := func(at time.Time) int64 { return at.Sub(t.start).Microseconds() }
	f := liveFrameStats{Epoch: v.epoch, Step: v.key.index, Graphics: v.gpu,
		Run: uint64(t.Run), Request: v.request, Sequence: s.Sequence, Base: s.Base, TargetMS: v.key.ms,
		RequestedUS: us(v.at), StartedUS: us(v.began), FinishedUS: us(v.finished), AcceptedUS: us(v.accepted), PaintStartUS: us(began), PaintEndUS: us(end),
		Physical: [2]int{physical(box.W), physical(box.H)}, PixelRatio: scale, Accelerated: acc, Speaker: dual, Resync: s.Resynced,
		Bytes: s.Bytes, Replacements: s.Replacements, Changes: s.Changes, Reused: s.Reused,
		EvaluationUS: s.Evaluate.Microseconds(), DecodeUS: s.Decode.Microseconds(), Detailed: s.Detailed,
		LocateUS: s.Locate.Microseconds(), MotionUS: s.Motion.Microseconds(), ProjectionUS: s.Projection.Microseconds(),
		NodesUS: s.Nodes.Microseconds(), DiffUS: s.Diff.Microseconds(), EncodeUS: s.Encode.Microseconds(),
		ProcessAllocation: v.allocated, ProcessGC: v.collections, Traces: tr, Paths: paths, Components: s.Components,
	}
	if !v.input.IsZero() {
		f.InputUS = end.Sub(v.input).Microseconds()
	}
	if !t.last.IsZero() {
		f.IntervalUS = end.Sub(t.last).Microseconds()
	}
	if v.key.status == "playing" && !v.key.hold {
		f.Direction = 1
		if v.key.direction == "reverse" {
			f.Direction = -1
		}
	}
	if s.Resynced {
		t.Resynced++
	}
	switch {
	case t.last.IsZero():
		f.Phase = "first"
	case v.epoch != t.lastEpoch || s.Resynced:
		f.Phase = "discontinuity"
	case tr.LayerBuilds > 0 || tr.Builds > 0:
		f.Phase = "rebuild"
	case tr.LayerHits > 0 || tr.Hits > 0:
		f.Phase = "hit"
	case f.Direction != 0 || v.key.layout < 1:
		f.Phase = "motion"
	default:
		f.Phase = "hold"
	}
	t.last, t.lastEpoch = end, v.epoch
	t.frames[t.Submitted%len(t.frames)] = f
	t.Submitted++
}
func (t *liveTrace) recent() []liveFrameStats {
	n := min(t.Submitted, len(t.frames))
	rows := make([]liveFrameStats, 0, n)
	for i := t.Submitted - n; i < t.Submitted; i++ {
		rows = append(rows, t.frames[i%len(t.frames)])
	}
	return rows
}
func liveDistribution(v []int64) distribution {
	n := len(v)
	if n == 0 {
		return distribution{}
	}
	slices.Sort(v)
	return distribution{n, (v[(n-1)/2] + v[n/2]) / 2, v[(95*n+99)/100-1], v[n-1]}
}
func groupLive(rows []liveFrameStats) map[string]liveGroup {
	groups := map[string][]liveFrameStats{"all": rows}
	for _, f := range rows {
		groups[f.Phase] = append(groups[f.Phase], f)
		if f.Speaker {
			groups["dual"] = append(groups["dual"], f)
		} else {
			groups["single"] = append(groups["single"], f)
		}
		if f.Direction != 0 {
			groups["playing"] = append(groups["playing"], f)
		}
	}
	out := map[string]liveGroup{}
	for k, g := range groups {
		var v [8][]int64
		for _, r := range g {
			// A long deliberate hold is a gap in callbacks, not a slow frame.
			if r.IntervalUS > 0 && r.Direction != 0 && r.Phase != "discontinuity" {
				v[0] = append(v[0], r.IntervalUS)
			}
			if r.InputUS > 0 {
				v[1] = append(v[1], r.InputUS)
			}
			v[2] = append(v[2], r.StartedUS-r.RequestedUS)
			v[3] = append(v[3], r.FinishedUS-r.StartedUS)
			v[4] = append(v[4], r.AcceptedUS-r.FinishedUS)
			v[5] = append(v[5], r.PaintStartUS-r.AcceptedUS)
			v[6] = append(v[6], r.PaintEndUS-r.PaintStartUS)
			v[7] = append(v[7], r.PaintEndUS-r.RequestedUS)
		}
		out[k] = liveGroup{liveDistribution(v[0]), liveDistribution(v[1]), liveDistribution(v[2]), liveDistribution(v[3]), liveDistribution(v[4]), liveDistribution(v[5]), liveDistribution(v[6]), liveDistribution(v[7])}
	}
	return out
}
func (t *liveTrace) report() O {
	frames := t.recent()
	gpu := graphicsStats(frames)
	unavailable := []string{"GPU execution", "cross-adapter transfer time", "display latency"}
	if gpu.Last == nil {
		unavailable = append(unavailable, "framework mask spills", "finishSpills", "device", "texture upload", "submission")
	}
	if gpu.FlipIntervals.Samples == 0 {
		unavailable = append(unavailable, "matched refresh intervals")
	}
	return O{"boundary": "scene draw, optional backend submission and matched refresh samples", "presentationMeasured": gpu.FlipIntervals.Samples > 0,
		"graphics": gpu, "clips": graphicsClips(frames), "unavailable": unavailable,
		"timeUnit": "microseconds since capture start, except TargetMS", "allocationScope": "process during sampling",
		"counters": t, "frames": frames, "groups": groupLive(frames)}
}
