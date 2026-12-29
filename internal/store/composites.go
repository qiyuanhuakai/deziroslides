package store

import (
	"fmt"
	"slices"
)

// Shader source is never an input. Each operator has one bounded built-in
// implementation. A glow is kept separate until a layer-wide pass needs it.
func checkComposites(scene O, path string) error {
	rows := List(scene["composites"])
	if len(rows) == 0 {
		if Has(scene, "composites") && rows == nil {
			return issue("INVALID_ARGUMENT", path)
		}
		return nil
	}
	if len(rows) > 32 {
		return issue("COMPOSITE_LIMIT", path)
	}
	if _, err := indexCollection(rows, path); err != nil {
		return err
	}
	owners := map[string]bool{}
	shaders := 0
	samples := map[float64]bool{}
	for i, v := range rows {
		layer := Obj(v)
		at := fmt.Sprintf("%s/%d", path, i)
		targets, stack := List(layer["targets"]), List(layer["effects"])
		if Num(layer["version"], 0) != 1 || len(targets) < 1 || len(targets) > 512 || len(stack) < 1 || len(stack) > 12 {
			return issue("COMPOSITE_LIMIT", at)
		}
		for _, item := range targets {
			id := Str(item)
			obj := Definition(scene, id)
			if id == "" || obj == nil || obj["type"] == "group" {
				return issue("DANGLING_BINDING", at+"/targets", id)
			}
			if owners[id] {
				return issue("DUPLICATE_DRIVER", at+"/targets", id)
			}
			owners[id] = true
		}
		glow := false
		for j, row := range stack {
			e := Obj(row)
			kind := Str(e["kind"])
			loc := fmt.Sprintf("%s/effects/%d", at, j)
			for k := range e {
				if !slices.Contains([]string{"kind", "scope", "radius", "color", "opacity", "shape", "maskId", "invert", "region", "feather", "mode", "pattern", "period", "seed", "driverId", "shutterMs", "samples", "strength", "enabled"}, k) {
					return issue("INVALID_ARGUMENT", loc+"/"+k)
				}
			}
			for _, k := range []string{"invert", "enabled"} {
				if _, valid := e[k].(bool); Has(e, k) && !valid {
					return issue("INVALID_ARGUMENT", loc+"/"+k)
				}
			}
			if Has(e, "scope") && e["scope"] != "layer" && e["scope"] != "effect" || !diagramBound(e, "opacity", 0, 1, false) || !diagramBound(e, "radius", 0, 32, false) || !diagramBound(e, "strength", 0, 6, false) ||
				Has(e, "color") && !ruleInk.MatchString(Str(e["color"])) {
				return issue("INVALID_ARGUMENT", loc)
			}
			if e["enabled"] != false {
				if e["scope"] == "effect" && (!glow || kind == "glow" || kind == "blend") {
					return issue("MISSING_EFFECT_INPUT", loc)
				}
				if e["scope"] != "effect" {
					glow = kind == "glow"
				}
			}
			switch kind {
			case "blur", "glow":
			case "texture":
				if Has(e, "pattern") && !slices.Contains([]string{"stripes", "grain", "checks"}, Str(e["pattern"])) || !diagramBound(e, "seed", 0, 65535, true) || !diagramBound(e, "period", 2, 512, false) {
					return issue("INVALID_ARGUMENT", loc)
				}
			case "mask":
				if Has(e, "maskId") {
					id := Str(e["maskId"])
					item := Definition(scene, id)
					if id == "" || item == nil || item["type"] != "shape" || slices.Contains(targets, any(id)) {
						return issue("DANGLING_BINDING", loc+"/maskId", id)
					}
				}
				if Has(e, "shape") && e["shape"] != "rect" && e["shape"] != "ellipse" || !diagramBound(e, "feather", 0, 32, false) {
					return issue("INVALID_ARGUMENT", loc)
				}
				if Has(e, "region") {
					box := Obj(e["region"])
					if box == nil || !diagramBound(box, "x", -4, 4, false) || !diagramBound(box, "y", -4, 4, false) || !diagramBound(box, "w", .001, 8, false) || !diagramBound(box, "h", .001, 8, false) {
						return issue("INVALID_RANGE", loc+"/region")
					}
				}
			case "motionBlur":
				if !diagramBound(e, "shutterMs", 1, 200, false) || !diagramBound(e, "samples", 2, 16, true) || Has(e, "driverId") && !slices.Contains(targets, e["driverId"]) {
					return issue("INVALID_ARGUMENT", loc)
				}
				samples[Num(e["shutterMs"], 50)] = true
			case "blend":
				if j != len(stack)-1 || !slices.Contains([]string{"normal", "multiply", "screen", "overlay"}, Str(e["mode"])) {
					return issue("INVALID_ARGUMENT", loc)
				}
			default:
				return issue("INVALID_ARGUMENT", loc+"/kind", kind)
			}
			shaders++
		}
	}
	if shaders > 96 || len(samples) > 4 {
		return issue("COMPOSITE_LIMIT", path)
	}
	return nil
}
