package store

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func keyMotion(id, property string, from, to any) O {
	targets := []any{"a"}
	if strings.HasPrefix(property, "camera.") {
		targets = []any{}
	}
	return O{"version": 1., "kind": "keyframes", "id": id, "targets": targets, "property": property, "durationMs": 800., "at": 0.,
		"keys": []any{O{"t": 0., "value": from}, O{"t": 1., "value": to}}}
}
func keyFixture(actions ...any) O {
	d, s := motionFixture()
	s["steps"] = []any{O{"id": "point", "ops": []any{}, "motion": actions}}
	return d
}
func TestPropertyCatalog(t *testing.T) {
	specs := Obj(MotionCatalog()["x-properties"])
	if len(specs) != 24 {
		t.Fatal("catalog size", len(specs))
	}
	for name, raw := range specs {
		spec := Obj(raw)
		t.Run(name, func(t *testing.T) {
			val := spec["default"]
			if !keyValueOK(spec, val, false) || Str(spec["en"]) == "" || Str(spec["zh"]) == "" || Str(spec["unit"]) == "" || Str(spec["interpolation"]) == "" {
				t.Fatal(spec)
			}
			m := keyMotion("move", name, val, val)
			d := keyFixture(m)
			base := Obj(Find(d, "scenes", "s1")["base"])
			switch spec["target"] {
			case "shape":
				o := Find(base, "elements", "a")
				o["type"] = "shape"
				o["shape"] = "rect"
				delete(o, "content")
			case "edge":
				base["elements"] = append(List(base["elements"]), O{"id": "wire", "type": "edge", "from": "b", "to": "c"})
				m["targets"] = []any{"wire"}
			}
			before := Copy(d)
			p, err := Compile(d)
			if err != nil {
				t.Fatal(err)
			}
			req, _ := dzs.Features(d)
			if !slices.Contains(req, any(dzs.Keyframes)) || !dzs.Supported(req) {
				t.Fatal(req)
			}
			cue := p.Steps[0].Motion[0]
			if cue.Spec["ease"] != "linear" || cue.End != 800 || !reflect.DeepEqual(before, d) {
				t.Fatal("unexpected clock or source mutation", cue)
			}
		})
	}
	d := keyFixture(cue("plain", "pulse", "a"))
	req, _ := dzs.Features(d)
	if slices.Contains(req, any(dzs.Keyframes)) {
		t.Fatal("legacy sample upgraded", req)
	}
}

func TestPropertyKeyframeErrors(t *testing.T) {
	for name, problem := range map[string]struct {
		code   string
		change func(O, O)
	}{
		"badColor":     {"KEYFRAME_VALUE", func(a, k O) { a["property"] = "style.color" }},
		"badNumber":    {"INVALID_SCHEMA", func(a, k O) { k["value"] = "0.5" }},
		"tooLarge":     {"KEYFRAME_VALUE", func(a, k O) { k["value"] = 1.5 }},
		"muted":        {"KEYFRAME_VALUE", func(a, k O) { k["value"] = -.1; a["muted"] = true }},
		"badVector":    {"KEYFRAME_VALUE", func(a, k O) { a["property"] = "transform"; k["value"] = O{"x": 2., "y": 1.} }},
		"camera":       {"MOTION_TARGET", func(a, k O) { a["property"] = "camera.zoom" }},
		"element":      {"MOTION_TARGET", func(a, k O) { a["targets"] = []any{} }},
		"missing":      {"MOTION_TARGET", func(a, k O) { a["targets"] = []any{"unknown"} }},
		"time":         {"MOTION_KEY_TIME", func(a, k O) { k["t"] = .25 }},
		"duplicate":    {"MOTION_KEY_TIME", func(a, k O) { a["keys"] = slices.Insert(List(a["keys"]), 1, any(Copy(k))) }},
		"curve":        {"MOTION_CURVE", func(a, k O) { k["ease"] = "bezier"; k["bezier"] = []any{-1., .4, .9, 1.} }},
		"noTangents":   {"MOTION_CURVE", func(a, k O) { k["ease"] = "bezier" }},
		"noColorAdd":   {"KEYFRAME_BLEND", func(a, k O) { a["property"] = "style.color"; a["blend"] = "add" }},
		"wrongTarget":  {"KEYFRAME_PROPERTY", func(a, k O) { a["property"] = "edge.control" }},
		"discreteEase": {"MOTION_CURVE", func(a, k O) { a["property"] = "visible"; k["value"] = true; k["ease"] = "smooth" }},
	} {
		t.Run(name, func(t *testing.T) {
			a := keyMotion("key", "opacity", .1, .8)
			problem.change(a, Obj(List(a["keys"])[0]))
			if _, err := Compile(keyFixture(a)); err == nil || !strings.Contains(err.Error(), problem.code) {
				t.Fatal(err)
			}
		})
	}
	for _, name := range []string{"content", "__proto__", "style.__proto__", "constructor", "x-private", "camera.toString"} {
		if _, err := Compile(keyFixture(keyMotion("unsafe", name, 0., 1.))); err == nil {
			t.Fatal(name)
		}
	}
}
func TestPropertyKeyframeLanes(t *testing.T) {
	a := keyMotion("p", "position", O{"x": 1., "y": 3.}, O{"x": 5., "y": 7.})
	x := keyMotion("x", "x", 0., 5.)
	clean := func(actions ...any) {
		t.Helper()
		if _, err := Compile(keyFixture(actions...)); err != nil {
			t.Fatal(err)
		}
	}
	collision := func(actions ...any) {
		t.Helper()
		if _, err := Compile(keyFixture(actions...)); err == nil || !strings.Contains(err.Error(), "MOTION_CONFLICT") {
			t.Fatal(err)
		}
	}
	clean(x, keyMotion("other", "y", 0., 1.))
	collision(a, x)
	x["blend"] = "add"
	clean(a, x)
	x["blend"] = "replace"
	clean(a, x)
	collision(x, a) // same onset, document order matters
	x["at"] = 40.
	clean(x, a) // earlier actual start wins the tie breaker
	delete(x, "blend")
	collision(x, a)
	x["at"] = 800.
	clean(a, x)
	x["at"] = 0.
	path := cue("move", "path", "a")
	path["path"] = []any{O{"x": 20., "y": 40.}, O{"x": 0., "y": 0.}}
	path["at"] = 0.
	collision(x, path)
	collision(path, x)
	clean(path, keyMotion("width", "w", 80., 120.))
	clean(keyMotion("center", "camera.focus", O{"x": 1., "y": 3.}, O{"x": 5., "y": 7.}), keyMotion("zoom", "camera.zoom", 1., 2.))
	collision(keyMotion("z", "camera.zoom", 1., 2.), keyMotion("z2", "camera.zoom", 2., 1.))
}

func TestPropertyIntervalDynamics(t *testing.T) {
	for _, field := range []O{{"ease": "spring", "damping": 12., "stiffness": 170.}, {"ease": "inertia", "inertia": 4.}} {
		a := keyMotion("travel", "x", 10., 500.)
		row := Obj(List(a["keys"])[0])
		for k, v := range field {
			row[k] = v
		}
		d := keyFixture(a)
		if _, err := Compile(d); err != nil {
			t.Fatal(err)
		}
		req, _ := dzs.Features(d)
		if !slices.Contains(req, any(dzs.Sequence)) {
			t.Fatal(req)
		}
		row["ease"] = "smooth"
		if _, err := Compile(keyFixture(a)); err == nil {
			t.Fatal("incompatible interval parameters")
		}
		a = keyMotion("toggle", "visible", true, false)
		Obj(List(a["keys"])[0])["ease"] = field["ease"]
		if _, err := Compile(keyFixture(a)); err == nil {
			t.Fatal("spring on discrete value")
		}
	}
}
