package stage

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func densePlaybackPlan(t testing.TB, n int) *store.Plan {
	t.Helper()
	cam := store.O{"x": 640, "y": 360, "zoom": 1, "roll": 0, "tiltX": 0, "tiltY": 0, "perspective": 1200}
	s := store.State{Camera: cam, Elements: map[string]store.O{}}
	add := func(id string, o store.O) { o["id"] = id; s.Order = append(s.Order, id); s.Elements[id] = o }
	add("root", store.O{"type": "group", "x": 4, "y": 12, "scale": 1.05, "rotateZ": 5, "opacity": .91})
	add("inner", store.O{"type": "group", "parentId": "root", "x": 12, "y": 47, "rotateZ": -17})
	st := store.Step{Duration: 1600}
	for i := range n {
		id := fmt.Sprintf("moving%d", i)
		o := store.O{"type": "shape", "shape": "rect", "x": 5 + i*12%300, "y": 70, "w": 50, "h": 15, "text": "", "style": store.O{"bg": "#e0c7fa", "radius": 3}}
		switch i % 10 {
		case 1:
			o["parentId"] = "inner"
		case 2:
			o["x-screenFixed"] = true
		case 3:
			o["pivotX"] = 3.
			o["pivotY"] = 15.
			o["opacity"] = .6
		case 4:
			o["x-layerId"] = "edge"
			o["x-continuityId"] = id
		case 5:
			o["x-master"] = true
		case 6:
			o["x-kind"] = "image"
			o["type"] = "text"
			o["x-assetId"] = "img"
			delete(o, "shape")
		case 7:
			o["type"] = "text"
			o["content"] = "before"
			delete(o, "shape")
		}
		add(id, o)
		set := store.O{"x": i * 3, "y": 45, "w": 20 + i, "h": 9, "rotateZ": -45 + i%70, "opacity": .75, "scale": 1.1, "z": i%6 - 3}
		if i%10 == 7 {
			set["content"] = "after"
		}
		ease := []string{"linear", "inQuad", "inCubic", "outQuad", "outCubic", "inOutQuad", "inOutCubic"}[i%7]
		st.Tracks = append(st.Tracks, &store.Track{Action: "update", ID: id, Start: i % 7 * 50, End: 1200 + i%7, Patch: set, Anim: store.O{"type": "morph", "ease": ease}})
	}
	st.Tracks = append(st.Tracks, &store.Track{Action: "update", ID: "root", Start: 0, End: 1400, Patch: store.O{"scale": .75, "rotateZ": 34, "x": -5}})
	for i, k := range []string{"path", "pulse", "trace", "particles", "write", "path", "underline", "surround"} {
		a := store.O{"kind": k, "id": fmt.Sprint("cue", i), "targets": []any{fmt.Sprint("moving", i)}, "ease": "smooth"}
		if k == "trace" || k == "write" {
			a["controlPoints"] = trajectory.Pack([]any{store.O{"x": 0.25, "y": 3.}, store.O{"x": 91.1, "y": 16.}})
		}
		if k == "path" {
			pts := []any{}
			for j := range 32 {
				q := store.O{"t": float64(j) / 31, "x": float64(j) + .301, "y": math.Sin(float64(j)) + .002}
				if i == 0 {
					q["z"] = float64(j) / 5
				} else {
					q["w"] = float64(j) + 4
					q["h"] = 8.5
				}
				pts = append(pts, q)
			}
			a["path"] = trajectory.Pack(pts)
			a["relativePath"] = true
		}
		st.Motion = append(st.Motion, store.MotionTrack{Start: 20, End: 1299, Spec: a})
	}
	return &store.Plan{Base: s, Doc: store.O{"meta": store.O{"viewport": store.O{"width": 1280, "height": 720}, "x-sceneId": "base"}, "steps": []any{store.O{"id": "motion"}}}, Steps: []store.Step{st}}
}

func TestPlaybackDenseSeekAndReceipt(t *testing.T) {
	plan := densePlaybackPlan(t, minPoseTracks)
	e, err := NewPlaybackEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	if e.live == nil || e.live.program(1) == nil {
		t.Fatal("dense plan took fallback")
	}
	full := fullSamples(t, plan)
	var base, first *Delta
	for _, ms := range []float64{0, 19, 20, 759.123, 1201, 1299, 1599, 1600, 1822, 15, 0} {
		got, err := e.SampleDelta(1, ms, nil, base)
		if err != nil {
			t.Fatal(ms, err)
		}
		if e.eval != nil {
			t.Fatalf("unneeded runtime at %.2f", ms)
		}
		if base != nil && got.Base != base.Sequence {
			t.Fatal("lost acknowledgement")
		}
		expectFullSample(t, &got.Frame, full(1, ms, nil))
		if first == nil {
			first = got
		}
		base = got
	}
	expectFullSample(t, &first.Frame, full(1, 0, nil))
	damaged := *base
	damaged.Nodes = slices.Clone(base.Nodes)
	damaged.Nodes[1] = nil
	next, err := e.SampleDelta(1, 258, nil, &damaged)
	if err != nil || next.Base != 0 || !e.LastSample().Resynced {
		t.Fatalf("invalid receipt accepted: %v", err)
	}
	expectFullSample(t, &next.Frame, full(1, 258, nil))
}

func TestPlaybackPagesRandomAccess(t *testing.T) {
	// The same element IDs intentionally recur on every page.
	p := densePlaybackPlan(t, 128)
	motion := p.Steps[0]
	meta := store.Obj(p.Doc["meta"])
	scenes := store.O{}
	meta["x-scenes"] = scenes
	defs := store.List(p.Doc["steps"])
	p.Stops = []store.Stop{{Key: "entry", SceneID: "base"}, {Key: "initial", SceneID: "base", Index: 1}}
	scenes["base"] = store.O{"id": "base"}
	for i := 1; i <= 8; i++ {
		name := fmt.Sprint("slide", i)
		scenes[name] = store.O{"id": name}
		scene := densePlaybackPlan(t, 128)
		scene.Base.Elements["moving0"]["x"] = i * 71
		next := scene.Steps[0]
		next.Motion[2].Spec["amount"] = i
		entry := store.Step{Duration: 400, Transition: &store.Transition{Type: "fade", Base: scene.Base}}
		p.Steps = append(p.Steps, entry, next)
		defs = append(defs, store.O{"id": name}, store.O{"id": name + "-move"})
		p.Stops = append(p.Stops, store.Stop{Key: name, SceneID: name}, store.Stop{Key: name + "-move", SceneID: name, Index: 1})
	}
	p.Doc["steps"] = defs
	// The next page has only two moving elements but many projections.
	p.Steps[8].Tracks = p.Steps[8].Tracks[:2]
	p.Steps[8].Motion = nil
	// Exercise a script-only page between accelerated pages.
	p.Steps[6].Tracks[0].Patch["style"] = store.O{"bg": "#da1651", "radius": 7}
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	if e.live == nil || len(e.live.pages) != len(p.Stops) {
		t.Fatal("expected windowed evaluation")
	}
	if e.live.program(9) == nil {
		t.Fatal("missed sparse animation on a dense page")
	}
	if e.live.program(7) != nil {
		t.Fatal("expected fallback for changing radius")
	}
	if e.live.required(8, nil) != (playbackRange{6, 9}) || e.live.required(7, nil) != (playbackRange{6, 7}) {
		t.Fatal("wrong pages for a transition or an in-page edit")
	}
	full := fullSamples(t, p)
	var prev *Delta
	for _, v := range []struct {
		i  int
		ms float64
	}{{0, 0}, {0, math.Inf(1)}, {1, 711}, {16, 0}, {16, 311}, {16, 400}, {17, 709}, {7, 312}, {2, 94}, {6, 399}, {7, 721}, {9, 1302}, {4, math.Inf(1)}, {1, 0}} {
		d, err := e.SampleDelta(v.i, v.ms, nil, prev)
		if err != nil {
			t.Fatal(v, err)
		}
		t.Log("comparing", v)
		expectFullSample(t, &d.Frame, full(v.i, v.ms, nil))
		prev = d
		if v.i < len(p.Steps) {
			program := e.live.poses
			view, err := e.Sample(v.i+1, math.Inf(1), nil)
			if program != e.live.poses {
				t.Fatal("speaker replaced the live program")
			}
			if err != nil {
				t.Fatal(err)
			}
			expectFullSample(t, view, full(v.i+1, math.Inf(1), nil))
		}
	}
	if len(p.Steps[0].Tracks) != len(motion.Tracks) || len(p.Steps[1].Transition.Base.Order) == 0 || len(p.Steps[2].Motion) == 0 {
		t.Fatal("source mutated when binding pages")
	}
}

func TestPlaybackLimitsAndReuse(t *testing.T) {
	p := densePlaybackPlan(t, minPoseTracks)
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	q := e.live.program(1)
	x := p.Base.Elements["moving0"]["x"]
	delete(p.Base.Elements["moving0"], "x")
	if compilePose(p, p.Base, 0, 0, 1, 0) != nil {
		t.Fatal("interpolated an absent position")
	}
	p.Base.Elements["moving0"]["x"] = x
	for _, key := range []string{"layers", "columns", "vars", "camera", "viewport", "fan", "soloClock", "beforeSolo"} {
		opts := store.O{"explore": store.O{"index": 1, "local": store.O{"sceneId": "base", key: store.O{"key": true}}}}
		if q.compatibleAt(1, opts) {
			t.Fatalf("ignored %q override", key)
		}
	}
	d, err := e.SampleDelta(1, 1500, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.SampleDelta(1, 1560, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	if n := d.ByID("moving2"); n == nil || n != other.ByID("moving2") {
		t.Fatal("copied finished cue")
	}
	p.Base.Elements["moving7"]["content"] = []any{store.O{"run": true}}
	if compilePose(p, p.Base, 0, 0, 1, 0) != nil {
		t.Fatal("unsupported content")
	}
	p = densePlaybackPlan(t, minPoseTracks)
	p.Steps[0].Tracks[0].Temp = true
	e, err = NewPlaybackEvaluator(p)
	if err != nil || e.live.program(1) != nil {
		t.Fatal("unsupported transient track")
	}
	d, err = e.SampleDelta(1, 100, nil, nil)
	if err != nil || e.eval == nil {
		t.Fatal("missing general evaluator", err)
	}
	expectFullSample(t, &d.Frame, fullSamples(t, p)(1, 100, nil))
}

func TestCanvasDenseHandleParity(t *testing.T) {
	p := densePlaybackPlan(t, minPoseTracks)
	e, err := NewCanvasEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	var prev *Delta
	for _, i := range []int{0, 1, 0} {
		for _, tt := range []float64{0, 124.25, 1550, math.Inf(1)} {
			for _, patch := range []map[string]store.O{
				nil,
				{"moving1": {"x": 12.1, "y": 87.125}, "moving4": {"rotateZ": -4.87}},
				{"moving3": {"w": 270.3, "h": 156.3, "opacity": .91}},
				{"root": {"x": 93.5, "scale": .93, "rotateZ": 31}},
			} {
				opts := store.O{"handles": true}
				if patch != nil {
					opts["edit"] = patch
				}
				got, err := e.SampleDelta(i, tt, opts, prev)
				if err != nil || e.eval != nil {
					t.Fatal("unexpected fallback", i, tt, patch, err)
				}
				t.Log("step", i, tt, patch)
				expectFullSample(t, &got.Frame, full(i, tt, opts))
				prev = got
			}
		}
	}
	opts := store.O{"handles": true, "edit": map[string]store.O{"moving1": {"style": store.O{"bg": "#11ffee"}}}}
	got, err := e.SampleDelta(1, 643, opts, prev)
	if err != nil || e.eval == nil {
		t.Fatal("expected normal evaluator for styles", err)
	}
	expectFullSample(t, &got.Frame, full(1, 643, opts))
}

func TestPlaybackBorrowedFramesStayIndependent(t *testing.T) {
	p := densePlaybackPlan(t, minPoseTracks+7)
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	var slots [3]PlaybackBuffer
	monitor, err := e.SamplePlayback(1, 395, nil, nil, &slots[0])
	if err != nil || !slots[0].Uses(monitor) {
		t.Fatal("monitor", err)
	}
	held := full(1, 395, nil)
	var base = monitor
	for i, ms := range []float64{242, 242, 941, 0, 1210, 1588, 1600, 1600, 1600, 233.1, 900, 270} {
		slot := &slots[i%2+1]
		got, err := e.SamplePlayback(1, ms, nil, base, slot)
		if err != nil || got.Base != base.Sequence || !slot.Uses(got) {
			t.Fatal(i, err)
		}
		expectFullSample(t, &got.Frame, full(1, ms, nil))
		expectFullSample(t, &monitor.Frame, held)
		if _, err = e.SamplePlayback(1, 121, nil, got, slot); err == nil {
			t.Fatal("overwrote pending base")
		}
		base = got
	}
	opts := store.O{"handles": true}
	fallback, err := e.SamplePlayback(1, 440, opts, base, &slots[1])
	if err != nil || fallback.Base != 0 || slots[1].Uses(fallback) {
		t.Fatal("borrowed frame escaped to script", err)
	}
	expectFullSample(t, &fallback.Frame, full(1, 440, opts))
	resumed, err := e.SamplePlayback(1, 1300, nil, fallback, &slots[2])
	if err != nil {
		t.Fatal(err)
	}
	expectFullSample(t, &resumed.Frame, full(1, 1300, nil))
	expectFullSample(t, &fallback.Frame, full(1, 440, opts))
	expectFullSample(t, &monitor.Frame, held)
}

// Measure the same forward and reverse samples through both evaluators.
// Rotate two slots while keeping the last acknowledged frame readable.
func BenchmarkDensePlayback(b *testing.B) {
	plan := densePlaybackPlan(b, 640)
	for _, tc := range []struct {
		name string
		live bool
	}{{"frame-stream", false}, {"display-slots", true}} {
		b.Run(tc.name, func(b *testing.B) {
			makeEvaluator := NewEvaluator
			if tc.live {
				makeEvaluator = NewPlaybackEvaluator
			}
			e, err := makeEvaluator(plan)
			if err != nil {
				b.Fatal(err)
			}
			var slots [2]PlaybackBuffer
			var last *Delta
			sample := func(i int) {
				var slot *PlaybackBuffer
				if tc.live {
					slot = &slots[i%2]
				}
				ms := float64(min(i%120, 120-i%120)*16 + 240)
				last, err = e.SamplePlayback(1, ms, nil, last, slot)
				if err != nil {
					b.Fatal(err)
				}
			}
			sample(0)
			if tc.live && !slots[0].Uses(last) {
				b.Fatal("unexpected fallback")
			}
			sample(1)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				sample(i)
			}
		})
	}
}
