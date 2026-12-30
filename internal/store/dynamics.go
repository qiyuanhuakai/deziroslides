package store

import (
	"fmt"
	"math"
	"slices"
)

// Simulation records only describe a bounded initial-value problem. States,
// checkpoints and presentation input never enter the source implicitly.
var dynamicRanges = map[string][2]float64{
	"omega": {.05, 20}, "damping": {0, 2},
	"drag": {0, 10}, "ax": {-5000, 5000}, "ay": {-5000, 5000},
	"spin": {-10, 10}, "radial": {0, 4}, "jitter": {0, 1000},
}

// ValidSimulationParameter is shared by document validation and live controls.
func ValidSimulationParameter(key string, v any) bool {
	x := Num(v, math.NaN())
	limits, ok := dynamicRanges[key]
	return ok && x >= limits[0] && x <= limits[1]
}

func dynamicParam(kind, key string, v any) bool {
	if !ValidSimulationParameter(key, v) {
		return false
	}
	switch key {
	case "omega", "damping":
		return kind == "spring"
	case "spin", "radial":
		return kind == "field"
	case "drag", "ax", "ay":
		return kind == "particle"
	}
	return true
}

var simulationSlots = []string{"targetId", "trailId", "coilId", "plotId", "readoutId"}

func (r *expressions) checkDynamics(path string) error {
	rows := List(r.scene["simulations"])
	if len(rows) == 0 {
		if Has(r.scene, "simulations") && rows == nil {
			return issue("INVALID_ARGUMENT", path)
		}
		return nil
	}
	if len(rows) > 12 {
		return issue("SIMULATION_LIMIT", path)
	}
	if _, err := indexCollection(rows, path); err != nil {
		return err
	}
	// Component parameters may expose a slider with an instance override.
	// Validate exactly the same initial values and limits as playback.
	info := O{"variables": r.scene["variables"], "controls": r.scene["controls"]}
	r.book.parameterControls(r.scene, info, false)
	writers := map[string]bool{}
	for _, raw := range List(r.scene["diagrams"]) {
		for _, v := range List(Obj(raw)["items"]) {
			writers[Str(Obj(v)["targetId"])] = true
		}
	}
	for _, step := range List(r.scene["steps"]) {
		for _, v := range List(Obj(step)["motion"]) {
			if Obj(v)["kind"] == "shapePath" {
				for _, id := range motionIDs(Obj(v), "targets") {
					writers[id] = true
				}
			}
		}
	}
	budget := 115200.
	for i, raw := range rows {
		m := Obj(raw)
		at := fmt.Sprintf("%s/%d", path, i)
		kind := Str(m["kind"])
		if Num(m["version"], 0) != 1 || !slices.Contains([]string{"particle", "field", "spring"}, kind) ||
			Has(m, "integrator") && m["integrator"] != "rk4" && m["integrator"] != "euler" {
			return issue("INVALID_ARGUMENT", at)
		}
		for _, key := range simulationSlots {
			if !Has(m, key) && key != "targetId" {
				continue
			}
			id := Str(m[key])
			item := Definition(r.scene, id)
			if id == "" || item == nil {
				return issue("DANGLING_BINDING", at+"/"+key, id)
			}
			if writers[id] {
				return issue("DUPLICATE_DRIVER", at+"/"+key, id)
			}
			writers[id] = true
			if key == "readoutId" && item["type"] != "text" || key == "targetId" && (item["type"] == "edge" || item["type"] == "group") ||
				key != "targetId" && key != "readoutId" && item["type"] != "shape" || key == "coilId" && kind != "spring" {
				return issue("INVALID_ARGUMENT", at+"/"+key, id)
			}
		}
		rate := Num(m["rate"], 120)
		if !slices.Contains([]float64{60, 120, 240}, rate) || !diagramBound(m, "rate", 60, 240, true) ||
			!diagramBound(m, "durationMs", 1, 120000, true) || !diagramBound(m, "startMs", 0, 1e7, false) ||
			!diagramBound(m, "speed", .05, 8, false) || !diagramBound(m, "seed", 0, 4294967295, true) ||
			!diagramBound(m, "checkpointTicks", 6, 1200, true) || !diagramBound(m, "plotRange", .01, 1e5, false) {
			return issue("INVALID_RANGE", at)
		}
		start, end := Num(m["startMs"], 0), Num(m["durationMs"], 10000)
		ticks := math.Ceil(end * rate * Num(m["speed"], 1) / 1000)
		budget -= ticks
		if budget < 0 || ticks > 28800 {
			return issue("SIMULATION_LIMIT", at)
		}
		for _, name := range []string{"origin", "initial", "anchor"} {
			point := Obj(m[name])
			if Has(m, name) && point == nil {
				return issue("INVALID_ARGUMENT", at+"/"+name)
			}
			for _, key := range []string{"x", "y", "vx", "vy"} {
				if !diagramBound(point, key, -1e5, 1e5, false) {
					return issue("INVALID_RANGE", at+"/"+name+"/"+key)
				}
			}
		}
		if Has(m, "params") && Obj(m["params"]) == nil {
			return issue("INVALID_ARGUMENT", at+"/params")
		}
		for prop, value := range Obj(m["params"]) {
			if !dynamicParam(kind, prop, value) {
				return issue("INVALID_RANGE", at+"/params/"+prop)
			}
		}
		for _, key := range []string{"events", "stopsMs", "controls"} {
			if Has(m, key) && List(m[key]) == nil {
				return issue("INVALID_ARGUMENT", at+"/"+key)
			}
		}
		if len(List(m["events"])) > 512 || len(List(m["stopsMs"])) > 128 || len(List(m["controls"])) > 8 {
			return issue("SIMULATION_LIMIT", at)
		}
		seen := map[string]bool{}
		for j, q := range List(m["controls"]) {
			v := Obj(q)
			name, prop := Str(v["variableId"]), Str(v["property"])
			def := Find(info, "variables", name)
			if def == nil || def["type"] != "number" || def["scope"] == "session" || def["shared"] == true || seen[prop] || !dynamicParam(kind, prop, def["initial"]) {
				return issue("INVALID_CONTROL", fmt.Sprintf("%s/controls/%d", at, j), name)
			}
			for _, raw := range List(info["controls"]) {
				control := Obj(raw)
				if control["variableId"] == name && (control["kind"] == "slider" || control["kind"] == "handle") {
					if !dynamicParam(kind, prop, Num(control["min"], 0)) || !dynamicParam(kind, prop, Num(control["max"], 100)) {
						return issue("INVALID_CONTROL", fmt.Sprintf("%s/controls/%d", at, j), name)
					}
				}
			}
			seen[prop] = true
		}
		previous := start
		for j, v := range List(m["events"]) {
			event := Obj(v)
			ms := Num(event["atMs"], math.NaN())
			if !(ms >= previous && ms <= start+end) || !dynamicParam(kind, Str(event["property"]), event["value"]) {
				return issue("INVALID_RANGE", fmt.Sprintf("%s/events/%d", at, j))
			}
			previous = ms
		}
		previous = start
		for j, v := range List(m["stopsMs"]) {
			ms := Num(v, math.NaN())
			if !(ms >= previous && ms <= start+end) {
				return issue("INVALID_RANGE", fmt.Sprintf("%s/stopsMs/%d", at, j))
			}
			previous = ms
		}
	}
	for _, v := range List(r.scene["bindings"]) {
		b := Obj(v)
		if id := Str(b["targetId"]); writers[id] && slices.Contains([]string{"x", "y", "content", "text", "value"}, Str(b["property"])) {
			for _, raw := range rows {
				m := Obj(raw)
				isText := b["property"] != "x" && b["property"] != "y"
				if isText && m["readoutId"] == id || !isText && (m["targetId"] == id || m["coilId"] == id || m["trailId"] == id) {
					return issue("DUPLICATE_DRIVER", path, id)
				}
			}
		}
	}
	return nil
}

// CommitSimulationInputs produces ordinary, undoable author commands. A value
// can drive different physical parameters on more than one declared model.
func CommitSimulationInputs(scene O, inputs []any) ([]any, error) {
	commands := []any{}
	for _, raw := range List(scene["simulations"]) {
		model := Obj(raw)
		events := slices.Clone(List(model["events"]))
		start := Num(model["startMs"], 0)
		end := start + Num(model["durationMs"], 10000)
		changed := false
		for _, v := range inputs {
			input := Obj(v)
			at := Num(input["atMs"], math.NaN())
			if at > end {
				continue
			}
			for _, link := range List(model["controls"]) {
				if Obj(link)["variableId"] != input["variableId"] {
					continue
				}
				property := Str(Obj(link)["property"])
				if !(at >= 0) || !dynamicParam(Str(model["kind"]), property, input["value"]) {
					return nil, issue("INVALID_RANGE", "/simulationInputs")
				}
				events = append(events, O{"atMs": max(start, at), "value": input["value"], "property": property})
				changed = true
			}
		}
		if !changed {
			continue
		}
		slices.SortStableFunc(events, func(a, b any) int {
			x, y := Num(Obj(a)["atMs"], 0), Num(Obj(b)["atMs"], 0)
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
			return 0
		})
		commands = append(commands, O{"type": "upsert_scene_item", "scene_id": scene["id"], "collection": "simulations", "record": With(model, O{"events": events})})
	}
	if len(commands) == 0 {
		return nil, issue("NOT_FOUND", "/simulationInputs")
	}
	return commands, nil
}
