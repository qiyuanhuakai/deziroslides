package engine

import "maps"

func styleTween(a, b Object, r float64) Object {
	out := merge(a, nil)
	for _, k := range []string{"bg", "fill", "color", "border", "stroke"} {
		if truth(a[k]) && truth(b[k]) {
			out[k] = ColorMix(str(a[k]), str(b[k]), unit(r))
		}
	}
	for _, k := range []string{"strokeWidth", "fontSize", "radius", "borderWidth", "letterSpacing"} {
		if a[k] != nil && b[k] != nil {
			out[k] = mix(num(a[k], 0), num(b[k], 0), r)
		}
	}
	return out
}
func moveFromTo(src, dest Object, q float64) Object {
	out := Object{}
	for _, k := range []string{"x", "y", "z", "w", "h", "scale", "rotateX", "rotateY", "rotateZ", "pivotX", "pivotY"} {
		if !number(src[k]) && !number(dest[k]) {
			continue
		}
		def := func(o Object) float64 {
			switch k {
			case "scale":
				return 1
			case "pivotX":
				return num(o["w"], 0) / 2
			case "pivotY":
				return num(o["h"], 0) / 2
			}
			return 0
		}
		from := def(src)
		if k == "w" || k == "h" {
			from = num(dest[k], 0)
		}
		from = num(src[k], from)
		into := from
		if truth(dest["id"]) {
			into = def(dest)
		}
		out[k] = mix(from, num(dest[k], into), q)
	}
	if truth(dest["style"]) {
		out["style"] = styleTween(obj(src["style"]), obj(dest["style"]), q)
	}
	if truth(src["x-crop"]) || truth(dest["x-crop"]) {
		out["x-crop"] = interpolate(merge(cropDefaults, obj(src["x-crop"])), merge(cropDefaults, obj(dest["x-crop"])), unit(q), false)
	}
	return out
}

func morph(s State, m moment, f *Frame, seen map[string]bool) {
	a := m.a
	from, to := ids(a["targets"]), ids(a["to"])
	if len(from) == 0 {
		return
	}
	for _, v := range from {
		seen[str(v)] = true
	}
	if len(to) == 0 {
		if m.future {
			return
		}
		for _, v := range from {
			id := str(v)
			o := s.Elements[id]
			if o == nil {
				continue
			}
			if rect := obj(a["rect"]); rect != nil {
				patch(s, id, moveFromTo(o, rect, unit(m.r)))
			}
			if len(list(a["controlPoints"])) > 0 {
				f.add(id, m)
			}
		}
		return
	}
	for _, v := range to {
		id := str(v)
		if m.future && !seen[id] || !m.future && m.raw == 0 {
			patch(s, id, Object{"visible": false})
		}
		seen[id] = true
	}
	if m.future || m.raw == 0 {
		return
	}
	// Splits and copies all start at the same snapshot, regardless of the
	// order of source and destination IDs.
	saved := map[string]Object{}
	for _, group := range [][]any{from, to} {
		for _, v := range group {
			saved[str(v)] = s.Elements[str(v)]
		}
	}
	n := max(len(from), len(to))
	for i := range n {
		id, target := str(from[i%len(from)]), str(to[i%len(to)])
		old, next := saved[id], saved[target]
		if old == nil || next == nil {
			continue
		}
		r := m.progress(i, n)
		x, y := num(old["opacity"], 1), num(next["opacity"], 1)
		if a["kind"] == "copyTransform" || len(to) > len(from) {
			if a["kind"] != "copyTransform" {
				patch(s, id, Object{"visible": false})
			}
			o := moveFromTo(next, old, 1-r)
			o["visible"], o["opacity"] = true, mix(x, y, r)
			patch(s, target, o)
			continue
		}
		if r <= 0 {
			patch(s, target, Object{"visible": false})
			continue
		}
		if r >= 1 {
			patch(s, id, Object{"visible": false})
			patch(s, target, Object{"visible": true})
			continue
		}
		changed := old["x-kind"] != next["x-kind"] || old["content"] != next["content"] || old["text"] != next["text"] || old["x-assetId"] != next["x-assetId"]
		vector := old["x-kind"] == "svg" && next["x-kind"] == "svg"
		words := changed && !truth(old["x-kind"]) && !truth(next["x-kind"]) && oneOf(a["match"], "word", "glyph", "paragraph", "group")
		line := moveFromTo(old, next, r)
		if changed && !vector && !words {
			line["opacity"] = x * (1 - r)
			patch(s, id, line)
			into := moveFromTo(next, old, 1-r)
			into["visible"], into["opacity"] = true, y*r
			patch(s, target, into)
		} else {
			line["opacity"] = mix(x, y, r)
			patch(s, id, line)
			patch(s, target, Object{"visible": false})
			if vector || words {
				effect := m.with(r)
				effect.a = maps.Clone(a)
				effect.a["destination"] = next
				f.add(id, effect)
			}
		}
	}
}
