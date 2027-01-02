package store

import (
	"reflect"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// Documents are acyclic JSON trees. Comparing their common types directly
// avoids a reflection visited set and key/value boxing for every field.
// Keep strict type and nil equality for schema and compilation reuse.
func sameJSON(a, b any) bool {
	switch x := a.(type) {
	case O:
		y, ok := b.(O)
		if !ok || len(x) != len(y) || (x == nil) != (y == nil) {
			return false
		}
		if sameMap(x, y) {
			return true
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !sameJSON(v, w) {
				return false
			}
		}
		return true
	case trajectory.Track:
		if y, ok := b.(trajectory.Track); ok {
			return x.EqualTrack(y)
		}
		rows, ok := b.([]any)
		if !ok || x.Len() != len(rows) {
			return false
		}
		for i, row := range rows {
			if !sameJSON(x.Row(i), row) {
				return false
			}
		}
		return true
	case []any:
		if packed, ok := b.(trajectory.Track); ok {
			return sameJSON(packed, x)
		}
		if packed, ok := b.(*trajectory.Path); ok {
			return packed.EqualRows(x)
		}
		y, ok := b.([]any)
		if !ok || len(x) != len(y) || (x == nil) != (y == nil) {
			return false
		}
		if len(x) == 0 || &x[0] == &y[0] {
			return true
		}
		for i, v := range x {
			if !sameJSON(v, y[i]) {
				return false
			}
		}
		return true
	case float64, int, bool, string, nil, *dzs.Blob:
		return a == b
	case *trajectory.Path:
		if rows, ok := b.([]any); ok {
			return x.EqualRows(rows)
		}
		y, ok := b.(*trajectory.Path)
		return ok && x.Equal(y)
	default:
		return reflect.DeepEqual(a, b)
	}
}

func sameMap(a, b O) bool { return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer() }

func sameBase(a, b State) bool {
	if len(a.Elements) != len(b.Elements) || !sameJSON(a.Camera, b.Camera) || !reflect.DeepEqual(a.Order, b.Order) {
		return false
	}
	for id, item := range a.Elements {
		if other, ok := b.Elements[id]; !ok || !sameJSON(item, other) {
			return false
		}
	}
	return true
}
