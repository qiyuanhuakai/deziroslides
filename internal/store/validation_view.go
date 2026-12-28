package store

import (
	"maps"
)

// Only arrays of independent items with no minItems or cross-item schema
// constraints can be reduced this way. Empty arrays remain present. No
// reduction is used to build the plan or resolve references.
func changedItems(value, previous any, projected bool) ([]any, bool) {
	items, ok := value.([]any)
	was, prior := previous.([]any)
	if !ok || !prior || len(was) == 0 || len(items) == 0 {
		return nil, false
	}
	var out []any
	changed := false
	for i, item := range items {
		if i < len(was) {
			a, b := Obj(item), Obj(was[i])
			if a != nil && b != nil && (sameMap(a, b) || projected && sameJSON(a, b)) {
				if !changed {
					out = append([]any{}, items[:i]...)
					changed = true
				}
				continue
			}
		}
		if changed {
			out = append(out, item)
		}
	}
	return out, changed
}

func sceneValidationView(sc, previous O, projected bool) O {
	base, oldBase := Obj(sc["base"]), Obj(previous["base"])
	elements, e := changedItems(base["elements"], oldBase["elements"], projected)
	steps, s := changedItems(sc["steps"], previous["steps"], projected)
	if !e && !s {
		return sc
	}
	view := maps.Clone(sc)
	if e {
		base = maps.Clone(base)
		base["elements"] = elements
		view["base"] = base
	}
	if s {
		view["steps"] = steps
	}
	return view
}

// Revalidate all document fields and the changed portions of each scene
// against the same schema. Retry on the full array on failure so diagnostics
// address the original row. compileBook always checks global invariants.
func validateRevision(d O, old *Plan) error {
	if old != nil && old.Book != nil && d["schemaVersion"] == PresentationVersion {
		all, ok := d["scenes"].([]any)
		if ok && len(all) > 0 {
			changes := make([]any, 0, len(all))
			for _, item := range all {
				scene := Obj(item)
				previous := old.Book.Get("scenes", Str(scene["id"]))
				if scene == nil || previous == nil {
					changes = append(changes, item)
				} else if !sameMap(previous, scene) {
					changes = append(changes, sceneValidationView(scene, previous, false))
				}
			}
			if len(changes) == 0 {
				// scenes has minItems: 1.
				first := Obj(all[0])
				changes = append(changes, sceneValidationView(first, first, false))
			}
			view := maps.Clone(d)
			view["scenes"] = changes
			if Validate(view) == nil {
				return nil
			}
		}
	}
	return Validate(d)
}

func validateProjection(d O, old *Plan) error {
	spec := projectedContract()
	if old != nil && validateAgainst(sceneValidationView(d, old.Doc, true), spec) == nil {
		return nil
	}
	return validateAgainst(d, spec)
}
