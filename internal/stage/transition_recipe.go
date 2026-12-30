package stage

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Compile the static portion of a resolved cross-page frame once. Opaque
// generated geometry and interactive scenes stay on the full sampler.
func transitionFrom(p *store.Plan, i int, s *engine.Surface, f *Frame) *transitionRecipe {
	frame := s.Sample
	m := frame.Mix
	if m == nil || s.Geo.From == nil || s.Geo.To == nil || m.Ratio != .5 || m.Mode != "morph" && m.Mode != "fade" || m.DX != 0 || m.DY != 0 || frame.Parallax != nil {
		return nil
	}
	for id := range frame.FX {
		if frame.State.Elements[id]["type"] != "edge" {
			return nil
		}
	}
	indices := make(map[string]int, len(f.Nodes))
	wires := map[string]bool{}
	for _, v := range f.Nodes {
		if v.Kind == "edge" {
			wires[v.ID] = true
		}
	}
	endpoints := func(id string) (*engine.Projection, *engine.Projection) {
		prev := m.Pairs[id]
		if prev == "" {
			prev = m.Prev[id]
		}
		return s.Geo.From.Objects[prev], s.Geo.To.Objects[id]
	}
	for _, id := range frame.State.Order {
		o := frame.State.Elements[id]
		if o["type"] == "group" {
			continue
		}
		if o["type"] == "edge" {
			if m.Pairs[id] != "" || m.Pairs[store.Str(o["from"])] != "" || m.Pairs[store.Str(o["to"])] != "" || frame.FX[id] == nil || frame.Motion[id] != nil {
				return nil
			}
			if wires[id] {
				indices[id] = len(indices)
			}
			continue
		}
		table := o["x-kind"] == "table" && m.Pairs[id] == ""
		if (o["type"] != "shape" && o["type"] != "text") || store.Str(o["x-kind"]) != "" && o["x-kind"] != "image" && !table || o["x-crop"] != nil || o["x-appearance"] != nil || o["x-slice"] == true || o["x-semanticZoom"] != nil || !table && (o["x-dataset"] != nil || o["x-data"] != nil) || o["x-anchor"] != nil || o["x-mask"] != nil || store.Str(o["backContent"]) != "" || o["x-timeFields"] == true {
			return nil
		}
		a, b := endpoints(id)
		if a == nil && b == nil || a != nil && a.Alpha < 0 || b != nil && b.Alpha < 0 {
			return nil
		}
		if a != nil && a.Alpha > 0 || b != nil && b.Alpha > 0 {
			indices[id] = len(indices)
		}
	}
	if len(indices) != len(f.Nodes) {
		return nil
	}
	// Equal-depth ties at any point of the transition follow semantic order.
	slices.SortFunc(f.Nodes, func(a, b *Node) int { return cmp.Compare(indices[a.ID], indices[b.ID]) })
	q := &transitionRecipe{From: p.Stops[i-1].Background, To: p.Stops[i].Background, Rows: make([]transitionRow, len(f.Nodes))}
	if q.From == "" {
		q.From = "#ffffff"
	}
	if q.To == "" {
		q.To = "#ffffff"
	}
	pose := func(g *engine.Projection, o store.O) transitionPose {
		v := transitionPose{W: store.Num(o["w"], 0), H: store.Num(o["h"], 0), Depth: g.Depth}
		for j, pt := range g.Corners {
			v.Corners[j] = pt
		}
		return v
	}
	for j, n := range f.Nodes {
		order, ok := indices[n.ID]
		if !ok || n.Back || n.Geometry != nil {
			return nil
		}
		row := &q.Rows[j]
		if n.Kind == "edge" {
			k := 1
			if m.Prev[n.ID] != "" {
				k = 0
			}
			row.Alphas[k] = store.Num(frame.State.Elements[n.ID]["opacity"], 1)
			continue
		}
		a, b := endpoints(n.ID)
		if a != nil {
			row.Alphas[0] = a.Alpha
		}
		if b != nil {
			row.Alphas[1] = b.Alpha
		}
		old := m.Pairs[n.ID]
		if old == "" {
			continue
		}
		from, to := m.From.Elements[old], m.To.Elements[n.ID]
		if a == nil || b == nil || from == nil || to == nil {
			return nil
		}
		pair := &transitionPair{From: pose(a, from), To: pose(b, to), Order: order, Fixed: to["x-screenFixed"] == true,
			Match: from["type"] == "text" && store.Str(from["x-kind"]) == "" && (from["content"] != to["content"] || from["text"] != to["text"])}
		if min(pair.From.W, pair.From.H, pair.To.W, pair.To.H) <= 0 {
			return nil
		}
		for k, x := range store.Obj(to["style"]) {
			prev := store.Obj(from["style"])[k]
			l, r := store.Num(prev, math.NaN()), store.Num(x, math.NaN())
			if !math.IsNaN(l+r) && l != r {
				pair.Numbers = append(pair.Numbers, struct {
					Key      string
					From, To float64
				}{k, l, r})
			} else if s, t := store.Str(prev), store.Str(x); s != t && strings.HasPrefix(s, "#") && strings.HasPrefix(t, "#") {
				pair.Colors = append(pair.Colors, transitionColor{Key: k, From: s, To: t})
			}
		}
		row.Pair = pair
	}
	return q
}
