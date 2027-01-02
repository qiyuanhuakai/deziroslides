package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestDetachedColumnsSeekBothWays(t *testing.T) {
	for _, tc := range []struct {
		property string
		values   []any
	}{
		{"opacity", []any{.5, .25, .75, 1.}},
		{"w", []any{5., 70., 33.7, 21.}},
		{"position", []any{Object{"x": 1., "y": 4.}, Object{"x": 1.2, "y": -1.}, Object{"x": 2.5, "y": 1.}, Object{"x": 2., "y": 1.}}},
		{"style.bg", []any{"#204060", "#d8e", "#4e9894af", "#00000000"}},
	} {
		t.Run(tc.property, func(t *testing.T) {
			times := []float64{0, .3, .71, 1}
			raw := []any{}
			for i, x := range tc.values {
				raw = append(raw, Object{"t": times[i], "value": x})
			}
			for _, blend := range []string{"replace", "add"} {
				a := Object{"property": tc.property, "kind": "keyframes", "keys": raw, "blend": blend}
				before, _ := json.Marshal(a)
				p := &Plan{Steps: []Step{{Motion: []store.MotionTrack{{Spec: a}}}}}
				CompactPlayback(p)
				CompactPlayback(p)
				b, e := json.Marshal(a)
				if e != nil || !bytes.Equal(before, b) {
					t.Fatalf("private plan cannot round-trip %s %s %v", before, b, e)
				}
				ref := BindKeys(tc.property, raw, blend == "add")
				c := BindMotionKeys(a)
				if c == nil || c.columns == nil {
					t.Fatal("not compacted")
				}
				for _, r := range []float64{0, .41, 1, .3, .29, .303, .0001, .89, .71, .9999999999, 0} {
					source := Object{"x": 1., "opacity": .72, "y": 20.}
					target := Object{"x": 1., "opacity": .72, "y": 20.}
					applyKeys(store.With(a, Object{"keys": raw}), r, source, nil)
					applyKeys(a, r, target, nil)
					if !reflect.DeepEqual(source, target) {
						t.Fatalf("t=%v: %v, %v", r, source, target)
					}
					switch tc.property {
					case "position":
						x, y := c.Position(r, 3, 4)
						u, v := ref.Position(r, 3, 4)
						if x != u || y != v {
							t.Fatal(r, x, y, u, v)
						}
					case "style.bg":
						if c.Color(r) != ref.Color(r) {
							t.Fatal(r, c.Color(r), ref.Color(r))
						}
					default:
						if c.Number(r, 5) != ref.Number(r, 5) {
							t.Fatal(r)
						}
					}
				}
			}
		})
	}
}

func TestDetachedContourTiming(t *testing.T) {
	var keys []any
	for i, x := range []float64{0, .2, .8, 1} {
		p := trajectory.ReadVertices(3, func(j, k int) (byte, float64, bool) {
			return "xy"[k], [][2]float64{{.1, .25}, {.25, .9}, {.5 + .04*float64(i), .1}}[j][k], true
		})
		if p == nil {
			t.Fatal("test vertices")
		}
		keys = append(keys, Object{"t": x, "points": p, "closed": true, "keepStart": true})
	}
	spec := Object{"kind": "shapePath", "shapeKeys": keys, "id": "m", "reverse": true}
	ref := CompileVertexTween(spec)
	raw, _ := json.Marshal(spec)
	CompactPlayback(&Plan{Steps: []Step{{Span: []Step{{Motion: []store.MotionTrack{{Spec: spec}}}}}}})
	next := CompileVertexTween(spec)
	b, err := json.Marshal(spec)
	if err != nil || !bytes.Equal(raw, b) || ref == nil || next == nil || len(next.program.times) != 4 {
		t.Fatal("vertex data changed", err)
	}
	for _, r := range []float64{0, .01, .5, .2, .999, .8, 1, .043, .8, 0} {
		a, x := ref.Sample(r, 720, 360, nil)
		b, y := next.Sample(r, 720, 360, nil)
		if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(x, y) {
			t.Fatal(r)
		}
	}
	// Easing, extensions and changing correspondences require the normal path.
	obj(keys[1])["trim"] = []any{.1, .8}
	if compactVertices(keys) != nil {
		t.Fatal("accepted trim")
	}
	if compactKeys(Object{"property": "x", "keys": []any{Object{"t": 0., "value": 0., "ease": "hold"}, Object{"t": 1., "value": 30.}}}) != nil {
		t.Fatal("lost easing")
	}
}
