package engine

import (
	"errors"
	"math"
	"slices"
	"strconv"
)

// EventsAt distinguishes a base-only trigger (stepId == "") from one
// without a stepId, which remains accessible at every stop.
func EventsAt(scene Object, stepID string) []Object {
	var out []Object
	for _, row := range list(scene["events"]) {
		event := obj(row)
		on := obj(event["on"])
		if !has(on, "stepId") || on["stepId"] == stepID {
			out = append(out, event)
		}
	}
	return out
}
func (t *transaction) selectIDs(ids []any, sid string, view any) error {
	if ids == nil || len(ids) > 4096 {
		return errors.New("INVALID_VALUE")
	}
	for _, id := range ids {
		if _, ok := id.(string); !ok {
			return errors.New("INVALID_VALUE")
		}
	}
	l := t.local()
	if l["selectedScene"] == sid && l["selectedView"] == view && slices.Equal(list(l["selected"]), ids) {
		return nil
	}
	l["selected"], l["selectedScene"] = ids, sid
	if view == nil {
		delete(l, "selectedView")
	} else {
		l["selectedView"] = view
	}
	return t.fire(Object{"type": "selection", "sceneId": sid, "viewId": view, "elementId": or(entry(ids, 0), ""), "selection": ids})
}
func filterHighlights(items []any, sid string) []any {
	out := make([]any, 0, len(items))
	for _, v := range items {
		if obj(v)["sceneId"] == sid {
			out = append(out, v)
		}
	}
	return out
}
func (t *transaction) emphasize(id, sid string, explicit []any) {
	l := t.local()
	match := []any{}
	if explicit != nil {
		for _, eid := range explicit {
			match = append(match, Object{"sceneId": sid, "elementId": eid})
		}
	} else if id != "" {
		match = Related(list(Meta(t.plan)["x-links"]), sid, id)
	}
	l["highlights"] = match
	if obj(l["sync"])["highlight"] == false {
		l["highlights"] = filterHighlights(match, sid)
	}
	l["unmatched"] = id != "" && explicit == nil && len(list(t.scene()["views"])) > 0 && len(match) == 1
}
func (t *transaction) trackTime(target Object) float64 {
	if has(target, "ms") {
		return ScenePosition(Subplan(t.plan, str(target["sceneId"])), int(num(target["step"], 0)), num(target["ms"], 0))
	}
	parent := obj(obj(t.local()["soloClock"])["parent"])
	return ScenePosition(t.line(), t.current(), num(parent["positionMs"], t.ms()))
}
func (t *transaction) syncInputs() {
	update := func(dest Object) {
		src := Scene(t.plan, str(dest["sceneId"]))
		if dest != nil && len(list(src["simulations"])) > 0 {
			dest["vars"] = SimulationVars(dest, src, t.trackTime(dest))
		}
	}
	update(t.local())
	for _, c := range obj(t.local()["columns"]) {
		update(obj(c))
	}
}
func (t *transaction) variable(scene Object, id any) Object {
	for _, v := range Variables(t.plan, scene) {
		if obj(v)["id"] == id {
			return obj(v)
		}
	}
	return nil
}
func (t *transaction) assign(dest, scene, def Object, value any, record bool) error {
	vars := obj(dest["vars"])
	if SharedDef(def) {
		vars = obj(t.x["shared"])
	}
	if vars == nil {
		return errors.New("INVALID_CURSOR")
	}
	id := str(def["id"])
	vars[id] = value
	if record && len(list(scene["simulations"])) > 0 {
		return RecordSimulationInput(dest, scene, t.trackTime(dest), id, value)
	}
	return nil
}
func (t *transaction) fire(evt Object) error {
	l := t.local()
	target := l
	sid := str(or(evt["sceneId"], l["sceneId"]))
	step := t.stepID()
	if channel := obj(obj(l["columns"])[str(evt["viewId"])]); channel != nil {
		target = channel
		sid = str(channel["sceneId"])
		step = documentStep(Subplan(t.plan, sid), int(num(channel["step"], 0)))
	}
	source := Scene(t.plan, sid)
	events := EventsAt(source, step)
	ctx := Context{Vars: obj(target["vars"]), Shared: obj(t.x["shared"]), Tables: obj(Meta(t.plan)["x-tables"]), Input: evt}
	if len(events) > 0 && len(list(source["bindings"])) > 0 {
		var issues []string
		bindings := ResolveBindings(source, ctx, &issues)
		ctx.Ref = func(key string) (any, error) { return bindings[key], nil }
	}
	evaluate := func(expr, fallback any) any {
		v, err := Evaluate(expr, ctx)
		if err != nil {
			if t.notice == "" {
				t.notice = err.Error()
			}
			return fallback
		}
		return v
	}
	active := evt["type"] == "activate"
	hover := active && !slices.ContainsFunc(events, func(e Object) bool {
		on := obj(e["on"])
		return (on["type"] == "activate" || on["type"] == "click") && (!truth(on["elementId"]) || on["elementId"] == evt["elementId"])
	})
	// All guards see the same snapshot, then an action can read a previous
	// assignment in this batch. Mark every match before recursively dispatching.
	var matches []Object
	for _, e := range events {
		on := obj(e["on"])
		if evt["type"] == "widget" {
			if e["id"] != evt["eventId"] {
				continue
			}
		} else {
			match := on["type"] == evt["type"] || hover && on["type"] == "hover" || active && (on["type"] == "click" || on["type"] == "key" && truth(evt["key"]))
			if !match || truth(on["elementId"]) && on["elementId"] != evt["elementId"] || truth(on["key"]) && on["key"] != evt["key"] {
				continue
			}
		}
		if has(e, "when") && !truth(evaluate(e["when"], or(e["fallback"], false))) {
			continue
		}
		key := [2]string{sid, str(e["id"])}
		if t.visited[key] || len(t.visited) > 128 {
			return errors.New("EVENT_LOOP")
		}
		t.visited[key] = true
		matches = append(matches, e)
	}
	for _, e := range matches {
		t.changed = true
		for _, v := range list(e["actions"]) {
			a := obj(v)
			element := or(a["elementId"], evt["elementId"])
			switch a["type"] {
			case "openScene", "return", "home", "jump":
				if err := t.navigate(a); err != nil {
					return err
				}
			case "select":
				if err := t.selectIDs(list(or(a["ids"], []any{element})), sid, evt["viewId"]); err != nil {
					return err
				}
			case "highlight":
				t.emphasize(str(element), sid, list(a["ids"]))
			case "setVariable":
				d := t.variable(source, a["variableId"])
				if d == nil {
					return errors.New("DANGLING_VARIABLE")
				}
				fallback, err := Initial(d)
				if err != nil {
					return err
				}
				value := evaluate(or(a["expr"], a["value"]), or(a["fallback"], fallback))
				value, err = ValueFor(d, value)
				if err != nil {
					return err
				}
				if err = t.assign(target, source, d, value, true); err != nil {
					return err
				}
			default:
				action := a
				if a["viewId"] == nil && evt["viewId"] != nil {
					action = merge(a, Object{"viewId": evt["viewId"]})
				}
				if err := t.control(action, false); err != nil {
					return err
				}
			}
		}
	}
	if active && truth(evt["elementId"]) && len(matches) == 0 {
		if !truth(l["tracking"]) {
			t.emphasize(str(evt["elementId"]), sid, nil)
		}
		t.changed = true
		return t.selectIDs([]any{evt["elementId"]}, sid, evt["viewId"])
	}
	return nil
}

func (t *transaction) widget(dest, def, a Object) error {
	w := find(def, "controls", str(a["controlId"]))
	if w == nil {
		return errors.New("DANGLING_CONTROL")
	}
	value := a["value"]
	if w["kind"] != "button" {
		variable := t.variable(def, w["variableId"])
		var err error
		value, err = ValueFor(variable, value)
		if err != nil {
			return err
		}
		if w["kind"] == "slider" || w["kind"] == "handle" {
			lo, hi, step := num(w["min"], 0), num(w["max"], 100), num(w["step"], 1)
			n := num(value, math.NaN())
			if !finite(n) || n < lo || n > hi || step <= 0 {
				return errors.New("INVALID_RANGE")
			}
			n = lo + math.Round((n-lo)/step)*step
			n, _ = strconv.ParseFloat(strconv.FormatFloat(n, 'g', 13, 64), 64)
			value = clamp(n, lo, hi)
		}
		if choices := list(w["options"]); w["kind"] == "options" && len(choices) > 0 && !slices.ContainsFunc(choices, func(x any) bool { return same(x, value) }) {
			return errors.New("INVALID_ENUM")
		}
		if err = t.assign(dest, def, variable, value, true); err != nil {
			return err
		}
	}
	if truth(w["eventId"]) {
		return t.fire(Object{"type": "widget", "eventId": w["eventId"], "value": value, "viewId": a["viewId"], "elementId": w["elementId"]})
	}
	return nil
}

func (t *transaction) control(a Object, direct bool) error {
	l := t.local()
	col := obj(obj(l["columns"])[str(a["viewId"])])
	if truth(a["viewId"]) && col == nil {
		return errors.New("DANGLING_VIEW")
	}
	dest := col
	if dest == nil {
		dest = l
	}
	def := Scene(t.plan, str(dest["sceneId"]))
	affected := []Object{dest}
	if col != nil && truth(l["linked"]) {
		affected = nil
		for _, v := range obj(l["columns"]) {
			if item := obj(v); item != nil {
				affected = append(affected, item)
			}
		}
	}
	t.changed = true
	switch a["type"] {
	case "widget":
		return t.widget(dest, def, a)
	case "resetControls":
		if obj(dest["vars"]) == nil {
			return errors.New("INVALID_CURSOR")
		}
		ResetSimulationInputs(dest, def, obj(dest["vars"]))
		for _, v := range list(def["controls"]) {
			variable := t.variable(def, obj(v)["variableId"])
			if variable == nil {
				continue
			}
			init, err := Initial(variable)
			if err != nil {
				return err
			}
			if err = t.assign(dest, def, variable, init, false); err != nil {
				return err
			}
		}
	case "visitPage":
		n, err := checkedIndex(a["index"], len(t.plan.Stops)-1)
		if err != nil {
			return err
		}
		if len(list(t.x["stack"])) >= 8 {
			return errors.New("SCENE_DEPTH")
		}
		t.push(true)
		return t.position(n, false, false, true)
	case "hold":
		if t.data["status"] == "paused" {
			t.data["status"] = "playing"
		} else {
			t.pause()
		}
	case "return", "home":
		return t.navigate(a)
	case "toggleLayer":
		layers, id := obj(dest["layers"]), str(a["layerId"])
		if !has(layers, id) {
			return errors.New("DANGLING_LAYER")
		}
		if _, ok := a["visible"].(bool); has(a, "visible") && !ok {
			return errors.New("INVALID_VALUE")
		}
		layers[id] = or(a["visible"], !truth(layers[id]))
	case "track":
		l["tracking"] = or(a["locked"], !truth(l["tracking"]))
		if !truth(l["tracking"]) {
			l["highlights"], l["selected"], l["unmatched"] = []any{}, []any{}, false
		}
		if truth(a["shared"]) || truth(t.x["sharedTrack"]) {
			t.x["sharedTrack"] = l["highlights"]
		}
	case "sync":
		sync, key := obj(l["sync"]), str(a["key"])
		if sync == nil || key != "stage" && key != "time" && key != "highlight" {
			return errors.New("INVALID_VALUE")
		}
		sync[key] = truth(a["value"])
		if !truth(sync["highlight"]) && truth(l["selectedScene"]) {
			l["highlights"] = filterHighlights(list(l["highlights"]), str(l["selectedScene"]))
		}
	case "compare":
		return t.compare(a)
	case "columnStep":
		return t.columnStep(col, a)
	case "setStage":
		if err := t.finishColumn(); err != nil {
			return err
		}
		id, progress := str(a["stageId"]), num(or(a["progress"], 1.), math.NaN())
		if direct {
			return t.scrubStage(id, progress)
		}
		return SetStage(t.plan, t.scene(), l, id, progress)
	case "viewport":
		factor, pt := num(a["factor"], 0), list(a["point"])
		if !finite(factor) || factor <= 0 || len(pt) != 2 {
			return errors.New("INVALID_VALUE")
		}
		for _, v := range pt {
			if !number(v) || num(v, 0) < 0 || num(v, 0) > 1 {
				return errors.New("INVALID_VALUE")
			}
		}
		t.pause()
		if col != nil {
			for _, item := range affected {
				item["viewport"] = ZoomAt(obj(item["viewport"]), factor, pt)
			}
		} else {
			t.data["view"] = ZoomAt(obj(t.data["view"]), factor, pt)
		}
	case "camera":
		t.pause()
		pose, err := validPose(obj(a["camera"]))
		if err != nil {
			return err
		}
		for _, item := range affected {
			item["camera"] = merge(obj(item["camera"]), pose)
		}
	case "fan":
		if !number(a["spacing"]) {
			return errors.New("INVALID_VALUE")
		}
		t.pause()
		for _, item := range affected {
			item["fan"] = clamp(num(a["spacing"], 0), -2048, 2048)
		}
	case "space":
		t.pause()
		return spaceControl(dest, def, a)
	case "restore":
		clear := func(c Object) {
			for _, k := range []string{"viewport", "camera", "effects", "fan"} {
				delete(c, k)
			}
		}
		clear(l)
		for _, v := range obj(l["columns"]) {
			clear(obj(v))
		}
		t.data["view"] = unitView()
	case "reset":
		if err := t.finishColumn(); err != nil {
			return err
		}
		t.enter(str(l["sceneId"]))
		t.local()["step"] = l["step"]
		if err := t.syncStage(); err != nil {
			return err
		}
		t.clean()
	default:
		return errors.New("INVALID_ACTION")
	}
	return nil
}

func spaceControl(dest, def, a Object) error {
	items := list(dest["effects"])
	if items == nil {
		items = []any{}
	}
	switch a["action"] {
	case "restoreCamera", "assemble":
		kinds := []string{"focus", "orbit", "front"}
		if a["action"] == "assemble" {
			delete(dest, "fan")
			kinds = []string{"stack", "peel", "explode"}
		} else {
			delete(dest, "camera")
		}
		for i := len(items) - 1; i >= 0; i-- {
			if slices.Contains(kinds, str(obj(items[i])["action"])) {
				items = slices.Delete(items, i, i+1)
				break
			}
		}
	case "explode", "stack", "peel", "focus", "orbit", "front", "flip":
		if len(items) >= 64 {
			return errors.New("EXPRESSION_LIMIT")
		}
		event := copyObj(a)
		if event["ids"] == nil {
			ids := []any{}
			for _, v := range list(def["planes"]) {
				ids = append(ids, obj(v)["id"])
			}
			event["ids"] = ids
		}
		items = append(items, event)
	default:
		return errors.New("INVALID_ACTION")
	}
	dest["effects"] = items
	return nil
}

func validPose(o Object) (Object, error) {
	pose := Object{}
	for k, r := range map[string][2]float64{"x": {-1e7, 1e7}, "y": {-1e7, 1e7}, "zoom": {.001, 128}, "perspective": {100, 1e7}, "roll": {-360, 360}, "tiltX": {-85, 85}, "tiltY": {-85, 85}} {
		if !has(o, k) {
			continue
		}
		if !number(o[k]) {
			return nil, errors.New("INVALID_CAMERA")
		}
		pose[k] = clamp(num(o[k], 0), r[0], r[1])
	}
	if len(pose) == 0 {
		return nil, errors.New("INVALID_CAMERA")
	}
	return pose, nil
}

func ZoomAt(view Object, factor float64, point []any) Object {
	prev := num(view["zoom"], 1)
	zoom := clamp(prev*factor, 1, 8)
	if zoom == 1 || prev <= 0 {
		return unitView()
	}
	old := list(view["center"])
	center := []any{.5, .5}
	for i := range center {
		center[i] = clamp(num(entry(old, i), .5)+(num(entry(point, i), .5)-.5)*(1/prev-1/zoom), 0, 1)
	}
	return Object{"zoom": zoom, "center": center}
}
