package engine

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/expr"
)

var markup = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func numericField(key string) bool {
	return oneOf(key, "x", "y", "z", "w", "h", "scale", "rotateX", "rotateY", "rotateZ", "opacity", "zoom", "tiltX", "tiltY", "roll", "perspective", "fontSize", "strokeWidth", "radius")
}
func typed(key string, value any) (any, error) {
	if !numericField(key) {
		return value, nil
	}
	n := num(value, math.NaN())
	if !finite(n) {
		switch {
		case value == true:
			n = 1
		case value == false || value == "":
			n = 0
		default:
			var err error
			n, err = expr.Numeric(value)
			if err != nil {
				return nil, err
			}
		}
	}
	switch key {
	case "opacity":
		return unit(n), nil
	case "perspective":
		return clamp(n, 100, 1e7), nil
	case "zoom", "scale":
		return clamp(n, .001, 128), nil
	case "w", "h", "fontSize":
		return clamp(n, 1, 1e5), nil
	case "tiltX", "tiltY":
		return clamp(n, -85, 85), nil
	}
	return clamp(n, -1e7, 1e7), nil
}

func sceneBase(p *Plan, sid string) State {
	if root, _ := Address(p, 0); sid == "" || sid == root {
		return p.Base
	}
	for i, s := range p.Steps {
		if s.Transition != nil && i+1 < len(p.Stops) && p.Stops[i+1].SceneID == sid {
			return s.Transition.Base
		}
	}
	if child := Subplan(p, sid); child != p {
		return child.Base
	}
	return State{}
}
func frameContext(p *Plan, s State, local, shared, clock Object) Context {
	base := sceneBase(p, str(local["sceneId"]))
	return Context{Vars: obj(local["vars"]), Shared: shared, Clock: clock, Tables: obj(Meta(p)["x-tables"]),
		Field: func(id, key, read string) any {
			item := s.Elements[id]
			if read == "base" {
				item = base.Elements[id]
			}
			if strings.HasPrefix(key, "style.") {
				return obj(item["style"])[key[6:]]
			}
			return item[key]
		}}
}
func bindState(scene Object, initial State, ctx Context, issues *[]string, w, h float64) State {
	if len(list(scene["bindings"])) == 0 {
		return initial
	}
	values := ResolveBindings(scene, ctx, issues)
	next := fork(initial)
	next.Camera = merge(initial.Camera, nil)
	focus := ""
	for _, raw := range list(scene["bindings"]) {
		b := obj(raw)
		prop, id, key := str(b["property"]), str(b["targetId"]), BindingKey(b)
		v := values[key]
		set := func(dst Object, field string) {
			value, err := typed(field, v)
			if err != nil {
				*issues = append(*issues, err.Error()+" "+key)
			} else {
				dst[field] = value
			}
		}
		if id == "camera" {
			if prop == "target" {
				if a := list(v); a != nil {
					focus = str(entry(a, 0))
				} else {
					focus = text(v)
				}
			} else {
				set(next.Camera, prop)
			}
			continue
		}
		src := next.Elements[id]
		if src == nil {
			continue
		}
		o := maps.Clone(src)
		next.Elements[id] = o
		switch prop {
		case "text", "content", "value":
			field := "content"
			if o["type"] == "shape" {
				field = "text"
			}
			o[field] = markup.Replace(text(v))
			switch o["x-kind"] {
			case "code", "equation":
				o["x-source"] = text(v)
			case "markdown":
				o["x-source"] = o[field]
			}
		case "label":
			o["label"] = text(v)
		case "visible":
			o["visible"] = truth(v)
		case "data":
			if data := obj(o["x-dataset"]); data != nil {
				rows := slices.Clone(list(data["rows"]))
				for i, row := range rows {
					if obj(row)["id"] == b["rowId"] {
						rows[i] = merge(obj(row), Object{"values": merge(obj(obj(row)["values"]), Object{str(b["columnId"]): v})})
					}
				}
				o["x-dataset"] = merge(data, Object{"rows": rows})
			}
		default:
			if strings.HasPrefix(prop, "style.") {
				style := merge(obj(o["style"]), nil)
				set(style, prop[6:])
				o["style"] = style
			} else if numericField(prop) {
				set(o, prop)
			}
		}
	}
	if focus != "" && next.Elements[focus] != nil {
		next.Camera = fitCamera(next, w, h, Object{"action": "focus", "ids": []any{focus}})
	}
	return next
}

// Live samples one set of variable, diagram, motion and spatial bindings.
// The solver, scene clock and field readers never depend on the last paint.
func (d *Deck) Live(root *Plan, f Frame, local, x Object, issues *[]string) Frame {
	info := Scene(root, str(local["sceneId"]))
	shared := obj(x["shared"])
	ms := num(f.Clock["sceneMs"], 0)
	updated := false
	if len(list(info["simulations"])) > 0 {
		local = merge(local, Object{"vars": SimulationVars(local, info, ms)})
	}
	s := f.State
	if len(list(info["bindings"])) > 0 {
		s = bindState(info, s, frameContext(root, s, local, shared, f.Clock), issues, d.Width, d.Height)
		updated = true
	}
	d.diagrams.activate(info)
	if rows := list(info["diagrams"]); len(rows) > 0 {
		scale := f.Scale
		if scale <= 0 {
			scale = 1
		}
		s = d.diagrams.state(s, rows, frameContext(root, s, local, shared, f.Clock), issues, scale)
		updated = true
	}
	if len(list(info["simulations"])) > 0 {
		s = d.simulations.State(s, info, ms, list(local["simulationInputs"]), issues, num(f.Clock["stepProgress"], 0) == 1)
		updated = true
	}
	if updated || !f.Constrained {
		sample := f
		sample.State = s
		s = constrain(sample, int(num(local["step"], 0)), d.Width, d.Height).State
	}
	changed := false
	for _, raw := range list(info["motionControls"]) {
		rule := obj(raw)
		id, k := str(rule["targetId"]), str(rule["variableId"])
		v := or(obj(local["vars"])[k], shared[k])
		rows := f.Motion[id]
		if !number(v) || len(rows) == 0 {
			continue
		}
		if !changed {
			f.Motion = maps.Clone(f.Motion)
			changed = true
		}
		value := num(v, 0)*num(rule["factor"], 1) + num(rule["offset"], 0)
		if rule["property"] == "count" {
			value = math.Floor(value + .5)
		}
		rows = slices.Clone(rows)
		for i, m := range rows {
			if a := obj(m["a"]); a["id"] == rule["actionId"] {
				rows[i] = merge(m, Object{"a": merge(a, Object{str(rule["property"]): value})})
			}
		}
		f.Motion[id] = rows
	}
	for _, preset := range list(local["effects"]) {
		s = spatialPose(s, d.Width, d.Height, obj(preset))
	}
	if truth(local["fan"]) {
		var targets []any
		for _, v := range list(info["planes"]) {
			targets = append(targets, obj(v)["id"])
		}
		s = spatialPose(s, d.Width, d.Height, Object{"action": "explode", "ids": targets, "spacing": local["fan"]})
	}
	if pose := obj(local["camera"]); pose != nil {
		s.Camera = merge(s.Camera, pose)
	}
	f.State, f.Layers = s, obj(local["layers"])
	if f.Spatial != nil {
		f.Spatial = merge(obj(info["spatial"]), f.Spatial)
	} else {
		f.Spatial = obj(info["spatial"])
	}
	return f
}

func (d *Deck) liveBoundary(root *Plan, i int, ms float64, local, x Object, issues *[]string, scale float64) (Frame, bool) {
	st := d.step(i)
	if st.Transition == nil || ms >= float64(st.Duration) || i >= len(d.Plan.Stops) {
		return Frame{}, false
	}
	active := func(i int) bool {
		info := Scene(root, d.Plan.Stops[i].SceneID)
		for _, k := range []string{"simulations", "composites", "diagrams", "bindings", "motionControls"} {
			if len(list(info[k])) > 0 {
				return true
			}
		}
		return false
	}
	from, to := active(i-1), active(i)
	if !from && !to {
		return Frame{}, false
	}
	frame := d.crossPage(i, ms, func(f Frame, index int) Frame {
		if (index == i && !to) || (index != i && !from) {
			return f
		}
		side := local
		if d.Plan.Stops[index].SceneID != local["sceneId"] {
			side = obj(InitExplore(d.Plan, index)["local"])
		}
		f.Scale = scale
		return d.Live(root, f, side, x, issues)
	})
	if frame.Mix != nil && from != to {
		frame.Mix.fixed = d.boundary(i)
		frame.Mix.liveFrom, frame.Mix.liveTo = from, to
	}
	return frame, true
}
func (d *Deck) cameraOverride(id string, options Object) (Object, error) {
	c := obj(options["camera"])
	if truth(options["preview"]) && c != nil {
		for k, v := range c {
			if !has(d.Plan.Base.Camera, k) || !number(v) {
				return nil, errors.New("INVALID_CAMERA")
			}
		}
		if num(c["zoom"], 1) <= 0 || num(c["perspective"], 100) < 100 {
			return nil, errors.New("INVALID_CAMERA")
		}
	}
	key := str(options["named_view"])
	if key == "" {
		return c, nil
	}
	views := or(Scene(d.Plan, id)["namedViews"], Meta(d.Plan)["x-namedViews"])
	view := find(Object{"views": views}, "views", key)
	if view == nil || truth(view["private"]) || c != nil {
		return nil, errors.New("UNKNOWN_CAMERA_VIEW")
	}
	c = Object{}
	copyFields(c, obj(view["camera"]), "x", "y", "zoom", "tiltX", "tiltY", "roll", "perspective")
	return c, nil
}

// Replay reconstructs an inspectable cursor for exports and headless previews.
func (d *Deck) Replay(index int, ms float64, options Object) (Object, error) {
	p := d.Plan
	if obj(Meta(p)["x-scenes"]) == nil {
		return nil, nil
	}
	j := NewJourney(p, false)
	s, _ := j.Run(nil, Object{"type": "start", "value": float64(index), "static": true})
	if code := str(obj(s["explore"])["problem"]); code != "" {
		return nil, errors.New(code)
	}
	if ms < num(s["durationMs"], 0) {
		s["positionMs"], s["status"] = ms, "paused"
	}
	var actions []any
	if stage := str(or(options["stage"], options["stage_id"])); stage != "" {
		actions = append(actions, Object{"type": "setStage", "stageId": stage, "progress": or(options["progress"], 1.)})
	}
	actions = append(actions, list(options["interactions"])...)
	if truth(options["mode"]) {
		actions = append(actions, Object{"type": "compare", "mode": options["mode"], "ids": or(options["view_ids"], []any{})})
	}
	for _, v := range actions {
		a := obj(v)
		switch a["type"] {
		case "seekMs":
			n := num(a["value"], -1)
			if !finite(n) || n < 0 || n > num(s["durationMs"], 0) {
				return nil, errors.New("INVALID_POSITION")
			}
			s["positionMs"], s["status"] = n, "paused"
			continue
		case "next", "prev", "jump", "reset", "settle":
		default:
			a = Object{"type": "event", "event": a}
		}
		s, _ = j.Run(s, a)
		if code := str(obj(s["explore"])["problem"]); code != "" {
			return nil, errors.New(code)
		}
	}
	x := obj(s["explore"])
	local := obj(x["local"])
	if truth(local["followMs"]) {
		next, err := AtStageTime(p, Scene(p, str(local["sceneId"])), local, num(s["positionMs"], 0))
		if err != nil {
			return nil, err
		}
		local = next
		x["local"] = local
	}
	if options["view_step"] != nil {
		col := obj(obj(local["columns"])[str(entry(list(local["active"]), 0))])
		if col == nil || local["mode"] != "single" {
			return nil, errors.New("DANGLING_VIEW")
		}
		sub := Subplan(p, str(col["sceneId"]))
		step, err := checkedIndex(options["view_step"], len(sub.Steps))
		if err != nil {
			return nil, errors.New("INVALID_STATES")
		}
		delete(local, "followMs")
		delete(local, "soloClock")
		col["missing"], col["step"], col["ms"] = false, float64(step), Duration(sub, step)
	}
	return s, nil
}
