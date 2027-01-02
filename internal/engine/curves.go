package engine

import (
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func mix(a, b, t float64) float64 { return a + (b-a)*t }
func unit(v float64) float64      { return clamp(v, 0, 1) }
func ease5(t float64) float64     { return t * t * t * (10 - 15*t + 6*t*t) }
func square(x float64) float64    { return x * x }

func Ease(name string, t float64) float64             { return motion.Ease(name, t) }
func Curve(a Object, t float64, bounded bool) float64 { return motion.Curve(a, t, bounded) }
func rgba(v string) ([4]byte, bool)                   { return motion.RGBA(v) }
func ColorMix(a, b string, t float64) string          { return motion.ColorMix(a, b, t) }
func Stagger(t, duration float64, i, n int, stagger float64) float64 {
	return motion.Stagger(t, duration, i, n, stagger)
}
func SeedAt(seed uint32, index int) float64 { return motion.SeedAt(seed, index) }

// keyLeft selects the outgoing segment for an interior sample.
func keyLeft(keys []any, t float64) int {
	lo, hi := 0, len(keys)-1
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if num(obj(keys[mid])["t"], 0) <= t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// SampleKeys uses the outgoing interval's easing, including when seeking
// backwards. The property catalog bounds the fields that can be written.
func SampleKeys(property string, keys []any, t float64) any {
	if len(keys) == 0 {
		return nil
	}
	if t <= 0 || len(keys) == 1 {
		return obj(keys[0])["value"]
	}
	if t >= 1 {
		return obj(keys[len(keys)-1])["value"]
	}
	lo := keyLeft(keys, t)
	a, b := obj(keys[lo]), obj(keys[lo+1])
	spec := store.KeyframeSpec(property)
	x, y := a["value"], b["value"]
	left, right := num(a["t"], 0), num(b["t"], 1)
	if t == left || right <= left || a["ease"] == "hold" || spec["type"] == "discrete" {
		return x
	}
	r := Curve(a, (t-left)/(right-left), false)
	if spec["type"] == "color" {
		return ColorMix(str(x), str(y), unit(r))
	}
	if comps := list(spec["components"]); comps != nil {
		value := Object{}
		for _, v := range comps {
			k := str(v)
			value[k] = mix(num(obj(x)[k], 0), num(obj(y)[k], 0), r)
		}
		return value
	}
	return mix(num(x, 0), num(y, 0), r)
}

// KeyComponent applies the property catalog's defaults, blend and bounds
// to a scalar, including a single component of a position key.
func KeyComponent(key string, prior, value any, add bool) float64 {
	spec := store.KeyframeSpec(key)
	x := num(value, 0)
	if !has(spec, "min") {
		return x
	}
	if add {
		x += num(prior, num(spec["default"], 0))
	}
	return clamp(x, num(spec["min"], 0), num(spec["max"], 0))
}
func applyKeys(a Object, t float64, o, fx Object) {
	key := str(a["property"])
	spec := store.KeyframeSpec(key)
	if spec == nil {
		return
	}
	var v any
	if k, ok := a["keys"].(*trajectory.Linear); ok {
		v = columnSample(k, t)
	} else {
		keys := list(a["keys"])
		if len(keys) == 0 {
			return
		}
		v = SampleKeys(key, keys, t)
	}
	add := a["blend"] == "add"
	if key == "edge.control" || key == "anchor.offset" {
		if fx == nil {
			return
		}
		field := "labelOffset"
		if key == "edge.control" {
			field = "controlOffset"
		}
		old := obj(fx[field])
		fx[field] = Object{"x": KeyComponent("x", old["x"], obj(v)["x"], add), "y": KeyComponent("y", old["y"], obj(v)["y"], add)}
		return
	}
	if components := list(spec["components"]); components != nil {
		for _, part := range components {
			k := str(part)
			o[k] = KeyComponent(k, o[k], obj(v)[k], add)
		}
		return
	}
	field := key[strings.IndexByte(key, '.')+1:]
	if strings.HasPrefix(key, "style.") {
		s := merge(obj(o["style"]), nil)
		o["style"] = s
		o = s
	}
	if number(v) {
		v = KeyComponent(key, o[field], v, add)
	}
	o[field] = v
}
