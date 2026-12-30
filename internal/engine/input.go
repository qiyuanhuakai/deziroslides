package engine

import (
	"errors"
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var errParameter = errors.New("INVALID_SIMULATION_PARAMETER")
var errLimit = errors.New("SIMULATION_LIMIT")

// RecordSimulationInput replaces the future of one control on a rewound
// branch. Simultaneous edits to other controls keep their relative order.
func RecordSimulationInput(track, scene Object, at float64, id string, value any) error {
	if !number(value) {
		return nil
	}
	active, bad := false, false
	for _, v := range list(scene["simulations"]) {
		model := obj(v)
		for _, link := range list(model["controls"]) {
			b := obj(link)
			if b["variableId"] != id {
				continue
			}
			active = active || at <= num(model["startMs"], 0)+num(model["durationMs"], 10000)
			bad = bad || !store.ValidSimulationParameter(str(b["property"]), value)
		}
	}
	if !active {
		return nil
	}
	if bad {
		return errParameter
	}
	old := list(track["simulationInputs"])
	events := make([]any, 0, len(old)+1)
	for _, row := range old {
		e := obj(row)
		if num(e["atMs"], 0) < at || e["variableId"] != id {
			events = append(events, row)
		}
	}
	if len(events) >= 512 {
		return errLimit
	}
	i := slices.IndexFunc(events, func(v any) bool { return num(obj(v)["atMs"], 0) > at })
	if i < 0 {
		i = len(events)
	}
	track["simulationInputs"] = slices.Insert(events, i, any(Object{"atMs": at, "variableId": id, "value": value}))
	return nil
}

func ResetSimulationInputs(track, scene, vars Object) {
	delete(track, "simulationInputs")
	for _, v := range list(scene["simulations"]) {
		for _, link := range list(obj(v)["controls"]) {
			id := str(obj(link)["variableId"])
			if def := find(scene, "variables", id); def != nil {
				vars[id] = def["initial"]
			}
		}
	}
}

// SimulationVars reads the controls on the solver clock. Never write an
// adjacent sample (such as a shutter exposure) into the interactive cursor.
func SimulationVars(track, scene Object, at float64) Object {
	vars := obj(track["vars"])
	if len(list(scene["simulations"])) == 0 {
		return vars
	}
	type sample struct {
		time  float64
		value any
	}
	current := map[string]sample{}
	take := func(id string, t float64, v any) {
		if prev, ok := current[id]; t <= at && (!ok || t >= prev.time) {
			current[id] = sample{t, v}
		}
	}
	for _, v := range list(scene["simulations"]) {
		m := obj(v)
		for _, link := range list(m["controls"]) {
			b := obj(link)
			id := str(b["variableId"])
			def := find(scene, "variables", id)
			if def == nil {
				continue
			}
			take(id, -1, def["initial"])
			for _, row := range list(m["events"]) {
				e := obj(row)
				if e["property"] == b["property"] {
					take(id, num(e["atMs"], 0), e["value"])
				}
			}
		}
	}
	for _, row := range list(track["simulationInputs"]) {
		e := obj(row)
		id := str(e["variableId"])
		if _, ok := current[id]; ok {
			take(id, num(e["atMs"], 0), e["value"])
		}
	}
	changed := false
	for id, s := range current {
		if same(vars[id], s.value) {
			continue
		}
		if !changed {
			vars = maps.Clone(vars)
			if vars == nil {
				vars = Object{}
			}
			changed = true
		}
		vars[id] = s.value
	}
	return vars
}
