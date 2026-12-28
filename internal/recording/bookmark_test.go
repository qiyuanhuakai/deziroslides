package recording

import (
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"math"
	"testing"
)

func TestBookmarkIsAnOccurrence(t *testing.T) {
	_, plan := testPlan(t)
	pose := func(at, pos float64, status, dir string) Event {
		return Event{At: at, Pose: &Pose{Address: address(plan, 0, nil), Position: pos, Duration: 3400, Status: status, Direction: dir, View: presenter.View{Zoom: 1}}}
	}
	events := []Event{pose(0, 0, "playing", "forward"), pose(3400, 3400, "paused", "forward"),
		{At: 3600, Kind: "clear"}, pose(4500, 3400, "playing", "reverse"), pose(6900, 1000, "paused", "reverse")}
	v := Visit{ID: "a", SceneID: plan.Stops[0].SceneID, SlideID: plan.Stops[0].SlideID, Duration: 7800, Events: events}
	take := Take{ID: "test", Visits: []Visit{v, v}}
	take.Visits[1].ID = "b"
	r := Resolve(plan, take)
	if len(r.Issues) > 0 {
		t.Fatal(r.Issues)
	}
	var second Bookmark
	for _, c := range []struct {
		ms, want    float64
		visit, pose int
	}{
		{1200, 1200, 1, 0}, {3500, 3400, 1, 1}, {4100, 3400, 1, 1}, {6700, 1200, 1, 2}, {7800, 0, 2, 0}, {14500, 1200, 2, 2}, {15600, 1000, 2, 3},
	} {
		b, e := r.Locate(c.ms)
		if e != nil || b.Ordinal != c.visit || b.Pose != c.pose || b.SourceMS != c.want || b.VideoMS != c.ms {
			t.Fatal(e, b, c)
		}
		if ms, e := r.ReturnMS(b); e != nil || ms != c.ms {
			t.Fatal(e, ms, b)
		}
		if c.ms == 14500 {
			second = b
		}
	}
	for _, ms := range []float64{-1, math.Inf(1), math.NaN(), 15601} {
		if _, e := r.Locate(ms); e == nil {
			t.Fatal("invalid time", ms)
		}
	}
	take.Visits[0].Duration += 523
	moved := Resolve(plan, take)
	if ms, e := moved.ReturnMS(second); e != nil || ms != 15023 {
		t.Fatal(ms, e)
	}
	take.Visits[1].ID = "new"
	if _, e := Resolve(plan, take).ReturnMS(second); e == nil {
		t.Fatal("rebound a different visit")
	}
}

// A review seek can land between milliseconds. ReturnMS recombines the
// relative pose and visit offsets, which need not sum to the same float.
func TestBookmarkSubmillisecondOffsets(t *testing.T) {
	_, plan := testPlan(t)
	pose := func(at float64) Event {
		return Event{At: at, Pose: &Pose{Address: address(plan, 0, nil), Duration: 3400, Status: "playing", Direction: "forward", View: presenter.View{Zoom: 1}}}
	}
	v := Visit{ID: "visit", SceneID: plan.Stops[0].SceneID, SlideID: plan.Stops[0].SlideID, Duration: 500.2371, Events: []Event{pose(0), pose(.2744)}}
	r := Resolve(plan, Take{ID: "test", Visits: []Visit{v}})
	if len(r.Issues) != 0 {
		t.Fatal(r.Issues)
	}
	ms := v.Duration / 2
	b, err := r.Locate(ms)
	if err != nil || b.VisitID != v.ID || b.Pose != 1 {
		t.Fatal(err, b)
	}
	at, err := r.ReturnMS(b)
	if err != nil || !(math.Abs(at-ms) <= 1e-6) {
		t.Fatalf("return to %.17g ms gave %.17g ms: %v", ms, at, err)
	}
	got, err := r.Locate(at)
	if err != nil || got.VisitID != b.VisitID || got.Pose != b.Pose || got.SceneID != b.SceneID || got.StepID != b.StepID {
		t.Fatal(err, got)
	}
	t.Logf("position before and after return: %.17g / %.17g ms", ms, at)
}

func TestBookmarkSoloSource(t *testing.T) {
	v := Visit{ID: "clip", Duration: 400, Events: []Event{{At: 0, Pose: &Pose{Address: Address{SlideID: "parent", LocalID: "branch", LocalStep: "join", Columns: map[string]string{"c": "inside"}}}}}}
	st := presenter.State{Explore: O{"local": O{"columns": O{"c": O{"sceneId": "nested"}}, "soloClock": O{"viewId": "c"}}}, Position: 100, Duration: 450, Status: "playing"}
	r := Replay{Starts: []float64{0}, Duration: v.Duration, Segments: []Segment{{Visit: v, Poses: map[int]Stop{0: {State: st}}}}}
	if b, e := r.Locate(200); e != nil || b.SceneID != "nested" || b.StepID != "inside" || b.SourceMS != 300 {
		t.Fatal(e, b)
	}
	delete(v.Events[0].Pose.Columns, "c")
	if _, e := r.Locate(100); e == nil {
		t.Fatal("guessed missing column")
	}
}
