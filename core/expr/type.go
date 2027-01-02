package expr

// ResultType checks all branches before a portable expression is used.
// A missing type means this scalar operation or signature is not allowed.
func ResultType(op string, types []string) string {
	numeric := func(k string) bool { return k == "number" || k == "integer" }
	equivalent := func(a, b string) bool { return a == b || numeric(a) && numeric(b) }
	if len(types) == 0 {
		return ""
	}
	sig := func(args ...string) bool {
		if len(args) != len(types) {
			return false
		}
		for i, expect := range args {
			if !equivalent(expect, types[i]) {
				return false
			}
		}
		return true
	}
	switch op {
	case "add", "sub", "div", "mul", "min", "max", "pow", "atan2Rad":
		if sig("number", "number") {
			return "number"
		}
	case "abs", "log", "exp", "sqrt", "cosRad", "sinRad", "tanRad", "sinDeg", "cosDeg", "tanDeg":
		if sig("number") {
			return "number"
		}
	case "gt", "lt", "lte", "gte":
		if sig("number", "number") {
			return "boolean"
		}
	case "eq", "ne":
		if len(types) == 2 && equivalent(types[0], types[1]) {
			return "boolean"
		}
	case "and", "or":
		if sig("boolean", "boolean") {
			return "boolean"
		}
	case "not":
		if sig("boolean") {
			return "boolean"
		}
	case "if":
		if len(types) == 3 && types[0] == "boolean" && equivalent(types[1], types[2]) {
			if numeric(types[1]) && types[1] != types[2] {
				return "number"
			}
			return types[1]
		}
	case "concat":
		return "string"
	}
	return ""
}
