package core_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"sync"
	"testing"
	"time"
)

type O = core.Object

func fixture() core.Snapshot {
	return core.Snapshot{
		Initial: core.Initial{
			Labels:   []core.Entity{{ID: "name", Text: "A", Visible: contract.Ptr(false)}},
			Entities: []core.Entity{{ID: "grid", Kind: "grid", Grid: &core.Grid{Rows: []string{"a", "b"}, Columns: []string{"x", "y"}, Type: "number", Cells: []core.Cell{{Row: "a", Column: "x", Value: nil}, {Row: "b", Column: "x", Value: 0}}}}},
		},
		Stops: []core.Stop{{ID: "reveal"}, {ID: "travel", Duration: 500}, {ID: "close"}},
		Events: []core.Event{
			{ID: "one", Kind: "value.set", Milestone: "reveal", Target: core.Target{Entity: "name", Field: "visible"}, Value: true},
			{ID: "two", Kind: "value.set", Milestone: "reveal", Target: core.Target{Entity: "grid", Row: "a", Column: "y"}, Value: 42, Sources: []string{"one"}},
			{ID: "set", Kind: "range.mark", Milestone: "reveal", Target: core.Target{Entity: "grid"}, Span: &core.Span{First: "x", Last: "y", Color: "#012"}},
			{ID: "three", Kind: "entity.add", Milestone: "travel", At: .5, Target: core.Target{Entity: "dot"}, New: &core.Entity{ID: "dot", Kind: "circle"}},
			{ID: "edge", Kind: "relation.set", Milestone: "travel", At: .5, Target: core.Target{Entity: "pair"}, Relation: &core.Relation{ID: "pair", From: "dot", To: "name"}},
			{ID: "four", Kind: "entity.remove", Milestone: "close", Target: core.Target{Entity: "dot"}},
		},
		Tracks:   []core.Track{{Target: core.Target{Entity: "name", Field: "x"}, Milestone: "travel", Keys: []core.Key{{T: 0, Value: 0, Ease: "smooth"}, {T: 1, Value: 80}}}},
		Controls: map[string]core.Schema{"size": {Type: "number", Minimum: contract.Ptr(1.), Maximum: contract.Ptr(100.), Default: 4}},
		Bindings: []core.Binding{{Target: core.Target{Entity: "name", Field: "fontSize"}, Expr: O{"op": "mul", "args": []any{O{"var": "size"}, 2}}}},
	}
}
func TestIndependentReplay(t *testing.T) {
	ctx := t.Context()
	doc := fixture()
	scene, err := core.Open(ctx, doc)
	if err != nil {
		t.Fatal(err)
	}
	doc.Events[0].Value = false
	snap, err := scene.Bake(ctx, core.Portable)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := snap.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	scene.Close()
	if _, err = scene.Step(1); contract.Code(err) != "closed" {
		t.Fatal(err)
	}
	s, err := core.Decode(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	defer s.Close()
	if s.Steps() != 3 || s.Events() != 6 {
		t.Fatal(s.Timeline())
	}
	for _, i := range []int{0, 1, 2, 3, 2, 0, 2, 1} {
		f, err := s.Step(i)
		if err != nil {
			t.Fatal(err)
		}
		p, ok := f.Pose("name")
		if !ok || p.Visible != (i >= 1) || p.FontSize != 8 || f.Active("dot") != (i == 2) || (p.X == 80) != (i >= 2) || len(f.Relations()) != map[bool]int{true: 1}[i == 2] {
			t.Fatal(i, p, f.Relations())
		}
		if v, ok := f.Cell("grid", "a", "x"); !ok || v != nil {
			t.Fatal("null")
		}
		if v, ok := f.Cell("grid", "b", "x"); !ok || v != 0. {
			t.Fatal("zero")
		}
		if v, ok := f.Cell("grid", "a", "y"); ok != (i >= 1) || ok && v != 42. {
			t.Fatal("uncomputed vs set")
		}
		if _, ok := f.Range("grid"); ok != (i >= 1) {
			t.Fatal("span")
		}
	}
	sub, err := s.Seek(ctx, "one", nil)
	if err != nil || sub.LastEvent() != "one" {
		t.Fatal(err)
	}
	if _, ok := sub.Cell("grid", "a", "y"); ok {
		t.Fatal("future event at same timestamp leaked")
	}
	for _, v := range []float64{.75, .25, .5, .25} {
		f, err := s.Sample(ctx, 2, v, &core.Inputs{Controls: O{"size": 11}})
		if err != nil {
			t.Fatal(err)
		}
		p, _ := f.Pose("name")
		if p.X != 80*(3*v*v-2*v*v*v) || p.FontSize != 22 || f.Active("dot") != (v >= .5) {
			t.Fatal(v, p)
		}
	}
	if _, err := s.Sample(ctx, 0, 0, &core.Inputs{Controls: O{"size": 110}}); err == nil {
		t.Fatal("invalid input")
	}
}
func TestCheckedClosures(t *testing.T) {
	for _, damage := range []func(*core.Snapshot){
		func(d *core.Snapshot) { d.Events[0].Sources = []string{"two"} },
		func(d *core.Snapshot) { d.Events[2].Span.First = "unknown" },
		func(d *core.Snapshot) { d.Events[0].Value = 1 },
		func(d *core.Snapshot) { d.Events[1].Target.Column = "z" },
		func(d *core.Snapshot) { d.Events[5].Milestone = "reveal" },
		func(d *core.Snapshot) { d.Tracks[0].Target.Field = "visible" },
		func(d *core.Snapshot) { d.Tracks[0].Keys[1].T = .5 },
		func(d *core.Snapshot) {
			d.Bindings[0].Expr = O{"op": "if", "args": []any{true, 10, O{"ref": "private"}}}
		},
		func(d *core.Snapshot) {
			d.Initial.Entities = append(d.Initial.Entities, core.Entity{ID: "unavailable", Kind: "image", Resource: "absent"})
		},
	} {
		d := fixture()
		damage(&d)
		if s, e := core.Open(t.Context(), d); e == nil {
			s.Close()
			t.Fatal("unexpected success")
		}
	}
	d := fixture()
	d.HostOnly = []string{"special camera"}
	s, err := core.Open(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, e := s.Bake(t.Context(), core.Portable); contract.Code(e) != "not_portable" {
		t.Fatal(e)
	}
}
func static(name string) core.Generator {
	hash := contract.Digest([]byte(name))
	return core.Generator{Desc: core.Descriptor{Package: core.Identity{ID: name, Version: "1.0.0", SHA256: hash}, ID: "move", Kind: "component", Input: contract.Record(map[string]core.Schema{"x": contract.Range(0, 10)}), Output: "scene.v1", Deterministic: true, Portability: "portable", Definition: hash},
		Generate: func(ctx context.Context, o O) (core.Snapshot, error) {
			d := fixture()
			d.Initial.Labels[0].Y = o["x"].(float64)
			o["x"] = 100
			return d, nil
		}}
}
func TestRegistry(t *testing.T) {
	e := core.New()
	defer e.Close()
	other := core.New()
	defer other.Close()
	ctx := t.Context()
	g := static("org.sample.a")
	lease, err := e.Register(g)
	if err != nil {
		t.Fatal(err)
	}
	lease2, err := e.Register(g)
	if err != nil {
		t.Fatal(err)
	}
	if len(other.List()) != 0 {
		t.Fatal("leak")
	}
	g.Desc.Input.Properties["x"] = core.Schema{Type: "string"}
	if d, e := e.Describe("move"); e != nil || d.Validate(O{"x": 1}) != nil {
		t.Fatal(e)
	}
	if _, err := e.Register(g); contract.Code(err) != "export_conflict" {
		t.Fatal(err)
	}
	next, err := e.Register(static("org.sample.b"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Describe("move"); contract.Code(err) != "export_conflict" {
		t.Fatal(err)
	}
	lease.Close()
	lease.Close()
	input := O{"x": 7}
	s, err := e.Build(ctx, g.Desc.Locked(), input)
	if err != nil || input["x"] != 7 {
		t.Fatal(err, input)
	}
	lease2.Close()
	if len(e.List()) != 1 {
		t.Fatal(e.List())
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := lease.Wait(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	f, _ := s.Step(2)
	p, ok := f.Pose("name")
	if !ok || p.Y != 7 {
		t.Fatal(p)
	}
	s.Close()
	if err := lease2.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if p, ok = f.Pose("name"); !ok || p.Y != 7 {
		t.Fatal("freed backing")
	}
	next.Close()
}
func TestCloseCancelsInFlight(t *testing.T) {
	g := static("org.sample.a")
	ready := make(chan struct{})
	g.Generate = func(ctx context.Context, _ O) (core.Snapshot, error) {
		close(ready)
		<-ctx.Done()
		return core.Snapshot{}, ctx.Err()
	}
	e := core.New()
	h, err := e.Register(g)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := e.Build(t.Context(), "move", O{"x": 5}); result <- err }()
	<-ready
	h.Close()
	if _, err := e.Describe("move"); err == nil {
		t.Fatal("registered after close")
	}
	e.Close()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := h.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentRegistry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	g := static("org.sample.race")
	e := core.New()
	var w sync.WaitGroup
	for range 8 {
		w.Go(func() {
			for range 18 {
				h, err := e.Register(g)
				if err != nil {
					t.Error(err)
					return
				}
				s, err := e.Build(ctx, "move", O{"x": 6})
				if err != nil {
					t.Error(err)
					return
				}
				h.Close()
				if _, err := s.Step(2); err != nil {
					t.Error(err)
				}
				if _, err := s.Bake(ctx, core.Portable); err != nil {
					t.Error(err)
				}
				s.Close()
			}
		})
	}
	w.Wait()
	if len(e.List()) != 0 {
		t.Error("retained registrations")
	}
	e.Close()
}
func FuzzDecode(f *testing.F) {
	raw, _ := json.Marshal(fixture())
	f.Add(raw)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			return
		}
		if s, e := core.Decode(t.Context(), b); e == nil {
			defer s.Close()
			_, _ = s.Step(s.Steps())
			_, _ = s.Bake(t.Context(), core.Standard)
		}
	})
}
