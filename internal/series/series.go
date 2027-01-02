package series

import (
	"encoding/binary"
	"math/bits"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

type obj = map[string]any
type Kind byte

const (
	Points Kind = iota + 1
	Contours
	Keys
	Vertices
)

type Block []byte

// Scratch belongs to one archive record or playback transfer. It borrows
// no source buffers and is discarded with the operation. In particular
// large coordinates never accumulate in a process-global pool.
type Scratch struct {
	column []float64
	block  Block
}

func (s *Scratch) values(n int) []float64 {
	if cap(s.column) < n {
		s.column = make([]float64, n)
	}
	return s.column[:n]
}

// Pack accepts a closed subset only. A scalar expression, extra attribute,
// Bézier handle, varying key type or extension stays in ordinary MessagePack.
func Pack(k Kind, v any) Block { return new(Scratch).Pack(k, v) }

// Pack lends its output until the next Pack on this scratch. Both writers
// append the block immediately, before encoding another property.
func (s *Scratch) Pack(k Kind, v any) Block {
	b := s.pack(k, v)
	if cap(b) > cap(s.block) {
		s.block = b[:0]
	}
	return b
}

func (s *Scratch) pack(k Kind, v any) Block {
	a, _ := v.([]any)
	switch k {
	case Points, Vertices:
		p := path(v, k == Vertices)
		if p == nil {
			return nil
		}
		fields := p.Fields()
		out := binary.AppendUvarint(append(s.block[:0], byte(k), byte(len(fields))), uint64(p.Len()))
		out = append(out, fields...)
		values := s.values(p.Len())
		for j := range fields {
			for i := range values {
				values[i] = p.At(i, j)
			}
			out = column(out, values, 0)
		}
		return out
	case Contours:
		if c, ok := v.(*trajectory.Contours); ok {
			n := c.Len()
			buf := binary.AppendUvarint(append(s.block[:0], byte(Contours)), uint64(n))
			times := make([]float64, n)
			paths := make([]*trajectory.Path, n)
			size := c.Path(0).Len()
			for i := range n {
				buf = binary.AppendUvarint(buf, uint64((size-2)<<4|int(c.Flags(i))))
				times[i], paths[i] = c.Time(i), c.Path(i)
			}
			return s.vertexColumns(buf, times, paths, size*n, size)
		}
		return s.contours(a)
	case Keys:
		if t, ok := v.(*trajectory.Linear); ok {
			if t.IsColor() {
				return nil
			}
			fields := ""
			if t.XY() {
				fields = "xy"
			}
			buf := binary.AppendUvarint(append(s.block[:0], byte(Keys), byte(len(fields))), uint64(t.Len()))
			buf = append(buf, fields...)
			col := s.values(t.Len())
			for i := range col {
				col[i] = t.Time(i)
			}
			buf = column(buf, col, 0)
			for i := range col {
				col[i] = t.X(i, 0)
			}
			buf = column(buf, col, 0)
			if t.XY() {
				for i := range col {
					col[i] = t.Y(i, 0)
				}
				buf = column(buf, col, 0)
			}
			return buf
		}
		return s.keys(a)
	}
	return nil
}

func finite(v any) (float64, bool) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case int:
		f = float64(x)
	default:
		return 0, false
	}
	return f, f >= -safe && f <= safe
}

func path(v any, vertex bool) *trajectory.Path {
	if p, ok := v.(*trajectory.Path); ok {
		if p == nil || vertex && !p.UnitVertices() || !vertex && p.Len() < 16 {
			return nil
		}
		return p
	}
	a, _ := v.([]any)
	if vertex {
		return trajectory.PackVertices(a)
	}
	return trajectory.Pack(a)
}

func (s *Scratch) contours(a []any) Block {
	if len(a) < 2 || len(a) > 128 {
		return nil
	}
	buf := binary.AppendUvarint(append(s.block[:0], byte(Contours)), uint64(len(a)))
	paths := make([]*trajectory.Path, len(a))
	times := make([]float64, len(a))
	count, stride := 0, 0
	for i, raw := range a {
		o, _ := raw.(obj)
		t, ok := finite(o["t"])
		if !ok || t < 0 || t > 1 {
			return nil
		}
		times[i] = t
		p := path(o["points"], true)
		if p == nil {
			return nil
		}
		flags := 0
		for j, k := range [...]string{"closed", "keepStart"} {
			if v, has := o[k]; has {
				b, ok := v.(bool)
				if !ok {
					return nil
				}
				flags |= 1 << j
				if b {
					flags |= 4 << j
				}
			}
		}
		if 2+bits.OnesCount8(byte(flags&3)) != len(o) {
			return nil
		}
		buf = binary.AppendUvarint(buf, uint64((p.Len()-2)<<4|flags))
		count += p.Len()
		if i == 0 {
			stride = p.Len()
		} else if p.Len() != stride {
			stride = 0
		}
		paths[i] = p
	}
	return s.vertexColumns(buf, times, paths, count, stride)
}

func (s *Scratch) vertexColumns(buf []byte, times []float64, paths []*trajectory.Path, count, stride int) Block {
	buf = column(buf, times, 0)
	vals := s.values(count)
	for j := 0; j < 2; j++ {
		off := 0
		for _, p := range paths {
			for i := 0; i < p.Len(); i++ {
				vals[off+i] = p.At(i, j)
			}
			off += p.Len()
		}
		buf = column(buf, vals, stride)
	}
	return buf
}

const axes = "htwxyz"

func (s *Scratch) keys(a []any) Block {
	if len(a) < 2 || len(a) > 512 {
		return nil
	}
	var fields string
	first, _ := a[0].(obj)
	if m, ok := first["value"].(obj); ok {
		for _, k := range axes {
			if _, ok := m[string(k)]; ok {
				fields += string(k)
			}
		}
		if len(fields) == 0 || len(m) != len(fields) {
			return nil
		}
	}
	buf := binary.AppendUvarint(append(s.block[:0], byte(Keys), byte(len(fields))), uint64(len(a)))
	buf = append(buf, fields...)
	var columns [7][]float64
	for i := 0; i <= max(1, len(fields)); i++ {
		columns[i] = make([]float64, len(a))
	}
	for i, raw := range a {
		o, _ := raw.(obj)
		t, ok := finite(o["t"])
		if !ok || t < 0 || t > 1 || len(o) != 2 {
			return nil
		}
		columns[0][i] = t
		if len(fields) == 0 {
			x, ok := finite(o["value"])
			if !ok {
				return nil
			}
			columns[1][i] = x
		} else {
			m, _ := o["value"].(obj)
			if len(m) != len(fields) {
				return nil
			}
			for j := range fields {
				x, ok := finite(m[fields[j:j+1]])
				if !ok {
					return nil
				}
				columns[1+j][i] = x
			}
		}
	}
	for _, col := range columns {
		if col != nil {
			buf = column(buf, col, 0)
		}
	}
	return buf
}

// Decode consumes exactly one field. The budget is charged for every key,
// value and container of the original expanded tree, excluding its root
// (already counted by the enclosing decoder). A failure changes no budget.
func Decode(k Kind, raw []byte, packed bool, depth int, budget *int) (any, bool) {
	return new(Scratch).Decode(k, raw, packed, depth, budget)
}

// Decode reuses only intermediate column data. Every returned track owns
// all its coordinates and remains valid after a failed or later decode.
func (s *Scratch) Decode(k Kind, raw []byte, packed bool, depth int, budget *int) (any, bool) {
	if len(raw) < 3 || raw[0] != byte(k) || depth < 2 || *budget < 0 {
		return nil, false
	}
	r := reader{raw[1:]}
	var x any
	var cost int
	if k == Contours {
		x, cost = r.contours(s, packed, depth, *budget)
	} else {
		x, cost = r.points(k, packed, depth, *budget)
	}
	if x == nil || len(r.data) != 0 || cost > *budget {
		return nil, false
	}
	*budget -= cost
	return x, true
}
func (r *reader) points(k Kind, packed bool, depth, budget int) (any, int) {
	width := int(r.data[0])
	r.data = r.data[1:]
	n := r.count(2048)
	if width > 6 || n < 2 || len(r.data) < width {
		return nil, 0
	}
	fields := string(r.data[:width])
	r.data = r.data[width:]
	for j := range fields {
		if strings.IndexByte(axes, fields[j]) < 0 || j > 0 && fields[j] <= fields[j-1] {
			return nil, 0
		}
	}
	cost := n * (1 + width*2)
	cols := width
	switch k {
	case Keys:
		if n > 512 || width > 0 && depth < 3 {
			return nil, 0
		}
		cost = n * (5 + width*2)
		cols = 1 + max(1, width)
	case Vertices:
		if fields != "xy" || n > 512 {
			return nil, 0
		}
	case Points:
		if width < 2 || n < 16 {
			return nil, 0
		}
	default:
		return nil, 0
	}
	if cost > budget || len(r.data) < cols*n {
		return nil, 0
	}
	var values [7][]float64
	for j := 0; j < cols; j++ {
		values[j] = make([]float64, n)
		if !r.column(values[j], 0) {
			return nil, 0
		}
	}
	if k == Keys {
		if packed && (fields == "" || fields == "xy") {
			if track := trajectory.TakeNumbers(values[0], values[1], values[2]); track != nil {
				return track, cost
			}
		}
		a := make([]any, n)
		for i, t := range values[0] {
			if !(t >= 0 && t <= 1) {
				return nil, 0
			}
			var value any = values[1][i]
			if width > 0 {
				o := make(obj, width)
				for j := range fields {
					o[fields[j:j+1]] = values[j+1][i]
				}
				value = o
			}
			a[i] = obj{"t": t, "value": value}
		}
		return a, cost
	}
	next := func(i, j int) (byte, float64, bool) { return fields[j], values[j][i], true }
	var p *trajectory.Path
	if k == Points {
		p = trajectory.Read(n, width, next)
	} else {
		p = trajectory.ReadVertices(n, next)
	}
	if p == nil {
		return nil, 0
	}
	if !packed {
		return p.JSONList(), cost
	}
	return p, cost
}

func (r *reader) contours(s *Scratch, packed bool, depth, budget int) (any, int) {
	n := r.count(128)
	if n < 2 || depth < 4 || len(r.data) < n {
		return nil, 0
	}
	var lengths [128]int
	var flags [128]byte
	total, cost, stride := 0, 0, 0
	for j := range n {
		u := r.count((512-2)<<4 | 15)
		if u < 0 || ((u>>2)&3)&^(u&3) != 0 {
			return nil, 0
		}
		flags[j] = byte(u & 15)
		size := 2 + (u >> 4)
		lengths[j] = size
		if j == 0 {
			stride = size
		} else if stride != size {
			stride = 0
		}
		total += size
		cost += 5 + 2*bits.OnesCount8(flags[j]&3) + 5*size
	}
	if cost > budget || len(r.data) < n+2*total {
		return nil, 0
	}
	ts := make([]float64, n)
	xy := s.values(2 * total)
	x, y := xy[:total:total], xy[total:]
	if !r.column(ts, 0) || !r.column(x, stride) || !r.column(y, stride) {
		return nil, 0
	}
	paths := make([]*trajectory.Path, n)
	off := 0
	for i, t := range ts {
		if !(t >= 0 && t <= 1) {
			return nil, 0
		}
		p := trajectory.ReadVertices(lengths[i], func(a, b int) (byte, float64, bool) {
			if b == 0 {
				return 'x', x[off+a], true
			}
			return 'y', y[off+a], true
		})
		if p == nil {
			return nil, 0
		}
		off += lengths[i]
		paths[i] = p
	}
	if packed {
		if track := trajectory.TakeContours(ts, paths, flags[:n]); track != nil {
			return track, cost
		}
	}
	out := make([]any, n)
	for i, t := range ts {
		p := paths[i]
		o := obj{"t": t, "points": p}
		if !packed {
			o["points"] = p.JSONList()
		}
		if flags[i]&1 != 0 {
			o["closed"] = flags[i]&4 != 0
		}
		if flags[i]&2 != 0 {
			o["keepStart"] = flags[i]&8 != 0
		}
		out[i] = o
	}
	return out, cost
}
