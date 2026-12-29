package store

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

var slotToken = regexp.MustCompile("\\{\\{([a-zA-Z_][a-zA-Z0-9_]*)\\}\\}")

func diagramRange(v any) bool {
	z := List(v)
	if len(z) != 2 {
		return false
	}
	a, b := Num(z[0], math.NaN()), Num(z[1], math.NaN())
	return finiteParam(a) && finiteParam(b) && a < b && b-a >= 1e-12 && math.Max(math.Abs(a), math.Abs(b)) <= 1e12
}
func diagramBound(item O, key string, lo, hi float64, integer bool) bool {
	if !Has(item, key) {
		return true
	}
	value := Num(item[key], math.NaN())
	return finiteParam(value) && value >= lo && value <= hi && (!integer || value == math.Trunc(value))
}

// A diagram owns only its declared output fields. Other object properties
// (stroke, typography, layering and ordinary entrance effects) stay editable.
func (r *expressions) checkDiagrams(where string) error {
	raw := List(r.scene["diagrams"])
	if len(raw) == 0 {
		return nil
	}
	if len(raw) > 32 {
		return issue("DIAGRAM_LIMIT", where)
	}
	if _, err := indexCollection(raw, where); err != nil {
		return err
	}
	r.diagram = true
	defer func() { r.diagram = false }()
	writers := map[string]string{}
	for _, step := range List(r.scene["steps"]) {
		for _, motion := range List(Obj(step)["motion"]) {
			a := Obj(motion)
			if a["kind"] == "shapePath" {
				for _, target := range motionIDs(a, "targets") {
					writers[target] = Str(a["id"])
				}
			}
		}
	}
	deps := map[string][]string{}
	var nodes []string
	remaining := 512
	for i, v := range raw {
		graph := Obj(v)
		path := fmt.Sprintf("%s/%d", where, i)
		items := List(graph["items"])
		remaining -= len(items)
		if len(items) == 0 || remaining < 0 {
			return issue("DIAGRAM_LIMIT", path+"/items")
		}
		if _, err := indexCollection(items, path+"/items"); err != nil {
			return err
		}
		for _, k := range []string{"xRange", "yRange"} {
			if (Has(graph, "frameId") || Has(graph, k)) && !diagramRange(graph[k]) {
				return issue("INVALID_RANGE", path+"/"+k)
			}
		}
		for _, k := range []string{"frameId", "warningId"} {
			if Has(graph, k) && Definition(r.scene, Str(graph[k])) == nil {
				return issue("DANGLING_BINDING", path+"/"+k, Str(graph[k]))
			}
		}
		if Has(graph, "matrix") {
			if len(List(graph["matrix"])) != 4 {
				return issue("INVALID_ARITY", path+"/matrix")
			}
			for j, expr := range List(graph["matrix"]) {
				if err := r.expr(expr, fmt.Sprintf("%s/matrix/%d", path, j), 0); err != nil {
					return err
				}
			}
		}
		for j, value := range items {
			item := Obj(value)
			id, target, kind := Str(item["id"]), Str(item["targetId"]), Str(item["kind"])
			at := fmt.Sprintf("%s/items/%d", path, j)
			if target == "" || target == Str(graph["frameId"]) || target == Str(graph["warningId"]) || Definition(r.scene, target) == nil {
				return issue("DANGLING_BINDING", at+"/targetId", target)
			}
			if old := writers[target]; old != "" {
				return issue("BINDING_CONFLICT", at, old, id, target)
			}
			writers[target] = id
			if kind != "readout" && !Has(graph, "frameId") {
				return issue("DANGLING_BINDING", path+"/frameId", id)
			}
			if Has(item, "memberIndex") && !diagramBound(item, "memberIndex", 0, 65535, true) {
				return issue("DIAGRAM_LIMIT", at+"/memberIndex", id)
			}
			key := Str(graph["id"]) + "/" + id
			nodes = append(nodes, key)
			dep := func(field, name string, kinds ...string) error {
				obj := Find(graph, "items", name)
				if obj == nil || !slices.Contains(kinds, Str(obj["kind"])) {
					return issue("DANGLING_BINDING", at+"/"+field, id, name)
				}
				deps[key] = append(deps[key], Str(graph["id"])+"/"+name)
				return nil
			}
			var inspect func(any, string) error
			inspect = func(expr any, where string) error {
				o := Obj(expr)
				if Has(o, "pointId") {
					return dep(where, Str(o["pointId"]), "point", "intersection", "vector")
				}
				if Has(o, "ref") {
					return issue("INVALID_EXPRESSION", at+"/"+where, id, "ref")
				}
				if Has(o, "input") && !slices.Contains([]string{"t", "x"}, Str(o["input"])) {
					return issue("INVALID_EXPRESSION", at+"/"+where, id)
				}
				for _, a := range List(o["args"]) {
					if err := inspect(a, where); err != nil {
						return err
					}
				}
				return nil
			}
			check := func(expr any, k string) error {
				if err := r.expr(expr, at+"/"+k, 0); err != nil {
					return err
				}
				return inspect(expr, k)
			}
			var required []string
			owned := "x y w h"
			switch kind {
			case "grid", "axes":
				if !diagramBound(item, "xStep", 1e-12, 1e12, false) || !diagramBound(item, "yStep", 1e-12, 1e12, false) {
					return issue("INVALID_RANGE", at, id)
				}
			case "curve", "parametric", "area":
				if Has(item, "domain") && !diagramRange(item["domain"]) || !diagramBound(item, "samples", 8, 4096, true) || !diagramBound(item, "errorPx", .05, 8, false) || len(List(item["breaks"])) > 128 {
					return issue("INVALID_RANGE", at, id)
				}
				for _, b := range List(item["breaks"]) {
					if !finiteParam(Num(b, math.NaN())) {
						return issue("INVALID_RANGE", at+"/breaks", id)
					}
				}
				switch kind {
				case "curve":
					required = []string{"expr"}
				case "parametric":
					required = []string{"x", "y"}
				case "area":
					if Has(graph, "matrix") && item["transform"] != false {
						return issue("INVALID_DIAGRAM", at, id, "area")
					}
					if err := dep("curveId", Str(item["curveId"]), "curve"); err != nil {
						return err
					}
				}
			case "point":
				owned = "x y"
				if Has(item, "curveId") {
					if err := dep("curveId", Str(item["curveId"]), "curve", "parametric"); err != nil {
						return err
					}
					if Has(item, "t") {
						required = []string{"t"}
					} else {
						required = []string{"x"}
					}
				} else {
					required = []string{"x", "y"}
				}
			case "intersection":
				owned = "x y"
				if !diagramRange(item["interval"]) {
					return issue("INVALID_RANGE", at+"/interval")
				}
				for _, k := range []string{"curveId", "otherId"} {
					if err := dep(k, Str(item[k]), "curve"); err != nil {
						return err
					}
				}
			case "vector", "segment":
				required = []string{"x", "y"}
			case "tangent", "secant":
				required = []string{"x"}
				if err := dep("curveId", Str(item["curveId"]), "curve"); err != nil {
					return err
				}
				if kind == "secant" {
					required = append(required, "delta")
				}
			case "readout":
				owned = "content text value"
				if Has(item, "anchorId") {
					if err := dep("anchorId", Str(item["anchorId"]), "point", "intersection", "vector"); err != nil {
						return err
					}
					owned += " x y"
				}
				if len(List(item["slots"])) > 32 || len(Str(item["template"])) > 65536 {
					return issue("DIAGRAM_LIMIT", at)
				}
				keys := map[string]bool{}
				for n, raw := range List(item["slots"]) {
					slot := Obj(raw)
					name := Str(slot["name"])
					if name == "" || len(name) > 80 || keys[name] || slotToken.FindString("{{"+name+"}}") != "{{"+name+"}}" || !diagramBound(slot, "digits", 0, 10, true) {
						return issue("INVALID_PROPERTY", at+"/slots", name)
					}
					keys[name] = true
					if err := check(slot["expr"], fmt.Sprintf("slots/%d/expr", n)); err != nil {
						return err
					}
				}
				for _, m := range slotToken.FindAllStringSubmatch(Str(item["template"]), -1) {
					if !keys[m[1]] {
						return issue("DANGLING_SLOT", at+"/template", m[1])
					}
				}
			default:
				return issue("INVALID_DIAGRAM", at+"/kind", kind)
			}
			for _, prop := range strings.Fields(owned) {
				if r.keys[target+"."+prop] {
					return issue("BINDING_CONFLICT", at, target, prop)
				}
			}
			for _, k := range required {
				if err := check(item[k], k); err != nil {
					return err
				}
			}
			for _, k := range []string{"startX", "startY"} {
				if Has(item, k) {
					if err := check(item[k], k); err != nil {
						return err
					}
				}
			}
		}
	}
	return cycles(deps, nodes, "BINDING_CYCLE", where)
}
