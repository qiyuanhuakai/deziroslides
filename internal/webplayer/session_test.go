package webplayer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func encode(t *testing.T, a any) []byte {
	t.Helper()
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func load(t *testing.T, name string) *store.Plan {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func render(t *testing.T, s *Session, r Request) *Packet {
	t.Helper()
	f, err := s.Call("frame", r)
	if err != nil {
		t.Fatal(err)
	}
	return f.(*Packet)
}

// Compare native plan sampling with sampling after serializing to the exact
// transport that the WASM host mounts. Both must survive out-of-order seeks.
func TestNativeAndMountedFrames(t *testing.T) {
	files, err := filepath.Glob("../../examples/*.deziro.json")
	if err != nil || len(files) == 0 {
		t.Fatal("missing examples", err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			p := load(t, path)
			q, err := Decode(encode(t, p))
			if err != nil {
				t.Fatal(err)
			}
			native, web := New(p), New(q)
			for i := 0; i <= len(p.Steps); i++ {
				for _, portion := range []float64{0, .35, 1, .15} {
					r := Request{Index: i, MS: portion * engine.Duration(p, i)}
					a, b := render(t, native, r), render(t, web, r)
					// The same immutable action may have multiple addresses in a native
					// plan. Compare its content, not the chosen alias.
					av, bv := encode(t, expanded(p, a)), encode(t, expanded(q, b))
					if !bytes.Equal(av, bv) {
						j := 0
						for j < min(len(av), len(bv)) && av[j] == bv[j] {
							j++
						}
						t.Fatalf("step %d at %g: %s vs %s", i, r.MS, av[max(0, j-24):min(len(av), j+80)], bv[max(0, j-24):min(len(bv), j+80)])
					}
				}
			}
		})
	}
}
func expanded(p *store.Plan, q *Packet) *Packet {
	for _, moments := range q.Motion {
		for _, m := range moments {
			if ref, ok := m["ref"].(address); ok {
				plan := p
				if ref.Scene != "" {
					plan = store.Obj(engine.Meta(p)["x-subplans"])[ref.Scene].(*store.Plan)
				}
				step := plan.Steps[ref.Steps[0]]
				for _, i := range ref.Steps[1:] {
					step = step.Span[i]
				}
				m["a"] = step.Motion[ref.Action].Spec
				delete(m, "ref")
			}
		}
	}
	for _, w := range q.Panes {
		if w.Packet != nil {
			expanded(p, w.Packet)
		}
	}
	return q
}

func TestProjectionDeltaRequiresAcknowledgement(t *testing.T) {
	p := load(t, "../engine/testdata/particle.deziro.json")
	// Force the changing simulation and many static leaves to share a frame.
	for i := range 48 {
		id := fmt.Sprintf("leaf%d", i)
		p.Base.Order = append(p.Base.Order, id)
		p.Base.Elements[id] = Object{"id": id, "type": "shape", "shape": "ellipse", "x": 20. * float64(i), "y": 130., "w": 10., "h": 10.}
	}
	s := New(p)
	request := Request{Stream: true, Index: 1, MS: 405}
	first := render(t, s, request)
	if first.Patch != nil || first.Sequence == 0 || len(first.Nodes) < 48 {
		t.Fatalf("expected complete initial frame, got %d", len(first.Nodes))
	}
	request.Base = first.Sequence
	request.MS = 807
	diff := render(t, s, request)
	if diff.Patch == nil || len(diff.Nodes) > 4 || len(diff.Patch.Slots) != len(diff.Nodes) || len(diff.State.Elements) > 4 {
		t.Fatalf("expected changed nodes only, got %d/%d", len(diff.Nodes), len(diff.State.Elements))
	}
	if len(encode(t, diff)) >= len(encode(t, first)) {
		t.Fatal("static geometry retransmitted")
	}
	// A dropped response, or a different consumer, may have advanced the
	// producer. A stale acknowledgement must never cause a partial frame.
	request.MS = 400
	got := render(t, s, request)
	if got.Patch != nil || len(got.Nodes) != len(first.Nodes) {
		t.Fatal("stale base accepted")
	}
	request.Base = got.Sequence
	request.MS = 725
	request.Options = Object{"poseAdds": []any{Object{"id": "more", "type": "shape", "shape": "rect", "x": 0., "y": 30., "w": 12., "h": 14.}}}
	added := render(t, s, request)
	if added.Patch != nil || !slices.Contains(added.State.Order, "more") {
		t.Fatal("topology change not transmitted")
	}
	if full := render(t, s, Request{Index: 1, MS: 800}); full.Patch != nil || full.Sequence != 0 || s.recent != nil {
		t.Fatal("static projection kept a stream open")
	}
}

func TestVisibilityRemapsOnlyThePaintList(t *testing.T) {
	p := load(t, "../engine/testdata/glyphs.deziro.json")
	for _, id := range []string{"a", "b", "c", "d"} {
		p.Base.Order = append(p.Base.Order, id)
		p.Base.Elements[id] = Object{"id": id, "type": "shape", "shape": "rect", "x": 25., "y": 20., "w": 20., "h": 20.}
	}
	s := New(p)
	r := Request{Stream: true}
	full := render(t, s, r)
	if len(full.Nodes) != 5 || full.Nodes[1].ID != "a" {
		t.Fatal("bad test setup")
	}
	r.Base = full.Sequence
	r.Options = Object{"edit": Object{"a": Object{"opacity": 0.}}}
	hidden := render(t, s, r)
	if hidden.Patch == nil || !slices.Equal(hidden.Patch.Sources, []int{0, 2, 3, 4}) || len(hidden.Nodes) != 0 || len(hidden.Patch.Values) != 9 || hidden.Patch.Values[0] != zOrder {
		t.Fatalf("hiding one object sent %d nodes, patch %+v", len(hidden.Nodes), hidden.Patch)
	}
	r.Base = hidden.Sequence
	r.Options = nil
	visible := render(t, s, r)
	if visible.Patch == nil || !slices.Equal(visible.Patch.Sources, []int{0, -1, 1, 2, 3}) || !slices.Equal(visible.Patch.Slots, []int{1}) || len(visible.Nodes) != 1 || visible.Nodes[0].ID != "a" {
		t.Fatalf("revealing one object sent %d nodes, patch %+v", len(visible.Nodes), visible.Patch)
	}
	r.Base = visible.Sequence
	r.Options = Object{"edit": Object{"a": Object{"z": 100.}}}
	front := render(t, s, r)
	if front.Patch == nil || !slices.Equal(front.Patch.Sources, []int{0, 2, 3, 4, 1}) {
		t.Fatalf("depth change remap %+v", front.Patch)
	}
}

func TestRejectInvalidTransport(t *testing.T) {
	for _, src := range []string{`null`, `{}`, `{"document":{"meta":{}},"steps":[{"tracks":[null]}]}`, `{"document":{"meta":{"x-subplans":{"b":null}}}}`} {
		if _, err := Decode([]byte(src)); err == nil {
			t.Fatal(src)
		}
	}
	s := New(load(t, "../engine/testdata/particle.deziro.json"))
	for _, r := range []Request{{Subplan: "ghost"}, {Index: 2}, {MS: -1}, {MS: math.NaN()}, {MS: math.Inf(1)}} {
		if _, err := s.Call("frame", r); err == nil {
			t.Fatalf("invalid request %#v", r)
		}
	}
}
