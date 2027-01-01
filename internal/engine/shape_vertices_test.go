package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestVertexTweenMatchesContourSampler(t *testing.T) {
	first := []any{Object{"x": .05, "y": .125}, Object{"x": 0., "y": 1.}, Object{"x": 1., "y": .1}}
	second := []any{Object{"x": .123456789, "y": .9}, Object{"x": .375, "y": .75}, Object{"x": 1., "y": .5}}
	third := []any{Object{"x": .9, "y": .7}, Object{"x": .7, "y": .4}, Object{"x": 0., "y": .25}}
	for _, closed := range []bool{true, false} {
		for _, rev := range []bool{true, false} {
			keys := func(pack bool) []any {
				result := []any{}
				for i, pts := range [][]any{first, second, third} {
					k := Object{"t": []float64{0, .375, 1}[i], "closed": closed, "points": pts, "keepStart": true}
					if pack {
						k["points"] = trajectory.PackVertices(pts)
					}
					result = append(result, k)
				}
				return result
			}
			a, b := keys(false), keys(true)
			spec := Object{"id": "track", "shapeKeys": b, "reverse": rev}
			sample := CompileVertexTween(spec)
			if sample == nil {
				t.Fatal("eligible keys declined")
			}
			reference := compileShape(a)
			if reference.rings != nil {
				t.Fatal("expected ordinary contour reference")
			}
			var slot VertexBuffer
			for _, v := range []float64{1, .5, 0, .375, .374999, .376, .1234, .75, 0, 1} {
				got, x := sample.Sample(v, 511.34, 882.5, &slot)
				want := reference.geometry(spec, v, 511.34, 882.5)
				p, err := json.Marshal(got)
				q, _ := json.Marshal(want)
				if err != nil || !bytes.Equal(p, q) {
					t.Fatalf("at %g closed=%t reverse=%t got %s want %s: %v", v, closed, rev, p, q, err)
				}
				y := BuildShape("freeform", 511.34, 882.5, want)
				if !reflect.DeepEqual(x, y) {
					t.Fatal("outline or normalized ports changed", v)
				}
			}
		}
	}
}

func TestVertexTweenRejectsGeneralContourSemantics(t *testing.T) {
	a := []any{Object{"x": 0., "y": 0.}, Object{"x": 1., "y": 1.}}
	pts := trajectory.PackVertices(a)
	for _, k := range []Object{
		{"points": pts},
		{"points": pts, "keepStart": true, "closed": true},
		{"points": pts, "keepStart": true, "trim": []any{.2, .9}},
		{"points": pts, "keepStart": true, "order": []any{0.}},
		{"points": trajectory.PackVertices(append(a, a[0])), "keepStart": true},
		{"points": []any{Object{"x": 0., "y": .5, "outX": .25, "outY": .75}, a[1]}, "keepStart": true},
	} {
		k["t"] = 1.
		spec := Object{"shapeKeys": []any{Object{"t": 0., "points": pts}, k}}
		if CompileVertexTween(spec) != nil {
			t.Fatalf("must retain general program: %v", k)
		}
		if compileShape(list(spec["shapeKeys"])).at(.3, 16, 16)["points"] == nil {
			t.Fatal("general program lost vertices")
		}
	}
}
