package store

import (
	"maps"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

var coordinateFields = [...]string{"path", "lookPath", "controlPoints"}

func pointCount(v any) int {
	if p, ok := v.(*trajectory.Path); ok {
		return p.Len()
	}
	return len(List(v))
}

// CompactMotionPaths packs only a private, newly decoded or edited record.
// Callers editing a snapshot receive mutable JSON via Copy. Browser sessions
// mounting an exported plan use the same representation as archive playback.
func CompactMotionPaths(action O) {
	for _, k := range coordinateFields {
		if rows, ok := action[k].([]any); ok {
			if packed := trajectory.Pack(rows); packed != nil {
				action[k] = packed
			}
		}
	}
	if rows, ok := action["keys"].([]any); ok {
		if keys := trajectory.PackLinear(rows); keys != nil {
			action["keys"] = keys
		}
	}
	keys, ok := action["shapeKeys"].([]any)
	if !ok {
		return
	}
	for _, v := range keys {
		key := Obj(v)
		if rows, ok := key["points"].([]any); ok {
			if p := trajectory.PackVertices(rows); p != nil {
				key["points"] = p
			}
		}
	}
	if track := trajectory.PackContours(keys); track != nil {
		action["shapeKeys"] = track
	}
}

func compactAppearance(appearance O) {
	g := Obj(appearance["geometry"])
	if rows, ok := g["points"].([]any); ok {
		if path := trajectory.PackVertices(rows); path != nil {
			g["points"] = path
		}
	}
}

// CompactPlaybackState takes a freshly decoded, privately owned base.
// Flattened plans store later pages in transition bases, with the same
// appearance under the projected spelling instead of the editor spelling.
func CompactPlaybackState(base State) {
	for _, element := range base.Elements {
		compactAppearance(Obj(element["x-appearance"]))
	}
}

func compactScene(scene O) {
	for _, raw := range List(Obj(scene["base"])["elements"]) {
		compactAppearance(Obj(Obj(raw)["appearance"]))
	}
	for _, v := range List(scene["steps"]) {
		for _, raw := range List(Obj(v)["motion"]) {
			CompactMotionPaths(Obj(raw))
		}
	}
}
func compactPaths(d O, only string) {
	if d["schemaVersion"] != PresentationVersion {
		return
	}
	for _, v := range List(d["scenes"]) {
		if sc := Obj(v); only == "" || sc["id"] == only {
			compactScene(sc)
		}
	}
}

// The four simple value alternatives in motion.schema.json are disjoint.
// Keep transformed positions (scale or rotateZ) on the general path.
func simpleKeyValue(v any) bool {
	inRange := func(x float64) bool { return x >= -1e7 && x <= 1e7 }
	switch val := v.(type) {
	case float64:
		return inRange(val)
	case bool:
		return true
	case string:
		return trajectory.SimpleColor(val)
	case O:
		x, xok := val["x"].(float64)
		y, yok := val["y"].(float64)
		return len(val) == 2 && xok && yok && inRange(x) && inRange(y)
	}
	return false
}

// Dense tracks commonly contain thousands of simple {t,value} or
// {t,points,closed?,keepStart?} records. Validate the tail in place, keeping
// the two required rows in the JSON schema view. Only take this path for
// the exact subset covered by TestDenseKeySchema. Unknown keys, invalid
// bounds, easing, handles, trimming etc. retain the original array and
// diagnostics. The compiler always receives ALL rows for timeline checks.
func checkedKeyTail(rows []any, shape bool) bool {
	return len(rows) > 2 && checkedKeys(rows, shape, 2)
}

func checkedKeys(rows []any, shape bool, skip int) bool {
	if len(rows) < 2 || len(rows) > 512 || shape && len(rows) > 128 {
		return false
	}
	for _, v := range rows[skip:] {
		key := Obj(v)
		t, ok := key["t"].(float64)
		if !ok || !(t >= 0 && t <= 1) {
			return false
		}
		if !shape {
			if len(key) != 2 || !simpleKeyValue(key["value"]) {
				return false
			}
			continue
		}
		n := 2
		for _, flag := range []string{"closed", "keepStart"} {
			if _, yes := key[flag].(bool); yes {
				n++
			}
		}
		points, _ := key["points"].(*trajectory.Path)
		if n != len(key) || !points.UnitVertices() {
			return false
		}
	}
	return true
}

// Dense steps often have hundreds of simple tracks. For the strict
// single-target subset below every field can be checked in place without
// allocating a JSON validator per object. Enums come from the same motion
// schema. A single unexpected field, optional construct or invalid value
// leaves the entire step on the ordinary path, including its row numbers.
// See TestSimpleTrackSchema for the array and action constraints.
func checkedTracks(actions []any) bool {
	if len(actions) < 16 || len(actions) > 1024 {
		return false
	}
	defs := Obj(motionContract()["$defs"])
	props := Obj(Obj(defs["action"])["properties"])
	enums := func(key string) []any { return List(Obj(props[key])["enum"]) }
	properties, eases := enums("property"), enums("ease")
	clock := func(v any) bool {
		t, ok := v.(float64)
		return ok && t >= 0 && t <= 600000 && t == math.Trunc(t)
	}
	id := func(v any) bool { s := Str(v); return len(s) >= 1 && len(s) <= 512 }
	for _, raw := range actions {
		a := Obj(raw)
		ids, _ := a["targets"].([]any)
		if a["version"] != 1. || !id(a["id"]) || len(ids) != 1 || !id(ids[0]) ||
			!clock(a["at"]) || !clock(a["durationMs"]) || !slices.Contains(eases, any(Str(a["ease"]))) {
			return false
		}
		switch a["kind"] {
		case "keyframes":
			rows, _ := a["keys"].([]any)
			_, packed := a["keys"].(*trajectory.Linear)
			if len(a) != 9 || !slices.Contains(properties, any(Str(a["property"]))) || !packed && !checkedKeys(rows, false, 0) {
				return false
			}
		case "shapePath":
			rows, _ := a["shapeKeys"].([]any)
			_, packed := a["shapeKeys"].(*trajectory.Contours)
			if len(a) != 8 || !packed && !checkedKeys(rows, true, 0) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// UnitVertices has already checked the required coordinates, their bounds,
// the absence of any extra keys and the array length. Keep the schema's
// minimum number of points in its view without expanding dense tracks.
// Tuples with handles and subpaths always retain their original diagnostics.
func shapeSchemaView(keys []any) []any {
	var view []any
	if checkedKeyTail(keys, true) {
		keys = keys[:2]
	}
	for i, row := range keys {
		key := Obj(row)
		p, ok := key["points"].(*trajectory.Path)
		if !ok {
			continue
		}
		if view == nil {
			view = slices.Clone(keys)
		}
		k := maps.Clone(key)
		if p.UnitVertices() {
			k["points"] = checkedVertices
		} else {
			k["points"] = p.JSONList()
		}
		view[i] = k
	}
	if view == nil {
		return keys
	}
	return view
}

var checkedVertices = []any{O{"x": 0., "y": 0.}, O{"x": 1., "y": 1.}}

// The base outline of a freeform shape uses the same normalized vertex
// contract as a shape key, with a higher row limit. Only simple coordinate
// pairs qualify. The first two vertices and all other fields go through
// the ordinary schema, including every handle and contour break.
func geometrySchemaView(elements []any) []any {
	var view []any
outer:
	for i, item := range elements {
		el := Obj(item)
		app := Obj(el["appearance"])
		g := Obj(app["geometry"])
		var checked []any
		if p, ok := g["points"].(*trajectory.Path); ok {
			if p.UnitVertices() {
				checked = checkedVertices
			} else {
				checked = p.JSONList()
			}
		} else {
			rows, _ := g["points"].([]any)
			if len(rows) <= 2 || len(rows) > 4096 {
				continue
			}
			for _, row := range rows[2:] {
				p := Obj(row)
				x, xok := p["x"].(float64)
				y, yok := p["y"].(float64)
				if len(p) != 2 || !xok || !yok || !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
					continue outer
				}
			}
			checked = rows[:2]
		}
		if view == nil {
			view = slices.Clone(elements)
		}
		el, app, g = maps.Clone(el), maps.Clone(app), maps.Clone(g)
		g["points"] = checked
		app["geometry"] = g
		el["appearance"] = app
		view[i] = el
	}
	return view
}

// A packed array consists entirely of numeric rows checked by trajectory.Pack.
// Only omit the item checks in that case. Present original values on errors
// (including array length violations). Timing is checked on the original path
// in validateKeyTimes. Never replace coordinates in the authored scene.
func pathSchemaView(d O) O {
	scenes, ok := d["scenes"].([]any)
	if !ok {
		return d
	}
	var view []any
	for i, v := range scenes {
		sc := Obj(v)
		steps, _ := sc["steps"].([]any)
		var nextSteps []any
		for j, s := range steps {
			step := Obj(s)
			actions, _ := step["motion"].([]any)
			var nextActions []any
			if checkedTracks(actions) {
				nextActions = []any{}
				actions = nil
			}
			for m, item := range actions {
				action := Obj(item)
				var next O
				if keys, ok := action["keys"].(*trajectory.Linear); ok {
					next = maps.Clone(action)
					next["keys"] = []any{keys.Row(0), keys.Row(keys.Len() - 1)}
				} else if keys, _ := action["keys"].([]any); checkedKeyTail(keys, false) {
					next = maps.Clone(action)
					next["keys"] = keys[:2]
				}
				if keys, ok := action["shapeKeys"].(*trajectory.Contours); ok {
					if next == nil {
						next = maps.Clone(action)
					}
					next["shapeKeys"] = shapeSchemaView([]any{keys.Row(0), keys.Row(keys.Len() - 1)})
				} else if keys, _ := action["shapeKeys"].([]any); len(keys) != 0 {
					if next == nil {
						next = maps.Clone(action)
					}
					next["shapeKeys"] = shapeSchemaView(keys)
				}
				for _, k := range coordinateFields {
					p, packed := action[k].(*trajectory.Path)
					if !packed {
						continue
					}
					if next == nil {
						next = maps.Clone(action)
					}
					if p.Len() > 256 && k != "controlPoints" {
						next[k] = p.JSONList()
					} else {
						next[k] = []any{}
					}
				}
				if next != nil {
					if nextActions == nil {
						nextActions = slices.Clone(actions)
					}
					nextActions[m] = next
				}
			}
			if nextActions != nil {
				if nextSteps == nil {
					nextSteps = slices.Clone(steps)
				}
				next := maps.Clone(step)
				next["motion"] = nextActions
				nextSteps[j] = next
			}
		}
		base := Obj(sc["base"])
		elements, _ := base["elements"].([]any)
		nextElements := geometrySchemaView(elements)
		if nextSteps != nil || nextElements != nil {
			if view == nil {
				view = slices.Clone(scenes)
			}
			next := maps.Clone(sc)
			if nextSteps != nil {
				next["steps"] = nextSteps
			}
			if nextElements != nil {
				base = maps.Clone(base)
				base["elements"] = nextElements
				next["base"] = base
			}
			view[i] = next
		}
	}
	if view != nil {
		d = maps.Clone(d)
		d["scenes"] = view
	}
	return d
}

func packedTimeIndex(v any) (int, bool) {
	p, ok := v.(*trajectory.Path)
	if !ok {
		return -1, false
	}
	return p.InvalidTimeIndex(), true
}
