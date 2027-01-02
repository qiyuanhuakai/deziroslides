package webplayer

import (
	"encoding/binary"
	"math"
	"reflect"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
)

// Slots address full node replacements. Numeric edits fit in one contiguous
// float64 stream, with exactly the same precision as a full JSON snapshot.
// Small updates ride in the reply. Larger ones use a single JS buffer shared
// with the particle batches for every pane. See restore in engine/browser.ts.
type Patch struct {
	Sources []int      `json:"sources,omitempty"` // prior slot for each visible node, -1 for a newly visible node
	Fields  []string   `json:"fields,omitempty"`
	Slots   []int      `json:"slots"`
	Values  []float64  `json:"values,omitempty"`
	Buffer  *FloatSpan `json:"buffer,omitempty"`
}
type FloatSpan struct {
	Offset int `json:"offset"`
	Count  int `json:"count"`
}

const (
	fade      = 1 // node slot, alpha
	poseDelta = 2 // node slot, alpha, transform[8], box[4], corners[4][2]
	element   = 3 // order index, field mask, new scalars in field order
	zOrder    = 4 // node slot, z
)

// A fade reaching zero may remove one node and shift the ranks of hundreds
// more. Keep the common case allocation-free and remap only after a change.
func (p *Patch) reindex(now, prev []engine.PaintNode) bool {
	if len(now) == len(prev) {
		i := 0
		for i < len(now) && now[i].ID == prev[i].ID {
			i++
		}
		if i == len(now) {
			return true
		}
	}
	if len(now) == 0 || len(prev) == 0 {
		return false
	}
	slots := make(map[string]int, len(prev))
	for i := range prev {
		slots[prev[i].ID] = i + 1
	}
	if len(slots) != len(prev) {
		return false
	}
	p.Sources = make([]int, len(now))
	reused := 0
	for i := range now {
		id := now[i].ID
		n := slots[id]
		if n < 0 {
			return false
		}
		slots[id] = -1
		if n > 0 {
			reused++
		}
		p.Sources[i] = n - 1
	}
	return 2*reused >= len(now)
}

func (p *Patch) depth(i int, n, old *engine.PaintNode) {
	if n.Z != old.Z {
		p.Values = append(p.Values, zOrder, float64(i), float64(n.Z))
	}
}

func (p *Patch) write(dst []byte) []byte {
	if len(p.Values) < 32 {
		return dst
	}
	// Leave invalid data to the JSON encoder, which rejects non-finite
	// coordinates for the entire reply instead of emitting partial frames.
	for _, v := range p.Values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return dst
		}
	}
	// A previous pane may have ended with an odd number of float32 values.
	if pad := -len(dst) & 7; pad != 0 {
		dst = append(dst, make([]byte, pad)...)
	}
	p.Buffer = &FloatSpan{Offset: len(dst), Count: len(p.Values)}
	dst = slices.Grow(dst, 8*len(p.Values))
	for _, v := range p.Values {
		dst = binary.LittleEndian.AppendUint64(dst, math.Float64bits(v))
	}
	p.Values = nil
	return dst
}

// Restrict the fast path to known transform fields. An extension, a change
// to nested data, or a removed key always goes through the map replacement.
var transformFields = [...]string{"x", "y", "w", "h", "opacity", "scale", "z", "rotateZ", "rotateX", "rotateY", "pivotX", "pivotY"}

func (p *Patch) transform(i int, cur, old Object) bool {
	if len(cur) != len(old) {
		return false
	}
	var values [len(transformFields)]float64
	mask := 0
	for k, v := range cur {
		prior, ok := old[k]
		if !ok {
			return false
		}
		switch x := v.(type) {
		case float64:
			y, ok := prior.(float64)
			if !ok {
				return false
			}
			if math.Float64bits(x) == math.Float64bits(y) {
				continue
			}
			j := slices.Index(transformFields[:], k)
			if j < 0 {
				return false
			}
			values[j] = x
			mask |= 1 << j
		case string, bool, int, nil:
			if x != prior {
				return false
			}
		case Object:
			if reflect.ValueOf(x) != reflect.ValueOf(prior) && !reflect.DeepEqual(x, prior) {
				return false
			}
		default:
			if !reflect.DeepEqual(v, prior) {
				return false
			}
		}
	}
	if mask != 0 {
		p.Fields = transformFields[:]
		p.Values = append(p.Values, element, float64(i), float64(mask))
		for j, v := range values {
			if mask&(1<<j) != 0 {
				p.Values = append(p.Values, v)
			}
		}
	}
	return true
}

func explicitText(n *engine.PaintNode) bool {
	return n.Text != n.Object["content"] && n.Text != n.Object["text"] && (n.Text != "" || n.Projected.Back || n.Detail != "")
}

// A structural difference, including any optional decoration, takes the
// normal full-node path. The motion table is transported independently.
func (p *Patch) projected(i int, n, old *engine.PaintNode) bool {
	a, b := n.Projected, old.Projected
	if a == nil || b == nil || n.Source != old.Source || n.Blur != old.Blur ||
		n.Detail != old.Detail || n.Text != old.Text || explicitText(n) != explicitText(old) ||
		n.Spawn != nil || old.Spawn != nil || n.Origin != nil || old.Origin != nil ||
		n.Plot != nil || old.Plot != nil || n.Chart != old.Chart || n.Wire != nil || old.Wire != nil ||
		!slices.Equal(n.Parents, old.Parents) || a.Depth != b.Depth || a.Back != b.Back ||
		(a.Mat[1][1] < 0) != (b.Mat[1][1] < 0) || a.Outline != b.Outline {
		return false
	}
	p.depth(i, n, old)
	if n.Box == old.Box && a.Transform == b.Transform && a.Corners == b.Corners && a.Offset == b.Offset {
		if n.Alpha != old.Alpha {
			p.Values = append(p.Values, fade, float64(i), n.Alpha)
		}
		return true
	}
	// Grow once for kind, slot, alpha, matrix, bounds and four corners.
	p.Values = slices.Grow(p.Values, 3+8+4+4*2)
	p.Values = append(p.Values, poseDelta, float64(i), n.Alpha)
	p.Values = append(p.Values, a.Transform[:]...)
	p.Values = append(p.Values, n.Box[:]...)
	for _, pt := range a.Quad() {
		p.Values = append(p.Values, pt[0], pt[1])
	}
	return true
}
