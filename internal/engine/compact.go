package engine

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// CompactPlayback replaces arrays of uniform, validated key records with
// read-only columns in a privately owned playback plan. This removes one or
// two GC-visible maps per key. Never call on a mutable editor document.
// The public JSON representation stays unchanged.
func CompactPlayback(p *Plan) {
	var shrink func([]store.Step)
	shrink = func(steps []store.Step) {
		for i := range steps {
			for _, m := range steps[i].Motion {
				a := m.Spec
				switch a["kind"] {
				case "keyframes":
					if keys := compactKeys(a); keys != nil {
						a["keys"] = keys
					}
				case "shapePath":
					rows, _ := a["shapeKeys"].([]any)
					if keys := compactVertices(rows); keys != nil {
						a["shapeKeys"] = keys
					}
				}
			}
			shrink(steps[i].Span)
		}
	}
	shrink(p.Steps)
	for _, v := range obj(Meta(p)["x-subplans"]) {
		if c, ok := v.(*Plan); ok && c != nil {
			shrink(c.Steps)
		}
	}
}

// Archive decoding and detached plans use the same immutable columns.
// Unknown and malformed inputs stay on the ordinary key sampler.
func compactKeys(a Object) *trajectory.Linear {
	rows, _ := a["keys"].([]any)
	k := trajectory.PackLinear(rows)
	if k != nil && acceptsColumns(str(a["property"]), k) {
		return k
	}
	return nil
}
func acceptsColumns(name string, k *trajectory.Linear) bool {
	switch store.KeyframeSpec(name)["type"] {
	case "number":
		return !k.IsColor() && !k.XY()
	case "vector":
		return name == "position" && k.XY()
	case "color":
		return k.IsColor()
	}
	return false
}
func columnSample(k *trajectory.Linear, t float64) any {
	i, r := k.Interval(t)
	if k.IsColor() {
		if r == 0 {
			return k.Color(i)
		}
		return ColorMix(k.Color(i), k.Color(i+1), r)
	}
	x := k.X(i, r)
	if k.XY() {
		return Object{"x": x, "y": k.Y(i, r)}
	}
	return x
}

// BindMotionKeys accepts the stored representation and the detached
// playback representation without materializing a second copy.
func BindMotionKeys(a Object) *KeySampler {
	name, add := str(a["property"]), a["blend"] == "add"
	if k, ok := a["keys"].(*trajectory.Linear); ok && acceptsColumns(name, k) {
		if name == "position" {
			name = "x"
		}
		return &KeySampler{columns: k, x: bindAxis(name, add), y: bindAxis("y", add)}
	}
	return BindKeys(name, list(a["keys"]), add)
}

func compactVertices(keys []any) *trajectory.Contours { return trajectory.PackContours(keys) }

func motionShape(a Object, fixed bool) *shapeProgram {
	if k, ok := a["shapeKeys"].(*trajectory.Contours); ok {
		p := &shapeProgram{times: make([]float64, k.Len()), closed: k.Closed(), rings: make([]*trajectory.Path, k.Len())}
		for i := range k.Len() {
			p.times[i] = k.Time(i)
			p.rings[i] = normalizeRing(k.Path(i), p.closed)
		}
		return p
	}
	keys := list(a["shapeKeys"])
	if fixed {
		if len(keys) < 2 {
			return nil
		}
		return fixedContours(keys)
	}
	return compileShape(keys)
}
