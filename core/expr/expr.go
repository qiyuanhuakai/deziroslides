// Package expr evaluates the same bounded JSON expressions in batch authoring,
// portable scenes and native and browser playback. It has no IO callbacks.
package expr

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Context is a read-only snapshot. A binding cannot execute an arbitrary
// method, read global state or look up anything outside these resolvers.
type Context struct {
	Vars, Shared, Input, Tables, Clock Object
	MemberIndex                        any
	Field                              func(id, property, read string) any
	Point                              func(id, coordinate string) (float64, error)
	Ref                                func(key string) (any, error)
	Budget                             *int
	Phases                             *[]float64
}

func TooLong(s string) bool {
	if len(s) <= 65536 {
		return false
	}
	count := 0
	for _, r := range s {
		count += utf16.RuneLen(r)
		if count > 65536 {
			return true
		}
	}
	return false
}
func Checked(v any) (any, error) {
	switch x := v.(type) {
	case bool:
		return v, nil
	case int:
		return float64(x), nil
	case float64:
		if finite(x) {
			return v, nil
		}
	case string:
		if !TooLong(x) {
			return v, nil
		}
	case []any:
		if len(x) <= 4096 {
			for _, s := range x {
				if _, ok := s.(string); !ok {
					return nil, errors.New("INVALID_VALUE")
				}
			}
			return v, nil
		}
	case error:
		return nil, x
	case nil:
		return nil, errors.New("MISSING_VALUE")
	}
	return nil, errors.New("INVALID_VALUE")
}

func ValueFor(def Object, v any) (any, error) {
	if def == nil {
		return nil, errors.New("DANGLING_VARIABLE")
	}
	v, err := Checked(v)
	if err != nil {
		return nil, err
	}
	switch val := v.(type) {
	case float64:
		if def["type"] == "number" {
			return val, nil
		}
	case bool:
		if def["type"] == "boolean" {
			return val, nil
		}
	case string:
		if def["type"] == "string" || def["type"] == "enum" && slices.Contains(list(def["options"]), v) {
			return val, nil
		}
	case []any:
		if def["type"] == "ids" {
			unique := make([]any, 0, len(val))
			seen := map[string]bool{}
			for _, v := range val {
				if !seen[str(v)] {
					seen[str(v)] = true
					unique = append(unique, v)
				}
			}
			return unique, nil
		}
	}
	return nil, errors.New("VARIABLE_TYPE")
}
func Initial(def Object) (any, error) {
	v := or(def["initial"], def["default"])
	if v == nil {
		switch def["type"] {
		case "number":
			v = 0.
		case "boolean":
			v = false
		case "ids":
			v = []any{}
		case "enum":
			v = entry(list(def["options"]), 0)
		default:
			v = ""
		}
	}
	return ValueFor(def, v)
}

type pair [2]float64
type expression struct {
	// Curve probes supply x and t as one local value. A nested point
	// evaluation can have a different coordinate in the same context.
	coordinate any
	ctx        Context
	left       int
	err        error
}

func Evaluate(expr any, ctx Context) (any, error) {
	return EvaluateAt(expr, ctx, nil)
}

func EvaluateAt(expr any, ctx Context, coordinate any) (any, error) {
	e := expression{ctx: ctx, left: 2048, coordinate: coordinate}
	v := e.scalar(e.read(expr, 0).value())
	if e.err != nil {
		return nil, e.err
	}
	return v, nil
}
func (e *expression) fail(reason string) any {
	if e.err == nil {
		e.err = errors.New(reason)
	}
	return nil
}
func (e *expression) check(v any) any {
	if e.err != nil {
		return nil
	}
	x, err := Checked(v)
	e.err = err
	return x
}
func (e *expression) scalar(v any) any {
	if _, ok := v.(pair); ok {
		return e.fail("INVALID_NUMBER")
	}
	return v
}
func (e *expression) numeric(v any) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if n, err := strconv.ParseFloat(s, 64); err == nil && finite(n) && !strings.ContainsAny(s, "_pP") {
			return n
		}
		if len(s) > 2 && s[0] == '0' && strings.ContainsRune("xXoObB", rune(s[1])) && !strings.Contains(s, "_") {
			if n, err := strconv.ParseUint(s, 0, 64); err == nil {
				return float64(n)
			}
		}
	}
	e.fail("INVALID_NUMBER")
	return 0
}
func (e *expression) lookup(x Object) any {
	c := e.ctx
	var v any
	switch {
	case has(x, "var"):
		id := str(x["var"])
		v = or(c.Vars[id], c.Shared[id])
	case has(x, "ref"):
		if c.Ref != nil {
			v, e.err = c.Ref(str(x["ref"]))
		}
	case has(x, "time"):
		v = c.Clock[str(x["time"])]
	case has(x, "memberIndex"):
		v = c.MemberIndex
	case has(x, "field"):
		if c.Field != nil {
			v = c.Field(str(x["targetId"]), str(x["field"]), str(or(x["read"], "base")))
		}
	case has(x, "pointId"):
		if c.Point != nil {
			v, e.err = c.Point(str(x["pointId"]), str(x["coordinate"]))
		}
	case has(x, "input"):
		key := str(x["input"])
		if e.coordinate != nil && (key == "x" || key == "t") {
			v = e.coordinate
		} else {
			v = c.Input[key]
		}
	case has(x, "datasetId"):
		table := obj(c.Tables[str(x["datasetId"])])
		v = obj(find(table, "rows", str(x["rowId"]))["values"])[str(x["columnId"])]
	case has(x, "literal"):
		v = x["literal"]
	default:
		return e.fail("INVALID_EXPRESSION")
	}
	return e.check(v)
}
func Same(a, b any) bool {
	x, ok := a.([]any)
	y, ok2 := b.([]any)
	if ok || ok2 {
		if !ok || !ok2 || len(x) != len(y) {
			return false
		}
		present := make(map[string]bool, len(y))
		for _, v := range y {
			present[str(v)] = true
		}
		for _, v := range x {
			if !present[str(v)] {
				return false
			}
		}
		return true
	}
	return a == b
}

// Keep computed numbers on the stack between arithmetic operators.
// Literals and lookups already carry their interface value. Only
// consumers that need one (such as concat) box an intermediate result.
type expressionResult struct {
	number  float64
	raw     any
	numeric bool
}

func (r expressionResult) value() any {
	if r.numeric {
		return r.number
	}
	return r.raw
}
func (e *expression) result(x float64) expressionResult {
	if !finite(x) {
		e.fail("INVALID_VALUE")
		return expressionResult{}
	}
	return expressionResult{number: x, numeric: true}
}
func (e *expression) read(v any, depth int) expressionResult {
	if e.err != nil {
		return expressionResult{}
	}
	e.left--
	if e.left < 0 || depth > 48 {
		return expressionResult{raw: e.fail("EXPRESSION_LIMIT")}
	}
	if b := e.ctx.Budget; b != nil {
		*b--
		if *b < 0 {
			return expressionResult{raw: e.fail("EXPRESSION_LIMIT")}
		}
	}
	x, ok := v.(Object)
	if !ok {
		return expressionResult{raw: e.check(v)}
	}
	op := str(x["op"])
	if op == "" {
		return expressionResult{raw: e.lookup(x)}
	}
	args := list(x["args"])
	if args == nil && has(x, "var") {
		args = []any{Object{"var": x["var"]}, x["value"]}
	}
	read := func(index int) any { return e.read(entry(args, index), depth+1).value() }
	scalar := func(index int) any { return e.scalar(read(index)) }
	n := func(index int) float64 {
		r := e.read(entry(args, index), depth+1)
		if r.numeric {
			return r.number
		}
		return e.numeric(e.scalar(r.raw))
	}
	vector := func(index int) pair {
		p, ok := read(index).(pair)
		if !ok {
			e.fail("INVALID_VECTOR")
		}
		return p
	}
	makePair := func(x, y float64) expressionResult {
		if !finite(x) || !finite(y) {
			return expressionResult{raw: e.fail("INVALID_VECTOR")}
		}
		return expressionResult{raw: pair{x, y}}
	}
	switch op {
	case "vec":
		return makePair(n(0), n(1))
	case "vadd", "vsub", "dot":
		a, b := vector(0), vector(1)
		if op == "dot" {
			return e.result(a[0]*b[0] + a[1]*b[1])
		}
		if op == "vsub" {
			b[0], b[1] = -b[0], -b[1]
		}
		return makePair(a[0]+b[0], a[1]+b[1])
	case "vscale":
		a, b := vector(0), n(1)
		return makePair(a[0]*b, a[1]*b)
	case "vx":
		return e.result(vector(0)[0])
	case "vy":
		return e.result(vector(0)[1])
	case "norm":
		p := vector(0)
		return e.result(math.Hypot(p[0], p[1]))
	case "sinRad", "cosRad", "tanRad", "sinDeg", "cosDeg", "tanDeg":
		theta := n(0)
		if strings.HasSuffix(op, "Deg") {
			theta *= math.Pi / 180
		}
		if phases := e.ctx.Phases; phases != nil {
			*phases = append(*phases, theta)
		}
		if op[:3] == "sin" {
			return e.result(math.Sin(theta))
		}
		if op[:3] == "cos" {
			return e.result(math.Cos(theta))
		}
		if math.Abs(math.Cos(theta)) < 1e-14 {
			return expressionResult{raw: e.fail("UNDEFINED_POINT")}
		}
		return e.result(math.Tan(theta))
	case "sqrt":
		return e.result(math.Sqrt(n(0)))
	case "abs":
		return e.result(math.Abs(n(0)))
	case "log":
		return e.result(math.Log(n(0)))
	case "exp":
		return e.result(math.Exp(n(0)))
	case "pow":
		return e.result(math.Pow(n(0), n(1)))
	case "atan2Rad":
		return e.result(math.Atan2(n(0), n(1)))
	case "eq", "ne":
		return expressionResult{raw: Same(scalar(0), scalar(1)) == (op == "eq")}
	case "gt":
		return expressionResult{raw: n(0) > n(1)}
	case "lt":
		return expressionResult{raw: n(0) < n(1)}
	case "gte":
		return expressionResult{raw: n(0) >= n(1)}
	case "lte":
		return expressionResult{raw: n(0) <= n(1)}
	case "not":
		return expressionResult{raw: !Truth(scalar(0))}
	case "and", "or":
		or := op == "or"
		for i := range args {
			if Truth(read(i)) == or || e.err != nil {
				return expressionResult{raw: or}
			}
		}
		return expressionResult{raw: !or}
	case "if":
		if Truth(scalar(0)) {
			return e.read(entry(args, 1), depth+1)
		}
		return e.read(entry(args, 2), depth+1)
	case "add":
		return e.result(n(0) + n(1))
	case "sub":
		return e.result(n(0) - n(1))
	case "mul":
		return e.result(n(0) * n(1))
	case "div":
		d := n(1)
		if d == 0 {
			return expressionResult{raw: e.fail("DIVIDE_BY_ZERO")}
		}
		return e.result(n(0) / d)
	case "min":
		return e.result(math.Min(n(0), n(1)))
	case "max":
		return e.result(math.Max(n(0), n(1)))
	case "contains":
		a, b := list(scalar(0)), scalar(1)
		s, ok := b.(string)
		return expressionResult{raw: ok && slices.Contains(a, any(s))}
	case "count":
		if a, ok := scalar(0).([]any); ok {
			return e.result(float64(len(a)))
		}
		return expressionResult{raw: e.fail("INVALID_VALUE")}
	case "concat":
		var sb strings.Builder
		for i := range args {
			s := Text(read(i))
			if sb.Len()+len(s) > 4*65536 || e.err != nil {
				return expressionResult{raw: e.fail("EXPRESSION_LIMIT")}
			}
			sb.WriteString(s)
		}
		if TooLong(sb.String()) {
			return expressionResult{raw: e.fail("EXPRESSION_LIMIT")}
		}
		return expressionResult{raw: sb.String()}
	default:
		return expressionResult{raw: e.fail("INVALID_OPERATOR")}
	}
}

func BindingKey(b Object) string {
	key := str(b["targetId"]) + "." + str(b["property"])
	if b["property"] == "data" {
		key += "." + str(b["rowId"]) + "." + str(b["columnId"])
	}
	return key
}
func BindingFallback(property string) any {
	switch property {
	case "visible":
		return false
	case "text", "content", "target":
		return ""
	case "style.strokeWidth", "style.fontSize", "style.radius":
		return 0.
	}
	if strings.HasPrefix(property, "style.") {
		return "#333333"
	}
	return 0.
}

// ResolveBindings evaluates dependencies on demand, memoizes both successful
// results and fallbacks, and reports issues in document order.
func ResolveBindings(scene Object, ctx Context, issues *[]string) Object {
	rules := map[string]Object{}
	bindings := list(scene["bindings"])
	for _, v := range bindings {
		b := obj(v)
		rules[BindingKey(b)] = b
	}
	out := Object{}
	active := map[string]bool{}
	var ref func(string) (any, error)
	ref = func(key string) (any, error) {
		if val, ok := out[key]; ok {
			return val, nil
		}
		if active[key] || len(active) >= 128 {
			return nil, errors.New("BINDING_CYCLE")
		}
		b := rules[key]
		if b == nil {
			return nil, errors.New("MISSING_VALUE")
		}
		active[key] = true
		local := ctx
		local.Ref = ref
		local.MemberIndex = or(b["memberIndex"], or(ctx.MemberIndex, 0))
		local.Field = func(id, prop, read string) any {
			if k := id + "." + prop; read == "final" && rules[k] != nil {
				v, err := ref(k)
				if err != nil {
					return err
				}
				return v
			}
			if ctx.Field != nil {
				return ctx.Field(id, prop, read)
			}
			return nil
		}
		value, err := Evaluate(b["expr"], local)
		if err != nil {
			*issues = append(*issues, err.Error()+" "+key)
			value, err = Checked(or(b["fallback"], BindingFallback(str(b["property"]))))
		}
		delete(active, key)
		out[key] = value
		return value, err
	}
	for _, v := range bindings {
		ref(BindingKey(obj(v)))
	}
	return out
}

// Numeric applies the playback expression language's explicit numeric coercion.
func Numeric(value any) (float64, error) { e := expression{}; x := e.numeric(value); return x, e.err }
