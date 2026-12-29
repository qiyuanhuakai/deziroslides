package store

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

func scalarValue(v any) bool {
	switch t := v.(type) {
	case string:
		return len(t) <= 65536
	case float64:
		return !math.IsNaN(t) && !math.IsInf(t, 0)
	case int, bool:
		return true
	case []any:
		if len(t) > 4096 {
			return false
		}
		for _, item := range t {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}
func checkValue(def O, v any) bool {
	if !scalarValue(v) {
		return false
	}
	switch def["type"] {
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "number":
		return !math.IsNaN(Num(v, math.NaN()))
	case "string":
		_, ok := v.(string)
		return ok
	case "ids":
		return List(v) != nil
	case "enum":
		return slices.Contains(List(def["options"]), v)
	}
	return false
}
func checkVariable(def O, where string) error {
	id := Str(def["id"])
	if id == "__proto__" || !slices.Contains([]string{"number", "boolean", "enum", "string", "ids"}, Str(def["type"])) {
		return issue("VARIABLE_TYPE", where+"/type", id)
	}
	if def["type"] == "enum" {
		keys := map[string]bool{}
		for _, v := range List(def["options"]) {
			text, ok := v.(string)
			if !ok || keys[text] {
				return issue("INVALID_ENUM", where+"/options", id)
			}
			keys[text] = true
		}
		if len(keys) == 0 {
			return issue("INVALID_ENUM", where+"/options", id)
		}
	}
	for _, k := range []string{"initial", "default"} {
		if Has(def, k) && !checkValue(def, def[k]) {
			return issue("VARIABLE_TYPE", where+"/"+k, id)
		}
	}
	return nil
}

type expressions struct {
	book      *Book
	scene     O
	vars      map[string]O
	keys      map[string]bool
	remaining int
	diagram   bool
}

func bindingKey(o O) string {
	k := Str(o["targetId"]) + "." + Str(o["property"])
	if o["property"] == "data" {
		k += "." + Str(o["rowId"]) + "." + Str(o["columnId"])
	}
	return k
}
func (b *Book) rules(scene O, where string) (*expressions, error) {
	rules := &expressions{book: b, scene: scene, vars: map[string]O{}, keys: map[string]bool{}}
	for id, v := range b.Collections["variables"] {
		rules.vars[id] = v
	}
	for i, v := range List(scene["variables"]) {
		d := Obj(v)
		id := Str(d["id"])
		path := fmt.Sprintf("%s/variables/%d", where, i)
		if rules.vars[id] != nil {
			return nil, issue("DUPLICATE_ID", path, id)
		}
		if err := checkVariable(d, path); err != nil {
			return nil, err
		}
		rules.vars[id] = d
	}
	for _, v := range List(scene["bindings"]) {
		o := Obj(v)
		rules.keys[bindingKey(o)] = true
	}
	return rules, nil
}
func (r *expressions) expr(value any, path string, depth int) error {
	if depth == 0 {
		r.remaining = 2048
	}
	r.remaining--
	if depth > 48 || r.remaining < 0 {
		return issue("EXPRESSION_LIMIT", path)
	}
	if scalarValue(value) {
		return nil
	}
	o := Obj(value)
	if o == nil {
		return issue("INVALID_EXPRESSION", path)
	}
	if Has(o, "var") && r.vars[Str(o["var"])] == nil {
		return issue("DANGLING_VARIABLE", path+"/var", Str(o["var"]))
	}
	if Has(o, "op") {
		op := Str(o["op"])
		args := List(o["args"])
		if args == nil && Has(o, "var") {
			args = []any{O{"var": o["var"]}, o["value"]}
		}
		lo, hi := 2, 2
		switch op {
		case "eq", "ne", "lt", "gt", "gte", "lte", "add", "sub", "mul", "div", "min", "max", "contains":
		case "vec", "dot", "vadd", "vsub", "vscale", "pow", "atan2Rad":
		case "not", "count", "sinRad", "cosRad", "tanRad", "sinDeg", "cosDeg", "tanDeg", "sqrt", "abs", "log", "exp", "vx", "vy", "norm":
			lo, hi = 1, 1
		case "if":
			lo, hi = 3, 3
		case "and", "or", "concat":
			lo, hi = 1, 64
		default:
			return issue("INVALID_OPERATOR", path+"/op", op)
		}
		if len(args) < lo || len(args) > hi {
			return issue("INVALID_ARITY", path+"/args", op)
		}
		for i, arg := range args {
			if e := r.expr(arg, fmt.Sprintf("%s/args/%d", path, i), depth+1); e != nil {
				return e
			}
		}
		return nil
	}
	switch {
	case Has(o, "var"):
	case Has(o, "time"):
		if !slices.Contains([]string{"sceneMs", "stepMs", "localMs", "progress", "stepProgress"}, Str(o["time"])) {
			return issue("INVALID_EXPRESSION", path+"/time")
		}
	case Has(o, "memberIndex"):
		if o["memberIndex"] != true {
			return issue("INVALID_EXPRESSION", path+"/memberIndex")
		}
	case Has(o, "field"):
		id, k := Str(o["targetId"]), Str(o["field"])
		if Definition(r.scene, id) == nil || !slices.Contains(strings.Fields("x y w h z scale rotateX rotateY rotateZ visible opacity style.radius style.fontSize style.borderWidth"), k) || Has(o, "read") && o["read"] != "base" && o["read"] != "final" {
			return issue("DANGLING_BINDING", path+"/field", id, k)
		}
	case Has(o, "pointId"):
		if !r.diagram || !slices.Contains([]string{"x", "y"}, Str(o["coordinate"])) {
			return issue("INVALID_EXPRESSION", path+"/pointId")
		}
	case Has(o, "input"):
		if r.diagram && o["input"] == "t" {
			return nil
		}
		if !slices.Contains([]string{"elementId", "viewId", "selection", "key", "x", "y", "dx", "dy", "value"}, Str(o["input"])) {
			return issue("INVALID_EXPRESSION", path+"/input")
		}
	case Has(o, "ref"):
		if !r.keys[Str(o["ref"])] {
			return issue("DANGLING_BINDING", path+"/ref", Str(o["ref"]))
		}
	case Has(o, "datasetId"):
		id := Str(o["datasetId"])
		table := r.book.Get("datasets", id)
		if table == nil {
			return issue("DANGLING_DATASET", path+"/datasetId", id)
		}
		if Find(table, "rows", Str(o["rowId"])) == nil || Find(table, "columns", Str(o["columnId"])) == nil {
			return issue("DANGLING_FIELD", path, id, Str(o["rowId"]), Str(o["columnId"]))
		}
	case Has(o, "literal") && scalarValue(o["literal"]):
	default:
		return issue("INVALID_EXPRESSION", path)
	}
	return nil
}
func (r *expressions) binding(binding O, path string) error {
	id, prop := Str(binding["targetId"]), Str(binding["property"])
	if id == "camera" {
		if !slices.Contains([]string{"x", "y", "target", "zoom", "tiltX", "tiltY", "roll", "perspective"}, prop) {
			return issue("INVALID_BINDING", path+"/property", id, prop)
		}
		if prop == "target" && Str(binding["expr"]) != "" && Definition(r.scene, Str(binding["expr"])) == nil {
			return issue("DANGLING_BINDING", path+"/expr", Str(binding["expr"]))
		}
	} else {
		switch prop {
		case "text", "content", "value", "label", "visible", "opacity", "x", "y", "z", "w", "h", "scale", "rotateX", "rotateY", "rotateZ", "style.bg", "style.color", "style.border", "style.fontSize", "style.strokeWidth", "style.radius", "style.stroke":
		case "data":
			raw := Definition(r.scene, id)
			table := r.book.Get("datasets", Str(raw["datasetId"]))
			if table == nil || Find(table, "rows", Str(binding["rowId"])) == nil || Find(table, "columns", Str(binding["columnId"])) == nil {
				return issue("DANGLING_FIELD", path, id, Str(binding["rowId"]), Str(binding["columnId"]))
			}
		default:
			return issue("INVALID_BINDING", path+"/property", id, prop)
		}
	}
	if Has(binding, "fallback") && !scalarValue(binding["fallback"]) {
		return issue("INVALID_VALUE", path+"/fallback", id, prop)
	}
	return r.expr(binding["expr"], path+"/expr", 0)
}
func (r *expressions) action(a O, path string) error {
	scene, b := r.scene, r.book
	local := b.Scenes[Str(scene["id"])]
	switch a["type"] {
	case "setVariable":
		id := Str(a["variableId"])
		def := r.vars[id]
		if def == nil {
			return issue("DANGLING_VARIABLE", path+"/variableId", id)
		}
		value := "value"
		if Has(a, "expr") {
			value = "expr"
		}
		if Has(a, "fallback") && !checkValue(def, a["fallback"]) || scalarValue(a[value]) && !checkValue(def, a[value]) {
			return issue("VARIABLE_TYPE", path+"/"+value, id)
		}
		return r.expr(a[value], path+"/"+value, 0)
	case "toggleLayer":
		if Find(scene, "layers", Str(a["layerId"])) == nil {
			return issue("DANGLING_LAYER", path+"/layerId", Str(a["layerId"]))
		}
	case "compare":
		if !slices.Contains(strings.Fields("single pair four overview"), Str(a["mode"])) || len(List(scene["views"])) == 0 {
			return issue("INVALID_COMPARISON", path)
		}
		for _, id := range List(a["ids"]) {
			if Find(scene, "views", Str(id)) == nil {
				return issue("DANGLING_VIEW", path+"/ids", Str(id))
			}
		}
	case "setStage":
		if Find(scene, "stages", Str(a["stageId"])) == nil {
			return issue("STAGE_CONFLICT", path+"/stageId", Str(a["stageId"]))
		}
		if Has(a, "progress") && (Num(a["progress"], -1) < 0 || Num(a["progress"], -1) > 1) {
			return issue("STAGE_CONFLICT", path+"/progress")
		}
	case "space", "select", "highlight":
		if a["type"] == "space" {
			if !slices.Contains(strings.Fields("explode assemble stack peel focus orbit flip front restoreCamera"), Str(a["action"])) {
				return issue("INVALID_ACTION", path+"/action", Str(a["action"]))
			}
			for _, k := range []string{"angleX", "angleY", "distance", "padding", "spacing"} {
				if Has(a, k) && math.IsNaN(Num(a[k], math.NaN())) {
					return issue("INVALID_VALUE", path+"/"+k)
				}
			}
			if Has(a, "axis") && !slices.Contains([]string{"x", "y", "z"}, Str(a["axis"])) {
				return issue("INVALID_ACTION", path+"/axis")
			}
		}
		ids := List(a["ids"])
		if Has(a, "elementId") {
			ids = append(slices.Clone(ids), a["elementId"])
		}
		for _, id := range ids {
			if Definition(local.Doc, Str(id)) == nil {
				return issue("DANGLING_EVENT", path+"/ids", Str(id))
			}
		}
	case "jump":
		dest := b.Get("slides", Str(a["slideId"]))
		if dest != nil && b.Scenes[Str(dest["sceneId"])].Index(Str(a["stepId"])) < 0 {
			return issue("DANGLING_STEP", path+"/stepId", Str(a["stepId"]))
		}
	}
	return nil
}
