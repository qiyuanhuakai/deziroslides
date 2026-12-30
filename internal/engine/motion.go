package engine

import (
	"maps"
	"math"
	"slices"
	"strings"
)

type moment struct {
	cue                 *cue
	a                   Object
	raw, r, t, duration float64
	future, past        bool
}

func (c *cue) at(i int, ms float64) moment {
	m := moment{cue: c, a: c.spec, duration: float64(c.end - c.start), future: i < c.index || i == c.index && ms < float64(c.start), past: i > c.index || i == c.index && ms >= float64(c.end)}
	if m.past {
		m.t, m.raw = m.duration, 1
	} else if !m.future {
		m.t = ms - float64(c.start)
		m.raw = m.t / max(1, m.duration)
	}
	m.r = Curve(m.a, m.raw, false)
	return m
}
func (m moment) object() Object {
	return Object{"a": m.a, "duration": m.duration, "t": m.t, "raw": m.raw, "r": m.r, "active": !m.future && !m.past, "future": m.future, "past": m.past}
}
func (m moment) progress(i, n int) float64 {
	return Curve(m.a, Stagger(m.raw, m.duration, i, n, num(m.a["staggerMs"], 0)), true)
}
func (m moment) with(r float64) moment { m.r = r; return m }
func (f *Frame) add(id string, m moment) {
	f.Motion[id] = append(f.Motion[id], m.object())
	if m.a["kind"] == "particles" && !m.future && !m.past {
		if f.particles == nil {
			f.particles = map[string][]particleCue{}
		}
		f.particles[id] = append(f.particles[id], particleCue{m.a, m.cue.path, m.raw})
	}
}
func patch(s State, id string, data Object) {
	if o := s.Elements[id]; o != nil {
		s.Elements[id] = merge(o, data)
	}
}
func ids(v any) []any {
	if s, ok := v.(string); ok && s != "" {
		return []any{s}
	}
	return list(v)
}
func oneOf(v any, items ...string) bool { return slices.Contains(items, str(v)) }
func entryVisible(a Object, id string) bool {
	if !slices.Contains(list(a["x-entryVisible"]), any(id)) {
		return false
	}
	switch a["kind"] {
	case "fade", "float", "wipe", "reveal":
		return true
	case "paragraphs", "levels", "rows", "columns", "grow", "line", "trace", "write", "mask":
		return !truth(a["reverse"])
	}
	return false
}

func (d *Deck) motion(f Frame, cues []cue, index int, ms float64, delayed func(string, float64) Object, followOnly string) Frame {
	s := fork(f.State)
	f.FX = maps.Clone(f.FX)
	f.Motion = map[string][]Object{}
	var cameras []moment
	followers := map[string]moment{}
	var order []string
	visibility := map[string]bool{}
	parts := map[[3]string]bool{}
	for j := range cues {
		m := cues[j].at(index, ms)
		a := m.a
		kind := str(a["kind"])
		switch {
		case kind == "layout":
			if !m.future || f.Layout == nil {
				prev := obj(f.Layout["a"])
				m.a = maps.Clone(a)
				for from, key := range map[string]string{"fromLayout": "layout", "fromViewIds": "viewIds", "fromRegion": "region"} {
					if a[from] == nil && prev[key] != nil {
						m.a[from] = prev[key]
					}
				}
				f.Layout = m.object()
			}
			continue
		case kind == "camera.depth":
			if !m.future {
				f.Spatial = merge(f.Spatial, Object{"depthOfField": true, "focusZ": mix(num(a["fromValue"], 0), num(a["value"], 0), unit(m.r)), "focusIds": a["targets"]})
			}
			continue
		case strings.HasPrefix(kind, "camera.") || kind == "keyframes" && strings.HasPrefix(str(a["property"]), "camera."):
			cameras = append(cameras, m)
			continue
		case oneOf(kind, "transform", "match", "merge", "split", "copyTransform"):
			morph(s, m, &f, visibility)
			continue
		case oneOf(kind, "indicate", "surround", "pulse", "color", "underline", "spotlight", "magnify", "rowHighlight", "max", "particles", "shadow", "flow", "glow", "blur"):
			if m.future || m.past && !(truth(a["hold"]) && index == cues[j].index) {
				continue
			}
		}
		targets := ids(a["targets"])
		n := len(targets)
		for i, v := range targets {
			id := str(v)
			o := s.Elements[id]
			if o == nil {
				continue
			}
			r := m.progress(i, n)
			effects := func() Object { fx := merge(f.FX[id], nil); f.FX[id] = fx; return fx }
			switch kind {
			case "shapePath":
				if m.future || m.cue.shape == nil {
					continue
				}
				if truth(a["reverse"]) {
					r = 1 - r
				}
				geometry := m.cue.shape.at(r, num(o["w"], 0), num(o["h"], 0))
				geometry["motionId"], geometry["fraction"] = a["id"], r
				if truth(geometry["empty"]) {
					patch(s, id, Object{"visible": false})
					continue
				}
				patch(s, id, Object{"x-appearance": merge(obj(o["x-appearance"]), Object{"geometry": geometry})})
			case "keyframes":
				if m.future {
					continue
				}
				next := maps.Clone(o)
				fx := merge(f.FX[id], nil)
				applyKeys(a, r, next, fx)
				s.Elements[id] = next
				if a["property"] == "visible" {
					visibility[id] = true
				}
				if has(fx, "labelOffset") || has(fx, "controlOffset") {
					f.FX[id] = fx
				}
			case "fade", "float", "wipe", "reveal", "collapse", "fadeOut":
				entering := kind != "collapse" && kind != "fadeOut"
				if m.future && (visibility[id] || !entering) {
					continue
				}
				visibility[id] = true
				q := r
				if !entering {
					q = 1 - r
				} else if entryVisible(a, id) {
					q = 1
				}
				if o["visible"] != (q > 0) {
					patch(s, id, Object{"visible": q > 0})
				}
				if q > 0 && q < 1 {
					fx := effects()
					if kind == "wipe" || kind == "reveal" {
						f.add(id, m.with(r))
					} else {
						fx["alpha"] = q
					}
					if kind == "float" {
						offsets(fx, str(or(a["direction"], "up")), -num(a["amount"], d.Height*.02)*(1-q))
					}
					if kind == "collapse" {
						fx["scale"] = max(.001, q)
					}
				}
			case "unfold", "reflow":
				if m.future {
					continue
				}
				axis := str(a["axis"])
				if axis == "" {
					axis = "x"
					if kind == "unfold" {
						axis = "z"
					}
				}
				gap, start := num(a["spacing"], 84), num(o[axis], 0)
				dest := start + (float64(i)-float64(n-1)*.5)*gap
				if kind == "reflow" {
					dest = num(obj(a["origin"])[axis], num(s.Elements[str(targets[0])][axis], 0)) + float64(i)*gap
				}
				patch(s, id, Object{axis: mix(start, dest, r)})
			case "path":
				if m.future {
					continue
				}
				p := m.cue.path.Sample(r)
				if p == nil {
					continue
				}
				delta := Object{}
				for _, key := range []string{"x", "y", "z"} {
					if p[key] != nil {
						x := num(p[key], 0)
						if truth(a["relativePath"]) {
							x += num(o[key], 0)
						}
						delta[key] = x
					}
				}
				for _, key := range []string{"w", "h"} {
					if p[key] != nil {
						delta[key] = max(.001, num(p[key], 0))
					}
				}
				patch(s, id, delta)
			case "follow":
				if !m.future {
					if _, ok := followers[id]; !ok {
						order = append(order, id)
					}
					followers[id] = m
				}
			case "pulse", "color":
				amount := math.Sin(m.raw * math.Pi)
				if truth(a["hold"]) {
					amount = r
				}
				if kind == "pulse" {
					fx := effects()
					fx["scale"] = num(fx["scale"], 1) * (1 + num(a["intensity"], .075)*amount)
					continue
				}
				field, base := "color", "#17223b"
				if o["type"] == "shape" {
					field, base = "bg", "#e6edff"
				}
				style := obj(o["style"])
				color := ColorMix(str(or(style[field], base)), str(or(a["color"], "#1ba890")), amount)
				patch(s, id, Object{"style": merge(style, Object{field: color})})
			default:
				if m.future && !oneOf(kind, "paragraphs", "levels", "rows", "columns", "grow", "line", "count", "dataMorph", "trace", "write", "mask") {
					continue
				}
				part := [3]string{id, kind, text(or(a["partKey"], or(a["rowId"], or(a["columnId"], a["index"]))))}
				if m.future && parts[part] {
					continue
				}
				parts[part] = true
				if entryVisible(a, id) {
					continue
				}
				if kind == "trace" && o["type"] == "edge" {
					draw := r
					if truth(a["reverse"]) {
						draw = 1 - r
					}
					effects()["draw"] = draw
				}
				f.add(id, m.with(r))
			}
		}
	}
	// A lagged follower samples just the ancestry it needs. Converging chains
	// share a memo for this time only, never a previous screen frame.
	var follow func(string)
	follow = func(id string) {
		m, ok := followers[id]
		if !ok {
			return
		}
		delete(followers, id)
		a := m.a
		target := str(or(a["followId"], entry(ids(a["to"]), 0)))
		lag := 0.
		if !m.future && !m.past {
			lag = min(num(a["lagMs"], 0), m.t, m.duration-m.t)
		}
		var dest Object
		if lag == 0 || delayed == nil {
			follow(target)
		} else {
			dest = delayed(target, ms-lag)
		}
		if dest == nil {
			dest = s.Elements[target]
		}
		if o := s.Elements[id]; o != nil && dest != nil {
			delta := Object{}
			r := Curve(a, m.raw, true)
			for _, k := range []string{"x", "y", "z"} {
				delta[k] = mix(num(o[k], 0), num(dest[k], 0)+num(obj(a["origin"])[k], 0), r)
			}
			patch(s, id, delta)
		}
	}
	if followOnly != "" {
		follow(followOnly)
	} else {
		for _, id := range order {
			follow(id)
		}
		if len(cameras) > 0 {
			s.Camera = cameraFor(s, d.Width, d.Height, cameras)
		}
	}
	f.State = s
	return f
}

func cameraFor(s State, w, h float64, frames []moment) Object {
	base := s.Camera
	cam := merge(base, nil)
	var stack []Object
	for _, m := range frames {
		if m.future {
			continue
		}
		a := m.a
		kind := str(a["kind"])
		r := Curve(a, m.raw, true)
		if kind == "keyframes" {
			applyKeys(a, r, cam, nil)
			continue
		}
		dest := maps.Clone(cam)
		if kind == "camera.restore" {
			if n := len(stack); n > 0 {
				dest = stack[n-1]
				stack = stack[:n-1]
			} else {
				dest = base
			}
		} else {
			stack = append(stack, maps.Clone(cam))
			if kind == "camera.front" {
				dest["tiltX"], dest["tiltY"], dest["roll"] = 0., 0., 0.
			}
			if kind == "camera.orbit" {
				dest["tiltY"], dest["tiltX"] = num(a["angle"], -26), num(a["tilt"], 16)
			}
			var valid []any
			for _, v := range ids(a["targets"]) {
				if s.Elements[str(v)] != nil {
					valid = append(valid, v)
				}
			}
			if len(valid) > 0 {
				action := "focus"
				if kind == "camera.orbit" {
					action = "orbit"
				}
				s.Camera = dest
				fit := fitCamera(s, w, h, Object{"ids": valid, "action": action, "angleX": dest["tiltX"], "angleY": dest["tiltY"], "padding": num(a["padding"], 56)})
				if kind == "camera.track" {
					fit["zoom"] = dest["zoom"]
				}
				maps.Copy(dest, fit)
			}
			if rect := obj(a["rect"]); rect != nil {
				b, d, pad := num(rect["w"], 0), num(rect["h"], 0), num(a["padding"], 48)
				dest["x"], dest["y"] = num(rect["x"], 0)+b/2, num(rect["y"], 0)+d/2
				if b != 0 && d != 0 {
					dest["zoom"] = clamp(min((w-2*pad)/b, (h-2*pad)/d), .001, 128)
				}
			}
			maps.Copy(dest, obj(a["camera"]))
		}
		for _, k := range []string{"x", "y", "zoom", "tiltX", "tiltY", "roll", "perspective"} {
			x := num(cam[k], 0)
			cam[k] = mix(x, num(dest[k], x), r)
		}
		if m.cue.path != nil {
			maps.Copy(cam, m.cue.path.Sample(r))
		}
		if focus := m.cue.look.Sample(r); focus != nil {
			dz := max(1, num(cam["perspective"], 0)-num(focus["z"], 0))
			cam["tiltY"] = clamp(math.Atan2(num(cam["x"], 0)-num(focus["x"], 0), dz)*180/math.Pi, -85, 85)
			cam["tiltX"] = clamp(math.Atan2(num(focus["y"], 0)-num(cam["y"], 0), dz)*180/math.Pi, -85, 85)
		}
		cam["zoom"] = clamp(num(cam["zoom"], 1), .001, 128)
		cam["perspective"] = max(100, num(cam["perspective"], 0))
	}
	return cam
}
