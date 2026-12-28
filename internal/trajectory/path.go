// Package trajectory stores dense motion samples without a map and separate
// heap allocations for each coordinate. A Path is immutable and serializes
// as the original array of JSON point objects.
package trajectory

import (
	"slices"
	"strconv"
	"strings"
)

// Fields are sorted in the same order used by JSON and DZS writers. Preserve
// every original float64 (including sub-pixel motion), not just screen XY.
type Path struct {
	fields string
	values []float64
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

func (p *Path) NumberCount() int       { return len(p.values) }
func (p *Path) NumberAt(i int) float64 { return p.values[i] }
func (p *Path) Fields() string         { return p.fields }
func (p *Path) Len() int {
	if p == nil || len(p.fields) == 0 {
		return 0
	}
	return len(p.values) / len(p.fields)
}
func (p *Path) At(i, j int) float64 { return p.values[i*len(p.fields)+j] }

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
	b := make([]byte, 0, len(p.values)*14+2)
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
	return p == q || p != nil && q != nil && p.fields == q.fields && slices.Equal(p.values, q.values)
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
