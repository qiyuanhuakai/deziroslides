package engine

import "reflect"

// A plot and a moving point on it have different dependencies. Re-evaluating
// hundreds of samples just to move the probe makes interactive diagrams
// disproportionately expensive, especially on single-threaded platforms.
// Retain one result per eligible layer of the current scene only. Do not
// retain frames, clock snapshots, input maps or previous parameter sets.
type diagramMemo struct {
	scene reflect.Value
	plots map[reflect.Value]*plotSlot
	spare diagramTables
}

// Tables contain only one graph's working bindings. Clear all reference
// keys and values before keeping the storage for another sample.
type diagramTables struct {
	items    map[string]Object
	cache    map[string]vertex
	visiting map[string]bool
}

func (m *diagramMemo) tables() diagramTables {
	if m != nil && m.spare.items != nil {
		b := m.spare
		m.spare = diagramTables{}
		return b
	}
	return diagramTables{map[string]Object{}, map[string]vertex{}, map[string]bool{}}
}

func (m *diagramMemo) retire(b diagramTables) {
	if m == nil || len(b.items) > 256 || len(b.cache) > 256 {
		return
	}
	clear(b.items)
	clear(b.cache)
	clear(b.visiting)
	m.spare = b
}

type plotSlot struct {
	vars                map[string]any
	dynamic             bool
	key                 plotKey
	result              Object
	samples, operations int
}
type plotKey struct {
	graph, node reflect.Value
	box         Box
	x, y        domain
	basis       [4]float64
	scale       float64
	limit       int
}

func (m *diagramMemo) activate(scene Object) {
	id := reflect.ValueOf(scene)
	if m.scene != id {
		*m = diagramMemo{scene: id}
	}
}

// Only admit expressions whose entire read set consists of constants,
// coordinates and named scalar parameters. Traverse all branches, including
// short-circuited ones. New expression constructs are dynamic by default.
func (p *plotSlot) static(expr any, depth int) bool {
	if depth > 48 {
		return false
	}
	switch a := expr.(type) {
	case string, int, float64, bool:
		return true
	case Object:
		if str(a["op"]) != "" {
			args := list(a["args"])
			if args == nil {
				return false
			}
			for _, v := range args {
				if !p.static(v, depth+1) {
					return false
				}
			}
			return true
		}
		if len(a) != 1 {
			return false
		}
		if name := str(a["var"]); name != "" {
			if p.vars == nil {
				p.vars = map[string]any{}
			}
			p.vars[name] = nil
			return true
		}
		return has(a, "literal") || has(a, "input") || has(a, "memberIndex")
	}
	return false
}
func (m *diagramMemo) slot(g *diagram, item Object) *plotSlot {
	switch item["kind"] {
	case "grid", "axes", "curve", "parametric", "readout":
	default:
		return nil
	}
	if m == nil || m.scene == (reflect.Value{}) {
		return nil
	}
	if m.plots == nil {
		m.plots = make(map[reflect.Value]*plotSlot)
	}
	id := reflect.ValueOf(item)
	v := m.plots[id]
	if v == nil {
		if len(m.plots) >= 256 {
			return nil
		}
		v = new(plotSlot)
		switch item["kind"] {
		case "curve":
			v.dynamic = !v.static(item["expr"], 0)
		case "readout":
			// An anchor may follow a moving point even with no text slots.
			v.dynamic = truth(item["anchorId"])
			for _, raw := range list(item["slots"]) {
				if !v.static(obj(raw)["expr"], 0) {
					v.dynamic = true
					break
				}
			}
		case "parametric":
			v.dynamic = !v.static(item["x"], 0) || !v.static(item["y"], 0)
		}
		m.plots[id] = v
	}
	if v.dynamic {
		return nil
	}
	return v
}

// Cache hits charge exactly the same logical sample and expression budgets
// as a cold solve. Never cache incomplete paths or suppress warnings.
func (m *diagramMemo) draw(g *diagram, item, node Object) (Object, error) {
	slot := m.slot(g, item)
	if slot == nil {
		return buildPlot(g, item, node)
	}
	limit := min(*g.remaining, int(num(item["samples"], 2048)))
	key := plotKey{reflect.ValueOf(g.graph), reflect.ValueOf(node), g.box, g.x, g.y, g.basis, g.scale, limit}
	match := slot.key == key && slot.result != nil
	for k, old := range slot.vars {
		v := or(g.context.Vars[k], g.context.Shared[k])
		switch v.(type) {
		case string, int, float64, bool:
			if v != old {
				match = false
				slot.vars[k] = v
			}
		default:
			slot.result = nil
			return buildPlot(g, item, node)
		}
	}
	if match && *g.remaining >= slot.samples && *g.context.Budget >= slot.operations {
		*g.remaining -= slot.samples
		*g.context.Budget -= slot.operations
		return slot.result, nil
	}
	slot.result = nil
	before, cost, n := *g.remaining, *g.context.Budget, len(*g.issues)
	result, err := buildPlot(g, item, node)
	if err == nil && len(*g.issues) == n {
		slot.result = result
		slot.key = key
		slot.samples = before - *g.remaining
		slot.operations = cost - *g.context.Budget
	}
	return result, err
}
func buildPlot(g *diagram, item, node Object) (Object, error) {
	delta, err := g.draw(item, node)
	if err != nil {
		return nil, err
	}
	return merge(node, delta), nil
}
