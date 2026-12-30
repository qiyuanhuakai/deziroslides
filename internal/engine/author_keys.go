package engine

import (
	"errors"
	"maps"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Keep path presets intact unless the user explicitly expands a planar
// move into editable keys. Use the very same arc-length table as playback.
func expandPath(a Object) Object {
	pts := list(a["path"])
	if a["kind"] != "path" || truth(a["locked"]) || truth(a["relativePath"]) || len(pts) < 2 {
		return nil
	}
	timed := obj(pts[0])["t"] != nil
	for _, v := range pts {
		p := obj(v)
		if p["z"] != nil || p["w"] != nil || p["h"] != nil || (p["t"] != nil) != timed {
			return nil
		}
	}
	keys := []any{}
	add := func(t any, p Object) { keys = append(keys, Object{"t": t, "value": Object{"x": p["x"], "y": p["y"]}}) }
	if timed {
		for _, v := range pts {
			p := obj(v)
			add(p["t"], p)
		}
	} else {
		p := NewPath(pts, str(a["curve"]))
		length := p.distance[len(p.distance)-1]
		add(0., obj(pts[0]))
		for i := 1; i < len(p.distance); i++ {
			if p.distance[i] > p.distance[i-1] {
				add(p.distance[i]/length, p.at(i))
			}
			if len(keys) > 512 {
				return nil
			}
		}
		if length == 0 {
			add(1., obj(pts[0]))
		}
	}
	rest := maps.Clone(a)
	preset := Object{"kind": "path"}
	copyFields(preset, a, "path", "curve")
	delete(rest, "path")
	delete(rest, "curve")
	rest["kind"], rest["property"], rest["preset"], rest["keys"] = "keyframes", "position", preset, keys
	return rest
}

// A folded motion clock can cross a key multiple times. Authoring seeks
// the first crossing, except for an explicitly authored last key.
func keyTime(a Object, t float64) float64 {
	if t <= 0 || t >= 1 || a["ease"] == "linear" {
		return t
	}
	lo, hi := 0., 1.
	for j := 1; j <= 256; j++ {
		if Curve(a, float64(j)/256, true) >= t {
			lo, hi = float64(j-1)/256, float64(j)/256
			break
		}
	}
	for range 25 {
		mid := (lo + hi) * .5
		if Curve(a, mid, true) < t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}
func foldedClock(a Object) bool {
	if !oneOf(a["ease"], "spring", "bezier") {
		return false
	}
	last := 0.
	for i := 1; i <= 256; i++ {
		v := Curve(a, float64(i)/256, true)
		if v < last-1e-7 || v == last && (v == 1 || v == 0) {
			return true
		}
		last = v
	}
	return false
}
func officeKeys(a Object) []any {
	times := map[int]bool{0: true, 100000: true}
	keys := list(a["keys"])
	property := str(a["property"])
	sample := a["ease"] != "linear"
	for i, v := range keys {
		k := obj(v)
		sample = sample || k["ease"] != nil && !oneOf(k["ease"], "linear", "hold")
		t := int(math.Round(keyTime(a, num(k["t"], 0)) * 100000))
		times[t] = true
		if t > 0 && i > 0 && obj(keys[i-1])["ease"] == "hold" {
			times[t-1] = true
		}
	}
	if sample {
		for i := 1; i < 64; i++ {
			times[int(math.Round(float64(i)*100000/64))] = true
		}
	}
	out := make([]any, 0, len(times))
	for _, t := range slices.Sorted(maps.Keys(times)) {
		v := SampleKeys(property, keys, Curve(a, float64(t)/100000, true))
		o := Object{"tm": float64(t)}
		if m := obj(v); m != nil {
			maps.Copy(o, m)
		} else {
			o[property] = v
		}
		out = append(out, o)
	}
	return out
}
func handles(p, q Point) Object {
	return Object{"ease": "bezier", "bezier": []any{p[0], p[1], q[0], q[1]}}
}

// De Casteljau subdivision followed by independent normalization of both
// intervals. Report approximate splits for unrepresentable handles.
func splitBezier(b, c Point, at float64) (Object, Object) {
	if b[1] < -.4 || b[1] > 1.4 || c[1] < -.4 || c[1] > 1.4 {
		return nil, nil
	}
	a, d := Point{}, Point{1, 1}
	lo, hi := 0., 1.
	for range 54 {
		u := (lo + hi) * .5
		x := 3*u*(1-u)*(b[0]*(1-u)+c[0]*u) + u*u*u
		if x < at {
			lo = u
		} else {
			hi = u
		}
	}
	t := (lo + hi) * .5
	ab, bc, cd := a.lerp(b, t), b.lerp(c, t), c.lerp(d, t)
	abc, bcd := ab.lerp(bc, t), bc.lerp(cd, t)
	cut := abc.lerp(bcd, t)
	if math.Abs(cut[1]) < 1e-9 || math.Abs(1-cut[1]) < 1e-9 {
		return nil, nil
	}
	side := func(p, q, x, y Point) Object {
		norm := func(z Point) (Point, bool) {
			u := (z[0] - x[0]) / (y[0] - x[0])
			v := (z[1] - x[1]) / (y[1] - x[1])
			return Point{unit(u), v}, u >= -1e-9 && u <= 1+1e-9 && v >= -.4 && v <= 1.4
		}
		p, ok1 := norm(p)
		q, ok2 := norm(q)
		if ok1 && ok2 {
			return handles(p, q)
		}
		return nil
	}
	return side(ab, abc, a, cut), side(bcd, cd, cut, d)
}
func halves(a Object, r float64) (Object, Object) {
	switch a["ease"] {
	case nil, "linear", "hold":
		data := Object{}
		copyFields(data, a, "ease")
		return data, maps.Clone(data)
	case "in":
		return splitBezier(Point{1. / 3, 0}, Point{2. / 3, 0}, r)
	case "out":
		return splitBezier(Point{1. / 3, 1}, Point{2. / 3, 1}, r)
	case "smooth":
		return splitBezier(Point{1. / 3, 0}, Point{2. / 3, 1}, r)
	case "bezier":
		b := list(a["bezier"])
		if len(b) == 4 {
			return splitBezier(Point{num(b[0], 0), num(b[1], 0)}, Point{num(b[2], 0), num(b[3], 0)}, r)
		}
	case "classic":
		if math.Abs(r-.5) < 1e-12 {
			return handles(Point{1. / 3, 0}, Point{2. / 3, 1. / 3}), handles(Point{1. / 3, 2. / 3}, Point{2. / 3, 1})
		}
	case "inertia":
		k := num(a["inertia"], 6)
		if k*r >= .1 && k*(1-r) >= .1 {
			return Object{"ease": "inertia", "inertia": k * r}, Object{"ease": "inertia", "inertia": k * (1 - r)}
		}
	}
	return nil, nil
}
func splitKey(prop string, keys []any, t float64, action Object) (Object, error) {
	i := slices.IndexFunc(keys, func(x any) bool { return num(obj(x)["t"], 0) >= t })
	if i < 1 {
		return nil, errors.New("MOTION_KEY_TIME")
	}
	a, b := obj(keys[i-1]), obj(keys[i])
	left, right := num(a["t"], 0), num(b["t"], 0)
	if !(t > left+1e-8 && t < right-1e-8) {
		return nil, errors.New("MOTION_KEY_TIME")
	}
	value := SampleKeys(prop, keys, t)
	one, two := halves(a, (t-left)/(right-left))
	exact := one != nil && two != nil
	if exact {
		one["t"], one["value"] = left, a["value"]
	} else {
		one = a
		two = maps.Clone(a)
	}
	two["t"], two["value"] = t, value
	result := slices.Insert(slices.Clone(keys), i, any(two))
	result[i-1] = one
	rounded := store.KeyframeSpec(prop)["type"] == "color" && a["ease"] != "hold"
	points := func(arr []any) []any {
		samples := make([]any, 81)
		for j := range samples {
			samples[j] = SampleKeys(prop, arr, left+(right-left)*float64(j)/80)
		}
		return samples
	}
	return Object{"keys": result, "index": float64(i), "exact": exact && !rounded, "rounded": rounded, "from": left, "to": right, "before": points(keys), "after": points(result), "folded": foldedClock(action)}, nil
}
