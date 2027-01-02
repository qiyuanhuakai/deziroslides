package trajectory

import (
	"encoding/json"
	"slices"
	"sort"
)

// Track is a closed set of immutable, losslessly stored animation rows.
// Row returns a fresh map. Its nested *Path, if present, remains immutable.
// Mutable editor transactions explicitly expand those paths as well.
type Track interface {
	Len() int
	Row(int) map[string]any
	JSONList() []any
	EqualTrack(Track) bool
	immutableTrack()
}

func materializeRows(t Track) []any {
	a := make([]any, t.Len())
	for i := range a {
		a[i] = t.Row(i)
	}
	return a
}

func clock(ts []float64, maximum int) bool {
	if len(ts) < 2 || len(ts) > maximum || ts[0] != 0 || ts[len(ts)-1] != 1 {
		return false
	}
	for i := 1; i < len(ts); i++ {
		if !(ts[i] > ts[i-1]) {
			return false
		}
	}
	return true
}

// Linear holds scalar, XY or color keys with no per-interval modifiers.
// It preserves the original color strings and the float64 input values.
type Linear struct {
	t, x, y []float64
	colors  []string
}

// SimpleColor recognizes the exact hex formats accepted by the motion schema.
func SimpleColor(v string) bool {
	if (len(v) != 4 && len(v) != 7 && len(v) != 9) || v[0] != '#' {
		return false
	}
	for i := 1; i < len(v); i++ {
		c := v[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// TakeNumbers takes ownership of the columns built by the decoder. On
// failure callers keep them and use ordinary rows with full diagnostics.
func TakeNumbers(ts, x, y []float64) *Linear {
	if len(x) != len(ts) || y != nil && len(y) != len(ts) || !clock(ts, 512) {
		return nil
	}
	for _, v := range [...][]float64{x, y} {
		for _, n := range v {
			if !(n >= -1e7 && n <= 1e7) {
				return nil
			}
		}
	}
	return &Linear{t: ts, x: x, y: y}
}

// PackLinear only accepts exact generic JSON. Preserve malformed rows,
// control handles, custom easing and extra user fields for the usual path.
func PackLinear(keys []any) *Linear {
	return ReadLinear(len(keys), func(i int) map[string]any {
		row, _ := keys[i].(map[string]any)
		return row
	})
}

// ReadLinear consumes one record at a time. The caller may reuse its
// map on each call to next. A nil record stops the probe.
func ReadLinear(size int, next func(int) map[string]any) *Linear {
	if size < 2 || size > 512 {
		return nil
	}
	row := next(0)
	k := &Linear{t: make([]float64, size)}
	switch row["value"].(type) {
	case map[string]any:
		k.y = make([]float64, size)
		k.x = make([]float64, size)
	case float64:
		k.x = make([]float64, size)
	case string:
		k.colors = make([]string, size)
	default:
		return nil
	}
	for i := range size {
		if i != 0 {
			row = next(i)
		}
		t, ok := row["t"].(float64)
		if !ok || len(row) != 2 {
			return nil
		}
		k.t[i] = t
		switch {
		case k.colors != nil:
			s, ok := row["value"].(string)
			if !ok || !SimpleColor(s) {
				return nil
			}
			k.colors[i] = s
		case k.y != nil:
			v, _ := row["value"].(map[string]any)
			x, xok := v["x"].(float64)
			y, yok := v["y"].(float64)
			if len(v) != 2 || !xok || !yok {
				return nil
			}
			k.x[i], k.y[i] = x, y
		default:
			x, ok := row["value"].(float64)
			if !ok {
				return nil
			}
			k.x[i] = x
		}
	}
	if k.colors != nil {
		if !clock(k.t, 512) {
			return nil
		}
		return k
	}
	return TakeNumbers(k.t, k.x, k.y)
}

func (*Linear) immutableTrack()              {}
func (k *Linear) Len() int                   { return len(k.t) }
func (k *Linear) Time(i int) float64         { return k.t[i] }
func (k *Linear) IsColor() bool              { return k.colors != nil }
func (k *Linear) XY() bool                   { return k.y != nil }
func (k *Linear) Color(i int) string         { return k.colors[i] }
func (k *Linear) X(i int, t float64) float64 { return interpolate(k.x, i, t) }
func (k *Linear) Y(i int, t float64) float64 { return interpolate(k.y, i, t) }
func interpolate(v []float64, i int, t float64) float64 {
	if t == 0 {
		return v[i]
	}
	return v[i] + (v[i+1]-v[i])*t
}
func (k *Linear) Interval(t float64) (int, float64) {
	end := len(k.t) - 1
	if t <= 0 {
		return 0, 0
	}
	if t >= 1 {
		return end, 0
	}
	i := sort.Search(end, func(i int) bool { return k.t[i+1] > t })
	if i == end {
		return end, 0
	}
	return i, (t - k.t[i]) / (k.t[i+1] - k.t[i])
}
func (k *Linear) Row(i int) map[string]any {
	var v any
	switch {
	case k.colors != nil:
		v = k.colors[i]
	case k.y != nil:
		v = map[string]any{"x": k.x[i], "y": k.y[i]}
	default:
		v = k.x[i]
	}
	return map[string]any{"t": k.t[i], "value": v}
}
func (k *Linear) JSONList() []any              { return materializeRows(k) }
func (k *Linear) MarshalJSON() ([]byte, error) { return json.Marshal(materializeRows(k)) }
func (k *Linear) EqualTrack(other Track) bool {
	b, ok := other.(*Linear)
	return ok && (k == b || slices.Equal(k.t, b.t) && slices.Equal(k.x, b.x) && slices.Equal(k.y, b.y) && slices.Equal(k.colors, b.colors))
}

// Contours contains one-to-one vertex correspondences. An explicit false flag
// and an omitted flag must stay distinguishable on round trips.
type Contours struct {
	time   []float64
	points []*Path
	flags  []byte
}

var contourFlags = [...]string{"closed", "keepStart"}

// TakeContours takes ownership of the input columns on success. Flags use
// two presence bits followed by the corresponding value bits.
func TakeContours(ts []float64, paths []*Path, flags []byte) *Contours {
	if len(paths) != len(ts) || len(flags) != len(ts) || !clock(ts, 128) {
		return nil
	}
	for i, p := range paths {
		f := flags[i]
		if f&^15 != 0 || (f>>2)&^(f&3) != 0 || !p.UnitVertices() || f&4 != flags[0]&4 || i > 0 && (f&8 == 0 || p.Len() != paths[0].Len()) {
			return nil
		}
	}
	return &Contours{ts, paths, flags}
}

func PackContours(keys []any) *Contours {
	return ReadContours(len(keys), func(i int) map[string]any {
		row, _ := keys[i].(map[string]any)
		return row
	})
}

// ReadContours consumes one record at a time. The caller may reuse its
// map on each call to next. A nil record stops the probe.
func ReadContours(size int, next func(int) map[string]any) *Contours {
	if size < 2 || size > 128 {
		return nil
	}
	ts := make([]float64, size)
	points := make([]*Path, size)
	flags := make([]byte, size)
	for i := range size {
		row := next(i)
		t, ok := row["t"].(float64)
		p, packed := row["points"].(*Path)
		if !ok || !packed {
			return nil
		}
		ts[i], points[i] = t, p
		n := 2
		for j, name := range contourFlags {
			if v, present := row[name]; present {
				b, ok := v.(bool)
				if !ok {
					return nil
				}
				flags[i] |= 1 << j
				if b {
					flags[i] |= 4 << j
				}
				n++
			}
		}
		if len(row) != n {
			return nil
		}
	}
	return TakeContours(ts, points, flags)
}
func (*Contours) immutableTrack()      {}
func (k *Contours) Len() int           { return len(k.time) }
func (k *Contours) Time(i int) float64 { return k.time[i] }
func (k *Contours) Path(i int) *Path   { return k.points[i] }
func (k *Contours) Flags(i int) byte   { return k.flags[i] }
func (k *Contours) Closed() bool       { return k.flags[0]&4 != 0 }
func (k *Contours) Row(i int) map[string]any {
	m := map[string]any{"t": k.time[i], "points": k.points[i]}
	for j, name := range contourFlags {
		if k.flags[i]&(1<<j) != 0 {
			m[name] = k.flags[i]&(4<<j) != 0
		}
	}
	return m
}
func (k *Contours) JSONList() []any              { return materializeRows(k) }
func (k *Contours) MarshalJSON() ([]byte, error) { return json.Marshal(materializeRows(k)) }
func (k *Contours) EqualTrack(other Track) bool {
	b, ok := other.(*Contours)
	if !ok {
		return false
	}
	if k == b {
		return true
	}
	if !slices.Equal(k.time, b.time) || !slices.Equal(k.flags, b.flags) {
		return false
	}
	for i, p := range k.points {
		if !p.Equal(b.points[i]) {
			return false
		}
	}
	return true
}
