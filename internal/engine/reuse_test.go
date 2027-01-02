package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func reuseScene() State {
	a := State{Camera: Object{"zoom": 1., "x": 640., "y": 360., "roll": 10.}, Elements: map[string]Object{}}
	for i := range 12 {
		id := fmt.Sprintf("mark%d", i)
		a.Order = append(a.Order, id)
		a.Elements[id] = Object{"id": id, "type": "shape", "shape": "ellipse", "x": float64(i) * 50, "y": 10., "w": 10., "h": 20.}
	}
	return a
}

func TestTrackPrefixKeepsOverlapsAndSeekOrder(t *testing.T) {
	a := reuseScene()
	step := Step{Duration: 2000}
	for i, id := range a.Order {
		step.Tracks = append(step.Tracks, &Track{ID: id, OpID: id, Start: i * 10, End: i*10 + 25, Action: "update", Patch: Object{"x": float64(1000 + i)}})
	}
	// The short write finishes while the earlier one is still in flight.
	step.Tracks[9].End = 1300
	step.Tracks = append(step.Tracks, &Track{ID: a.Order[9], Start: 180, End: 190, Action: "update", Patch: Object{"x": 42.}})
	d := NewDeck(&Plan{Base: a, Steps: []Step{step}})
	for _, ms := range []float64{135, 180, 650, 940, 1333, 604, 127, 98, 2000, 1800, 125, 0} {
		got := d.raw(1, ms, nil)
		// A non-matching pre-track sentinel forces the ordinary unrolled path.
		want := d.raw(1, ms, &Track{})
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("commit order at %g", ms)
		}
	}
	_ = d.Sample(1, 650)
	changed := d.Draft(1, 650, []any{Object{"id": "mark2", "op": true, "skip": true}})
	if changed.State.Elements["mark2"]["x"] != 100. || d.Sample(1, 650).State.Elements["mark2"]["x"] != 1002. {
		t.Fatal("edited and committed rows share a prefix")
	}
}

func TestTransitionEndpointsDoNotStaleAfterLiveInputOrCameraSwitch(t *testing.T) {
	a, b := reuseScene(), reuseScene()
	b.Elements["mark1"]["x"] = 800.
	a.Elements["mark1"]["x-continuityId"] = "star"
	b.Elements["mark1"]["x-continuityId"] = "star"
	tr := &store.Transition{Base: b, Type: "morph"}
	p := &Plan{Base: a, Steps: []Step{{Transition: tr, Duration: 700}}}
	d := NewDeck(p)
	repr := func(f Frame, g *Geometry) string {
		raw, err := json.Marshal([]any{f.State, g.Objects, g.From.Objects, g.To.Objects})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	var first Frame
	var geometry *Geometry
	var before string
	for j, ms := range []float64{240, 600, 302, 302, 99, 240} {
		flat := j == 2
		var live func(Frame, int) Frame
		if j == 4 {
			live = func(f Frame, index int) Frame {
				f.State = fork(f.State)
				write(&f.State, "mark2", Object{"y": 520. + float64(index)*100}, nil)
				return f
			}
		}
		f := d.crossPage(1, ms, live)
		geom := project(f, 1280, 720, flat, nil, &d.projection)
		cold := NewDeck(p).crossPage(1, ms, live)
		expected := Project(cold, 1280, 720, flat, nil)
		if repr(f, geom) != repr(cold, expected) {
			t.Fatalf("different warm/cold projections at %g", ms)
		}
		if j == 0 {
			first, geometry, before = f, geom, repr(f, geom)
		}
		if j == 1 && (geom.From != geometry.From || geom.To != geometry.To) {
			t.Fatal("frozen endpoints reprojected")
		}
	}
	if repr(first, geometry) != before {
		t.Fatal("later input mutated a prior frame")
	}
}

func TestPrepareOnlyStaticSideOfLiveCut(t *testing.T) {
	for _, active := range []string{"left", "right"} {
		t.Run(active, func(t *testing.T) {
			a, b := reuseScene(), reuseScene()
			root := Object{"x-scenes": Object{
				active: Object{"id": active, "bindings": []any{Object{"property": "x", "targetId": "mark2", "expr": Object{"var": "offset"}}}},
			}}
			p := &Plan{Doc: Object{"meta": root}, Base: a, Steps: []Step{{Duration: 700, Transition: &store.Transition{Type: "fade", Base: b}}}, Stops: []store.Stop{{SceneID: "left"}, {SceneID: "right"}}}
			d := NewDeck(p)
			d.PrepareBoundary(-1)
			d.PrepareBoundary(10)
			d.PrepareBoundary(1)
			// The incoming/outgoing control is deliberately changed between
			// samples. Walking backwards must also give the same cold geometry.
			var previous *Geometry
			for j, x := range []float64{111, 300, 411, 111} {
				var issues []string
				local := Object{"sceneId": active, "vars": Object{"offset": x}}
				frame, ok := d.liveBoundary(p, 1, []float64{100, 580, 410, 100}[j], local, Object{}, &issues, 1)
				if !ok || len(issues) > 0 || frame.Mix == nil {
					t.Fatalf("not live: %v", issues)
				}
				warm := project(frame, 1280, 720, false, nil, &d.projection)
				fresh := Project(frame, 1280, 720, false, nil)
				same, change := warm.From, warm.To
				sample := frame.Mix.To
				if active == "left" {
					same, change = warm.To, warm.From
					sample = frame.Mix.From
				}
				if sample.Elements["mark2"]["x"] != x {
					t.Fatalf("stale variable: %v", sample.Elements["mark2"])
				}
				if !reflect.DeepEqual(warm.From, fresh.From) || !reflect.DeepEqual(warm.To, fresh.To) {
					t.Fatal("stale projection")
				}
				if previous != nil {
					old, live := previous.From, previous.To
					if active == "left" {
						old, live = previous.To, previous.From
					}
					if old != same || live == change {
						t.Fatal("reused wrong endpoint")
					}
				}
				previous = warm
			}
		})
	}
}
