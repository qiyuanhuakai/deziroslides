package vector

import (
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Color is unpremultiplied sRGB. Its wire form is a CSS hex color.
type Color struct{ R, G, B, A uint8 }

func (c Color) MarshalText() ([]byte, error) {
	b := []byte("#00000000")
	hex.Encode(b[1:], []byte{c.R, c.G, c.B, c.A})
	return b, nil
}

func paintColor(s string) (Color, bool) {
	if s == "" || strings.EqualFold(s, "none") {
		return Color{}, true
	}
	h := store.CSSColor(s)
	if (len(h) != 7 && len(h) != 9) || h[0] != '#' {
		return Color{}, false
	}
	b := [4]byte{0, 0, 0, 255}
	_, err := hex.Decode(b[:], []byte(h[1:]))
	return Color{b[0], b[1], b[2], b[3]}, err == nil
}

func clamp(a float32) float32 { return min(1, max(0, a)) }
func (c Color) fade(alpha float32) Color {
	c.A = uint8(float32(c.A)*clamp(alpha) + .5)
	return c
}

// Match CSS color-mix(in srgb, ...), including translucent endpoints.
func blend(a, b Color, t float32) Color {
	x, y := float32(a.A)*(1-t), float32(b.A)*t
	if x+y == 0 {
		return Color{}
	}
	channel := func(m, n byte) byte { return byte((x*float32(m)+y*float32(n))/(x+y) + .5) }
	return Color{channel(a.R, b.R), channel(a.G, b.G), channel(a.B, b.B), byte(x + y + .5)}
}

// Paint uses the width of the stroke relative to the geometric mean of
// the viewport dimensions. Opacity is included in each ink.
type Paint struct {
	Fill   Color   `json:"fill"`
	Stroke Color   `json:"stroke"`
	Width  float32 `json:"width"`
}

func (a vectorShape) paint(alpha float32) Paint {
	return Paint{a.fill.fade(a.opacity * a.fillAlpha * alpha), a.stroke.fade(a.opacity * a.strokeAlpha * alpha), a.weight}
}

// Loop contains normalized endpoints for a single subpath. Right is nil
// for static geometry, including a local fade or a stroke reveal.
type Loop struct {
	Left   []Point `json:"left"`
	Right  []Point `json:"right,omitempty"`
	Closed bool    `json:"closed"`
}

func (l Loop) At(i int, t float64) Point {
	if l.Right == nil {
		return l.Left[i]
	}
	return l.Left[i].between(l.Right[i], t)
}

// A Layer's loops must be painted together to preserve holes.
type Layer struct {
	Loops   []Loop `json:"loops"`
	From    Paint  `json:"from"`
	To      Paint  `json:"to"`
	EvenOdd bool   `json:"evenOdd,omitempty"`
	Fade    bool   `json:"fade,omitempty"`
}
type Program []Layer

func (l Layer) At(t float32) Paint {
	if l.From == l.To || t <= 0 {
		return l.From
	}
	if t >= 1 {
		return l.To
	}
	return Paint{blend(l.From.Fill, l.To.Fill, t), blend(l.From.Stroke, l.To.Stroke, t), l.From.Width*(1-t) + l.To.Width*t}
}

// Pairs reads explicit source and destination indices for both vector
// shapes and text runs. The first valid mapping for a source wins.
func Pairs(m store.O) map[int]int {
	out := map[int]int{}
	for _, v := range store.List(m["pairs"]) {
		pair := store.Obj(v)
		i, err := strconv.Atoi(store.Str(pair["from"]))
		if err != nil || i < 0 {
			continue
		}
		if _, ok := out[i]; ok {
			continue
		}
		j, err := strconv.Atoi(store.Str(pair["to"]))
		if err == nil {
			out[i] = j
		}
	}
	return out
}

func (a vectorShape) original(from, to float32) Layer {
	l := Layer{EvenOdd: a.evenOdd, From: a.paint(from), To: a.paint(to), Fade: from != to, Loops: make([]Loop, len(a.loops))}
	for i, part := range a.loops {
		l.Loops[i] = Loop{Left: part.pts, Closed: part.closed}
	}
	return l
}

// Trace keeps the original contours, without resampling edges or corners.
func Trace(src Artwork) Program {
	if len(src) == 0 {
		return nil
	}
	out := make(Program, len(src))
	for i, a := range src {
		out[i] = a.original(1, 1)
	}
	return out
}

func pair(a, b vectorShape) (Layer, bool) {
	if a.evenOdd != b.evenOdd || len(a.loops) != len(b.loops) {
		return Layer{}, false
	}
	l := Layer{EvenOdd: a.evenOdd, From: a.paint(1), To: b.paint(1), Loops: make([]Loop, len(a.loops))}
	// Even-odd paths can reverse individual rings. For nonzero fill,
	// reversing only an inner ring can silently fill or erase a hole.
	windingSign := 0
	for i, c := range a.loops {
		target := b.loops[i]
		if !a.evenOdd && len(a.loops) > 1 && c.closed && target.closed {
			if area := winding(c.pts) * winding(target.pts); area != 0 {
				sign := 1
				if area < 0 {
					sign = -1
				}
				if windingSign != 0 && windingSign != sign {
					return Layer{}, false
				}
				windingSign = sign
			}
		}
		left, right := alignContour(c, target)
		if left == nil {
			return Layer{}, false
		}
		l.Loops[i] = Loop{left, right, c.closed}
	}
	return l, true
}

// Morph pairs paths only once, with local crossfades for unmatched shapes
// and incompatible winding rules or topology. Unsupported artwork instead
// uses both original images so text or gradients can never disappear.
func Morph(src, dst Artwork, pairs map[int]int) Program {
	if len(src) == 0 || len(dst) == 0 {
		return nil
	}
	out := make(Program, 0, max(len(src), len(dst)))
	used := make([]bool, len(dst))
	for i, a := range src {
		j, ok := pairs[i]
		if !ok {
			j = i
		}
		if j < 0 || j >= len(dst) || used[j] {
			out = append(out, a.original(1, 0))
			continue
		}
		used[j] = true
		if l, ok := pair(a, dst[j]); ok {
			out = append(out, l)
		} else {
			out = append(out, a.original(1, 0), dst[j].original(0, 1))
		}
	}
	for j, b := range dst {
		if !used[j] {
			out = append(out, b.original(0, 1))
		}
	}
	return out
}

// Compile prepares one immutable asset transition. Pass a nil target for
// a trace. An empty or unsupported target must never act like a trace.
func Compile(src, dst []byte, action store.O) Program {
	a := Parse(src)
	if dst == nil {
		return Trace(a)
	}
	return Morph(a, Parse(dst), Pairs(action))
}
