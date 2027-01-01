package stage

import (
	"fmt"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestComponentSchedule(t *testing.T) {
	p := densePlaybackPlan(t, 240)
	p.Steps[0] = store.Step{Duration: 1600}
	track := func(id string, start, end int, patch store.O) {
		p.Steps[0].Tracks = append(p.Steps[0].Tracks, &store.Track{Action: "update", ID: id, Start: start, End: end, Patch: patch, Anim: store.O{"type": "morph", "ease": "linear"}})
	}
	// Dense activation in the second half, a single moving group before
	// that. The children include several levels of nested transforms.
	for i := 0; i < 240; i++ {
		track(fmt.Sprintf("moving%d", i), 800, 1200, store.O{"x": 150.5})
	}
	track("root", 100, 300, store.O{"x": 170.})
	track("moving3", 400, 600, store.O{"opacity": .94})
	track("moving3", 500, 700, store.O{"y": 20.})
	track("moving7", 1300, 1300, store.O{"content": "end"})
	slices.SortStableFunc(p.Steps[0].Tracks, func(a, b *store.Track) int { return a.Start - b.Start })
	n := p.Base.Elements["moving27"]
	n["x-kind"] = "equation"
	n["x-data"] = store.O{"syntax": "typst"}
	n["x-source"] = "x^2"
	full := fullSamples(t, p)
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	var held *Delta
	var slots [3]PlaybackBuffer
	var prev *Delta
	sample := func(ms float64, i int) ComponentStats {
		t.Helper()
		d, err := e.SamplePlayback(1, ms, nil, prev, &slots[i])
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &d.Frame, full(1, ms, nil))
		prev = d
		return e.LastSample().Components
	}
	if c := sample(125, 0); c.Entities != 242 || c.Local != 242 || c.Projected != 240 {
		t.Fatal(c)
	}
	held = prev
	if c := sample(155, 1); c.Local != 1 || c.World != 26 || c.Projected != 24 || c.Styles != 0 {
		t.Fatal("parent update", c)
	}
	sample(425, 2)
	if c := sample(450, 1); c.Local != 1 || c.Projected != 0 || c.Styles != 0 || c.Geometry != 0 {
		t.Fatal("alpha invalidated unrelated components", c)
	}
	if c := sample(450, 2); c.Local+c.World+c.Projected+c.Styles+c.Geometry != 0 {
		t.Fatal("repeated time", c)
	}
	if c := sample(550, 1); c.Local != 1 || c.Projected != 1 {
		t.Fatal("overlap", c)
	}
	if c := sample(970, 2); c.Local != 240 || c.Projected != 240 {
		t.Fatal("moving", c)
	}
	for j, ms := range []float64{1400, 1300, 1299, 80, 600, 601, 700, 200, 0, 1600, 1499, 10, 125} {
		sample(ms, 1+j%2)
	}
	expectFullSample(t, &held.Frame, full(1, 125, nil))
}

func TestComponentScheduleCanvas(t *testing.T) {
	p := densePlaybackPlan(t, 100)
	e, err := NewCanvasEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	for i, patch := range []store.O{nil, {"root": store.O{"scale": 1.75}}, {"moving4": store.O{"x": 10.5}}, nil, nil} {
		opts := store.O{"handles": true}
		if patch != nil {
			opts["edit"] = patch
		}
		got, err := e.SampleDelta(1, 235.25, opts, nil)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &got.Frame, full(1, 235.25, opts))
		if c := e.LastSample().Components; c.Local != []int{102, 1, 2, 1, 0}[i] {
			t.Fatal(i, c)
		}
	}
}

func TestComponentSparseStandalone(t *testing.T) {
	p := densePlaybackPlan(t, 750)
	p.Steps[0].Tracks = p.Steps[0].Tracks[:1]
	p.Steps[0].Motion = nil
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	for i, ms := range []float64{400, 505, 350, 740, 800, 1050} {
		d, err := e.SampleDelta(1, ms, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &d.Frame, full(1, ms, nil))
		if c := e.LastSample().Components; i > 0 && (c.Local != 1 || c.World != 1 || c.Projected != 1 || c.Geometry+c.Styles != 0) {
			t.Fatal("one moving element on a dense standalone page", c)
		}
	}
}
