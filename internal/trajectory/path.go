// Package trajectory stores dense motion samples without a map and separate
// heap allocations for each coordinate. A Path is immutable and serializes
// as the original array of JSON point objects.
package trajectory

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// Fields are sorted in the same order used by JSON and DZS writers. Preserve
// every original float64 (including sub-pixel motion), not just screen XY.
type Path struct {
	fields string
	values []float64
	// Large decimal XY outlines can store three exact coordinates per word.
	// This is an in-memory representation only. A nonzero fixedLen means
	// values is nil and fixed holds the entire contour.
	fixed    []uint64
	fixedLen int
}

const minRows = 16

// Pack recognizes only uniform rows in a strict subset of motion.schema.json
// point. Leave extensions, mixed layouts and out-of-range coordinates in the
// ordinary document tree for full schema validation and exact diagnostics.
func Pack(rows []any) *Path {
	if len(rows) < minRows || len(rows) > 2048 {
		return nil
	}
	first, ok := rows[0].(map[string]any)
	if !ok || len(first) < 2 || len(first) > 6 {
		return nil
	}
	fields := ""
	for _, k := range []string{"h", "t", "w", "x", "y", "z"} {
		if _, ok := first[k]; ok {
			fields += k
		}
	}
	if len(fields) != len(first) {
		return nil
	}
	var current map[string]any
	return Read(len(rows), len(fields), func(i, j int) (byte, float64, bool) {
		if j == 0 {
			current, _ = rows[i].(map[string]any)
			if len(current) != len(fields) {
				return 0, 0, false
			}
		}
		v, ok := current[fields[j:j+1]].(float64)
		return fields[j], v, ok
	})
}

// Read checks the same strict subset for canonical DZS input and ordinary
// JSON. The supplier provides one row at a time in sorted field order.
// A failed probe leaves the caller free to use the general decoder.
func Read(rows, width int, next func(row, col int) (byte, float64, bool)) *Path {
	if rows < minRows || rows > 2048 || width < 2 || width > 6 {
		return nil
	}
	return read(rows, width, next)
}

// ReadVertices accepts only simple, normalized shape keys. A key is often
// just a few vertices, repeated at dozens of times across hundreds of shapes.
// Handles, contour breaks and extension fields must use the general decoder.
func ReadVertices(rows int, next func(row, col int) (byte, float64, bool)) *Path {
	if rows < 2 || rows > 512 {
		return nil
	}
	n := rows * 2
	p := &Path{fields: "xy"}
	if rows >= 6 {
		p.fixedLen = n
		p.fixed = make([]uint64, (n+2)/3)
	} else {
		p.values = make([]float64, n)
	}
	for i := range n {
		k, x, ok := next(i/2, i%2)
		if !ok || k != "xy"[i%2] || !(x >= 0 && x <= 1) {
			return nil
		}
		if p.fixedLen != 0 {
			u := uint64(math.Round(x * vertexScale))
			if math.Float64bits(float64(u)/vertexScale) == math.Float64bits(x) {
				p.fixed[i/3] |= u << ((i % 3) * vertexBits)
				continue
			}
			// Keep all original bits, including negative zero and points
			// between decimal grid locations. No quantization is permitted.
			p.values = make([]float64, n)
			for j := range i {
				p.values[j] = p.fixedAt(j)
			}
			p.fixed, p.fixedLen = nil, 0
		}
		p.values[i] = x
	}
	return p
}

// A normalized value times 10^6 fits in twenty bits. This covers common
// editor and generated coordinates without rounding the geometry.
const vertexScale = 1e6
const vertexBits = 20

func (p *Path) fixedAt(i int) float64 {
	u := p.fixed[i/3] >> ((i % 3) * vertexBits)
	return float64(u&((1<<vertexBits)-1)) / vertexScale
}

func PackVertices(rows []any) *Path {
	return ReadVertices(len(rows), func(i, j int) (byte, float64, bool) {
		o, _ := rows[i].(map[string]any)
		v, ok := o["xy"[j:j+1]].(float64)
		return "xy"[j], v, ok && len(o) == 2
	})
}

// UnitVertices checks the exact subset of motion.pathVertex that can be
// validated without constructing a JSON map for every point.
func (p *Path) UnitVertices() bool {
	if p == nil || p.fields != "xy" || p.Len() < 2 || p.Len() > 512 {
		return false
	}
	for _, v := range p.values {
		if !(v >= 0 && v <= 1) {
			return false
		}
	}
	return true
}

func read(rows, width int, next func(row, col int) (byte, float64, bool)) *Path {
	var columns [6]byte
	p := &Path{values: make([]float64, 0, rows*width)}
	for i := range rows {
		for j := range width {
			key, v, ok := next(i, j)
			if !ok || !(v >= -1e7 && v <= 1e7) {
				return nil
			}
			if i == 0 {
				if j > 0 && columns[j-1] >= key {
					return nil
				}
				columns[j] = key
			} else if key != columns[j] {
				return nil
			}
			switch key {
			case 'x', 'y', 'z':
			case 't':
				if v < 0 || v > 1 {
					return nil
				}
			case 'w', 'h':
				if v < 0 {
					return nil
				}
			default:
				return nil
			}
			p.values = append(p.values, v)
		}
		if i == 0 {
			p.fields = string(columns[:width])
			if !strings.Contains(p.fields, "xy") {
				return nil
			}
		}
	}
	return p
}

func (p *Path) NumberCount() int {
	if p.fixedLen != 0 {
		return p.fixedLen
	}
	return len(p.values)
}
func (p *Path) NumberAt(i int) float64 {
	if p.fixedLen == 0 {
		return p.values[i]
	}
	if uint(i) >= uint(p.fixedLen) {
		panic("trajectory: vertex index out of range")
	}
	return p.fixedAt(i)
}
func (p *Path) Fields() string { return p.fields }
func (p *Path) Len() int {
	if p == nil || len(p.fields) == 0 {
		return 0
	}
	return p.NumberCount() / len(p.fields)
}
func (p *Path) At(i, j int) float64 { return p.NumberAt(i*len(p.fields) + j) }

// ReverseRing reverses the winding of an XY contour, keeping vertex zero.
func (p *Path) ReverseRing() *Path {
	if p.fixedLen != 0 {
		q := &Path{fields: "xy", fixedLen: p.fixedLen, fixed: make([]uint64, len(p.fixed))}
		for i := range p.fixedLen {
			j := i
			if i >= 2 {
				j = p.fixedLen - 2*(i/2) + i%2
			}
			v := (p.fixed[j/3] >> ((j % 3) * vertexBits)) & ((1 << vertexBits) - 1)
			q.fixed[i/3] |= v << ((i % 3) * vertexBits)
		}
		return q
	}
	q := &Path{fields: "xy", values: make([]float64, len(p.values))}
	copy(q.values[:2], p.values[:2])
	for i := 2; i < len(p.values); i += 2 {
		copy(q.values[i:i+2], p.values[len(p.values)-i:])
	}
	return q
}

// Between interpolates corresponding vertices of equal-sized XY contours.
// The result is immutable, so an acknowledged frame can outlive its sampler.
func (p *Path) Between(q *Path, t float64) *Path {
	return (*Output)(nil).Interpolate(p, q, t)
}

// Output belongs to one exclusively held live frame. Interpolate never
// writes either source path. A borrowed result is valid until the next
// write to this Output. A nil receiver returns an independent result.
type Output struct{ path Path }

func (o *Output) Interpolate(p, q *Path, t float64) *Path {
	if t <= 0 || p == q {
		return p
	}
	if t >= 1 {
		return q
	}
	if o == nil || &o.path == p || &o.path == q {
		o = &Output{}
	}
	out := &o.path
	out.fields = "xy"
	n := p.NumberCount()
	if cap(out.values) < n {
		out.values = make([]float64, n)
	}
	out.values = out.values[:n]
	for i := range n {
		a := p.NumberAt(i)
		out.values[i] = a + (q.NumberAt(i)-a)*t
	}
	return out
}

func (p *Path) JSONList() []any {
	out := make([]any, p.Len())
	for i := range out {
		row := make(map[string]any, len(p.fields))
		for j := range p.fields {
			row[p.fields[j:j+1]] = p.At(i, j)
		}
		out[i] = row
	}
	return out
}

func (p *Path) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, p.NumberCount()*14+2)
	b = append(b, '[')
	for i := 0; i < p.Len(); i++ {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, '{')
		for j := range p.fields {
			if j > 0 {
				b = append(b, ',')
			}
			b = append(b, '"', p.fields[j], '"', ':')
			x := p.At(i, j)
			// Match encoding/json's decimal notation for the entire permitted range.
			if x != 0 && x > -1e-6 && x < 1e-6 {
				b = strconv.AppendFloat(b, x, 'e', -1, 64)
				if n := len(b); b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
					b[n-2] = b[n-1]
					b = b[:n-1]
				}
			} else {
				b = strconv.AppendFloat(b, x, 'f', -1, 64)
			}
		}
		b = append(b, '}')
	}
	return append(b, ']'), nil
}

func (p *Path) Equal(q *Path) bool {
	if p == q {
		return true
	}
	if p == nil || q == nil || p.fields != q.fields || p.NumberCount() != q.NumberCount() {
		return false
	}
	if p.fixedLen == q.fixedLen {
		return slices.Equal(p.fixed, q.fixed) && slices.Equal(p.values, q.values)
	}
	for i := range p.NumberCount() {
		if p.NumberAt(i) != q.NumberAt(i) {
			return false
		}
	}
	return true
}

// EqualRows also covers short keys that aren't generic timed motion paths.
func (p *Path) EqualRows(rows []any) bool {
	if p == nil || p.Len() != len(rows) {
		return false
	}
	for i, item := range rows {
		row, _ := item.(map[string]any)
		if len(row) != len(p.fields) {
			return false
		}
		for j := range p.fields {
			if row[p.fields[j:j+1]] != p.At(i, j) {
				return false
			}
		}
	}
	return true
}

// InvalidTimeIndex is the first key violating the normalized time domain.
// An untimed path has no timestamp error and still uses its original curve.
func (p *Path) InvalidTimeIndex() int {
	if j := strings.IndexByte(p.Fields(), 't'); j >= 0 {
		last := -1.
		for i := 0; i < p.Len(); i++ {
			t := p.At(i, j)
			if t <= last || i == 0 && t != 0 || i == p.Len()-1 && t != 1 {
				return i
			}
			last = t
		}
	}
	return -1
}
