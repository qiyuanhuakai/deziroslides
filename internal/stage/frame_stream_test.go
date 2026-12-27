package stage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/MoeForge/moejs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
	"testing"
)

// Run the same plan with no address table, no transport state, and no
// projection cache. This includes all point fields at their original precision.
func fullSamples(t *testing.T, p *store.Plan) func(int, float64, store.O) []byte {
	t.Helper()
	b, err := json.Marshal(store.O{"version": Version, "plan": withoutResources(p)})
	if err != nil {
		t.Fatal(err)
	}
	vm, err := program.Bind(b)
	if err != nil {
		t.Fatal(err)
	}
	return func(i int, ms float64, opts store.O) []byte {
		t.Helper()
		opt := ""
		if len(opts) > 0 {
			b, _ := json.Marshal(opts)
			opt = string(b)
		}
		raw, err := vm.Call(moejs.Int(int64(i)), moejs.Number(ms), moejs.String(opt))
		if err != nil {
			t.Fatal(err)
		}
		var f Frame
		if err = json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		return streamJSON(t, &f)
	}
}

func streamJSON(t *testing.T, f *Frame) []byte {
	t.Helper()
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func expectFullSample(t *testing.T, f *Frame, full []byte) {
	t.Helper()
	b := streamJSON(t, f)
	if !bytes.Equal(b, full) {
		i := 0
		for i < min(len(b), len(full)) && b[i] == full[i] {
			i++
		}
		t.Fatalf("frame diverged at %d, got %s, want %s", i, b[max(0, i-65):min(len(b), i+110)], full[max(0, i-65):min(len(full), i+110)])
	}
}

func streamingPlan(t *testing.T) *store.Plan {
	t.Helper()
	p := sample(t, "flow")
	for i := range 48 {
		id := fmt.Sprintf("layer%d", i)
		p.Base.Order = append(p.Base.Order, id)
		p.Base.Elements[id] = store.O{"id": id, "type": "shape", "shape": "rect", "x": i * 15, "y": 95, "w": 140, "h": 92, "style": store.O{"bg": "#fff"}}
	}
	pts := []any{}
	for j := range 112 {
		pts = append(pts, store.O{"x": float64(j) * 1.000013, "y": 50 + math.Sin(float64(j)/20)*25, "z": j % 2})
	}
	p.Steps[0].Duration = 1200
	for i, kind := range []string{"trace", "particles", "path", "pulse", "float"} {
		spec := store.O{"kind": kind, "id": kind, "targets": []any{fmt.Sprintf("layer%d", i)}}
		if i == 0 {
			spec["controlPoints"] = pts
		}
		if i == 1 || i == 2 {
			spec["path"] = pts
		}
		p.Steps[0].Motion = append(p.Steps[0].Motion, store.MotionTrack{Start: 50, End: 1100, Spec: spec})
	}
	return p
}

func TestStreamExactRandomAccess(t *testing.T) {
	p := streamingPlan(t)
	e, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	var base *Delta
	for j, ms := range []float64{0, 300, 360, 450, 450, 450, 520, 1099, 1100, 1150, 799, 340, 0, 520, math.Inf(1)} {
		var opts store.O
		switch j {
		case 3:
			opts = store.O{"timelineDraft": []any{store.O{"id": "trace", "spec": store.O{"controlPoints": []any{store.O{"x": 21, "y": 60}, store.O{"x": 40, "y": 35}}}}}}
		case 4:
			opts = store.O{"edit": store.O{"layer4": store.O{"visible": false}, "layer12": store.O{"x": 12, "style": store.O{"bg": "#000"}}}}
		case 5:
			opts = store.O{"contentOnly": true}
		case 8:
			opts = store.O{"flat": true, "quality": 3}
		case 9:
			opts = store.O{"handles": true, "parallax": []float64{1, 2}}
		}
		want := full(1, ms, opts)
		f, err := e.Sample(1, ms, opts)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, f, want)
		e.Profile = j == 2
		d, err := e.SampleDelta(1, ms, opts, base)
		if err != nil {
			t.Fatal(j, err)
		}
		expectFullSample(t, &d.Frame, want)
		s := e.LastSample()
		if s.Sequence != d.Sequence || s.Detailed != e.Profile || s.Bytes == 0 {
			t.Fatal(j, s)
		}
		if j == 2 {
			if s.Base != base.Sequence || s.Changes < 2 || s.Reused < 38 || s.Bytes*4 > len(want) {
				t.Fatal(s, len(want))
			}
			if d.ByID("layer22") != base.ByID("layer22") {
				t.Fatal("static node rebuilt")
			}
			m := d.ByID("layer0").Motion[0]["controlPoints"].(*motionPoints)
			if m != d.ByID("layer1").Motion[0]["path"] || len(m.coords) != 112 {
				t.Fatal("path did not share frozen geometry")
			}
			generic := store.List(m)
			store.Obj(generic[0])["x"] = 500
			expectFullSample(t, &d.Frame, want)
		}
		if j == 3 && len(store.List(d.ByID("layer0").Motion[0]["controlPoints"])) != 2 {
			t.Fatal("draft used stale geometry")
		}
		// Let three unacknowledged samples expire. A random access call, such
		// as a speaker preview, must not change the acknowledged baseline.
		if j < 3 || j > 5 {
			base = d
		}
	}
}

func TestStreamBaseRecovery(t *testing.T) {
	p := sample(t, "flow")
	e, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	next := func(i int, ms float64, base *Delta) *Delta {
		t.Helper()
		d, err := e.SampleDelta(i, ms, nil, base)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &d.Frame, full(i, ms, nil))
		return d
	}
	a := next(0, 0, nil)
	b := next(1, 100, a)
	c := next(1, 110, b)
	if c.Base != b.Sequence {
		t.Fatal(c.Base)
	}
	for _, mutate := range []func(*Delta){
		func(d *Delta) { *d = *a },
		func(d *Delta) { d.Order = nil },
		func(d *Delta) { d.Nodes = nil },
		func(d *Delta) { d.Order = slices.Clone(d.Order); slices.Reverse(d.Order) },
		func(d *Delta) { d.Nodes = slices.Clone(d.Nodes); d.Nodes[0] = nil },
		func(d *Delta) { d.Sequence++ },
		func(d *Delta) { d.Scene += "moved" },
		func(d *Delta) { d.receipt = nil },
	} {
		damaged := *c
		mutate(&damaged)
		c = next(0, 0, &damaged)
		if c.Base != 0 || !e.LastSample().Resynced {
			t.Fatal(e.LastSample())
		}
	}
	// A valid candidate that was never acknowledged has aged out.
	next(1, 0, nil)
	next(1, 50, nil)
	if d := next(0, 0, c); d.Base != 0 || !e.LastSample().Resynced {
		t.Fatal("evicted candidate")
	}
	e, err = NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	fresh := next(0, 0, nil)
	if d := next(1, 10, a); d.Base != 0 || !e.LastSample().Resynced || a.Sequence != fresh.Sequence {
		t.Fatal("revision alias")
	}
}

func TestStreamCameraAndOrder(t *testing.T) {
	for _, kind := range []string{"camera", "comparison", "curve"} {
		t.Run(kind, func(t *testing.T) {
			p := sample(t, kind)
			full := fullSamples(t, p)
			e, err := NewEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			var d *Delta
			for i, step := range p.Steps {
				for _, ms := range []float64{1, float64(step.Duration) * .8, 0, math.Inf(1)} {
					d, err = e.SampleDelta(i+1, ms, nil, d)
					if err != nil {
						t.Fatal(err)
					}
					expectFullSample(t, &d.Frame, full(i+1, ms, nil))
				}
			}
		})
	}
}

func TestStreamIndependentPanes(t *testing.T) {
	p := sample(t, "matrix")
	e, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	var last *Delta
	for _, ids := range [][]string{nil, nil, {"paneC"}, {"paneC", "paneB"}, {"paneB", "paneA"}, {"paneA", "paneB"}, nil} {
		opts := store.O{}
		if len(ids) > 0 {
			mode := "pair"
			if len(ids) == 1 {
				mode = "single"
			}
			opts = store.O{"mode": mode, "view_ids": ids}
		}
		f, err := e.SampleDelta(0, 0, opts, last)
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &f.Frame, full(0, 0, opts))
		for _, v := range f.Panes {
			if v.Frame == nil || v.Frame.ByID("bar") == nil {
				t.Fatal(v.ID)
			}
			k := [2]string{v.ID, v.SceneID}
			if last != nil && last.receipt.views[k] != nil {
				if f.receipt.views[k].Base != last.Sequence {
					t.Fatal("view failed to use acknowledged frame", v.ID)
				}
			} else if f.receipt.views[k].Base != 0 {
				t.Fatal("view aliased", v.ID)
			}
		}
		if last != nil && len(last.Panes) == 5 && len(f.Panes) == 5 && e.LastSample().Reused < 5 {
			t.Fatal(e.LastSample())
		}
		last = f
	}
}

func TestMotionRegistryIsolation(t *testing.T) {
	path := []any{store.O{"x": 34.78, "y": 0, "t": 0}, store.O{"x": 9, "y": 2, "t": 1}}
	trace := []any{store.O{"x": 34.78, "y": 0}, store.O{"x": 9, "y": 2}}
	move := store.MotionTrack{Spec: store.O{"kind": "particles", "path": path}}
	draw := store.MotionTrack{Spec: store.O{"kind": "trace", "controlPoints": trace}}
	sub := &store.Plan{Steps: []store.Step{{Motion: []store.MotionTrack{move}}}}
	p := &store.Plan{Steps: []store.Step{{Span: []store.Step{{Motion: []store.MotionTrack{draw}}}}}, Doc: store.O{"meta": store.O{"x-subplans": store.O{"first": sub, "second": sub}}}}
	c, err := indexMotion(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.addresses) != 3 || !slices.Equal(c.addresses[0].Steps, []int{0, 0}) || !slices.Equal(c.addresses[2].Scenes, []string{"second"}) {
		t.Fatal(c.addresses)
	}
	a, b := c.specs[0]["controlPoints"].(*motionPoints), c.specs[1]["path"].(*motionPoints)
	if a == b || &a.coords[0] != &b.coords[0] || b != c.specs[2]["path"] {
		t.Fatal("geometry deduplication or loss of source metadata")
	}
	store.Obj(path[1])["x"] = 99
	if x := store.Obj(b.JSONList()[1]); x["x"] != float64(9) || x["t"] != float64(1) {
		t.Fatal(x)
	}
	e := &Evaluator{cues: c.specs}
	for _, invalid := range [][6]float64{{0}, {4}, {.5}, {1, 0, 0, 0, 0, 3}} {
		f := Frame{Nodes: []*Node{{MotionCues: [][6]float64{invalid}}}}
		if e.restoreMotion(&f) == nil {
			t.Fatal(invalid)
		}
	}
}
