package store

import (
	"math"
	"slices"
	"strings"
)

// Compile scalar rules once per rebuild. The same parser is used for the
// numeric bindings in diagrams. There is no runtime code evaluation.
type ruleFn func(map[string]float64) float64

func ruleFormula(s string, args map[string]float64, budget *int) (ruleFn, error) {
	if len(s) > 1024 || strings.HasPrefix(strings.TrimSpace(s), "{") {
		return nil, issue("INVALID_EXPRESSION", "/rule")
	}
	tree, err := ParseMathField(s)
	if err != nil {
		return nil, issue("INVALID_EXPRESSION", "/rule")
	}
	var emit func(any, int) ruleFn
	emit = func(v any, depth int) ruleFn {
		*budget--
		if depth > 24 || *budget < 0 {
			return nil
		}
		switch n := v.(type) {
		case float64:
			return func(map[string]float64) float64 { return n }
		case bool:
			return func(map[string]float64) float64 { return ruleBool(n) }
		}
		o := Obj(v)
		key := Str(o["input"])
		if key == "" {
			key = Str(o["var"])
		}
		if o["memberIndex"] == true {
			key = "i"
		}
		if _, ok := args[key]; key != "" && ok {
			return func(env map[string]float64) float64 { return env[key] }
		}
		op := Str(o["op"])
		var arity int
		switch {
		case slices.Contains(strings.Fields("abs sqrt log exp sinRad sinDeg cosRad cosDeg tanRad tanDeg not"), op):
			arity = 1
		case slices.Contains(strings.Fields("add sub mul div pow min max lt lte gt gte eq ne and or atan2Rad"), op):
			arity = 2
		case op == "if":
			arity = 3
		default:
			return nil
		}
		children := List(o["args"])
		if len(children) != arity {
			return nil
		}
		var fs [3]ruleFn
		for i, x := range children {
			fs[i] = emit(x, depth+1)
			if fs[i] == nil {
				return nil
			}
		}
		return func(env map[string]float64) float64 {
			a := fs[0](env)
			if !finiteParam(a) {
				return math.NaN()
			}
			switch op {
			case "abs":
				return math.Abs(a)
			case "sqrt":
				return math.Sqrt(a)
			case "exp":
				return math.Exp(a)
			case "log":
				return math.Log(a)
			case "sinRad":
				return math.Sin(a)
			case "sinDeg":
				return math.Sin(a * math.Pi / 180)
			case "cosRad":
				return math.Cos(a)
			case "cosDeg":
				return math.Cos(a * math.Pi / 180)
			case "tanRad":
				return math.Tan(a)
			case "tanDeg":
				return math.Tan(a * math.Pi / 180)
			case "not":
				return ruleBool(a == 0)
			case "if":
				if a != 0 {
					return fs[1](env)
				}
				return fs[2](env)
			case "and":
				if a == 0 {
					return 0
				}
			case "or":
				if a != 0 {
					return 1
				}
			}
			b := fs[1](env)
			if !finiteParam(b) {
				return math.NaN()
			}
			switch op {
			case "add":
				return a + b
			case "sub":
				return a - b
			case "mul":
				return a * b
			case "div":
				return a / b
			case "pow":
				return math.Pow(a, b)
			case "min":
				return min(a, b)
			case "max":
				return max(a, b)
			case "atan2Rad":
				return math.Atan2(a, b)
			case "lt":
				return ruleBool(a < b)
			case "lte":
				return ruleBool(a <= b)
			case "gt":
				return ruleBool(a > b)
			case "gte":
				return ruleBool(a >= b)
			case "eq":
				return ruleBool(a == b)
			case "ne":
				return ruleBool(a != b)
			case "and", "or":
				return ruleBool(b != 0)
			}
			return math.NaN()
		}
	}
	fn := emit(tree, 0)
	if fn == nil {
		return nil, issue("INVALID_EXPRESSION", "/rule")
	}
	return fn, nil
}

func ruleBool(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
