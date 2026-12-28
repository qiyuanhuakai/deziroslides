package store

import (
	"math"
	"strings"
)

// Only expose leaves that the original action already writes. In particular,
// a text change must not add a new style override or take ownership of a
// position written by a coincident action. Keep IDs and timing immutable.
func OperationValues(op O) O {
	var from O
	switch op["action"] {
	case "create":
		from = Obj(op["element"])
	case "update":
		from = Obj(op["set"])
	case "camera":
		from = Obj(op["to"])
	case "show", "hide":
		return O{"visible": op["action"] == "show"}
	default:
		return nil
	}
	values := O{}
	for k, v := range fields(from) {
		switch k {
		case "content", "text", "label", "visible", "opacity", "x", "y", "z", "w", "h", "rotateX", "rotateY", "rotateZ", "scale", "zoom", "perspective", "roll", "tiltX", "tiltY",
			"style.fontFamily", "style.fontSize", "style.fontWeight", "style.color", "style.bg", "style.stroke", "style.strokeWidth", "style.bold", "style.italic", "style.underline", "style.lineHeight", "style.align", "style.textAlign", "style.border":
			if compatibleOperationValue(v, v) {
				values[k] = v
			}
		}
	}
	return values
}
func compatibleOperationValue(before, after any) bool {
	switch before.(type) {
	case string:
		_, ok := after.(string)
		return ok
	case bool:
		_, ok := after.(bool)
		return ok
	case float64, int:
		n := Num(after, math.NaN())
		return !math.IsNaN(n) && !math.IsInf(n, 0)
	}
	return false
}

func patchOperationValues(op, patch O) error {
	invalid := func() error { return issue("INVALID_COMMAND", "/edit_timeline/patch", Str(op["op_id"])) }
	if len(patch) == 0 {
		return invalid()
	}
	before := OperationValues(op)
	for k, v := range patch {
		if k == "style" {
			style := Obj(v)
			if len(style) == 0 {
				return invalid()
			}
			for name, field := range style {
				if !compatibleOperationValue(before["style."+name], field) {
					return invalid()
				}
			}
			continue
		}
		if strings.Contains(k, ".") || !compatibleOperationValue(before[k], v) {
			return invalid()
		}
	}
	switch op["action"] {
	case "show", "hide":
		op["action"] = "hide"
		if patch["visible"] == true {
			op["action"] = "show"
		}
	case "camera":
		Apply(Obj(op["to"]), patch)
	case "update":
		Apply(Obj(op["set"]), patch)
	case "create":
		Apply(Obj(op["element"]), patch)
	default:
		return invalid()
	}
	return nil
}
