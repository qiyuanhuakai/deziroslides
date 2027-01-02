package engine

import (
	"encoding/json"
	"maps"
	"reflect"

	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
)

// Options accepts typed values supplied by Go clients (such as []string,
// []Object and float32 geometry) in addition to ordinary decoded JSON.
// Reuse immutable subtrees, especially live exploration state on each frame.
func Options(opts Object) Object {
	normalized, _ := normalize(opts)
	return obj(normalized)
}
func normalize(v any) (any, bool) {
	switch x := v.(type) {
	case nil, string, bool, float64, *reactive.Layer:
		return v, false
	case int:
		return float64(x), true
	case float32:
		return float64(x), true
	case Object:
		out := x
		changed := false
		for k, item := range x {
			if a, ok := normalize(item); ok {
				if !changed {
					out = maps.Clone(x)
					changed = true
				}
				out[k] = a
			}
		}
		return out, changed
	case []any:
		out := x
		changed := false
		for i, item := range x {
			if a, ok := normalize(item); ok {
				if !changed {
					out = append([]any{}, x...)
					changed = true
				}
				out[i] = a
			}
		}
		return out, changed
	case interface{ JSONList() []any }:
		return v, false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Slice:
		a := make([]any, rv.Len())
		for i := range a {
			a[i], _ = normalize(rv.Index(i).Interface())
		}
		return a, true
	case reflect.Map:
		if rv.Type().Key().Kind() == reflect.String {
			out := make(Object, rv.Len())
			it := rv.MapRange()
			for it.Next() {
				out[it.Key().String()], _ = normalize(it.Value().Interface())
			}
			return out, true
		}
	}
	// Only for externally supplied option structs with JSON field names.
	var a any
	if b, err := json.Marshal(v); err == nil && json.Unmarshal(b, &a) == nil {
		return a, true
	}
	return v, false
}
