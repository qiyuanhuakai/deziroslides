package engine

import (
	"math"
	"strings"
)

func anchorParams(a, p Object) Object {
	if p["port"] == nil {
		return p
	}
	anchor, ok := shapeOf(a).port(int(num(p["port"], 0)))
	if !ok {
		return nil
	}
	return merge(p, Object{"u": anchor[0], "v": anchor[1], "targetU": num(p["targetU"], .5), "targetV": num(p["targetV"], .5)})
}
func placementOffset(s State, target, source string, screen bool, w, h float64, params Object) Object {
	a, o := s.Elements[source], s.Elements[target]
	if a == nil || o == nil {
		return Object{}
	}
	p := anchorParams(a, params)
	if p == nil && params["port"] != nil {
		return Object{}
	}
	if screen {
		boxes := Project(Empty(s), w, h, false, nil).Objects
		if boxes[source] == nil || boxes[target] == nil {
			return Object{}
		}
		from, to := boxes[source].At(num(p["u"], .5), num(p["v"], .5)), boxes[target].At(.5, .5)
		return Object{"dx": to[0] - from[0], "dy": to[1] - from[1]}
	}
	pt := world(s, source).Transform(num(a["w"], 0)*num(p["u"], 0), num(a["h"], 0)*num(p["v"], 0), 0)
	pos := world(s, str(o["parentId"])).local(pt)
	return Object{
		"dx": num(o["x"], 0) + num(o["w"], 0)*num(p["targetU"], num(p["u"], 0)) - pos[0],
		"dy": num(o["y"], 0) + num(o["h"], 0)*num(p["targetV"], num(p["v"], 0)) - pos[1]}
}
func freezeLabel(s State, id string, w, h float64) Object {
	o := s.Elements[id]
	pt := Project(Empty(s), w, h, false, nil).Objects[id]
	if pt == nil || !truth(o["w"]) || !truth(o["h"]) {
		return Object{}
	}
	b := pt.Box
	parent := world(s, str(o["parentId"]))
	k := max(.0001, math.Sqrt(parent.scale2()))
	p := parent.local(Vec3{b[0] + b[2]/2, b[1] + b[3]/2, 0})
	width, height := num(o["w"], 0), num(o["h"], 0)
	return Object{"screenFixed": true, "billboard": true, "scale": b[2] / width / k, "pivotX": width / 2, "pivotY": height / 2, "x": p[0] - width/2, "y": p[1] - height/2, "z": p[2]}
}

// The document compiler sorts dependencies and resolves competing soft
// constraints. Evaluate in that order against this frame's live values.
func constrain(f Frame, index int, w, h float64) Frame {
	program := list(f.State.Camera["x-constraints"])
	if len(program) == 0 || f.Mix != nil {
		return f
	}
	s := fork(f.State)
	for _, row := range program {
		rule := obj(row)
		if float64(index) < num(rule["first"], 0) || float64(index) > num(rule["last"], math.Inf(1)) {
			continue
		}
		kind, id, ids := str(rule["type"]), str(rule["targetId"]), list(rule["sourceIds"])
		p := obj(rule["params"])
		if kind == "fit" {
			var valid []any
			for _, k := range ids {
				if o := s.Elements[str(k)]; o != nil && o["visible"] != false {
					valid = append(valid, k)
				}
			}
			if len(valid) > 0 {
				s.Camera = fitCamera(s, w, h, Object{"action": "focus", "ids": valid, "padding": p["padding"]})
			}
			continue
		}
		dest := s.Elements[id]
		if dest == nil {
			continue
		}
		o := merge(dest, nil)
		s.Elements[id] = o
		a, b := s.Elements[str(entry(ids, 0))], s.Elements[str(entry(ids, 1))]
		switch {
		case kind == "data":
			field, k, _ := strings.Cut(str(p["property"]), ".")
			if k != "" {
				o[field] = merge(obj(o[field]), Object{k: p["value"]})
			} else {
				o[field] = p["value"]
			}
			continue
		case kind == "visible":
			o["visible"] = (a != nil && a["visible"] != false && num(a["opacity"], 1) != 0) != truth(p["invert"])
			continue
		case a == nil:
			o["visible"] = false
			continue
		case kind == "connect":
			if b == nil {
				o["visible"] = false
			} else {
				o["from"], o["to"] = a["id"], b["id"]
			}
			continue
		}
		if p["port"] != nil {
			p = anchorParams(a, p)
			if p == nil || a["visible"] == false {
				o["visible"] = false
				continue
			}
		}
		if kind == "anchor" {
			o["x-anchor"] = merge(obj(o["x-anchor"]), Object{"targetId": a["id"], "u": num(p["u"], .5), "v": num(p["v"], .5), "dx": num(p["dx"], 0), "dy": num(p["dy"], 0)})
			continue
		}
		parent := world(s, str(o["parentId"]))
		locate := func(q Object) Vec3 {
			point := world(s, str(q["id"])).Transform(num(q["w"], 0)*num(p["u"], 0), num(q["h"], 0)*num(p["v"], 0), 0)
			return parent.local(point)
		}
		pt := locate(a)
		x, y := pt[0], pt[1]
		if kind == "distribute" && b != nil {
			q, r := locate(b), num(p["fraction"], .5)
			x, y = mix(x, q[0], r), mix(y, q[1], r)
		}
		if kind == "arrange" {
			n := max(0, num(p["index"], 1))
			cols := n + 1
			if p["axis"] == "y" {
				cols = 1
			}
			cols = max(1, num(p["columns"], cols))
			gap := num(p["gap"], 16)
			x += math.Mod(n, cols) * (num(p["width"], num(a["w"], 0)) + gap)
			y += math.Floor(n/cols) * (num(p["height"], num(a["h"], 0)) + num(p["rowGap"], gap))
		}
		if p["axis"] != "y" {
			o["x"] = x + num(p["dx"], 0) - num(o["w"], 0)*num(p["targetU"], num(p["u"], 0))
		}
		if p["axis"] != "x" {
			o["y"] = y + num(p["dy"], 0) - num(o["h"], 0)*num(p["targetV"], num(p["v"], 0))
		}
	}
	f.State = s
	f.Constrained = true
	return f
}
func constraintDrag(s State, index int, next Object, preview *State) Object {
	program := list(s.Camera["x-constraints"])
	offsets := Object{}
	if len(program) == 0 {
		return Object{"patches": next, "offsets": offsets}
	}
	patches := Object{}
	for id, v := range next {
		patches[id] = merge(obj(v), nil)
	}
	delta := func(k, axis string) float64 {
		if change := obj(next[k]); has(change, axis) {
			return num(change[axis], 0) - num(s.Elements[k][axis], 0)
		}
		return 0
	}
	result := append([]any{}, program...)
	for i, row := range program {
		r := obj(row)
		id := str(r["targetId"])
		if float64(index) < num(r["first"], 0) || float64(index) > num(r["last"], math.Inf(1)) || !oneOf(r["type"], "follow", "align", "anchor", "distribute", "arrange") {
			continue
		}
		patch := obj(patches[id])
		if patch == nil {
			continue
		}
		p := merge(obj(r["params"]), nil)
		ids := list(r["sourceIds"])
		a, b := str(entry(ids, 0)), str(entry(ids, 1))
		shift := Object{}
		for _, axis := range []string{"x", "y"} {
			if !has(patch, axis) || axis == "x" && p["axis"] == "y" || axis == "y" && p["axis"] == "x" {
				continue
			}
			t := 0.
			if r["type"] == "distribute" {
				t = num(p["fraction"], .5)
			}
			inc := delta(id, axis) - (1-t)*delta(a, axis) - t*delta(b, axis)
			delete(patch, axis)
			key := "d" + axis
			if math.Abs(inc) > 1e-6 {
				p[key] = num(p[key], 0) + inc
				shift[key] = p[key]
			}
		}
		if len(patch) == 0 {
			delete(patches, id)
		}
		if len(shift) > 0 {
			offsets[str(r["id"])] = shift
			result[i] = merge(r, Object{"params": p})
		}
	}
	if preview != nil {
		preview.Camera = merge(preview.Camera, Object{"x-constraints": result})
	}
	return Object{"patches": patches, "offsets": offsets}
}
