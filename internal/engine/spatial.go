package engine

import (
	"math"
	"slices"
)

func selected(s State, ids []any, roots bool) []string {
	picked := make(map[string]bool, len(ids))
	for _, id := range ids {
		picked[str(id)] = true
	}
	var out []string
	related := func(id string) bool {
		for i := 0; i <= len(s.Order) && id != ""; i++ {
			if picked[id] {
				return true
			}
			id = str(s.Elements[id]["parentId"])
		}
		return false
	}
	if roots {
		for _, v := range ids {
			id := str(v)
			if o := s.Elements[id]; o != nil && !related(str(o["parentId"])) {
				out = append(out, id)
			}
		}
	} else {
		for _, id := range s.Order {
			o := s.Elements[id]
			if o != nil && !oneOf(o["type"], "group", "edge") && !truth(o["x-master"]) && related(id) {
				out = append(out, id)
			}
		}
	}
	return out
}

func fitCamera(s State, w, h float64, opts Object) Object {
	geo := Project(Empty(s), w, h, false, nil)
	ids := selected(s, list(opts["ids"]), false)
	ids = slices.DeleteFunc(ids, func(id string) bool { g := geo.Objects[id]; return g == nil || g.Alpha <= 0 })
	cam := merge(s.Camera, nil)
	pad := clamp(num(opts["padding"], 48), 0, min(w, h)*.45)
	points := make([]Vec3, 0, len(ids)*4)
	for _, id := range ids {
		m := geo.Objects[id].World
		o := s.Elements[id]
		for _, x := range [2]float64{0, num(o["w"], 0)} {
			for _, y := range [2]float64{0, num(o["h"], 0)} {
				points = append(points, m.Transform(x, y, 0))
			}
		}
	}
	mid := func(i int, base float64) float64 {
		if len(points) == 0 {
			return base
		}
		a, b := math.Inf(1), math.Inf(-1)
		for _, p := range points {
			a = min(a, p[i])
			b = max(b, p[i])
		}
		return (a + b) / 2
	}
	if opts["action"] == "orbit" {
		cam["tiltX"], cam["tiltY"] = clamp(num(opts["angleX"], 16), -75, 75), clamp(num(opts["angleY"], -26), -75, 75)
		cam["perspective"] = max(160, num(opts["distance"], num(cam["perspective"], 1000)))
	} else if truth(opts["faceOn"]) && len(ids) > 0 {
		m := geo.Objects[ids[0]].World
		cam["tiltY"] = clamp(math.Atan2(-m[0][2], m[2][2])*degrees, -85, 85)
		cam["tiltX"] = clamp(math.Atan2(m[1][2], math.Hypot(m[0][2], m[2][2]))*degrees, -85, 85)
		cam["roll"] = 0.
		upright := rotation(cam).mul(m)
		cam["roll"] = math.Atan2(upright[1][0], upright[0][0]) * degrees
	}
	// Center the optical axis even for a target above or below the slide plane.
	x, y, z := mid(0, num(cam["x"], w/2)), mid(1, num(cam["y"], h/2)), mid(2, 0)
	r := rotation(cam)
	det := r[0][0]*r[1][1] - r[0][1]*r[1][0]
	if math.Abs(det) >= 1e-6 {
		x += z * (r[0][2]*r[1][1] - r[0][1]*r[1][2]) / det
		y += z * (r[0][0]*r[1][2] - r[1][0]*r[0][2]) / det
	}
	cam["x"], cam["y"] = x, y
	mat := r.translate(-x, -y, 0)
	for _, pt := range points {
		cam["perspective"] = max(num(cam["perspective"], 1000), mat.Transform(pt[0], pt[1], pt[2])[2]+140)
	}
	if len(ids) == 0 {
		return cam
	}
	s.Camera = merge(cam, Object{"zoom": 1.})
	bounds := Project(Empty(s), w, h, false, nil)
	zoom := 12.
	if opts["action"] == "orbit" {
		zoom = num(cam["zoom"], 1)
	}
	for _, id := range ids {
		for _, p := range bounds.Objects[id].Corners {
			zoom = min(zoom, (w/2-pad)/max(.001, math.Abs(p[0]-w/2)), (h/2-pad)/max(.001, math.Abs(p[1]-h/2)))
		}
	}
	cam["zoom"] = max(.001, zoom)
	return cam
}

func spatialPose(s State, w, h float64, opts Object) State {
	action := str(opts["action"])
	switch action {
	case "front":
		s.Camera = merge(s.Camera, Object{"tiltX": 0., "tiltY": 0., "roll": 0.})
	case "camera", "restoreCamera":
		s.Camera = merge(s.Camera, obj(opts["camera"]))
	case "focus", "orbit":
		s.Camera = fitCamera(s, w, h, opts)
	default:
		ids := selected(s, list(opts["ids"]), true)
		if truth(opts["reverse"]) {
			slices.Reverse(ids)
		}
		axis := str(or(opts["axis"], "z"))
		spacing := num(opts["spacing"], 84)
		origin := 0.
		if truth(opts["centered"]) || axis != "z" {
			origin = float64(len(ids)-1) * .5
		}
		s = fork(s)
		for i, id := range ids {
			o := s.Elements[id]
			if o == nil || o["type"] == "edge" || truth(o["x-master"]) {
				continue
			}
			offset := (float64(i) - origin) * spacing
			delta := Object{}
			switch action {
			case "flip":
				if !oneOf(o["type"], "shape", "text") {
					continue
				}
				k := "rotateY"
				if axis == "x" {
					k = "rotateX"
				}
				delta[k] = num(o[k], 0) + 180
				if has(opts, "back") {
					delta["backContent"] = opts["back"]
				}
			case "stack":
				delta[axis] = offset
			case "peel":
				delta[axis] = num(o[axis], 0) + float64(len(ids)-1-i)*spacing
			default:
				if action == "assemble" {
					offset = -offset
				}
				delta[axis] = num(o[axis], 0) + offset
			}
			patch(s, id, delta)
		}
	}
	return s
}
