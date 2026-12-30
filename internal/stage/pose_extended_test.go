package stage

import (
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func matchDensePlayback(t *testing.T, p *store.Plan) {
	t.Helper()
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	if e.live == nil || e.live.program(1) == nil {
		t.Fatal("dense motion was not compiled")
	}
	full := fullSamples(t, p)
	var base *Delta
	var slots [2]PlaybackBuffer
	for i, ms := range []float64{0, 10.5, 160, 402.83, 600, 799, 801, 1000, 1450, 1600, 600, 0, math.Inf(1)} {
		got, err := e.SamplePlayback(1, ms, nil, base, &slots[i%2])
		if err != nil {
			t.Fatal(ms, err)
		}
		if e.eval != nil {
			t.Fatalf("unexpected general evaluation at %v", ms)
		}
		expectFullSample(t, &got.Frame, full(1, ms, nil))
		base = got
	}
	// A user-defined viewport overrides the authored camera.
	opts := store.O{"explore": store.O{"index": 1, "local": store.O{"sceneId": "base", "camera": store.O{"zoom": 2.}}}}
	if e.live.program(1).compatibleAt(1, opts) {
		t.Fatal("interactive override would be lost")
	}
}

func TestDenseColorsAndTriggers(t *testing.T) {
	p := densePlaybackPlan(t, minPoseTracks)
	s := &p.Steps[0]
	s.Tracks[1].Patch["style"] = store.O{"bg": "#e4d"}
	s.Tracks[4].Patch["style"] = store.O{"bg": "#09b3d37f"}
	s.Tracks[9].Patch = store.O{"scale": 1.42}
	s.Tracks[9].Anim["ease"] = "outBack"
	s.Tracks = append(s.Tracks, &store.Track{Action: "update", ID: "moving4", Start: 1300, End: 1490, Patch: store.O{"style": store.O{"bg": "#efefff"}}, Anim: store.O{"type": "morph", "ease": "linear"}})
	metadata := store.Obj(p.Doc["meta"])
	metadata["x-scenes"] = store.O{"base": store.O{"id": "base", "events": []any{
		store.O{"on": store.O{"kind": "click", "stepId": "motion", "targetId": "moving1"}},
		store.O{"on": store.O{"kind": "click", "stepId": ""}},
		store.O{"on": store.O{"kind": "key", "key": "e"}},
	}}}
	matchDensePlayback(t, p)
	s.Tracks[len(s.Tracks)-1].Start = 800
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	if e.live.program(1) != nil {
		t.Fatal("overlapping colors need the full engine")
	}
}

func TestDenseCameraProjection(t *testing.T) {
	p := densePlaybackPlan(t, minPoseTracks)
	p.Base.Elements["moving1"]["x-billboard"] = true
	p.Base.Elements["moving11"]["x-billboard"] = true
	p.Base.Elements["moving8"]["z"] = 140.
	move := store.O{"id": "view", "kind": "camera.move", "targets": []any{}, "ease": "smooth", "camera": store.O{"x": 608., "y": 321., "tiltX": 14., "tiltY": 47., "zoom": .742, "roll": -12.}}
	other := store.O{"id": "next", "kind": "camera.move", "targets": []any{}, "ease": "classic", "camera": store.O{"zoom": 1.3, "tiltY": -29., "tiltX": -11., "perspective": 1910.}}
	st := &p.Steps[0]
	st.Motion = append(st.Motion, store.MotionTrack{Start: 10, End: 800, Spec: move}, store.MotionTrack{Start: 800, End: 1599, Spec: other})
	matchDensePlayback(t, p)
	for key, v := range (store.O{"targets": []any{"moving2"}, "rect": store.O{"x": 2, "y": 3}, "path": []any{store.O{"x": 4}}}) {
		prev := move[key]
		move[key] = v
		e, err := NewPlaybackEvaluator(p)
		if err != nil {
			t.Fatal(err)
		}
		if e.live.program(1) != nil {
			t.Errorf("unsupported camera %q must fall back", key)
		}
		move[key] = prev
	}
}

func TestPreparedTurnReleasesOutgoingPage(t *testing.T) {
	p := denseTransition(t, "morph")
	p.Steps[2].Tracks = densePlaybackPlan(t, 204).Steps[0].Tracks
	// Supply enough independent pages to enter the windowed path.
	for range 3 {
		p.Steps = append(p.Steps, p.Steps[1:3]...)
		p.Stops = append(p.Stops, p.Stops[2:4]...)
	}
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	e.PrepareTransition(2)
	if e.eval == nil || e.live.transition == nil || len(e.live.pages) == 0 {
		t.Fatal("missing two-page binding")
	}
	var d *Delta
	for _, v := range []struct {
		i  int
		ms float64
	}{{2, 121}, {2, 1750}, {3, 800}, {2, 1720}, {2, 0}, {1, 980}} {
		d, err = e.SampleDelta(v.i, v.ms, nil, d)
		if err != nil {
			t.Fatal(err)
		}
		if v.i == 3 && (e.eval != nil || len(e.cues) > 0) {
			t.Fatal("general evaluator retained after turn")
		}
		if v.i == 2 && v.ms == 1720 && e.eval != nil {
			t.Fatal("reverse turn invoked the general evaluator")
		}
		expectFullSample(t, &d.Frame, full(v.i, v.ms, nil))
	}
}
