// Package series implements a lossless numeric transport shared by DZS
// records and the compiled offline player. There are no renderer types,
// document IDs or sampling decisions in this package.
package series

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// Exact decimal columns are frequent in authored motion. A multiplier is
// usable only if division recovers the *original* float64. Non-decimal
// values, outliers and negative zero keep their original IEEE bits.
var scales = [...]float64{1, 10, 100, 1000, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15}

const integerLimit = 1<<52 - 1
const safe = 1<<53 - 1

func decimal(x, scale float64) (int64, bool) {
	n := math.Round(x * scale)
	if n > integerLimit || n < -integerLimit || math.IsNaN(n) {
		return 0, false
	}
	i := int64(n)
	return i, math.Float64bits(float64(i)/scale) == math.Float64bits(x)
}
func scaleOf(v []float64) byte {
	// A single outlier must not turn an otherwise small column into literals.
	var used [len(scales)]int
	n := 0
	for i := 0; i < len(v); i += max(1, (len(v)+63)/64) {
		n++
		for j, s := range scales {
			if _, ok := decimal(v[i], s); ok {
				used[j]++
				break
			}
		}
	}
	for j, k := range used {
		n -= k
		if n <= min(4, len(v)/16) {
			return byte(j)
		}
	}
	return 0
}
func code(n int64) uint64 { return (uint64(n<<1) ^ uint64(n>>63)) + 1 }
func cost(n int64) int    { return (bits.Len64(code(n)) + 6) / 7 }

// Predictor 0 is first difference, 1 second difference, and 2 subtracts
// the corresponding vertex of the previous equal-size contour.
func column(out []byte, v []float64, stride int) []byte {
	idx := scaleOf(v)
	scale := scales[idx]
	start := len(out)
	out = append(out, idx)
	var a, b, c int
	prev, delta := int64(0), int64(0)
	for i, x := range v {
		n, ok := decimal(x, scale)
		if !ok {
			continue
		}
		a += cost(n - prev)
		b += cost(n - prev - delta)
		if stride > 0 {
			var q int64
			if i >= stride {
				q, _ = decimal(v[i-stride], scale)
			}
			c += cost(n - q)
		}
		delta, prev = n-prev, n
	}
	if b < a {
		idx |= 16
		a = b
	}
	if stride > 0 && c < a {
		idx = idx&15 | 32
	}
	out[start] = idx
	prev, delta = 0, 0
	for i, x := range v {
		n, ok := decimal(x, scale)
		if !ok {
			out = binary.LittleEndian.AppendUint64(append(out, 0), math.Float64bits(x))
			continue
		}
		predict := prev
		switch idx >> 4 {
		case 1:
			predict += delta
		case 2:
			predict = 0
			if i >= stride {
				predict, _ = decimal(v[i-stride], scale)
			}
		}
		out = binary.AppendUvarint(out, code(n-predict))
		delta, prev = n-prev, n
	}
	return out
}

type reader struct{ data []byte }

func (r *reader) count(maximum int) int {
	n, size := binary.Uvarint(r.data)
	if size <= 0 || n > uint64(maximum) {
		return -1
	}
	r.data = r.data[size:]
	return int(n)
}
func (r *reader) column(v []float64, stride int) bool {
	if len(r.data) < len(v)+1 {
		return false
	}
	idx, data := r.data[0], r.data[1:]
	mode := idx >> 4
	if mode > 2 || mode == 2 && stride <= 0 {
		return false
	}
	scale := scales[idx&15]
	prev, delta := int64(0), int64(0)
	for i := range v {
		if len(data) == 0 {
			return false
		}
		u := uint64(data[0])
		if u >= 128 {
			n, size := binary.Uvarint(data)
			if size <= 0 || n <= 127 || n > 1<<56 {
				return false
			}
			data = data[size:]
			u = n
		} else {
			data = data[1:]
		}
		if u == 0 {
			if len(data) < 8 {
				return false
			}
			x := math.Float64frombits(binary.LittleEndian.Uint64(data))
			if !(x >= -safe && x <= safe) {
				return false
			}
			data = data[8:]
			v[i] = x
			continue
		}
		u--
		d := int64(u>>1) ^ -int64(u&1)
		n := prev + d
		switch mode {
		case 1:
			n += delta
		case 2:
			n = d
			if i >= stride {
				q, _ := decimal(v[i-stride], scale)
				n += q
			}
		}
		if n > integerLimit || n < -integerLimit {
			return false
		}
		v[i] = float64(n) / scale
		delta, prev = n-prev, n
	}
	r.data = data
	return true
}

// Scalars stores one numeric property of a run of objects. A run may only
// use this encoding when every value is an ordinary finite JSON number.
func Scalars(values []float64) []byte {
	if len(values) == 0 || len(values) > 65535 {
		return nil
	}
	for _, v := range values {
		if !(v >= -safe && v <= safe) {
			return nil
		}
	}
	return column(nil, values, 0)
}

func ReadScalars(data []byte, n int) ([]float64, bool) {
	if n <= 0 || n > 65535 || n >= len(data) {
		return nil, false
	}
	v := make([]float64, n)
	r := reader{data}
	if !r.column(v, 0) || len(r.data) != 0 {
		return nil, false
	}
	return v, true
}
