package stage

import (
	"math"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func sample(t *testing.T, kind string) *store.Plan {
	t.Helper()
	d, err := store.NewExample(kind, "en", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestPortableFrames(t *testing.T) {
	for _, kind := range []string{"flow", "camera", "comparison", "curve"} {
		t.Run(kind, func(t *testing.T) {
			p := sample(t, kind)
			e, err := NewEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			start, err := e.Sample(0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(start.Nodes) == 0 || start.ByID("title") == nil || start.ByID("title").Text == "" {
				t.Fatal("empty frame")
			}
			if kind == "flow" && start.ByID("edge2") == nil {
				t.Fatal("missing connector")
			}
			if kind == "comparison" && start.ByID("line0").Width != 392 {
				t.Fatal("data not applied")
			}
			for i, step := range p.Steps {
				for _, time := range []float64{0, float64(step.Duration) / 2, math.Inf(1)} {
					f, err := e.Sample(i+1, time, nil)
					if err != nil {
						t.Fatal(err)
					}
					if len(f.Issues) != 0 {
						t.Fatal(f.Issues)
					}
					if kind == "camera" && i == 0 && math.IsInf(time, 1) && f.ByID("gear0").Transform[0] < 2 {
						t.Fatal("missing camera")
					}
				}
			}
			again, err := e.Sample(0, 0, nil)
			if err != nil || !reflect.DeepEqual(again, start) {
				t.Fatal("seek drift", err)
			}
		})
	}
}
func TestDeltaReconstruction(t *testing.T) {
	a := &Delta{Frame: Frame{Version: Version, Width: 100, Height: 50, Nodes: []*Node{{ID: "a"}, {ID: "b"}}}, Order: []string{"a", "b"}, Sequence: 1}
	if err := a.Resolve(nil); err != nil {
		t.Fatal(err)
	}
	b := &Delta{Frame: Frame{Version: Version, Width: 100, Height: 50, Nodes: []*Node{{ID: "a", Alpha: .5}}}, Sequence: 3, Base: 1}
	if err := b.Resolve(a); err != nil || len(b.Nodes) != 2 || b.Nodes[0].Alpha != .5 || b.Nodes[1] != a.Nodes[1] || a.Nodes[0].Alpha != 0 {
		t.Fatal(err)
	}
	b.Base = 2
	if b.Resolve(a) == nil {
		t.Fatal("accepted stale delta")
	}
}
