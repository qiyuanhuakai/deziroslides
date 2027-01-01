package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

func pipelineTest(t *testing.T) (*audienceSurface, *ui.Tester) {
	t.Helper()
	a := nativeSurface(t, "flow", "en")
	if a.liveMetrics() != nil {
		t.Fatal("diagnostics turned on without opt in")
	}
	a.show.host.editor = &nativeEditor{perf: &perfTrace{active: true, began: time.Now()}}
	w := ui.NewTester(a.view, 1024, 600)
	t.Cleanup(func() { w.Close(); a.renderer.Release() })
	w.Frame()
	return a, w
}
func takeSample(t *testing.T, a *audienceSurface) sampleJob {
	t.Helper()
	select {
	case j := <-a.jobs:
		return j
	default:
		t.Fatal("worker did not receive request")
		return sampleJob{}
	}
}
func TestLivePipelineCancellation(t *testing.T) {
	a, w := pipelineTest(t)
	key := sampleKey{index: 1, status: "playing", direction: "forward", ms: 10, layout: 1}
	request := func(ms float64) { key.ms = ms; a.request(sampleJob{key: key}) }
	request(10)
	stale := a.evaluate(takeSample(t, a))
	for at := 20; at <= 100; at += 10 {
		request(float64(at))
	}
	if len(a.jobs) != 1 {
		t.Fatal("unbounded queue")
	}
	a.receive(stale)
	if a.current.Sequence != 0 || a.play.ready != stale {
		t.Fatal("worker changed hit-test state")
	}
	w.Frame()
	if a.current.Sequence != stale.frame.Sequence || a.play.visible.ms != 10 {
		t.Fatal("continuous playback starved")
	}
	live := takeSample(t, a)
	if live.key.ms != 100 {
		t.Fatal("queued superseded request")
	}
	wait := a.evaluate(live)
	a.inputAt(presenter.Input{Type: "pause"})
	if a.play.input.IsZero() {
		t.Fatal("pause not timestamped")
	}
	// Establish a known input lead rather than depending on the host clock
	// ticking between sample and paint (sub-millisecond with a small deck).
	a.play.input = a.play.input.Add(-3 * time.Millisecond)
	key.status = "paused"
	request(101)
	a.receive(wait)
	if a.play.ready != nil {
		t.Fatal("stale result accepted after pause")
	}
	paused := takeSample(t, a)
	if paused.base.Sequence != stale.frame.Sequence {
		t.Fatal("wrong transport acknowledgement")
	}
	f := a.evaluate(paused)
	a.receive(f)
	w.Frame()
	if a.current.Sequence != f.frame.Sequence || a.play.visible.status != "paused" || a.play.visible.ms != 101 {
		t.Fatal("lost pause frame")
	}
	key.status = "playing"
	request(120)
	a.receive(a.evaluate(takeSample(t, a)))
	key.direction = "reverse"
	request(118)
	if a.play.ready != nil {
		t.Fatal("a ready frame survived reverse")
	}
	prior := takeSample(t, a)
	request(91)
	a.receive(a.evaluate(prior))
	a.receive(a.evaluate(takeSample(t, a)))
	w.Frame()
	if a.play.visible.ms != 91 {
		t.Fatal("did not coalesce")
	}
	tr := a.liveMetrics()
	if tr.Superseded != 8 || tr.Stale != 1 || tr.Submitted != 3 || tr.Invalidated != 1 || tr.Coalesced != 1 {
		t.Fatalf("incorrect trace counters %+v", tr.report()["groups"])
	}
	// Stale failures must not replace an accepted frame or leave a warning.
	a.receive(wait)
	if a.play.ready != nil {
		t.Fatal("out-of-order frame accepted")
	}
	rows := tr.recent()
	if !rows[0].Detailed || rows[0].Bytes != 0 || rows[1].InputUS < 3000 || rows[2].Direction != -1 || rows[2].Physical[0] == 0 {
		t.Fatal(rows)
	}
}

func TestLiveSpeakerPrefetch(t *testing.T) {
	a, w := pipelineTest(t)
	a.show.speaker = &mygo.Window{}
	key := sampleKey{index: 0, status: "idle", direction: "forward", layout: 1, serial: 4}
	a.request(sampleJob{key: key})
	j := takeSample(t, a)
	if j.preview {
		t.Fatal("preview scheduled ahead of audience")
	}
	a.receive(a.evaluate(j))
	if len(a.jobs) != 0 || a.next != nil {
		t.Fatal("preview delayed initial draw")
	}
	w.Frame()
	spare := takeSample(t, a)
	if !spare.preview || a.current.Sequence == 0 {
		t.Fatal("no preview after first commit")
	}
	a.jobs <- spare
	key.serial++
	a.request(sampleJob{key: key})
	live := takeSample(t, a)
	if live.preview || a.scheduledNext {
		t.Fatal("preview blocked live frame")
	}
	a.receive(a.evaluate(live))
	w.Frame()
	req := takeSample(t, a)
	seq := a.current.Sequence
	if !req.preview {
		t.Fatal("missing preview retry")
	}
	a.receive(a.evaluate(req))
	if a.next == nil || a.nextAt != 0 || a.current.Sequence != seq {
		t.Fatal("preview replaced current frame")
	}
	key.index = 1
	key.serial++
	a.request(sampleJob{key: key})
	if a.next != nil {
		t.Fatal("old preview still visible")
	}
	next := takeSample(t, a)
	if next.base.Sequence != seq {
		t.Fatal("preview became live baseline")
	}
	a.show.speaker = nil
	a.clearMonitor()
	if a.play.monitor != nil || a.next != nil || a.liveMetrics().Prefetched != 1 {
		t.Fatal("monitor retained after closing")
	}
}

func TestLiveCaptureBounds(t *testing.T) {
	a, w := pipelineTest(t)
	tr := a.liveMetrics()
	s := &a.play
	t0 := time.Now()
	s.monitor = &stage.Delta{}
	s.monitorAt = t0
	s.paintTime = 40 * time.Millisecond
	if s.refreshMonitor(t0.Add(liveBudget), true) || !s.refreshMonitor(t0.Add(liveBudget), false) || !s.refreshMonitor(t0.Add(90*time.Millisecond), true) {
		t.Fatal("preview rate / forced stop")
	}
	s.paintTime = 3 * time.Millisecond
	s.sampleTime = 2 * time.Millisecond
	if !s.refreshMonitor(t0.Add(liveBudget), true) {
		t.Fatal("monitor failed to recover")
	}
	s.sampleTime = 6 * time.Millisecond
	if liveBudget != time.Second/120 || s.refreshMonitor(t0.Add(playbackInterval), true) {
		t.Fatal("monitor exceeded the frame work budget")
	}
	for i := range 414 {
		req := t0.Add(time.Duration(i) * time.Second / 60)
		v := &liveSample{sampleJob: sampleJob{request: uint64(i + 1), at: req, epoch: 7, options: O{"text": "private message"}, key: sampleKey{scene: "private scene", status: "playing", direction: "forward", ms: float64(i)}}, began: req.Add(time.Millisecond), finished: req.Add(6 * time.Millisecond), accepted: req.Add(7 * time.Millisecond)}
		v.stats.Sequence = uint64(i + 1)
		v.stats.Bytes = 256
		tr.painted(v, req.Add(8*time.Millisecond), req.Add(11*time.Millisecond), ui.Rect{W: 1280, H: 720}, 1.5, true, stage.TraceStats{Hits: 4}, stage.StreamStats{Paths: 3}, true)
	}
	recent := tr.recent()
	if len(recent) != 360 || recent[0].Request != 55 || recent[359].Request != 414 || recent[0].Physical != [2]int{1920, 1080} {
		t.Fatal("trace ring or viewport")
	}
	summary := groupLive(recent)["all"]
	if summary.Sample.P95US != 5000 || summary.Paint.MedianUS != 3000 || summary.Interval.MaxUS > 16667 {
		t.Fatal(summary)
	}
	b, err := json.Marshal(tr.report())
	if err != nil || strings.Contains(string(b), "private") || !strings.Contains(string(b), "\"presentationMeasured\":false") {
		t.Fatal(err)
	}
	a.show.host.editor.endTrace()
	w.Frame()
	if a.liveMetrics() != nil {
		t.Fatal("capture stayed active")
	}
}

func TestLiveFollows(t *testing.T) {
	old := sampleKey{index: 2, serial: 4, status: "playing", direction: "forward", ms: 100, layout: .5, revision: 6}
	for _, change := range []func(*sampleKey){
		func(k *sampleKey) { k.layout = .4 }, func(k *sampleKey) { k.ms = 99 }, func(k *sampleKey) { k.direction = "reverse" }, func(k *sampleKey) { k.hold = true },
		func(k *sampleKey) { k.serial++ }, func(k *sampleKey) { k.revision++ }, func(k *sampleKey) { k.index++ }, func(k *sampleKey) { k.scene = "other" }, func(k *sampleKey) { k.status = "paused" },
	} {
		k := old
		change(&k)
		if k.follows(old) {
			t.Fatal(k)
		}
	}
	next := old
	next.layout = 1
	next.ms = 177
	if !next.follows(old) {
		t.Fatal("normal playback")
	}
}

func TestPlaybackSlotsRetireQueuedAndInFlightJobs(t *testing.T) {
	a, w := pipelineTest(t)
	next := func(i int) {
		a.request(sampleJob{key: sampleKey{index: 1, status: "playing", direction: "forward", ms: float64(10 * i)}})
	}
	next(1)
	running := takeSample(t, a)
	if running.slot == nil || !running.slot.busy {
		t.Fatal("no running slot")
	}
	for i := 2; i <= 30; i++ {
		next(i)
	}
	queued := takeSample(t, a)
	if queued.slot == nil || queued.slot == running.slot || !running.slot.busy {
		t.Fatal("overwrote running slot")
	}
	a.receive(a.evaluate(running))
	next(31)
	subsequent := takeSample(t, a)
	if subsequent.slot == nil || subsequent.slot == running.slot || subsequent.slot == queued.slot {
		t.Fatal("overwrote pending paint")
	}
	a.receive(a.evaluate(queued))
	a.receive(a.evaluate(subsequent))
	w.Frame()
	for i := range a.play.slots {
		if a.play.slots[i].busy {
			t.Fatal("leaked slot", i)
		}
	}
}

func TestMonitorYieldsOnlyDuringContinuousOverrun(t *testing.T) {
	now := time.Now()
	key := sampleKey{index: 2, ms: 10, status: "playing", direction: "forward"}
	s := livePlayback{committed: 10, visible: key, monitor: &stage.Delta{}, monitorAt: now, lastAudience: now}
	v := &liveSample{sampleJob: sampleJob{request: 11, key: key}}
	v.key.ms = 26
	s.observeAudience(v, now.Add(playbackInterval), true)
	if !s.refreshMonitor(now.Add(playbackInterval), true) {
		t.Fatal("healthy animation lost a monitor update")
	}
	v.request = 12
	v.key.ms = 42
	s.monitorAt = now.Add(playbackInterval)
	s.observeAudience(v, now.Add(2*playbackInterval), true)
	if s.refreshMonitor(now.Add(2*playbackInterval), true) || !s.refreshMonitor(now.Add(3*playbackInterval), true) {
		t.Fatal("monitor did not yield exactly one beat after coalescing")
	}
	if !s.refreshMonitor(now.Add(2*playbackInterval), false) {
		t.Fatal("paused sample was not delivered")
	}
	s.monitorAt = now.Add(time.Second)
	if !s.refreshMonitor(s.monitorAt, true) {
		t.Fatal("monitor did not recover")
	}
	v.request = 11
	s.observeAudience(v, s.monitorAt, true)
	if s.refreshMonitor(s.monitorAt, true) {
		t.Fatal("late presentation with no request gap was ignored")
	}
	v.key.index++
	s.observeAudience(v, s.monitorAt, true)
	if !s.refreshMonitor(s.monitorAt, true) {
		t.Fatal("navigation was delayed")
	}
}
