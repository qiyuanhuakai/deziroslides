package luahost

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"unicode/utf8"

	lua "github.com/yuchanns/moelua"
)

// The bridge accepts plain data only, with no reflection or metamethods.
// Back references along a path are cycles. Shared tables count against
// the output budget each time, as they do in the serialized result.
type bridge struct {
	ctx                     context.Context
	s                       *lua.State
	remaining, count, depth int
	parents                 map[lua.Value]bool
}

func (b *bridge) charge(n, d int) error {
	b.remaining -= n + 1
	b.count--
	if d > b.depth || b.count < 0 || b.remaining < 0 {
		return fault("budget_exceeded", "data depth, item or byte limit")
	}
	return b.ctx.Err()
}
func finite(v float64) bool { return !math.IsInf(v, 0) && !math.IsNaN(v) }
func (b *bridge) push(v any, d int) (lua.Value, error) {
	if err := b.charge(1, d); err != nil {
		return lua.Nil(), err
	}
	switch x := v.(type) {
	case nil:
		return lua.Nil(), nil
	case bool:
		return lua.Bool(x), nil
	case int:
		return b.number(float64(x))
	case int64:
		return b.number(float64(x))
	case float64:
		return b.number(x)
	case json.Number:
		if n, e := x.Float64(); e == nil {
			return b.number(n)
		}
	case string:
		if utf8.ValidString(x) {
			if err := b.charge(len(x), d); err != nil {
				return lua.Nil(), err
			}
			return b.s.TryString(x)
		}
	case []any:
		if len(x) > b.count {
			return lua.Nil(), fault("budget_exceeded", "array length")
		}
		t, err := b.s.TryNewTable(len(x), 0)
		if err != nil {
			return lua.Nil(), err
		}
		h := b.s.Pin(t.Value())
		defer h.Release()
		for i, z := range x {
			if z == nil {
				return lua.Nil(), fault("invalid_input", "null in array needs an explicit missing-value marker")
			}
			w, err := b.push(z, d+1)
			if err != nil {
				return lua.Nil(), err
			}
			if err = t.SetInt(int64(i+1), w); err != nil {
				return lua.Nil(), err
			}
		}
		return t.Value(), nil
	case map[string]any:
		if len(x) > b.count {
			return lua.Nil(), fault("budget_exceeded", "record length")
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			if !utf8.ValidString(k) {
				return lua.Nil(), fault("invalid_input", "invalid UTF-8 key")
			}
			if err := b.charge(len(k), d); err != nil {
				return lua.Nil(), err
			}
			keys = append(keys, k)
		}
		slices.Sort(keys)
		t, err := b.s.TryNewTable(0, len(keys))
		if err != nil {
			return lua.Nil(), err
		}
		h := b.s.Pin(t.Value())
		defer h.Release()
		for _, k := range keys {
			w, err := b.push(x[k], d+1)
			if err != nil {
				return lua.Nil(), err
			}
			if err = t.SetString(k, w); err != nil {
				return lua.Nil(), err
			}
		}
		return t.Value(), nil
	}
	return lua.Nil(), fault("invalid_input", "expected UTF-8 strings, finite numbers, booleans, arrays or records")
}
func (b *bridge) number(x float64) (lua.Value, error) {
	if !finite(x) || math.Abs(x) > 9007199254740991 {
		return lua.Nil(), fault("invalid_input", "number outside portable range")
	}
	if math.Trunc(x) == x {
		return lua.Int(int64(x)), nil
	}
	return lua.Float(x), nil
}

func (b *bridge) pull(v lua.Value, d int) (any, error) {
	if e := b.charge(1, d); e != nil {
		return nil, e
	}
	switch {
	case v.IsNil():
		return nil, nil
	case v.IsBool():
		return v.IsTrue(), nil
	case v.IsFloat():
		if finite(v.Float()) {
			return v.Float(), nil
		}
	case v.IsInt():
		if x := v.Int(); x >= -9007199254740991 && x <= 9007199254740991 {
			return float64(x), nil
		}
	case v.IsString():
		x, _ := b.s.ToString(v)
		if utf8.ValidString(x) {
			if e := b.charge(len(x), d); e != nil {
				return nil, e
			}
			return x, nil
		}
	case v.IsTable():
		t := b.s.TableOf(v)
		if t.Metatable() != nil || b.parents[v] {
			return nil, fault("invalid_output", "cyclic table or metatable")
		}
		b.parents[v] = true
		defer delete(b.parents, v)
		var obj map[string]any
		seq := 0
		err := t.ForEach(func(k, value lua.Value) error {
			if k.IsInt() && k.Int() >= 1 && obj == nil {
				seq++
				if seq > b.count {
					return fault("budget_exceeded", "array size")
				}
				return b.ctx.Err()
			}
			if seq != 0 || !k.IsString() {
				return fault("invalid_output", "use only string keys or a dense array")
			}
			name, _ := b.s.ToString(k)
			if !utf8.ValidString(name) {
				return fault("invalid_output", "invalid key")
			}
			if err := b.charge(len(name), d); err != nil {
				return err
			}
			if obj == nil {
				obj = make(map[string]any)
			}
			v, e := b.pull(value, d+1)
			if e == nil {
				obj[name] = v
			}
			return e
		})
		if err != nil {
			return nil, err
		}
		if seq > 0 {
			a := make([]any, 0, min(seq, 1024))
			for i := 1; i <= seq; i++ {
				val := t.GetInt(int64(i))
				if val.IsNil() {
					return nil, fault("invalid_output", "sparse output array")
				}
				z, err := b.pull(val, d+1)
				if err != nil {
					return nil, err
				}
				a = append(a, z)
			}
			return a, nil
		}
		if obj == nil {
			obj = map[string]any{}
		}
		return obj, nil
	}
	return nil, fault("invalid_output", "expected portable data, got "+v.TypeName())
}
