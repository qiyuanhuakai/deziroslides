package dzs

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/qiyuanhuakai/deziroslides/internal/series"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

const safeInteger = 1<<53 - 1

// Only the JSON-compatible MessagePack types defined by DZS are accepted.
// Keep all values in the same numeric domain used by the document compiler.
func validNumber(v float64) bool {
	return !math.IsInf(v, 0) && !math.IsNaN(v) && math.Abs(v) <= safeInteger
}
func Marshal(value any) ([]byte, error) {
	e := encoder{}
	if err := e.encode(value, 0); err != nil {
		return nil, err
	}
	return e.b, nil
}

type encoder struct {
	scratch series.Scratch
	b       []byte
	columns bool
	saved   int
}

func (e *encoder) put(marker byte, v uint64, n int) {
	e.b = append(e.b, marker)
	switch n {
	case 1:
		e.b = append(e.b, byte(v))
	case 2:
		e.b = binary.BigEndian.AppendUint16(e.b, uint16(v))
	case 4:
		e.b = binary.BigEndian.AppendUint32(e.b, uint32(v))
	case 8:
		e.b = binary.BigEndian.AppendUint64(e.b, v)
	}
}
func (e *encoder) count(n int, m byte) {
	if n < 16 {
		e.b = append(e.b, m|byte(n))
		return
	}
	tag := byte(0xdc)
	if m == 0x80 {
		tag = 0xde
	}
	if n <= 65535 {
		e.put(tag, uint64(n), 2)
	} else {
		e.put(tag+1, uint64(n), 4)
	}
}
func (e *encoder) text(v string) error {
	if !utf8.ValidString(v) {
		return invalid("/string")
	}
	n := len(v)
	switch {
	case n < 32:
		e.b = append(e.b, 0xa0|byte(n))
	case n <= 255:
		e.put(0xd9, uint64(n), 1)
	case n <= 65535:
		e.put(0xda, uint64(n), 2)
	default:
		e.put(0xdb, uint64(n), 4)
	}
	e.b = append(e.b, v...)
	return nil
}
func (e *encoder) numeric(v float64) error {
	if !validNumber(v) {
		return invalid("/number")
	}
	n := int64(v)
	switch {
	case float64(n) != v:
		e.put(0xcb, math.Float64bits(v), 8)
	case n >= -32 && n < 128:
		e.b = append(e.b, byte(n))
	case n >= 0:
		switch {
		case n <= 255:
			e.put(0xcc, uint64(n), 1)
		case n <= 65535:
			e.put(0xcd, uint64(n), 2)
		case n <= math.MaxUint32:
			e.put(0xce, uint64(n), 4)
		default:
			e.put(0xcf, uint64(n), 8)
		}
	case n >= math.MinInt8:
		e.put(0xd0, uint64(n), 1)
	case n >= math.MinInt16:
		e.put(0xd1, uint64(n), 2)
	case n >= math.MinInt32:
		e.put(0xd2, uint64(n), 4)
	default:
		e.put(0xd3, uint64(n), 8)
	}
	return nil
}
func (e *encoder) encode(v any, depth int) error {
	return e.value(v, depth, ordinary)
}
func (e *encoder) value(v any, depth int, at recordField) error {
	if depth > 128 || len(e.b) > 128<<20 {
		return limit("/structure")
	}
	if e.columns && at != ordinary {
		if done, err := e.storage(v, depth, at); done || err != nil {
			return err
		}
	}
	switch t := v.(type) {
	case nil:
		e.b = append(e.b, 0xc0)
	case bool:
		if t {
			e.b = append(e.b, 0xc3)
		} else {
			e.b = append(e.b, 0xc2)
		}
	case string:
		return e.text(t)
	case Object:
		e.count(len(t), 0x80)
		for _, k := range slices.Sorted(maps.Keys(t)) {
			if err := e.text(k); err != nil {
				return err
			}
			if err := e.value(t[k], depth+1, at.field(k)); err != nil {
				return err
			}
		}
	case trajectory.Track:
		e.count(t.Len(), 0x90)
		for i := range t.Len() {
			if err := e.value(t.Row(i), depth+1, at.item()); err != nil {
				return err
			}
		}
	case *trajectory.Path:
		if depth+2 > 128 {
			return limit("/structure")
		}
		e.count(t.Len(), 0x90)
		keys := t.Fields()
		for i := 0; i < t.Len(); i++ {
			e.count(len(keys), 0x80)
			for j := range keys {
				if err := e.text(keys[j : j+1]); err != nil {
					return err
				}
				if err := e.encode(t.At(i, j), depth+2); err != nil {
					return err
				}
			}
		}
	case []any:
		e.count(len(t), 0x90)
		for _, it := range t {
			if err := e.value(it, depth+1, at.item()); err != nil {
				return err
			}
		}
	case float64:
		return e.numeric(t)
	case int:
		return e.numeric(float64(t))
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return invalid("/number")
		}
		return e.numeric(f)
	default:
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return e.numeric(float64(rv.Int()))
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return e.numeric(float64(rv.Uint()))
		case reflect.Float32:
			return e.numeric(rv.Float())
		case reflect.Slice:
			if rv.Type().Elem().Kind() == reflect.Uint8 {
				return invalid("/binary")
			}
			e.count(rv.Len(), 0x90)
			for i := 0; i < rv.Len(); i++ {
				if err := e.encode(rv.Index(i).Interface(), depth+1); err != nil {
					return err
				}
			}
		default:
			return invalid("/value")
		}
	}
	return nil
}

type decoder struct {
	scratch series.Scratch
	// A dense slide repeats the same keys and easing names thousands of
	// times. Share short, immutable values within this one record only.
	words            map[string]any
	b                []byte
	depth, nodes     int
	columns, mutable bool
}

func Unmarshal(b []byte, depth int) (any, error) { return unmarshal(b, depth, ordinary) }
func unmarshal(b []byte, depth int, at recordField) (any, error) {
	return decodeRecord(b, depth, at, false, false)
}
func decodeRecord(b []byte, depth int, at recordField, columns, mutable bool) (any, error) {
	d := decoder{b: b, depth: depth, nodes: 8 << 20, columns: columns, mutable: mutable}
	v, err := d.value(0, at)
	if err != nil {
		return nil, err
	}
	if len(d.b) != 0 {
		return nil, invalid("/trailing")
	}
	return v, nil
}
func (d *decoder) take(n int) ([]byte, error) {
	if n < 0 || len(d.b) < n {
		return nil, invalid("/length")
	}
	v := d.b[:n]
	d.b = d.b[n:]
	return v, nil
}
func (d *decoder) read(n int) (uint64, error) {
	v, err := d.take(n)
	if err != nil {
		return 0, err
	}
	var u uint64
	for _, b := range v {
		u = u<<8 | uint64(b)
	}
	return u, nil
}

// The marker has already been consumed and checked as 0xca..0xd3.
func (d *decoder) number(c byte) (float64, error) {
	n := 1 << (c & 3)
	u, err := d.read(n)
	if err != nil {
		return 0, err
	}
	var v float64
	switch {
	case c == 0xca:
		v = float64(math.Float32frombits(uint32(u)))
	case c == 0xcb:
		v = math.Float64frombits(u)
	case c >= 0xd0:
		v = float64(int64(u<<(64-n*8)) >> (64 - n*8))
	default:
		v = float64(u)
	}
	if !validNumber(v) {
		return 0, invalid("/number")
	}
	return v, nil

}
func (d *decoder) value(depth int, at recordField) (any, error) {
	d.nodes--
	if depth > d.depth || d.nodes < 0 {
		return nil, limit("/structure")
	}
	if len(d.b) == 0 {
		return nil, invalid("/length")
	}
	c := d.b[0]
	d.b = d.b[1:]
	var count int
	var typ byte
	switch {
	case c < 0x80:
		return float64(c), nil
	case c >= 0xe0:
		return float64(int8(c)), nil
	case c < 0x90:
		count = int(c & 15)
		typ = 'm'
	case c < 0xa0:
		count = int(c & 15)
		typ = 'a'
	case c < 0xc0:
		count = int(c & 31)
		typ = 's'
	case c == 0xc0:
		return nil, nil
	case c == 0xc2 || c == 0xc3:
		return c == 0xc3, nil
	case c >= 0xc7 && c <= 0xc9 && d.columns:
		return d.storage(c, depth, at)
	case c >= 0xca && c <= 0xd3:
		return d.number(c)
	case c >= 0xd9 && c <= 0xdf:
		n := 2
		if c == 0xd9 {
			n = 1
		} else if c%2 == 1 {
			n = 4
		}
		u, err := d.read(n)
		if err != nil {
			return nil, err
		}
		count = int(u)
		switch {
		case c <= 0xdb:
			typ = 's'
		case c <= 0xdd:
			typ = 'a'
		default:
			typ = 'm'
		}
	default:
		return nil, invalid("/type")
	}
	if typ != 's' && count > d.nodes {
		return nil, limit("/structure")
	}
	if count > len(d.b) {
		return nil, invalid("/length")
	}
	if typ == 's' {
		p, err := d.take(count)
		if err != nil || !utf8.Valid(p) {
			return nil, invalid("/string")
		}
		if len(p) <= 24 {
			if text, ok := d.words[string(p)]; ok {
				return text, nil
			}
			if len(d.words) < 384 {
				if d.words == nil {
					d.words = make(map[string]any)
				}
				key := string(p)
				val := any(key)
				d.words[key] = val
				return val, nil
			}
		}
		return string(p), nil
	}
	if typ == 'a' {
		if !d.mutable && (at == pointList || at == vertices || at == staticVertices) {
			if path := d.coordinates(count, depth, at); path != nil {
				return path, nil
			}
		}
		if !d.mutable && (at == shapeKeys || at == keyframes) {
			if track := d.keyTrack(count, depth, at); track != nil {
				return track, nil
			}
		}
		child := at.item()
		a := make([]any, 0, min(count, 2048))
		for range count {
			v, err := d.value(depth+1, child)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		return a, nil
	}
	if count > len(d.b)/2 {
		return nil, invalid("/length")
	}
	return d.mapFields(make(Object, min(count, 2048)), count, depth, at)
}

func (d *decoder) mapFields(o Object, count, depth int, at recordField) (Object, error) {
	for range count {
		k, err := d.value(depth+1, ordinary)
		if err != nil {
			return nil, err
		}
		key, ok := k.(string)
		if !ok || has(o, key) {
			return nil, invalid("/map")
		}
		o[key], err = d.value(depth+1, at.field(key))
		if err != nil {
			return nil, err
		}
	}
	return o, nil
}

// ReadJSON is used for the editable tree. Reject duplicate keys before
// converting to a map so that an index cannot have two different meanings.
func ReadJSON(b []byte) (Object, error) {
	if !utf8.Valid(b) {
		return nil, invalid("/json")
	}
	r := json.NewDecoder(bytes.NewReader(b))
	r.UseNumber()
	var value func(int) (any, error)
	value = func(n int) (any, error) {
		if n > 128 {
			return nil, limit("/structure")
		}
		k, err := r.Token()
		if err != nil {
			return nil, invalid("/json")
		}
		switch x := k.(type) {
		case json.Number:
			f, e := strconv.ParseFloat(string(x), 64)
			if e != nil || !validNumber(f) {
				return nil, invalid("/number")
			}
			return f, nil
		case json.Delim:
			if x == '{' {
				o := Object{}
				for r.More() {
					part, e := r.Token()
					key, ok := part.(string)
					if e != nil || !ok || has(o, key) {
						return nil, invalid("/map")
					}
					o[key], e = value(n + 1)
					if e != nil {
						return nil, e
					}
				}
				if _, e := r.Token(); e != nil {
					return nil, invalid("/map")
				}
				return o, nil
			}
			if x != '[' {
				return nil, invalid("/json")
			}
			a := []any{}
			for r.More() {
				v, e := value(n + 1)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			if _, e := r.Token(); e != nil {
				return nil, invalid("/array")
			}
			return a, nil
		default:
			return k, nil
		}
	}
	v, e := value(0)
	if e != nil {
		return nil, e
	}
	if _, e = r.Token(); e != io.EOF || obj(v) == nil {
		return nil, invalid("/json")
	}
	return obj(v), nil
}
