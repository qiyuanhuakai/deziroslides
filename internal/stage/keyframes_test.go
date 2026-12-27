package stage

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"reflect"
	"testing"
)

func TestNativePropertiesAndSeeking(t *testing.T) {
	type obj = store.O
	doc := store.NewPresentation()
	sc := store.Find(doc, "scenes", "s1")
	a := obj{"type": "shape", "shape": "rect", "id": "a", "x": 100., "y": 220., "w": 60., "h": 40., "style": obj{"bg": "#000000"}}
	b := store.With(a, obj{"x": 500., "id": "b"})
	line := obj{"id": "ab", "type": "edge", "from": "a", "to": "b"}
	label := obj{"type": "text", "id": "label", "x": 150., "y": 10., "w": 120., "h": 60., "content": "Fixed"}
	store.Obj(sc["base"])["elements"] = []any{a, b, line, label}
	key := func(id, p string, v1, v2 any) obj {
		ids := []any{}
		if id != "" {
			ids = append(ids, id)
		}
		return obj{"id": "track" + p, "kind": "keyframes", "version": 1., "targets": ids, "at": 0., "durationMs": 500., "property": p, "keys": []any{obj{"t": 0., "value": v1}, obj{"t": 1., "value": v2}}}
	}
	vec := func(x, y float64) obj { return obj{"x": x, "y": y} }
	sc["steps"] = []any{
		obj{"id": "move", "ops": []any{}, "motion": []any{
			key("a", "position", vec(100, 220), vec(200, 220)), key("a", "opacity", 1., .5), key("a", "style.bg", "#000000", "#ffffff"),
			key("label", "anchor.offset", vec(0, 0), vec(40, 60)), key("ab", "edge.control", vec(0, 0), vec(0, -160)),
		}},
		obj{"id": "camera", "ops": []any{}, "motion": []any{key("", "camera.focus", vec(640, 360), vec(540, 360)), key("", "camera.zoom", 1., 1.4), key("label", "visible", true, false)}},
	}
	raw, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	p, err := raw.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	sample := func(i int, ms float64) *Frame {
		f, err := e.Sample(i, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Issues) > 0 {
			t.Fatal(f.Issues)
		}
		return f
	}
	initial, mid := sample(0, 0), sample(1, 250)
	n := mid.ByID("a")
	if n == nil || math.Abs(float64(n.Box[0])-150) > .1 || n.Alpha != .75 || n.Style["bg"] != "#808080ff" {
		t.Fatal("shape track", n)
	}
	v := mid.ByID("label")
	if v == nil || math.Abs(float64(v.Box[0])-170) > .1 || math.Abs(float64(v.Box[1])-40) > .1 {
		t.Fatal("anchor offset", v)
	}
	l := mid.ByID("ab")
	if l == nil || math.Abs(float64(l.Path[3]-initial.ByID("ab").Path[3])+80) > .2 {
		t.Fatal("control point", l)
	}
	end := sample(2, 500)
	if !end.Camera || end.ByID("label") != nil && end.ByID("label").Alpha > 0 {
		t.Fatal("camera or discrete")
	}
	if !reflect.DeepEqual(mid, sample(1, 250)) || !reflect.DeepEqual(initial, sample(0, 0)) {
		t.Fatal("backward seek drifted")
	}
}

func TestOrderedTableAlpha(t *testing.T) {
	m := map[string]any{"dataOrder": []any{"B", "A"}, "raw": .5, "duration": 1000., "staggerMs": 500.}
	if orderedAlpha(m, 0, 3, "A") != 0 || orderedAlpha(m, 1, 3, "B") != 1 || orderedAlpha(m, 2, 3, "unused") != 1 {
		t.Fatal("key order ignored")
	}
	m["raw"] = .25
	if orderedAlpha(m, 0, 3, "B") != .5 {
		t.Fatal("wrong interpolation")
	}
}
