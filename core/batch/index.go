package batch

import (
	"cmp"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Region is a rectangle in local document pixels, sampled at a specified
// time. Screen coordinates must be transformed by the caller first.
type Region struct {
	Space string   `json:"space"`
	MS    *float64 `json:"ms"`
	X     float64  `json:"x"`
	Y     float64  `json:"y"`
	W     float64  `json:"w"`
	H     float64  `json:"h"`
}

func (r Region) Check() error {
	if r.Space != "local" || r.MS == nil || !contract.Finite(*r.MS) || *r.MS < 0 || !bound(r.X) || !bound(r.Y) || !bound(r.W) || !bound(r.H) || r.W < 0 || r.H < 0 {
		return invalid("region", "declare local coordinates and sample time")
	}
	return nil
}
func (r Region) Contains(x, y float64) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// Query is an intersection. The host supplies timeline and instance
// predicates before handing a layer to Index.Select.
type Query struct {
	ID     string   `json:"id,omitempty"`
	Kind   string   `json:"type,omitempty"`
	Role   string   `json:"role,omitempty"`
	Tag    string   `json:"tag,omitempty"`
	Group  string   `json:"group,omitempty"`
	Source string   `json:"source,omitempty"`
	Keys   []string `json:"keys,omitempty"`
	Region *Region  `json:"region,omitempty"`
	Min    *int     `json:"min,omitempty"`
	Max    *int     `json:"max,omitempty"`
}
type Selection struct {
	Layer    string   `json:"layer"`
	Revision string   `json:"revision"`
	Keys     []string `json:"keys"`
}
type Metrics struct {
	Count  int      `json:"count"`
	Keys   []string `json:"sample"`
	Digest string   `json:"digest"`
}

func (s Selection) Summary() Metrics {
	h, _ := contract.Hash(s)
	return Metrics{len(s.Keys), slices.Clone(s.Keys[:min(len(s.Keys), 5)]), h}
}
func (q Query) Matches(id, kind, role, source string, tags []string) bool {
	return (q.ID == "" || q.ID == id) && (q.Kind == "" || q.Kind == kind) && (q.Role == "" || q.Role == role) && (q.Source == "" || q.Source == source) && (q.Tag == "" || slices.Contains(tags, q.Tag))
}
func (q Query) Check(n int) error {
	if q.Region != nil {
		if err := q.Region.Check(); err != nil {
			return err
		}
	}
	if q.Min != nil && *q.Min < 0 || q.Max != nil && *q.Max < 0 || q.Max != nil && q.Min != nil && *q.Min > *q.Max {
		return invalid("selection", "invalid match limits")
	}
	if n == 0 && (q.Min == nil || *q.Min > 0) {
		return contract.Error("selection_empty", "selection", "no matching members")
	}
	if q.Min != nil && n < *q.Min || q.Max != nil && n > *q.Max {
		return contract.Error("selection_mismatch", "selection", "unexpected match count")
	}
	return nil
}

type Index struct {
	layer    Layer
	revision string
	byKey    map[string]int
	byX      []int
	changes  map[int]Mark
	span     float64
}

// Index builds a deterministic x index and materializes only changed marks.
// The caller treats the source layer as immutable while the index is live.
func (l Layer) Index() (*Index, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	rev, e := contract.Hash(l)
	if e != nil {
		return nil, e
	}
	b := &Index{layer: l, byKey: make(map[string]int, len(l.Keys)), byX: make([]int, len(l.Keys)), revision: rev}
	for i, k := range l.Keys {
		b.byKey[k] = i
		b.byX[i] = i
	}
	if len(l.Edits) > 0 {
		b.changes = map[int]Mark{}
	}
	for _, source := range []string{"author", "manual"} {
		for _, edit := range l.Edits {
			if edit.Origin != source {
				continue
			}
			v := edit.Change
			for _, k := range edit.Keys {
				i := b.byKey[k]
				m := b.At(i)
				m.X += v.DX
				m.Y += v.DY
				if l.Kind == "line" {
					m.EndX += v.DX
					m.EndY += v.DY
				}
				if !bound(m.X) || !bound(m.Y) || !bound(m.EndX) || !bound(m.EndY) {
					return nil, invalid(k, "offset is out of range")
				}
				if v.Fill != "" {
					m.Fill = v.Fill
				}
				if v.Radius != nil {
					m.Width = *v.Radius * 2
					m.Height = m.Width
				}
				if v.Opacity != nil {
					m.Opacity = *v.Opacity
				}
				if v.Label != nil {
					m.Label = *v.Label
				}
				b.changes[i] = m
			}
		}
	}
	for i := range l.Keys {
		m := b.At(i)
		b.span = max(b.span, m.Width/2)
		if l.Kind == "line" {
			b.span = max(b.span, math.Abs(m.X-m.EndX)+m.Width/2)
		}
	}
	slices.SortFunc(b.byX, func(i, j int) int {
		if d := cmp.Compare(b.x(i), b.x(j)); d != 0 {
			return d
		}
		return cmp.Compare(i, j)
	})
	return b, nil
}
func (b *Index) x(i int) float64 {
	if m, ok := b.changes[i]; ok {
		return m.X
	}
	return b.layer.X[i]
}
func (b *Index) Kind() string { return b.layer.Kind }
func (b *Index) At(i int) Mark {
	if i < 0 || i >= len(b.byX) {
		return Mark{}
	}
	if m, ok := b.changes[i]; ok {
		return m
	}
	return b.layer.base(i)
}
func (b *Index) Lookup(key string) (Mark, bool) {
	n, ok := b.byKey[key]
	if !ok {
		return Mark{}, false
	}
	return b.At(n), true
}
func (b *Index) between(lo, hi float64) []int {
	cmpX := func(i int, a float64) int { return cmp.Compare(b.x(i), a) }
	i, _ := slices.BinarySearchFunc(b.byX, lo, cmpX)
	j, _ := slices.BinarySearchFunc(b.byX, math.Nextafter(hi, math.Inf(1)), cmpX)
	if j < i {
		return nil
	}
	return b.byX[i:j]
}

// Hit returns the last drawn visible member at a local coordinate.
func (b *Index) Hit(x, y, tolerance float64) (Mark, bool) {
	if !bound(x) || !bound(y) || !bound(tolerance) || tolerance < 0 {
		return Mark{}, false
	}
	best := -1
	for _, i := range b.between(x-b.span-tolerance, x+b.span+tolerance) {
		if i <= best {
			continue
		}
		m := b.At(i)
		if m.Opacity == 0 {
			continue
		}
		dx, dy := x-m.X, y-m.Y
		rx, ry := m.Width/2+tolerance, m.Height/2+tolerance
		switch b.layer.Kind {
		case "circle":
			if dx*dx/(rx*rx)+dy*dy/(ry*ry) > 1 {
				continue
			}
		case "line":
			vx, vy := m.EndX-m.X, m.EndY-m.Y
			t := 0.
			if d := vx*vx + vy*vy; d > 0 {
				t = max(0, min(1, (dx*vx+dy*vy)/d))
			}
			if math.Hypot(dx-vx*t, dy-vy*t) > rx {
				continue
			}
		default:
			if math.Abs(dx) > rx || math.Abs(dy) > ry {
				continue
			}
		}
		best = i
	}
	return b.At(best), best >= 0
}
func (b *Index) Select(q Query) (Selection, error) {
	return b.SelectWhere(q, nil)
}

// SelectWhere intersects the ordinary query with a caller-supplied test
// on the resolved mark (including sparse edits). For example, a host can
// project it through a sampled layer transform. Counts refer to the final
// intersection, with the same stable row ordering and revision as Select.
func (b *Index) SelectWhere(q Query, accept func(Mark) bool) (Selection, error) {
	l := b.layer
	out := Selection{Layer: l.ID, Revision: b.revision}
	if !q.Matches(l.ID, l.Kind, l.Role, l.Source, l.Tags) {
		return out, q.Check(0)
	}
	keys := map[string]bool{}
	for _, k := range q.Keys {
		if keys[k] {
			return out, invalid(k, "duplicate selection key")
		}
		keys[k] = true
	}
	if q.Keys != nil && len(keys) == 0 {
		return out, q.Check(0)
	}
	var matched []int
	if q.Region != nil {
		r := q.Region
		if err := r.Check(); err != nil {
			return out, err
		}
		for _, i := range b.between(r.X, r.X+r.W) {
			m := b.At(i)
			if r.Contains(m.X, m.Y) {
				matched = append(matched, i)
			}
		}
		slices.Sort(matched)
	} else if len(keys) > 0 {
		for k := range keys {
			if i, ok := b.byKey[k]; ok {
				matched = append(matched, i)
			}
		}
		slices.Sort(matched)
	}
	add := func(i int) {
		k := l.Keys[i]
		if len(keys) > 0 && !keys[k] || q.Group != "" && (len(l.Groups) == 0 || q.Group != l.Groups[i]) {
			return
		}
		if accept != nil && !accept(b.At(i)) {
			return
		}
		out.Keys = append(out.Keys, k)
	}
	if q.Region != nil || q.Keys != nil {
		for _, i := range matched {
			add(i)
		}
	} else {
		for i := range l.Keys {
			add(i)
		}
	}
	if err := q.Check(len(out.Keys)); err != nil {
		return Selection{}, err
	}
	return out, nil
}
func (b *Index) Edit(s Selection, change Change, origin string) (Layer, error) {
	if s.Layer != b.layer.ID || s.Revision != b.revision {
		return Layer{}, contract.Error("stale_selection", s.Layer, "selection dependencies changed")
	}
	if len(s.Keys) == 0 {
		return Layer{}, invalid(s.Layer, "empty edit")
	}
	l := b.layer
	c, err := contract.Copy(change)
	if err != nil {
		return Layer{}, err
	}
	l.Edits = append(slices.Clip(l.Edits), Delta{Keys: slices.Clone(s.Keys), Change: c, Origin: origin})
	if _, err = l.Index(); err != nil {
		return Layer{}, err
	}
	return l, nil
}

// Tile reports count, missingness and extrema. It never subsamples members.
type Tile struct {
	Row, Column, Count, Missing int
	Min, Max                    float64
}

func (b *Index) Tiles(r Region, columns, rows int) ([]Tile, error) {
	if err := r.Check(); err != nil {
		return nil, err
	}
	if rows < 1 || columns < 1 || columns > 65536/rows || r.W <= 0 || r.H <= 0 {
		return nil, invalid("grid", "invalid tile grid")
	}
	tiles := make([]Tile, columns*rows)
	for _, i := range b.between(r.X, r.X+r.W) {
		m := b.At(i)
		if !r.Contains(m.X, m.Y) {
			continue
		}
		x := min(columns-1, int((m.X-r.X)/r.W*float64(columns)))
		y := min(rows-1, int((m.Y-r.Y)/r.H*float64(rows)))
		t := &tiles[y*columns+x]
		t.Row = y
		t.Column = x
		if m.Missing {
			t.Missing++
		} else if t.Count == t.Missing {
			t.Min = m.Value
			t.Max = m.Value
		} else {
			t.Min = min(t.Min, m.Value)
			t.Max = max(t.Max, m.Value)
		}
		t.Count++
	}
	return slices.DeleteFunc(tiles, func(t Tile) bool { return t.Count == 0 }), nil
}
