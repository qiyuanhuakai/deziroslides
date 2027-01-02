// Package motion shares timing functions between portable timelines,
// document playback and the native and browser compositors.
package motion

import (
	"encoding/hex"
	"math"
	"strconv"
	"strings"
)

type Object = map[string]any

func finite(x float64) bool           { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func clamp(t, lo, hi float64) float64 { return min(hi, max(lo, t)) }
func num(v any, d float64) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case float32:
		return float64(n)
	case float64:
		return n
	}
	return d
}
func entry(a any, i int) any {
	switch a := a.(type) {
	case []any:
		if i < len(a) {
			return a[i]
		}
	case []float64:
		if i < len(a) {
			return a[i]
		}
	case []float32:
		if i < len(a) {
			return a[i]
		}
	case []int:
		if i < len(a) {
			return a[i]
		}
	}
	return nil
}
func mix(a, b, t float64) float64 { return a + (b-a)*t }
func unit(v float64) float64      { return clamp(v, 0, 1) }
func ease5(t float64) float64     { return t * t * t * (10 - 15*t + 6*t*t) }
func square(x float64) float64    { return x * x }

// Ease evaluates the named operation curves in the original DZS schema.
// The bounce parabola intervals are measured from the end of the fall.
func Ease(name string, t float64) float64 {
	if t <= 0 || t >= 1 || name == "linear" {
		return unit(t)
	}
	family, param, _ := strings.Cut(name, "(")
	prefix := ""
	for _, p := range []string{"inOut", "outIn", "in", "out"} {
		if strings.HasPrefix(family, p) {
			prefix = p
			family = family[len(p):]
			break
		}
	}
	easeIn := func(r float64) float64 {
		switch family {
		case "Quad":
			return r * r
		case "Cubic":
			return r * r * r
		case "Quart":
			return square(r * r)
		case "Quint":
			return square(r*r) * r
		case "Sine":
			return 1 - math.Cos(r*math.Pi/2)
		case "Circ":
			return 1 - math.Sqrt(1-r*r)
		case "Expo":
			if r == 0 {
				return 0
			}
			return math.Exp2(10*r - 10)
		case "Back":
			k := 1.70158
			if param != "" {
				if n, err := strconv.ParseFloat(strings.TrimSuffix(param, ")"), 64); err == nil && finite(n) {
					k = n
				}
			}
			return (k+1)*r*r*r - k*r*r
		case "Bounce":
			x := 1 - r
			switch {
			case x < 4./11:
				return 1 - 7.5625*x*x
			case x < 8./11:
				return .25 - 7.5625*square(x-6./11)
			case x < 10./11:
				return .0625 - 7.5625*square(x-9./11)
			default:
				return .015625 - 7.5625*square(x-10.5/11)
			}
		}
		return r
	}
	switch prefix {
	case "out":
		return 1 - easeIn(1-t)
	case "inOut":
		if t < .5 {
			return easeIn(t*2) / 2
		}
		return 1 - easeIn(2-2*t)/2
	case "outIn":
		if t < .5 {
			return (1 - easeIn(1-2*t)) / 2
		}
		return (1 + easeIn(2*t-1)) / 2
	}
	return easeIn(t)
}

func cubicTime(t, x1, y1, x2, y2 float64) float64 {
	f := func(u, a, b float64) float64 { return 3*u*(1-u)*((1-u)*a+u*b) + u*u*u }
	lo, hi, left, right := 0., 1., 0., 1.
	for range 19 {
		u := (hi + lo) * .5
		x := f(u, x1, x2)
		if x == t {
			return f(u, y1, y2)
		}
		if x < t {
			lo, left = u, x
		} else {
			hi, right = u, x
		}
	}
	return f(lo+(t-left)*(hi-lo)/(right-left), y1, y2)
}

// Curve samples a motion or keyframe interval. Bounded curves drive
// visibility, path distance and camera interpolation.
func Curve(a Object, t float64, bounded bool) float64 {
	if t <= 0 || t >= 1 {
		return unit(t)
	}
	n := t
	switch a["ease"] {
	case "in":
		n = t * t * t
	case "out":
		n = 1 - (1-t)*(1-t)*(1-t)
	case "smooth":
		n = t * t * (3 - 2*t)
	case "smoother":
		n = ease5(t)
	case "classic":
		n = Ease("inOutQuad", t)
	case "bezier":
		b := a["bezier"]
		n = cubicTime(t, num(entry(b, 0), .35), num(entry(b, 1), 0), num(entry(b, 2), .65), num(entry(b, 3), 1))
	case "inertia":
		k := num(a["inertia"], 6)
		if k != 0 {
			n = math.Expm1(-k*t) / math.Expm1(-k)
		}
	case "spring":
		k, c := num(a["stiffness"], 145), num(a["damping"], 14)*.5
		d := k - c*c
		w := math.Sqrt(math.Abs(d))
		spring := func(x float64) float64 {
			if w < 1e-5 {
				return 1 - (1+c*x)*math.Exp(-c*x)
			}
			if d > 0 {
				return 1 - math.Exp(-c*x)*(math.Cos(w*x)+c*math.Sin(w*x)/w)
			}
			return 1 - ((c+w)*math.Exp((w-c)*x)+(w-c)*math.Exp((-c-w)*x))/(2*w)
		}
		n = clamp(spring(t)+(1-spring(1))*ease5(t), -.2, 1.24)
	}
	if bounded {
		return unit(n)
	}
	p := 0.
	if a["style"] == "Playful" {
		p = .07
	}
	if p = num(a["anticipation"], p); p != 0 {
		n -= p * square(math.Sin(math.Pi*unit(t*5)))
	}
	if v := num(a["settle"], 0); v != 0 {
		n += v * square(math.Sin(math.Pi*unit((t-.72)/.28)))
	}
	return clamp(n, -.4, 1.4)
}
func RGBA(v string) ([4]byte, bool) {
	c := [4]byte{0, 0, 0, 255}
	if !strings.HasPrefix(v, "#") {
		return c, false
	}
	h := v[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 && len(h) != 8 {
		return c, false
	}
	_, err := hex.Decode(c[:], []byte(h))
	return c, err == nil
}
func ColorMix(a, b string, t float64) string {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	span, ok := NewColorRamp(a, b)
	if !ok {
		if t < .5 {
			return a
		}
		return b
	}
	return span.At(t, "")
}

// ColorRamp stores the endpoints of a premultiplied interpolation.
// Parsing both colors once keeps keyframes and page transitions in sync.
type ColorRamp struct{ x, y [4]byte }

// NewColorRamp accepts RGB, RRGGBB or RRGGBBAA hexadecimal colors.
func NewColorRamp(a, b string) (ColorRamp, bool) {
	x, ok := RGBA(a)
	y, valid := RGBA(b)
	return ColorRamp{x, y}, ok && valid
}

// At returns the canonical #rrggbbaa color at a fraction in [0, 1].
// A previous token can be reused only if all rounded channels match.
// Exact authored key tokens are handled by the caller.
func (span ColorRamp) At(t float64, previous string) string {
	x, y := span.x, span.y
	alpha := mix(float64(x[3]), float64(y[3]), t)
	out := [4]byte{0, 0, 0, byte(math.Round(alpha))}
	if alpha > 0 {
		for i := range 3 {
			out[i] = byte(math.Round(mix(float64(x[i])*float64(x[3]), float64(y[i])*float64(y[3]), t) / alpha))
		}
	}
	b16 := [9]byte{'#'}
	hex.Encode(b16[1:], out[:])
	if string(b16[:]) == previous {
		return previous
	}
	return string(b16[:])
}
func Stagger(t, duration float64, i, n int, stagger float64) float64 {
	if n <= 1 || stagger == 0 || duration == 0 {
		return unit(t)
	}
	gap := min(duration*.88/float64(n-1), stagger)
	return unit((t*duration - float64(i)*gap) / (duration - gap*float64(n-1)))
}
func SeedAt(seed uint32, index int) float64 {
	x := seed ^ (uint32(index+1) * 0x9e3779b1)
	x = (x ^ (x >> 16)) * 0x7feb352d
	x = (x ^ (x >> 15)) * 0x846ca68b
	return float64(x^(x>>16)) / 4294967296
}
