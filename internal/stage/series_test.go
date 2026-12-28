package stage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// Exercise the same plan once through the conventional JSON VM and once
// through the native numbers bank. The source plan must remain exportable.
func TestNativeSeriesParity(t *testing.T) {
	for _, variant := range []string{"txy", "txyz", "untimed", "dimensions", "unsorted"} {
		t.Run(variant, func(t *testing.T) {
			p := streamingPlan(t)
			step := &p.Steps[0]
			for i, kind := range []string{"trace", "particles", "path", "path"} {
				var points []any
				n := 37 + i*13
				for j := range n {
					at := float64(j) / float64(n-1)
					q := store.O{"t": at, "x": 22.314159 + float64(i+j)*1.23456789, "y": math.Sin(at*8)*130 + float64(i)}
					switch variant {
					case "txyz":
						q["z"] = at * 7.9
					case "untimed":
						delete(q, "t")
					case "dimensions":
						q["w"] = at*5 + 22
						q["h"] = 37 - at*13
					case "unsorted":
						if j == n/2 {
							q["t"] = .2
						}
					}
					points = append(points, q)
				}
				path := trajectory.Pack(points)
				if path == nil {
					t.Fatal("expected dense path")
				}
				key := "path"
				if kind == "trace" {
					key = "controlPoints"
				}
				a := store.O{"kind": kind, "id": fmt.Sprintf("dense%d", i), "targets": []any{fmt.Sprintf("layer%d", i+6)}, key: path, "curve": "linear", "relativePath": i == 3}
				step.Motion = append(step.Motion, store.MotionTrack{Start: 50, End: 1100, Spec: a})
			}
			before, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			full := fullSamples(t, p)
			e, err := NewEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			var base *Delta
			for j, ms := range []float64{0, 50, 51, 575, 1099.5, 1100, 1130, 830, 600, 350, 50, 350, math.Inf(1)} {
				opts := store.O{"handles": true}
				if j >= 2 && j <= 6 {
					opts["edit"] = store.O{"layer20": store.O{"x": float64(200 + j)}, "layer42": store.O{"visible": false}}
				}
				if j == 6 {
					opts["flat"] = true
				}
				if j == 7 {
					opts["timelineDraft"] = []any{store.O{"id": "dense2", "spec": store.O{"path": []any{store.O{"x": 22., "y": 99.}, store.O{"x": 900., "y": 13.}}}}}
				}
				if j == 8 {
					opts["timelineDraft"] = []any{store.O{"id": "dense0", "spec": store.O{"amount": 4.}}}
				}
				if j == 12 {
					opts["contentOnly"] = true
				}
				want := full(1, ms, opts)
				f, err := e.SampleDelta(1, ms, opts, base)
				if err != nil {
					t.Fatal(j, err)
				}
				expectFullSample(t, &f.Frame, want)
				base = f
			}
			after, err := json.Marshal(p)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("binding altered the source plan", err)
			}
		})
	}
}

// Keep a representative, self-contained workload available to go test
// -bench Dense. No display, author document or system fonts are required.
func BenchmarkDenseTrajectories(b *testing.B) {
	const tracks = 256
	p := sample(b, "flow")
	p.Steps[0].Duration = 4000
	for i := range tracks {
		id := fmt.Sprintf("point%d", i)
		p.Base.Order = append(p.Base.Order, id)
		p.Base.Elements[id] = store.O{"id": id, "type": "shape", "shape": "ellipse", "x": 100., "y": 40., "w": 4.25, "h": 4.25, "style": store.O{"bg": "#fff"}}
		path := trajectory.Read(256, 4, func(j, k int) (byte, float64, bool) {
			t := float64(j) / 255
			phase := t*8 + float64(i)*.125
			v := [4]float64{t, 200 + 125*math.Cos(phase), 125 + 94*math.Sin(phase), float64(i % 23)}
			return "txyz"[k], v[k], true
		})
		p.Steps[0].Motion = append(p.Steps[0].Motion, store.MotionTrack{Start: i, End: 4000, Spec: store.O{"kind": "path", "id": "move" + id, "targets": []any{id}, "path": path}})
	}
	b.Run("bind", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, e := NewEvaluator(p); e != nil {
				b.Fatal(e)
			}
		}
	})
	b.Run("sample", func(b *testing.B) {
		e, err := NewEvaluator(p)
		if err != nil {
			b.Fatal(err)
		}
		var last *Delta
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			last, err = e.SampleDelta(1, 500+float64(i*17%3100), nil, last)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
