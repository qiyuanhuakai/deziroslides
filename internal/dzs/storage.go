package dzs

import (
	"encoding/binary"
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/series"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// A declared MessagePack extension inside a scene only. The editable model,
// document and Git / JSON protocols have no extension values. Old readers
// stop at the required capability, before looking at a single encoded record.
const (
	seriesType  = 0x53
	objectsType = 0x54
	minSaving   = 16 << 10
)

func marshalScene(o Object) ([]byte, bool, error) {
	e := encoder{columns: true}
	if err := e.value(o, 0, sceneField); err != nil {
		return nil, false, err
	}
	if e.saved >= minSaving {
		return e.b, true, nil
	}
	if e.saved == 0 {
		return e.b, false, nil
	}
	b, err := Marshal(o)
	return b, false, err
}

func (e *encoder) extension(t byte, raw []byte) {
	n := uint64(len(raw))
	switch {
	case n <= 255:
		e.put(0xc7, n, 1)
	case n <= 65535:
		e.put(0xc8, n, 2)
	default:
		e.put(0xc9, n, 4)
	}
	e.b = append(e.b, t)
	e.b = append(e.b, raw...)
}

func (at recordField) kind() series.Kind {
	switch at {
	case pointList:
		return series.Points
	case shapeKeys:
		return series.Contours
	case keyframes:
		return series.Keys
	case staticVertices:
		return series.Vertices
	}
	return 0
}
func rowCount(v any) int {
	if p, ok := v.(interface{ Len() int }); ok {
		return p.Len()
	}
	return len(array(v))
}

func (e *encoder) storage(v any, depth int, at recordField) (bool, error) {
	if at == elementList {
		if rows := array(v); len(rows) >= 32 && len(rows) <= 65535 {
			data, gain, err := encodeObjects(rows, depth)
			if err != nil {
				return false, err
			}
			if gain > 0 {
				e.saved += gain
				e.extension(objectsType, data)
				return true, nil
			}
		}
	}
	k := at.kind()
	if k == 0 {
		return false, nil
	}
	data := e.scratch.Pack(k, v)
	if len(data) == 0 {
		return false, nil
	}
	// This estimate only decides whether to opt a scene into the new wire
	// format. For small documents prefer compatibility with older releases.
	rows := rowCount(v)
	if c, ok := v.(*trajectory.Contours); ok {
		rows *= c.Path(0).Len()
	} else if k == series.Contours {
		rows = 0
		for _, key := range array(v) {
			rows += rowCount(obj(key)["points"])
		}
	}
	gain := rows*22 - len(data) - 6
	if gain < 16 {
		return false, nil
	}
	e.saved += gain
	e.extension(seriesType, data)
	return true, nil
}

func (d *decoder) storage(marker byte, depth int, at recordField) (any, error) {
	n, e := d.read(1 << (marker - 0xc7))
	if e != nil || len(d.b) < 1 || n > uint64(len(d.b)-1) {
		return nil, invalid("/extension")
	}
	kind := d.b[0]
	data := d.b[1 : 1+n]
	d.b = d.b[1+n:]
	if kind == objectsType && at == elementList {
		return d.objects(data, depth)
	}
	if kind != seriesType || at.kind() == 0 {
		return nil, invalid("/extension")
	}
	v, ok := d.scratch.Decode(at.kind(), data, !d.mutable, d.depth-depth, &d.nodes)
	if !ok {
		return nil, invalid("/series")
	}
	return v, nil
}

// Equal-field object runs are transposed without changing draw order.
// Numerical columns use the same scalar codec as animation. The other
// columns use the ordinary bounded value grammar, so every element owns its
// own style, content and extensions even when all objects look identical.
func encodeObjects(rows []any, depth int) ([]byte, int, error) {
	e := encoder{columns: true}
	e.b = binary.AppendUvarint(nil, uint64(len(rows)))
	for i := 0; i < len(rows); {
		o := obj(rows[i])
		if len(o) == 0 || len(o) > 96 {
			return nil, 0, nil
		}
		keys := slices.Sorted(maps.Keys(o))
		j := i + 1
		for ; j < len(rows); j++ {
			cur := obj(rows[j])
			if len(cur) != len(keys) || slices.ContainsFunc(keys, func(k string) bool { return !has(cur, k) }) {
				break
			}
		}
		n := j - i
		e.b = binary.AppendUvarint(e.b, uint64(n))
		e.b = append(e.b, byte(len(keys)))
		for _, k := range keys {
			if len(k) > 96 {
				return nil, 0, nil
			}
			if err := e.text(k); err != nil {
				return nil, 0, err
			}
			e.saved += (len(k) + 1) * (n - 1)
			if n >= 8 {
				values := make([]float64, n)
				good := true
				for a, raw := range rows[i:j] {
					v := obj(raw)[k]
					switch val := v.(type) {
					case float64:
						values[a] = val
					case int:
						values[a] = float64(val)
					default:
						good = false
					}
					if !good {
						break
					}
				}
				if good {
					if packed := series.Scalars(values); packed != nil && len(packed) < 7*n {
						e.b = binary.AppendUvarint(e.b, uint64(len(packed)))
						e.b = append(e.b, packed...)
						continue
					}
				}
			}
			e.b = append(e.b, 0)
			for _, item := range rows[i:j] {
				if err := e.value(obj(item)[k], depth+2, elementField.field(k)); err != nil {
					return nil, 0, err
				}
			}
		}
		i = j
	}
	return e.b, e.saved, nil
}

func (d *decoder) small(maximum int) int {
	v, n := binary.Uvarint(d.b)
	if n <= 0 || v > uint64(maximum) {
		return -1
	}
	d.b = d.b[n:]
	return int(v)
}

func (d *decoder) objects(data []byte, depth int) ([]any, error) {
	c := *d
	c.b = data
	total := c.small(65535)
	if total < 1 || total > len(data) || depth+2 > c.depth {
		return nil, invalid("/elements")
	}
	out := make([]any, 0, min(2048, total))
	for len(out) < total {
		n := c.small(total - len(out))
		if n <= 0 || len(c.b) == 0 {
			return nil, invalid("/elements")
		}
		width := int(c.b[0])
		c.b = c.b[1:]
		// Reserve each row map, its repeated keys and all value roots. The
		// first key is counted by value() and values are charged as they load.
		if width < 1 || width > 96 || n*(2*width+1) > c.nodes || len(c.b) < n*width {
			return nil, invalid("/elements")
		}
		c.nodes -= n + width*(n-1)
		idx := len(out)
		for range n {
			out = append(out, make(Object, width))
		}
		var prev string
		for col := 0; col < width; col++ {
			value, err := c.value(depth+2, ordinary)
			key, isString := value.(string)
			if err != nil || !isString || col > 0 && key <= prev || len(key) > 96 {
				return nil, invalid("/column")
			}
			prev = key
			size := c.small(len(c.b))
			if size < 0 || size > len(c.b) {
				return nil, invalid("/column")
			}
			if size > 0 {
				vals, ok := series.ReadScalars(c.b[:size], n)
				if !ok || c.nodes < n {
					return nil, invalid("/column")
				}
				c.b = c.b[size:]
				c.nodes -= n
				for i, x := range vals {
					obj(out[idx+i])[key] = x
				}
			} else {
				for _, o := range out[idx:] {
					v, err := c.value(depth+2, elementField.field(key))
					if err != nil {
						return nil, err
					}
					obj(o)[key] = v
				}
			}
		}
	}
	if len(c.b) != 0 {
		return nil, invalid("/trailing")
	}
	d.nodes = c.nodes
	d.words = c.words
	return out, nil
}
