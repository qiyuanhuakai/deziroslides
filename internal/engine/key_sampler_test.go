package engine

import (
	"math"
	"testing"
)

func TestKeySampler(t *testing.T) {
	for _, property := range []string{"x", "y", "opacity", "w", "h", "position", "style.bg"} {
		t.Run(property, func(t *testing.T) {
			ease := []string{"", "linear", "smooth", "hold", "bezier", "spring", "out", "classic", "inertia", "smoother", "in"}
			keys := make([]any, len(ease)+1)
			for i := range keys {
				x := float64(i%4) * .35
				var value any = x
				if property == "position" {
					value = Object{"x": x, "y": 1 - x}
				}
				if property == "style.bg" {
					value = []string{"#abc", "#010203", "#22008880", "#aabbcc00"}[i%4]
				}
				key := Object{"t": float64(i) / float64(len(ease)), "value": value}
				if i > 0 && i < len(ease) {
					key["ease"] = ease[i]
				}
				if i == 4 {
					key["bezier"] = []any{.42, -.1, .75, 1.2}
				}
				if i == 5 {
					key["anticipation"] = .2
					key["settle"] = .04
				}
				keys[i] = key
			}
			for _, add := range []bool{false, true} {
				c := BindKeys(property, keys, add)
				if c == nil {
					t.Fatal("valid channel rejected")
				}
				sample := func(at float64) {
					t.Helper()
					prior := .3
					v := SampleKeys(property, keys, at)
					switch property {
					case "style.bg":
						if got := c.Color(at); got != str(v) {
							t.Fatalf("color at %g got %v, want %v", at, got, v)
						}
					case "position":
						x, y := c.Position(at, prior, -prior)
						if x != KeyComponent("x", prior, obj(v)["x"], add) || y != KeyComponent("y", -prior, obj(v)["y"], add) {
							t.Fatalf("xy at %g got %v/%v, reference %v, add %v", at, x, y, v, add)
						}
					default:
						if got, want := c.Number(at, prior), KeyComponent(property, prior, v, add); got != want {
							t.Fatalf("number at %g got %v, want %v, add %v", at, got, want, add)
						}
					}
				}
				for i := range 151 {
					sample(float64(i) / 150)
				}
				for i := 150; i >= 0; i-- {
					sample(float64(i) / 150)
				}
				for i := range 257 {
					sample(float64((i*71)%257) / 256)
				}
				for _, k := range keys {
					x := num(obj(k)["t"], 0)
					sample(math.Nextafter(x, 1))
					sample(x)
					sample(math.Nextafter(x, -1))
				}
			}
		})
	}
	if BindKeys("opacity", nil, false) != nil || BindKeys("unknown", []any{Object{"value": 1.}}, false) != nil {
		t.Fatal("unsupported track bound")
	}
}
