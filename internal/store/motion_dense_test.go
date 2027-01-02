package store

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/schema"
)

func TestDenseKeySchema(t *testing.T) {
	var m O
	if err := json.Unmarshal(schema.Motion, &m); err != nil {
		t.Fatal(err)
	}
	defs := Obj(m["$defs"])
	check := func(name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("update dense validation for %s: %v", name, got)
		}
	}
	props := func(name string) O { return Obj(Obj(defs[name])["properties"]) }
	array := func(name string, max float64) O {
		return O{"type": "array", "items": O{"$ref": "#/$defs/" + name}, "minItems": 2., "maxItems": max}
	}
	check("keys", props("action")["keys"], array("key", 512))
	check("shapeKeys", props("action")["shapeKeys"], array("shapeKey", 128))
	check("geometry", props("shapeGeometry")["points"], array("pathVertex", 4096))
	check("shape points", props("shapeKey")["points"], array("pathVertex", 512))
	unit := O{"type": "number", "minimum": 0., "maximum": 1.}
	for _, name := range []string{"key", "shapeKey"} {
		obj := Obj(defs[name])
		check(name, obj["type"], "object")
		check(name+".t", props(name)["t"], unit)
		check(name+".additional", obj["additionalProperties"], false)
		if name == "key" {
			check(name, len(obj), 5)
			check(name, obj["required"], []any{"t", "value"})
			check(name+".patterns", obj["patternProperties"], O{"^x-": O{}})
		} else {
			check(name, len(obj), 4)
			check(name, obj["required"], []any{"t", "points"})
			for _, k := range []string{"closed", "keepStart"} {
				check(k, props(name)[k], O{"type": "boolean"})
			}
		}
	}
	value := Obj(props("key")["value"])
	check("key.value", len(value), 1)
	types := []any{}
	for _, o := range List(value["oneOf"]) {
		types = append(types, Obj(o)["type"])
	}
	check("value types", types, []any{"number", "boolean", "string", "object"})
	alts := List(value["oneOf"])
	number := O{"type": "number", "minimum": -1e7, "maximum": 1e7}
	check("number", alts[0], number)
	check("boolean", alts[1], O{"type": "boolean"})
	check("color", alts[2], O{"type": "string", "pattern": "^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$"})
	pos := Obj(alts[3])
	check("position schema fields", len(pos), 4)
	check("position.required", pos["required"], []any{"x", "y"})
	check("position.extra", pos["additionalProperties"], false)
	for _, field := range []string{"x", "y"} {
		check("position."+field, Obj(pos["properties"])[field], number)
	}
}

func TestSimpleMotionValues(t *testing.T) {
	for _, v := range []any{1., -1e7, true, false, "#f1A", "#067E0F", "#0000ffff", O{"x": 1e7, "y": -1e7}} {
		if !simpleKeyValue(v) {
			t.Errorf("expected simple %v", v)
		}
	}
	for _, v := range []any{nil, 1e7 + 1, math.NaN(), "", "#1234", "#00000", "#fff123a", "#FFFFFFFFF", "red", "1234", "#01g", "#0:3", "#ABCDEF\n", O{"x": 0.}, O{"x": 0., "y": 1., "rotateZ": 2.}, O{"x": true, "y": 1.}, O{"x": 0., "y": -1e7 - 1}, O{"x": math.Inf(1), "y": 1.}} {
		if simpleKeyValue(v) {
			t.Errorf("expected schema validation for %v", v)
		}
	}
}

func TestDenseKeyViewMatchesFullValidation(t *testing.T) {
	for _, which := range []string{"valid", "bound", "overflow", "optional", "invalid-ease", "missing", "out-of-order", "shape-time", "shape-flag", "shape-field", "vertex", "handle", "geometry", "geometry-extra", "geometry-overflow", "geometry-missing", "mixed", "position", "position-overflow", "position-extra", "flag", "color-length", "color-hex"} {
		t.Run(which, func(t *testing.T) {
			d, a := vertexDocument()
			sc := Find(d, "scenes", "s1")
			g := O{"points": []any{O{"x": 0., "y": 0.}, O{"x": 1., "y": 0.}, O{"x": 1., "y": 1.}}}
			Obj(List(Obj(sc["base"])["elements"])[0])["appearance"] = O{"geometry": g}
			step := Obj(List(sc["steps"])[0])
			track := cue("move", "keyframes", "A")
			track["property"] = "x"
			step["motion"] = []any{a, track}
			last := O{"t": 1., "value": 100.}
			track["keys"] = []any{O{"t": 0., "value": 0.}, O{"t": .5, "value": 30.}, last}
			v := Copy(Obj(List(a["shapeKeys"])[1]))
			Obj(List(a["shapeKeys"])[1])["t"] = .5
			a["shapeKeys"] = append(List(a["shapeKeys"]), v)
			end := Obj(List(g["points"])[2])
			bad := true
			switch which {
			case "valid":
				bad = false
			case "bound":
				last["value"] = 1e7
				bad = false
			case "overflow":
				last["value"] = 1e7 + 1
			case "optional":
				last["ease"] = "linear"
				bad = false
			case "invalid-ease":
				last["ease"] = "invalid"
			case "missing":
				delete(last, "value")
				last["other"] = 1.
			case "out-of-order":
				last["t"] = .4
				bad = false // checked on the original by Compile below
			case "shape-time":
				v["t"] = 1.1
			case "shape-flag":
				v["closed"] = "true"
			case "shape-field":
				v["wrong"] = false
			case "vertex":
				Obj(List(v["points"])[2])["x"] = -.1
			case "handle":
				Obj(List(v["points"])[2])["inX"] = .5
			case "geometry":
				end["x"] = -.1
			case "geometry-extra":
				end["extra"] = false
			case "geometry-overflow":
				for len(List(g["points"])) <= 4096 {
					g["points"] = append(List(g["points"]), end)
				}
			case "geometry-missing":
				delete(end, "x")
			case "position":
				last["value"] = O{"x": 1., "y": 0.}
				bad = false
			case "position-overflow":
				last["value"] = O{"x": 1., "y": 1e7 + 1}
			case "position-extra":
				last["value"] = O{"x": 1., "y": 1., "wrong": 0.}
			case "color-length":
				last["value"] = "#3214"
			case "color-hex":
				last["value"] = "#a24g01"
			case "flag":
				last["value"] = false
				bad = false
			case "mixed":
				last["value"] = "#abc"
				bad = false
			}
			want := validateAgainst(d, presentationContract())
			compactPaths(d, "")
			before, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			got := Validate(d)
			if bad != (want != nil) || !reflect.DeepEqual(want, got) {
				t.Fatalf("schema mismatch: %v vs %v", want, got)
			}
			after, err := json.Marshal(d)
			if err != nil || string(before) != string(after) {
				t.Fatal("validation changed document", err)
			}
			if which == "valid" {
				view := Find(pathSchemaView(d), "scenes", "s1")
				motions := List(Obj(List(view["steps"])[0])["motion"])
				geom := Obj(Obj(Obj(List(Obj(view["base"])["elements"])[0])["appearance"])["geometry"])
				if len(List(geom["points"])) != 2 || len(List(Obj(motions[0])["shapeKeys"])) != 2 || len(List(Obj(motions[1])["keys"])) != 2 {
					t.Fatal("did not take fast path")
				}
			}
			if which == "valid" || which == "out-of-order" {
				_, err = Compile(d)
				if which == "valid" && err != nil || which == "out-of-order" && err == nil {
					t.Fatalf("key time validation: %v", err)
				}
			}
		})
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, k := range []O{{"t": .5, "value": bad}, {"t": bad, "value": 1.}} {
			if checkedKeyTail([]any{nil, nil, k}, false) {
				t.Fatal("nonfinite key accepted")
			}
		}
	}
}

func TestSimpleTrackSchema(t *testing.T) {
	var v O
	if err := json.Unmarshal(schema.Presentation, &v); err != nil {
		t.Fatal(err)
	}
	prop := func(x any, name string) O { return Obj(Obj(Obj(x)["properties"])[name]) }
	def := func(doc O, name string) O { return Obj(Obj(doc["$defs"])[name]) }
	motion := prop(prop(List(def(v, "scene")["allOf"])[1], "steps")["items"], "motion")
	check := func(name string, a, b any) {
		t.Helper()
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("check motion validation for %s: %v", name, a)
		}
	}
	check("track array", motion, O{"type": "array", "maxItems": 1024., "items": O{"$ref": "motion.schema.json#/$defs/action"}})
	act := def(MotionCatalog(), "action")
	for _, k := range []string{"ease", "property", "kind"} {
		values := prop(act, k)
		check(k, len(values), 1)
		if len(List(values["enum"])) == 0 {
			t.Fatal(k, "is not an enum")
		}
		for _, raw := range List(values["enum"]) {
			if Str(raw) == "" {
				t.Fatal(k, "empty or non-string enum")
			}
		}
	}
	check("version", prop(act, "version"), O{"const": 1.})
	id := O{"type": "string", "minLength": 1., "maxLength": 512.}
	check("id", prop(act, "id"), id)
	check("targets", prop(act, "targets"), O{"type": "array", "maxItems": 1024., "uniqueItems": true, "items": id})
	ms := O{"type": "integer", "minimum": 0., "maximum": 600000.}
	check("durationMs", prop(act, "durationMs"), ms)
	at := prop(act, "at")
	check("at", len(at), 1)
	opts := List(at["oneOf"])
	check("at options", len(opts), 2)
	check("at number", opts[0], ms)
	check("at alternative", Obj(opts[1])["type"], "string")
	// Key and vertex definitions are checked by TestDenseKeySchema.
	delete(act, "properties")
	check("action constraints", act, O{
		"type": "object", "required": []any{"version", "id", "kind", "targets"},
		"if":                O{"properties": O{"kind": O{"const": "keyframes"}}},
		"then":              O{"required": []any{"keys", "property"}},
		"else":              O{"not": O{"anyOf": []any{O{"required": []any{"keys"}}, O{"required": []any{"property"}}, O{"required": []any{"blend"}}, O{"required": []any{"preset"}}}}},
		"patternProperties": O{"^x-": O{}}, "additionalProperties": false,
	})
}

func TestSimpleTracksAndOriginalErrors(t *testing.T) {
	run := func(t *testing.T, key string, val any, valid, fast bool) {
		t.Helper()
		doc, shape := vertexDocument()
		tree := Find(doc, "scenes", "s1")
		step := Obj(List(tree["steps"])[0])
		actions := []any{shape}
		for i := 1; i < 16; i++ {
			row := cue(fmt.Sprintf("track%d", i), "keyframes", "A")
			row["keys"] = []any{O{"t": 0., "value": 0.}, O{"t": 1., "value": 1.}}
			row["property"] = "x"
			actions = append(actions, row)
		}
		step["motion"] = actions
		for _, v := range actions {
			a := Obj(v)
			a["at"], a["durationMs"], a["ease"] = 0., 600000., "linear"
		}
		last := Obj(actions[len(actions)-1])
		switch key {
		case "":
		case "missing":
			delete(last, "id")
			last["invalid"] = "x"
		case "bad vertex":
			Obj(List(Obj(List(shape["shapeKeys"])[0])["points"])[0])["x"] = -1.
		case "length":
			for len(actions) <= 1024 {
				actions = append(actions, shape)
			}
			step["motion"] = actions
		default:
			last[key] = val
		}
		want := validateAgainst(doc, presentationContract())
		compactPaths(doc, "")
		if checkedTracks(actions) != fast {
			t.Errorf("%s: unexpected fast path decision", key)
		}
		if got := Validate(doc); valid != (want == nil) || !reflect.DeepEqual(want, got) {
			t.Errorf("%s: %v, expected %v", key, got, want)
		}
		if len(List(step["motion"])) != len(actions) {
			t.Fatal("validation changed motion count")
		}
	}
	run(t, "", nil, true, true)
	run(t, "x-local", true, true, false)
	run(t, "at", "<<", true, false)
	run(t, "id", strings.Repeat("字", 512), true, false)
	run(t, "keys", []any{O{"t": 0., "value": true}, O{"t": 1., "value": false}}, true, true)
	for _, bad := range []struct {
		k string
		v any
	}{
		{"missing", nil}, {"bad vertex", nil}, {"length", nil}, {"version", 2.}, {"kind", "fade"}, {"property", "unknown"}, {"ease", "no"}, {"id", ""}, {"targets", []any{""}}, {"targets", []any{"A", "A"}}, {"durationMs", 600001.}, {"at", .5}, {"at", -1.}, {"extra", 0.}, {"keys", []any{O{"t": 0., "value": 1.}}}, {"keys", []any{O{"t": 0., "value": "#Z11"}, O{"t": 1., "value": true}}},
	} {
		run(t, bad.k, bad.v, false, false)
	}
}
