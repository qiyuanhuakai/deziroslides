package store

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Parameters are authored once on the definition. Instance values are
// sparse overrides. The resolved view is also the CLI and MCP contract.
func ComponentParameters(doc O, sceneID, instanceID string) []any {
	out := []any{}
	for _, raw := range List(doc["scenes"]) {
		sc := Obj(raw)
		sid := Str(sc["id"])
		if sceneID != "" && sceneID != sid {
			continue
		}
		for _, v := range List(sc["instances"]) {
			ins := Obj(v)
			iid := Str(ins["id"])
			if instanceID != "" && iid != instanceID {
				continue
			}
			def := Find(doc, "components", Str(ins["componentId"]))
			values := Obj(ins["values"])
			fields := []any{}
			for _, item := range List(def["parameters"]) {
				param := Obj(item)
				key := Str(param["id"])
				value, ok := values[key]
				if !ok {
					value = param["default"]
				}
				sources := []any{}
				for _, ref := range List(param["bindings"]) {
					bind := Obj(ref)
					target := Str(Obj(ins["slots"])[Str(bind["slot"])])
					source := With(bind, O{"elementId": target, "value": mapParameter(value, bind)})
					if motionBinding(bind) {
						if step, action, _, err := parameterAction(sc, bind, target); err == nil {
							source["stepId"], source["actionId"] = step["id"], action["id"]
						}
					}
					sources = append(sources, source)
				}
				resolved := With(param, O{"value": value, "overridden": ok, "sources": sources, "writable": len(sources) > 0 || Str(param["variableId"]) != "", "animatable": param["animatable"] == true, "presenter": param["presenter"] == true})
				fields = append(fields, resolved)
			}
			out = append(out, O{"scene_id": sid, "instance_id": iid, "component_id": def["id"], "name": def["name"], "version": def["version"], "parameters": fields})
		}
	}
	return out
}
func mapParameter(v any, link O) any {
	if !Has(link, "factor") && !Has(link, "offset") {
		return v
	}
	return Num(v, 0)*Num(link["factor"], 1) + Num(link["offset"], 0)
}
func motionBinding(a O) bool { return Has(a, "actionId") || Has(a, "motionKind") }
func parameterProperty(a O) bool {
	key := Str(a["property"])
	if !motionBinding(a) {
		return semanticField(key)
	}
	switch key {
	case "rate", "trail", "count", "feather", "intensity", "amount", "color", "endColor", "durationMs", "speed", "staggerMs", "direction", "reverse", "hold", "seed", "distance", "angle":
		return true
	}
	return false
}

// Resolving a motion by type is permitted only when it has one unambiguous
// owner. An explicit step/action pair handles repeated kinds and duplicate IDs.
func parameterAction(scene, link O, member string) (O, O, int, error) {
	var step, action O
	index := -1
	for _, v := range List(scene["steps"]) {
		st := Obj(v)
		for j, x := range List(st["motion"]) {
			a := Obj(x)
			if Has(link, "stepId") && link["stepId"] != st["id"] && link["stepId"] != a["x-componentStep"] {
				continue
			}
			if Has(link, "actionId") && link["actionId"] != a["id"] && link["actionId"] != a["x-componentAction"] || Has(link, "motionKind") && link["motionKind"] != a["kind"] || !slices.Contains(List(a["targets"]), any(member)) {
				continue
			}
			if action != nil {
				return nil, nil, 0, issue("PARAMETER_AMBIGUOUS", "/bindings", member, Str(a["id"]))
			}
			step, action, index = st, a, j
		}
	}
	if action == nil {
		return nil, nil, 0, issue("DANGLING_SLOT", "/bindings", member, Str(link["actionId"]))
	}
	field := Str(link["property"])
	if !Has(action, field) && !slices.Contains([]string{"speed", "staggerMs", "durationMs"}, field) && !(action["kind"] == "particles" && slices.Contains([]string{"count", "rate", "trail", "intensity", "amount", "feather", "color", "endColor", "seed"}, field)) {
		return nil, nil, 0, issue("INVALID_PROPERTY", "/bindings", member, field)
	}
	return step, action, index, nil
}
func applyMotionParameter(flat, link O, target string, val any) error {
	step, a, i, err := parameterAction(flat, link, target)
	if err != nil {
		return err
	}
	actions := slices.Clone(List(step["motion"]))
	// The projection shares nested author data. Copy just the edited path.
	actions[i] = With(a, O{Str(link["property"]): val})
	step["motion"] = actions
	return nil
}
func checkParameterDeclaration(p O, path string) error {
	typ, key := Str(p["type"]), Str(p["id"])
	if Has(p, "presenter") && p["presenter"] != false && p["presenter"] != true {
		return issue("PARAMETER_TYPE", path, key)
	}
	if typ == "number" {
		low, high := Num(p["min"], -math.MaxFloat64), Num(p["max"], math.MaxFloat64)
		if low > high || Has(p, "step") && (!finiteParam(Num(p["step"], math.NaN())) || Num(p["step"], 0) <= 0) {
			return issue("INVALID_RANGE", path, key)
		}
	}
	if p["presenter"] == true {
		if !slices.Contains([]string{"boolean", "number", "enum"}, typ) || typ == "number" && (!Has(p, "min") || !Has(p, "max") || Num(p["min"], 0) >= Num(p["max"], 0) || Num(p["step"], 1) <= 0) {
			return issue("PARAMETER_TYPE", path, key)
		}
		if !Has(p, "variableId") && len(List(p["bindings"])) == 0 {
			return issue("DANGLING_SLOT", path, key)
		}
	}
	for i, v := range List(p["bindings"]) {
		pair := Obj(v)
		where := fmt.Sprintf("%s/bindings/%d", path, i)
		if Has(pair, "factor") || Has(pair, "offset") {
			if typ != "number" || Num(pair["factor"], 1) == 0 {
				return issue("PARAMETER_TYPE", where, key)
			}
			for _, k := range []string{"factor", "offset"} {
				if Has(pair, k) && !finiteParam(Num(pair[k], math.NaN())) {
					return issue("PARAMETER_TYPE", where, k)
				}
			}
		}
		if p["presenter"] == true {
			prop := Str(pair["property"])
			if motionBinding(pair) {
				if typ != "number" || !slices.Contains([]string{"rate", "count", "trail", "amount", "intensity", "feather"}, prop) {
					return issue("INVALID_PROPERTY", where, prop)
				}
			} else if !slices.Contains(strings.Fields("x y z w h scale rotateX rotateY rotateZ opacity visible style.fontSize style.radius style.strokeWidth"), prop) {
				return issue("INVALID_PROPERTY", where, prop)
			}
			if prop == "visible" && typ != "boolean" || prop != "visible" && typ != "number" {
				return issue("PARAMETER_TYPE", where, key)
			}
			if typ == "number" {
				if err := checkLiveRange(p, pair, where); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Check all possible live values, not just the current default. Otherwise a
// valid opening frame could expose out-of-range counts on the presenter.
func checkLiveRange(p, link O, path string) error {
	field := Str(link["property"])
	lo, hi := -1e7, 1e7
	switch field {
	case "count":
		lo, hi = 1, 20000
	case "rate":
		lo, hi = -1000, 1000
	case "intensity":
		lo, hi = 0, 1000
	case "feather":
		lo, hi = 0, 2048
	case "amount":
		lo, hi = -100000, 100000
	case "opacity", "trail":
		lo, hi = 0, 1
	case "style.strokeWidth", "style.radius":
		lo, hi = 0, 4096
	case "style.fontSize":
		lo, hi = 1, 4096
	case "w", "h", "scale":
		lo = 1e-6
	}
	for _, fieldKey := range []string{"min", "max"} {
		x := Num(mapParameter(p[fieldKey], link), math.NaN())
		if !finiteParam(x) || x < lo || x > hi || field == "count" && x != math.Trunc(x) {
			return issue("INVALID_RANGE", path+"/"+fieldKey, field)
		}
	}
	if field == "count" {
		d := Num(p["step"], 1) * Num(link["factor"], 1)
		if d != math.Trunc(d) {
			return issue("INVALID_RANGE", path+"/step", field)
		}
	}
	return nil
}

func finiteParam(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func componentVarID(instance, key string) string {
	return fmt.Sprintf("component_%d_%s_%s", len(instance), instance, key)
}
func componentLabel(p O) string {
	return cmp.Or(Str(p["label"]), Str(p["labelZh"]), Str(p["labelEn"]), Str(p["id"]))
}

// Explicit disclosure is required for a new presenter control. Project only
// the numeric/boolean state and its destinations. Notes, source definitions,
// private parameters and unbound internals stay out of the public player.
func (b *Book) parameterControls(sc, info O, public bool) {
	appendOne := func(field string, x O) { info[field] = append(slices.Clip(List(info[field])), x) }
	for _, v := range List(sc["instances"]) {
		ins := Obj(v)
		def := b.Get("components", Str(ins["componentId"]))
		if public && (IsPrivate(def) || IsPrivate(ins)) {
			continue
		}
		for _, it := range List(def["parameters"]) {
			param := Obj(it)
			if public && IsPrivate(param) {
				continue
			}
			k := Str(param["id"])
			value, ok := Obj(ins["values"])[k]
			if !ok {
				value = param["default"]
			}
			name := Str(param["variableId"])
			if name != "" {
				vars := List(info["variables"])
				for i, r := range vars {
					if Obj(r)["id"] == name {
						vars = slices.Clone(vars)
						vars[i] = With(Obj(r), O{"initial": value})
						info["variables"] = vars
						break
					}
				}
			}
			if param["presenter"] != true {
				continue
			}
			if name == "" {
				name = componentVarID(Str(ins["id"]), k)
				variable := O{"id": name, "initial": value, "type": param["type"]}
				if Has(param, "options") {
					variable["options"] = param["options"]
				}
				appendOne("variables", variable)
			}
			if !slices.ContainsFunc(List(info["controls"]), func(a any) bool { return Obj(a)["variableId"] == name }) {
				c := O{"id": name, "label": componentLabel(param), "variableId": name, "kind": map[string]string{"number": "slider", "boolean": "switch", "enum": "options"}[Str(param["type"])]}
				for _, key := range []string{"min", "max", "step", "options"} {
					if Has(param, key) {
						c[key] = param[key]
					}
				}
				appendOne("controls", c)
			}
			for _, x := range List(param["bindings"]) {
				link := Obj(x)
				field := Str(link["property"])
				id := Str(Obj(ins["slots"])[Str(link["slot"])])
				if motionBinding(link) {
					_, a, _, err := parameterAction(sc, link, id)
					if err == nil {
						appendOne("motionControls", O{"targetId": id, "actionId": a["id"], "variableId": name, "property": field, "factor": Num(link["factor"], 1), "offset": Num(link["offset"], 0)})
					}
					continue
				}
				expr := O{"var": name}
				if Has(link, "factor") {
					expr = O{"op": "mul", "args": []any{expr, link["factor"]}}
				}
				if Has(link, "offset") {
					expr = O{"op": "add", "args": []any{expr, link["offset"]}}
				}
				appendOne("bindings", O{"targetId": id, "property": field, "expr": expr, "fallback": mapParameter(value, link)})
			}
		}
	}
}
