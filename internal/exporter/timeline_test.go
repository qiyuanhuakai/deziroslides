package exporter

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestMovieTimelineBoundaries(t *testing.T) {
	p, e := store.Compile(store.NewPresentation())
	if e != nil {
		t.Fatal(e)
	}
	still, e := PlanDelivery(p, "mp4", Options{})
	if e != nil {
		t.Fatal(e)
	}
	if still.Timeline.Frames != 1 || len(still.Warnings) == 0 || still.Warnings[0].Code != "MOVIE_STATIC" || still.Width != 1920 || still.Height != 1080 {
		t.Fatal(still.Timeline)
	}
	if _, e = PlanDelivery(p, ".sequence", Options{}); e == nil {
		t.Fatal("sequence needs explicit intent")
	}
	for _, bad := range []Options{{FPS: 25}, {Transparent: true}, {Laser: true}, {Visits: "1"}, {Pages: "1", RecordingID: "r"}, {Timing: "fixed", RecordingID: "r"}, {Sequence: true}, {Quality: "medium"}, {Timing: "animation", HoldMS: new(float64)}, {RecordingID: "r", HoldMS: new(float64)}} {
		if _, e = PlanDelivery(p, "mp4", bad); e == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	seq, e := PlanDelivery(p, "", Options{Sequence: true, Transparent: true, Timing: "rehearsal", FPS: 60, Resolution: "4k"})
	if e != nil || seq.Timeline.Frames != 120 || !seq.Timeline.Alpha || seq.Timeline.Width != 3840 || seq.Timeline.Height != 2160 || seq.Warnings[0].Code != "REHEARSAL_FALLBACK" {
		t.Fatal(e, seq)
	}
	if _, e = PlanDelivery(p, "", Options{Sequence: true, Narration: true}); e == nil {
		t.Fatal("audio in PNG")
	}
	doc, e := store.NewExample("flow", "en", "")
	if e != nil {
		t.Fatal(e)
	}
	p, e = store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	hold := 125.
	d, e := PlanDelivery(p, ".mp4", Options{Timing: "fixed", HoldMS: &hold, From: "1.1", To: "1.2", FPS: 60, Resolution: "720p"})
	if e != nil {
		t.Fatal(e)
	}
	auto, err := PlanDelivery(p, ".mp4", Options{HoldMS: &hold, From: "1.1", To: "1.2", FPS: 60, Resolution: "720p"})
	if err != nil || auto.Timeline.Timing != "fixed" || auto.Timeline.Duration != d.Timeline.Duration || auto.Timeline.Frames != d.Timeline.Frames {
		t.Fatal("inferred timing must match explicit fixed timing", err)
	}
	a, b := d.StepAt(d.States[0]), d.StepAt(d.States[1])
	if len(d.States) != 2 || d.States[0].Step != 1 || d.Timeline.Duration != float64(a.Duration+b.Duration)+2*hold || d.Width != 1280 || d.Height != 720 {
		t.Fatal(d.Timeline)
	}
	idx := d.Timeline.Segments[1].First - 1
	if idx <= 0 || d.FrameAt(idx-1, nil).Step != 1 || d.FrameAt(idx, nil).Step != 2 || *d.FrameAt(idx, nil).Position < 0 || *d.FrameAt(idx, nil).Position >= 1000./60 {
		t.Fatal("boundary", idx)
	}
	for i := range d.Timeline.Frames {
		f := d.FrameAt(i, nil)
		if math.Abs(f.Time-float64(i)*1000/60) > 1e-6 || *f.Position < 0 || *f.Position > d.Timeline.Segments[f.Segment].Motion {
			t.Fatal(i, f)
		}
	}
	if _, e = PlanDelivery(p, "mp4", Options{From: "1.3", To: "1.2"}); e == nil {
		t.Fatal("invalid descending range")
	}
}

func TestRecordedMovieIsOptIn(t *testing.T) {
	raw, e := os.ReadFile("../../examples/route.deziro.json")
	if e != nil {
		t.Fatal(e)
	}
	doc, e := store.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	db, e := store.New(doc, "")
	if e != nil {
		t.Fatal(e)
	}
	r := db.Read()
	r.Plan, e = r.Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	leader := presenter.New(r, 0, false)
	c := recording.New(r.Plan, r.DocumentID(), r.Revision, "", "PRIVATE_TAKE")
	c.Sample(0, leader.Snapshot(0), presenter.Input{})
	sample := func(ms float64, in presenter.Input) {
		in.ID = store.Unique("input")
		leader.Dispatch(in, ms)
		c.Sample(ms, leader.Snapshot(ms), in)
	}
	sample(4, presenter.Input{Type: "tool", Tool: "pen"})
	sample(5, presenter.Input{Type: "stroke", Point: presenter.Point{.2, .1}})
	sample(6, presenter.Input{Type: "laser", Point: presenter.Point{.4, .3}})
	sample(125, presenter.Input{Type: "jump", Value: 1})
	sample(300, presenter.Input{Type: "jump", Value: 0})
	take := c.End(413.375)
	media, e := take.Attach(make([]byte, store.VoiceSamples(take.Duration())*2))
	if e != nil {
		t.Fatal(e)
	}
	obj, e := take.Object()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.EditRecording(r.Revision, take.ID, obj, media); e != nil {
		t.Fatal(e)
	}
	plan := db.Read().Plan
	d, e := PlanDelivery(plan, "mp4", Options{RecordingID: take.ID})
	if e != nil {
		t.Fatal(e)
	}
	cursor := new(recording.Cursor)
	s := d.FrameAt(1, cursor)
	if s.Runtime.Laser.Active || len(s.Runtime.Strokes) > 0 || d.Timeline.Audio || d.Timeline.Frames != 13 {
		t.Fatal(s)
	}
	if d.FrameAt(4, cursor).Index != 1 || d.FrameAt(10, cursor).Index != 0 {
		t.Fatal("visit order")
	}
	raw, e = json.Marshal(d)
	if e != nil || strings.Contains(string(raw), "PRIVATE_TAKE") || strings.Contains(string(raw), "audio/wav") || strings.Contains(string(raw), take.Visits[0].Audio) {
		t.Fatal("private event stream in delivery")
	}
	d, e = PlanDelivery(plan, "mp4", Options{RecordingID: take.ID, Narration: true, Ink: true, Laser: true, Visits: "1-2"})
	if e != nil {
		t.Fatal(e)
	}
	s = d.FrameAt(1, new(recording.Cursor))
	if !s.Runtime.Laser.Active || len(s.Runtime.Strokes) != 1 || !d.Timeline.Audio || d.Timeline.Frames != 9 || d.Timeline.Duration != 300 {
		t.Fatal(s, d.Timeline)
	}
}
