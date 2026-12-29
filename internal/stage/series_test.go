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
