package app

import (
	"github.com/qiyuanhuakai/deziroslides/internal/graphics"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
	"time"
)

func TestGraphicsSubmissionsAndRefresh(t *testing.T) {
	frame := func(id, observed uint32, qpc int64) liveFrameStats {
		return liveFrameStats{Run: 1, Epoch: 2, Graphics: &graphics.Frame{
			Backend: "Direct3D 11", Device: "A", Hardware: true, Submitted: true, SubmittedID: id, FlipID: observed,
			Frequency: 10000000, SyncQPC: qpc, FlipRefresh: observed + 43, SyncRefresh: observed + 43, SubmitUS: 130,
		}}
	}
	a, b, c, d, e := frame(3, 2, 100), frame(4, 3, 500), frame(5, 4, 167160), frame(6, 5, 200000), frame(7, 6, 300000)
	c.Graphics.CrossAdapter = true
	c.Graphics.OutputKnown = true
	c.Graphics.PresentCalled = true
	c.Graphics.PresentUS = 87
	c.Graphics.SpillPaths = 46
	c.Paths.Paths, c.Paths.Segments, c.Paths.Draws, c.Paths.OverBudget = 12, 100, 2, 1
	c.StartedUS, c.FinishedUS = 1000, 4600
	c.PaintStartUS, c.PaintEndUS = 6800, 11400
	c.Graphics.FinishSpillsUS = 4
	c.Graphics.SpillPixels = 300
	c.Graphics.SpillUS = 1040
	c.Graphics.UploadBytes = 100
	d.Graphics.SyncRefresh++
	e.Epoch = 3
	s := graphicsStats([]liveFrameStats{a, b, c, d, e})
	if s.ObservedFrames != 5 || s.SpillFrames != 1 || s.StreamPaths != 12 || s.StreamSegments != 100 || s.StreamDraws != 2 || s.Work.Samples != 5 || s.WorkP99US != 8334 || s.Over120Hz != 1 {
		t.Fatalf("invalid path or frame work accounting: %+v", s)
	}
	if s.StreamOverBudget != 1 || s.OverBeforePresent != 0 || s.BeforePresent.P95US != 8247 {
		t.Fatalf("Present must be counted exactly once: %+v", s)
	}
	if s.FlipIntervals.Samples != 1 || s.FlipIntervals.MedianUS != 16666 || s.Submit.Samples != 5 || s.Submit.MedianUS != 130 || s.CrossPresent.Samples != 1 || s.CrossPresent.P95US != 87 || s.LocalPresent.Samples != 0 || s.SpillPaths != 46 || s.SpillPixels != 300 || s.UploadBytes != 100 || s.SpillUS != 1040 || s.CrossAdapterSubmits != 1 {
		t.Fatalf("%+v", s)
	}
	// Deferred, missing, or duplicate submissions cannot contribute a new flip.
	a.Graphics.Deferred = true
	if g := graphicsStats([]liveFrameStats{{}, a, b, c}); g.Submit.Samples != 2 || g.FlipIntervals.Samples != 0 {
		t.Fatalf("counted a deferred frame: %+v", g)
	}
	a.Graphics.Deferred = false
	b.Graphics.Device = "B"
	if g := graphicsStats([]liveFrameStats{a, b, c}); g.FlipIntervals.Samples != 0 {
		t.Fatal("mixed devices")
	}
	b.Graphics.Device = "A"
	b.Run = 2
	if g := graphicsStats([]liveFrameStats{a, b, c}); g.FlipIntervals.Samples != 0 {
		t.Fatal("mixed presentations")
	}
}

func TestGraphicsWithoutFrames(t *testing.T) {
	s := graphicsStats([]liveFrameStats{{}, {Graphics: &graphics.Frame{}}})
	if s.Last != nil || s.Submit.Samples != 0 || s.FlipIntervals.Samples != 0 {
		t.Fatal("promoted unavailable graphics to a measurement")
	}
	sw := graphics.Frame{Mode: "system", Backend: "CPU", Fallback: "recovering", Submitted: true, SubmitUS: 42}
	g := graphicsStats([]liveFrameStats{{Graphics: &sw}})
	if g.Last == nil || g.Last.Hardware || g.Last.Fallback != "recovering" || g.Submit.Samples != 1 || g.FlipIntervals.Samples != 0 {
		t.Fatal("CPU presentation misclassified")
	}
}

func TestGraphicsClipsBoundaries(t *testing.T) {
	row := liveFrameStats{Graphics: &graphics.Frame{Backend: "Vulkan", Device: "Test"}, Step: 2, Epoch: 1, Run: 1, Direction: 1, Physical: [2]int{1600, 900}, IntervalUS: 300}
	rows := []liveFrameStats{row, row, row, row, row}
	rows[1].TargetMS = 123.5
	rows[2].Physical[0]++
	rows[3].Direction = 0
	rows[4].Direction = -1
	clips := graphicsClips(rows)
	if len(clips) != 3 || clips[0].LastMS != 123.5 || clips[0].Draw.Samples != 1 || clips[1].Draw.Samples != 0 || clips[2].Direction != -1 {
		t.Fatalf("mixed clips: %+v", clips)
	}
}

func TestPlaybackClockRecoversJitter(t *testing.T) {
	start := time.Unix(1, 0)
	ms := time.Millisecond
	beat, delay := nextBeat(time.Time{}, start, start.Add(2*ms), playbackInterval)
	if !beat.Equal(start.Add(16*ms)) || delay != 14*ms {
		t.Fatal(beat, delay)
	}
	beat, delay = nextBeat(beat, start.Add(19*ms), start.Add(23*ms), playbackInterval)
	if !beat.Equal(start.Add(32*ms)) || delay != 9*ms {
		t.Fatal("jitter accumulated", beat, delay)
	}
	late := start.Add(136 * ms)
	beat, delay = nextBeat(beat, late, late.Add(ms), playbackInterval)
	if !beat.Equal(late.Add(playbackInterval)) || delay != playbackInterval-ms {
		t.Fatal("attempted catch-up burst", beat, delay)
	}
	beat, delay = nextBeat(beat, late, late.Add(4*ms), 140*ms)
	if !beat.IsZero() || delay != 136*ms {
		t.Fatal("moving cadence during idle", beat, delay)
	}
}

func TestProjectionPreparationRequiresMotionAndHeadroom(t *testing.T) {
	plan := &store.Plan{Steps: []store.Step{{}, {Motion: []store.MotionTrack{{}}}}}
	if prepareProjection(nil, true, 0) || prepareProjection(&store.Plan{}, true, 0) ||
		prepareProjection(plan, false, 0) || prepareProjection(plan, true, 60<<20) {
		t.Fatal("projection preparation enabled for an ineligible presentation")
	}
	if !prepareProjection(plan, true, 0) || !prepareProjection(plan, true, 256<<20) {
		t.Fatal("did not request the driver on an animated page")
	}
}
