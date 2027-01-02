package engine

import (
	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// KeySampler is an evaluator-owned window onto an immutable key track.
// It holds one interval regardless of the number of keys. Every sample
// uses absolute time, including seeks, holds and reverse playback.
type KeySampler struct {
	columns    *trajectory.Linear
	paint      *keyPaint
	keys       []any
	left       int
	start, end float64
	a, b       any
	curve      Object
	x, y       keyAxis
}

type keyAxis struct {
	min, max float64
	add      bool
}

func bindAxis(name string, add bool) keyAxis {
	spec := store.KeyframeSpec(name)
	return keyAxis{num(spec["min"], 0), num(spec["max"], 0), add}
}

func (a keyAxis) apply(v, prior float64) float64 {
	if a.add {
		v += prior
	}
	return clamp(v, a.min, a.max)
}

// BindKeys binds a validated, time-ordered channel. Use Number for scalar
// properties, Position for the XY pair, and Color for color properties.
// Unsupported catalog properties stay on the general evaluator.
func BindKeys(property string, keys []any, add bool) *KeySampler {
	if len(keys) == 0 {
		return nil
	}
	c := &KeySampler{keys: keys, left: -1}
	switch store.KeyframeSpec(property)["type"] {
	case "number":
		c.x = bindAxis(property, add)
	case "vector":
		if property != "position" {
			return nil
		}
		c.x, c.y = bindAxis("x", add), bindAxis("y", add)
	case "color":
		// Colors use the authored endpoints directly.
	default:
		return nil
	}
	return c
}

// The outgoing key controls the interval. The right endpoint belongs to
// the following interval, so an exact key time retains its authored value.
func (c *KeySampler) interval(t float64) (any, any, float64) {
	if t <= 0 || len(c.keys) == 1 {
		return obj(c.keys[0])["value"], nil, 0
	}
	if t >= 1 {
		return obj(c.keys[len(c.keys)-1])["value"], nil, 0
	}
	if t < c.start || t >= c.end || c.left < 0 {
		// Try the adjacent interval before doing a random-access lookup.
		i := c.left + 1
		if t < c.start {
			i = c.left - 1
		}
		if i < 0 || i+1 >= len(c.keys) || num(obj(c.keys[i])["t"], 0) > t || num(obj(c.keys[i+1])["t"], 1) <= t {
			i = keyLeft(c.keys, t)
		}
		a, b := obj(c.keys[i]), obj(c.keys[i+1])
		c.left = i
		c.start, c.end = num(a["t"], 0), num(b["t"], 1)
		c.a, c.b = a["value"], b["value"]
		// With just time and value the outgoing segment is linear.
		c.curve = a
		if len(a) == 2 && has(a, "t") && has(a, "value") {
			c.curve = nil
		}
	}
	if t == c.start || c.end <= c.start || c.curve["ease"] == "hold" {
		return c.a, nil, 0
	}
	r := (t - c.start) / (c.end - c.start)
	if c.curve != nil || r < 0 || r > 1 {
		r = Curve(c.curve, r, false)
	}
	return c.a, c.b, r
}

func mixKey(a, b any, r float64) float64 {
	if b == nil {
		return num(a, 0)
	}
	return mix(num(a, 0), num(b, 0), r)
}

func (c *KeySampler) Number(t, prior float64) float64 {
	if k := c.columns; k != nil {
		i, r := k.Interval(t)
		return c.x.apply(k.X(i, r), prior)
	}
	a, b, r := c.interval(t)
	return c.x.apply(mixKey(a, b, r), prior)
}

func (c *KeySampler) Position(t, x, y float64) (float64, float64) {
	if k := c.columns; k != nil {
		i, r := k.Interval(t)
		return c.x.apply(k.X(i, r), x), c.y.apply(k.Y(i, r), y)
	}
	a, b, r := c.interval(t)
	v, w := obj(a), obj(b)
	return c.x.apply(mixKey(v["x"], w["x"], r), x), c.y.apply(mixKey(v["y"], w["y"], r), y)
}

// A color sampler remembers one parsed interval and the last rounded token.
// Repeated subpixel changes don't need a fresh string. Large tracks and
// random seeks have the same bounded storage as short linear tracks.
type keyPaint struct {
	a, b, token string
	ramp        motion.ColorRamp
	valid       bool
}

func (c *KeySampler) Color(t float64) string {
	var a, b string
	var r float64
	if k := c.columns; k != nil {
		i, f := k.Interval(t)
		if f == 0 {
			return k.Color(i)
		}
		a, b, r = k.Color(i), k.Color(i+1), f
	} else {
		x, y, f := c.interval(t)
		a, b, r = str(x), str(y), unit(f)
	}
	if r <= 0 {
		return a
	}
	if r >= 1 {
		return b
	}
	if c.paint == nil {
		c.paint = &keyPaint{}
	}
	p := c.paint
	if a != p.a || b != p.b {
		p.a, p.b = a, b
		p.ramp, p.valid = motion.NewColorRamp(a, b)
	}
	if !p.valid {
		return ColorMix(a, b, r)
	}
	p.token = p.ramp.At(r, p.token)
	return p.token
}
