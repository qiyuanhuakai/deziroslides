package stage

import (
	"fmt"
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func denseTransition(t testing.TB, mode string) *store.Plan {
	t.Helper()
	p := densePlaybackPlan(t, 204)
	to := densePlaybackPlan(t, 204)
	for i := 0; i < 156; i++ {
		k := fmt.Sprintf("moving%d", i)
		from, next := p.Base.Elements[k], to.Base.Elements[k]
		from["x-continuityId"] = k
		next["x-continuityId"] = k
		next["x"] = float64(110 - i)
		next["w"] = 72.25
		next["z"] = 1 - float64(i%5)
		next["rotateZ"] = i % 11
		next["opacity"] = .81
		next["style"] = store.O{"bg": "#12bd427f", "radius": 2.7}
		if i%10 == 7 {
			next["content"] = "incoming"
		}
	}
	// Discard the edit actions on the target; keep its future cues.
	to.Steps[0].Tracks = nil
	p.Stops = []store.Stop{
		{Key: "first", SceneID: "a", Background: "#089"},
		{Key: "first.end", SceneID: "a", Index: 1, Background: "#089"},
		{Key: "next", SceneID: "b", Background: "#bd0c3680"},
		{Key: "next.end", SceneID: "b", Index: 1, Background: "#bd0c3680"},
	}
	p.Doc["steps"] = []any{store.O{"id": "first.end"}, store.O{"id": "next"}, store.O{"id": "next.end"}}
	p.Steps = append(p.Steps, store.Step{Duration: 1750, Transition: &store.Transition{Type: mode, Base: to.Base}}, to.Steps[0])
	return p
}

func TestDenseTransitionSeek(t *testing.T) {
	for _, mode := range []string{"morph", "fade", "pushIn", "pullOut", "slide", "cover"} {
		t.Run(mode, func(t *testing.T) {
			p := denseTransition(t, mode)
			full := fullSamples(t, p)
			e, err := NewPlaybackEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			e.PrepareTransition(2)
			if e.live == nil || e.live.transition == nil {
				t.Fatal("did not prepare the transition")
			}
			var slots [3]PlaybackBuffer
			var last, held *Delta
			for j, ms := range []float64{750, 1439, 13.7, 1, 22.11, 875, 1648, 1749.9, 0, 1750, math.Inf(1), 1345} {
				k := 0
				if j > 0 {
					k = 1 + j%2
				}
				next, err := e.SamplePlayback(2, ms, nil, last, &slots[k])
				if err != nil {
					t.Fatal(err)
				}
				if j == 0 {
					held = next
				}
				if ms > 0 && ms < 1750 && !slots[k].Uses(next) {
					t.Fatalf("unnecessary fallback at %g", ms)
				}
				expectFullSample(t, &next.Frame, full(2, ms, nil))
				last = next
			}
			expectFullSample(t, &held.Frame, full(2, 750, nil))
			// A runtime override must never reuse prepared camera coordinates.
			o := store.O{"camera": store.O{"zoom": 2.5}}
			override, err := e.SampleDelta(2, 973, o, last)
			if err != nil {
				t.Fatal(err)
			}
			expectFullSample(t, &override.Frame, full(2, 973, o))
			again, err := e.SampleDelta(2, 973, nil, override)
			if err != nil {
				t.Fatal(err)
			}
			expectFullSample(t, &again.Frame, full(2, 973, nil))
		})
	}
}

func TestDenseTransitionStaticConnections(t *testing.T) {
	for _, mode := range []string{"morph", "fade"} {
		t.Run(mode, func(t *testing.T) {
			p := denseTransition(t, mode)
			for _, s := range []*store.State{&p.Base, &p.Steps[1].Transition.Base} {
				s.Elements["static"] = store.O{"id": "static", "type": "edge", "from": "moving160", "to": "moving162", "x-appearance": store.O{"color": "#4299ff", "gradient": "#888888"}, "x-anchor": store.O{"arrow": true}, "opacity": .47}
				s.Elements["muted"] = store.O{"id": "muted", "type": "edge", "from": "moving160", "to": "moving162", "visible": false}
				s.Elements["grid"] = store.O{"id": "grid", "type": "text", "x-kind": "table", "x": 56, "y": 45, "w": 120, "h": 70, "x-data": store.O{"rows": []any{[]any{"a", "b"}}}}
				s.Order = append(s.Order, "static", "muted", "grid")
			}
			full := fullSamples(t, p)
			e, err := NewPlaybackEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			e.PrepareTransition(2)
			if e.live == nil || e.live.transition == nil {
				t.Fatal("unmatched static edges and tables should be reusable")
			}
			var slots [2]PlaybackBuffer
			var last *Delta
			for i, ms := range []float64{.1, 400.5, 874.01, 1599, 1749.9, 41.3} {
				d, err := e.SamplePlayback(2, ms, nil, last, &slots[i%2])
				if err != nil {
					t.Fatal(err)
				}
				if !slots[i%2].Uses(d) {
					t.Fatal("unexpected conventional sample")
				}
				expectFullSample(t, &d.Frame, full(2, ms, nil))
				last = d
			}
			if mode == "morph" {
				p.Steps[1].Transition.Base.Elements["static"]["from"] = "moving11"
				e, err = NewPlaybackEvaluator(p)
				if err != nil {
					t.Fatal(err)
				}
				e.PrepareTransition(2)
				if e.live.transition != nil {
					t.Fatal("route attached to a moving object cannot be frozen")
				}
				d, err := e.SampleDelta(2, 1023, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				expectFullSample(t, &d.Frame, fullSamples(t, p)(2, 1023, nil))
			}
		})
	}
}

func TestTransitionFallback(t *testing.T) {
	for _, mode := range []string{"slide", "morph"} {
		p := denseTransition(t, mode)
		p.Steps[1].Transition.Base.Elements["moving11"]["x-anchor"] = store.O{"targetId": "moving4"}
		e, err := NewPlaybackEvaluator(p)
		if err != nil {
			t.Fatal(err)
		}
		e.PrepareTransition(2)
		if e.live == nil || e.live.transition != nil {
			t.Fatal("reused unsupported transition")
		}
		d, err := e.SampleDelta(2, 817, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &d.Frame, fullSamples(t, p)(2, 817, nil))
	}
}

// Animation prepared at the quiet boundary may be reused for a fresh,
// separate outgoing scene. Input received after preparation always wins.
func TestTransitionRespectsLiveState(t *testing.T) {
	p := denseTransition(t, "pushIn")
	meta := store.Obj(p.Doc["meta"])
	meta["x-scenes"] = store.O{"a": store.O{"variables": []any{}}}
	e, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	e.PrepareTransition(2)
	if e.live.transition == nil {
		t.Fatal("did not prepare separate outgoing scene")
	}
	full := fullSamples(t, p)
	for _, state := range []store.O{
		{"index": 2, "local": store.O{"sceneId": "b", "simulationInputs": []any{store.O{"variableId": "rate", "value": 1.5, "atMs": 450}}}},
		{"index": 2, "local": store.O{"sceneId": "b"}, "shared": store.O{"rate": 1.5}},
	} {
		opt := store.O{"explore": state}
		var slot PlaybackBuffer
		if e.tryTransition(2, 720, opt, 1, nil, &slot) != nil {
			t.Fatal("prepared a transition with live inputs")
		}
		got, err := e.SampleDelta(2, 720, opt, nil)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &got.Frame, full(2, 720, opt))
	}
	for _, key := range []string{"variables", "controls", "diagrams", "simulations"} {
		meta["x-scenes"] = store.O{"b": store.O{key: []any{}}}
		e, err = NewPlaybackEvaluator(p)
		if err != nil {
			t.Fatal(err)
		}
		e.PrepareTransition(2)
		if e.live.transition != nil {
			t.Fatalf("froze %s in active scene", key)
		}
	}
}

func TestTransitionStaticDataLayers(t *testing.T) {
	for _, mode := range []string{"fade", "slide", "pushIn"} {
		t.Run(mode, func(t *testing.T) {
			p := denseTransition(t, mode)
			target := &p.Steps[1].Transition.Base
			data := store.O{
				"columns": []any{store.O{"id": "key", "title": "Group"}, store.O{"id": "value", "title": "Count"}},
				"rows":    []any{store.O{"id": "r", "values": store.O{"key": "A", "value": 8.0}}, store.O{"id": "s", "values": store.O{"key": "B", "value": 11.0}}},
			}
			for i, kind := range []string{"table", "chart"} {
				target.Order = append(target.Order, kind)
				target.Elements[kind] = store.O{"type": "text", "id": kind, "x-kind": kind, "x-dataset": data,
					"x": i * 400, "y": 100, "w": 370, "h": 240, "style": store.O{"color": "#103d53"}}
			}
			e, err := NewPlaybackEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			e.PrepareTransition(2)
			if e.live == nil || e.live.transition == nil {
				t.Fatal("unpaired static dataset fell back")
			}
			full := fullSamples(t, p)
			var slots [2]PlaybackBuffer
			var last *Delta
			var previous [2]*faceVersion
			for j, ms := range []float64{0.1, 870, 1733, 37} {
				d, err := e.SamplePlayback(2, ms, nil, last, &slots[j%2])
				if err != nil {
					t.Fatal(err)
				}
				if !slots[j%2].Uses(d) {
					t.Fatalf("unnecessary fallback at %v", ms)
				}
				expectFullSample(t, &d.Frame, full(2, ms, nil))
				for i, kind := range []string{"table", "chart"} {
					n := d.ByID(kind)
					if n == nil || n.faceID == nil || j > 0 && n.faceID != previous[i] || kind == "chart" && n.Chart == "" {
						t.Fatalf("lost %s face at %v", kind, ms)
					}
					previous[i] = n.faceID
				}
				last = d
			}
			opt := store.O{"accessibleCharts": true}
			if e.tryTransition(2, 700, opt, 1, nil, &slots[0]) != nil {
				t.Fatal("reused a chart across a style override")
			}
			d, err := e.SampleDelta(2, 700, opt, last)
			if err != nil {
				t.Fatal(err)
			}
			expectFullSample(t, &d.Frame, full(2, 700, opt))
		})
	}
}
