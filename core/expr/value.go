package expr

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

type Object = map[string]any

func obj(v any) Object            { x, _ := v.(Object); return x }
func str(v any) string            { x, _ := v.(string); return x }
func has(a Object, k string) bool { _, ok := a[k]; return ok }
func list(v any) []any {
	switch a := v.(type) {
	case []any:
		return a
	case interface{ JSONList() []any }:
		return a.JSONList()
	case []int, []float32, []float64, []Object, []string:
		b, err := json.Marshal(v)
		var out []any
		if err == nil && json.Unmarshal(b, &out) == nil {
			return out
		}
	}
	return nil
}
func find(d Object, name, id string) Object {
	for _, v := range list(d[name]) {
		if obj(v)["id"] == id {
			return obj(v)
		}
	}
	return nil
}
func or(a, b any) any {
	if a == nil {
		return b
	}
	return a
}
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func entry(a []any, i int) any {
	if i >= 0 && i < len(a) {
		return a[i]
	}
	return nil
}
func Truth(v any) bool {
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
func NumberText(v float64) string {
	if v == 0 {
		return "0"
	}
	if a := math.Abs(v); a < 1e-6 || a >= 1e21 {
		return strings.Replace(strconv.FormatFloat(v, 'e', -1, 64), "e-0", "e-", 1)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
func Text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return NumberText(x)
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
			b.WriteString(Text(y))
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
