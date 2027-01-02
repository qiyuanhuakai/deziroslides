package core

import "github.com/qiyuanhuakai/deziroslides/core/expr"

func typeExpression(vars map[string]Schema, v any, depth int) (string, error) {
	if k := scalar(v); k != "" {
		return k, nil
	}
	if depth > 24 {
		return "", invalid("expr", "too many nested expressions")
	}
	obj, _ := v.(Object)
	if len(obj) == 1 {
		if id, ok := obj["var"].(string); ok && vars[id].Type != "" {
			return vars[id].Type, nil
		}
		if id, ok := obj["time"].(string); ok && (id == "step" || id == "progress" || id == "event") {
			return "number", nil
		}
		if k := scalar(obj["literal"]); k != "" {
			return k, nil
		}
	}
	args, _ := obj["args"].([]any)
	op, _ := obj["op"].(string)
	if len(obj) == 2 && len(args) > 0 && len(args) <= 64 {
		types := make([]string, len(args))
		for i, x := range args {
			k, err := typeExpression(vars, x, depth+1)
			if err != nil {
				return "", err
			}
			types[i] = k
		}
		if k := expr.ResultType(op, types); k != "" {
			return k, nil
		}
	}
	return "", invalid("expr", "unsupported expression or unknown public control")
}
