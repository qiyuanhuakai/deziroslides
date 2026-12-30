// Package engine evaluates immutable DZS playback plans. It has no desktop,
// DOM, interpreter, file system or wall clock dependency at evaluation time.
package engine

import (
	"math"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type Object = map[string]any
type Plan = store.Plan
type State = store.State

func obj(v any) Object { return store.Obj(v) }
func list(v any) []any {
	switch v.(type) {
	case []string, []float64, []float32, []int, []Object:
		converted, _ := normalize(v)
		return store.List(converted)
	}
	return store.List(v)
}
func str(v any) string               { return store.Str(v) }
func num(v any, def float64) float64 { return store.Num(v, def) }
func has(v Object, k string) bool    { return store.Has(v, k) }
func or(a, b any) any {
	if a == nil {
		return b
	}
	return a
}
func finite(x float64) bool         { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func number(x any) bool             { return finite(num(x, math.NaN())) }
func clamp(x, a, b float64) float64 { return min(b, max(a, x)) }
func entry(a []any, i int) any {
	if i >= 0 && i < len(a) {
		return a[i]
	}
	return nil
}
func copyObj(v Object) Object                     { return store.Copy(v) }
func find(v Object, collection, id string) Object { return store.Find(v, collection, id) }
func truth(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int:
		return x != 0
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}
func numberText(v float64) string {
	if v == 0 {
		return "0"
	}
	if a := math.Abs(v); a < 1e-6 || a >= 1e21 {
		return strings.Replace(strconv.FormatFloat(v, 'e', -1, 64), "e-0", "e-", 1)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return numberText(x)
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case []any:
		var b strings.Builder
		for i, y := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(text(y))
			if b.Len() > 262144 {
				break
			}
		}
		return b.String()
	case nil:
		return ""
	}
	return "[object Object]"
}
