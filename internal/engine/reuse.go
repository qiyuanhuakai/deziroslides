package engine

import "reflect"

// PaintID is an opaque identity, valid only while the projected object is
// immutable. Adapters still compare the source and stacking order. A token
// holds no reference to the deck or to any previous frame.
type PaintID struct{ _ byte }

func (p *PaintNode) Identity() *PaintID {
	g := p.Projected
	if g == nil || g.stamp == nil || p.ComparisonOnly || p.Comparison != nil || p.Spawn != nil ||
		p.Blur != 0 || p.Alpha != g.Alpha || len(p.Motion) != 0 || p.Plot != nil || p.Detail != "" || p.Object["x-semanticZoom"] != nil {
		return nil
	}
	return g.stamp
}

type projectedLeaf struct {
	source     Object
	projection *Projection
	hidden     bool
}
type cameraKey struct {
	matrix           Matrix
	center, parallax Point
	zoom, dist       float64
	flat             bool
}
type projectionMemo struct {
	key    cameraKey
	leaves []projectedLeaf
	mix    *endpointGeometry
	spare  map[string]*Projection
	count  int
}

// Only the map storage is returned by RetirePaint. The projected points
// themselves may still be held by detached display lists or a camera memo.
func (m *projectionMemo) objects(n int) map[string]*Projection {
	if m != nil && m.spare != nil {
		reuse := m.spare
		m.spare = nil
		if n == m.count {
			return reuse
		}
	}
	return make(map[string]*Projection, n)
}

// Cache only the immutable endpoints of the current page transition.
// A control or simulation on one page must not invalidate the projection
// of the static page, nor borrow the cached geometry of a live endpoint.
type endpointGeometry struct {
	key      *boundary
	flat     bool
	from, to *Geometry
}

func (m *projectionMemo) endpoints(blend *Mix, width, height float64, flat bool) (*Geometry, *Geometry) {
	if m == nil || blend.fixed == nil {
		return Project(*blend.Source, width, height, flat, nil), Project(*blend.Target, width, height, flat, nil)
	}
	if m.mix == nil || m.mix.key != blend.fixed || m.mix.flat != flat {
		m.mix = &endpointGeometry{key: blend.fixed, flat: flat}
	}
	e := m.mix
	from, to := e.from, e.to
	if blend.liveFrom || from == nil {
		from = Project(*blend.Source, width, height, flat, nil)
		if !blend.liveFrom {
			e.from = from
		}
	}
	if blend.liveTo || to == nil {
		to = Project(*blend.Target, width, height, flat, nil)
		if !blend.liveTo {
			e.to = to
		}
	}
	return from, to
}

// Only a single pose is retained per deck. Authored objects are immutable,
// and all samplers replace an object on edit, so the underlying map identity
// is an exact, cheap test. Both sides of the comparison hold a strong
// reference. Never compare bare addresses after garbage collection.
func (m *projectionMemo) prepare(f Frame, g *Geometry, flat bool) []projectedLeaf {
	s := f.State
	if f.Mix == nil || f.Mix.fixed == nil {
		m.mix = nil
	}
	if f.Mix != nil || len(s.Order) < 8 {
		m.leaves = nil
		return nil
	}
	k := cameraKey{matrix: g.Camera, center: g.Center, zoom: g.Zoom, dist: g.Perspective, flat: flat}
	if len(f.Parallax) == 2 && !flat {
		k.parallax = Point{f.Parallax[0], f.Parallax[1]}
	}
	if len(m.leaves) != len(s.Order) {
		m.leaves = make([]projectedLeaf, len(s.Order))
	} else if k != m.key {
		clear(m.leaves)
	}
	m.key = k
	for i, id := range s.Order {
		leaf := &m.leaves[i]
		o := s.Elements[id]
		// Parents, attached labels, appearance time windows and animated offsets
		// carry dependencies outside the object. Always reproject these.
		if o == nil || o["type"] == "edge" || o["parentId"] != nil || o["x-anchor"] != nil || f.FX[id] != nil {
			*leaf = projectedLeaf{}
			continue
		}
		if a := obj(o["x-appearance"]); a != nil && (a["startMs"] != nil || a["endMs"] != nil) {
			*leaf = projectedLeaf{}
			continue
		}
		hidden := f.Layers[str(o["x-layerId"])] == false
		if leaf.projection != nil && leaf.hidden == hidden && reflect.ValueOf(leaf.source) == reflect.ValueOf(o) {
			g.Objects[id] = leaf.projection
		} else {
			*leaf = projectedLeaf{source: o, hidden: hidden}
		}
	}
	return m.leaves
}
