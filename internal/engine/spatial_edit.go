package engine

import (
	"maps"
	"math"
	"slices"
	"strconv"
)

// SpatialDraft produces editable operations and an exact, reversible snapshot
// of the affected fields. Live playback and authoring use the same fit.
func (d *Deck) SpatialDraft(index int, req Object) Object {
	s := d.State(index)
	source := obj(req["source"])
	order := selected(s, list(source["ids"]), true)
	ids := make([]any, len(order))
	for i, id := range order {
		ids[i] = id
	}
	settings := merge(source, Object{"ids": ids})
	if truth(settings["reverse"]) {
		slices.Reverse(order)
	}
	to, before := Object{}, Object{}
	if origin := obj(req["origin"]); origin != nil {
		to, before = obj(origin["before"]), obj(origin["to"])
		// Map ordering is not a timeline. Replay a saved recipe in its authored order.
		old := list(origin["ids"])
		if len(old) > 0 {
			order = order[:0]
			for _, id := range old {
				order = append(order, str(id))
			}
			if truth(origin["reverse"]) {
				slices.Reverse(order)
			}
		}
	} else {
		dest, saved := Object{}, Object{}
		to["elements"], before["elements"] = dest, saved
		pose := spatialPose(s, d.Width, d.Height, settings)
		if oneOf(settings["action"], "front", "camera", "restoreCamera", "focus", "orbit") {
			to["camera"], before["camera"] = pose.Camera, s.Camera
		} else {
			axis := str(or(settings["axis"], "z"))
			field := axis
			flip := settings["action"] == "flip"
			if flip {
				field = "rotateY"
				if axis == "x" {
					field = "rotateX"
				}
			}
			for _, id := range order {
				el := s.Elements[id]
				if el == nil || el["type"] == "edge" || truth(el["x-master"]) || flip && !oneOf(el["type"], "shape", "text") {
					continue
				}
				a, b := Object{field: or(el[field], 0.)}, Object{field: pose.Elements[id][field]}
				if flip && has(settings, "back") {
					a["backContent"], b["backContent"] = or(el["backContent"], ""), settings["back"]
				}
				dest[id], saved[id] = b, a
			}
		}
	}
	duration, ease := num(req["duration"], 0), req["ease"]
	var ops, generated []any
	add := func(o Object) {
		id := str(req["id"]) + "_" + strconv.Itoa(len(ops))
		o["op_id"] = id
		if !has(o, "at") {
			o["at"] = 0.
		}
		ops = append(ops, o)
		generated = append(generated, id)
	}
	if camera := obj(to["camera"]); camera != nil {
		add(Object{"action": "camera", "to": camera, "anim": Object{"type": "camera3d", "duration": duration, "ease": ease}})
	}
	patches := obj(to["elements"])
	for _, id := range slices.Sorted(maps.Keys(patches)) {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	step := 0.
	for _, id := range order {
		delta := obj(patches[id])
		if delta == nil {
			continue
		}
		set := maps.Clone(delta)
		at := 0.
		if settings["action"] == "peel" {
			at = step * math.Round(duration*.72)
			step++
		}
		if value, ok := set["backContent"]; ok {
			delete(set, "backContent")
			add(Object{"action": "update", "targetId": id, "at": at, "set": Object{"backContent": value}})
		}
		anim := Object{"type": "morph", "duration": duration, "ease": ease}
		switch {
		case has(set, "rotateX"):
			anim["type"], anim["axis"] = "flip3d", "X"
		case has(set, "rotateY"):
			anim["type"], anim["axis"] = "flip3d", "Y"
		case has(set, "z"):
			anim["type"] = "elevate"
		}
		add(Object{"action": "update", "targetId": id, "at": at, "anim": anim, "set": set})
	}
	return Object{"ops": ops, "recipe": merge(settings, Object{"before": before, "to": to, "duration": duration, "ease": ease, "generated": generated})}
}
