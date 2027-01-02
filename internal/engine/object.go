// Package engine evaluates immutable DZS playback plans. It has no desktop,
// DOM, interpreter, file system or wall clock dependency at evaluation time.
package engine

import (
	"math"

	"github.com/qiyuanhuakai/deziroslides/core/expr"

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
func truth(v any) bool                            { return expr.Truth(v) }
func numberText(v float64) string                 { return expr.NumberText(v) }
func text(v any) string                           { return expr.Text(v) }
