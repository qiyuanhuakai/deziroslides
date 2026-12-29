package store

import (
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"slices"
	"testing"
)

func TestLabFeatureRequirements(t *testing.T) {
	for name, features := range map[string][]string{"spring": {dzs.Simulations}, "vortex": {dzs.Generators, dzs.Simulations}, "gridRule": {dzs.Generators}, "layers": {dzs.Composites}, "sort": {}} {
		d, err := NewExample(name, "zh", "")
		if err != nil {
			t.Fatal(err)
		}
		required, _ := dzs.Features(d)
		if !dzs.Supported(required) {
			t.Fatal(required)
		}
		for _, id := range []string{dzs.Simulations, dzs.Generators, dzs.Composites} {
			if slices.Contains(required, any(id)) != slices.Contains(features, id) {
				t.Fatal(name, id, required)
			}
		}
	}
}
func TestLabGuards(t *testing.T) {
	for _, entry := range []struct {
		name, field string
		change      func(O, O)
	}{
		{"gridRule", "generators", func(sc, m O) { sc["generators"] = O{} }},
		{"gridRule", "generators", func(sc, m O) { m["animate"] = "yes" }},
		{"gridRule", "generators", func(sc, m O) { Obj(m["rule"])["series"] = false }},
		{"gridRule", "generators", func(sc, m O) { Obj(Obj(m["rule"])["template"])["text"] = O{} }},
		{"spring", "simulations", func(sc, m O) {
			m["events"] = []any{O{"atMs": 12., "property": "omega", "value": 1.}, O{"atMs": 11., "property": "omega", "value": 4.}}
		}},
		{"spring", "simulations", func(sc, m O) { m["durationMs"] = 120000.; m["speed"] = 8. }},
		{"spring", "simulations", func(sc, m O) { m["params"] = O{"omega": -1.} }},
		{"spring", "simulations", func(sc, m O) { m["plotId"] = "coil" }},
		{"spring", "simulations", func(sc, m O) { m["coilId"] = "missing" }},
		{"spring", "simulations", func(sc, m O) {
			sc["controls"] = []any{O{"kind": "slider", "id": "custom", "variableId": "damping", "min": 0., "max": 5.}}
		}},
		{"spring", "simulations", func(sc, m O) { m["integrator"] = "script" }},
		{"layers", "composites", func(sc, m O) { m["effects"] = []any{O{"kind": "glow", "shader": "custom"}} }},
		{"layers", "composites", func(sc, m O) { m["targets"] = []any{"start"} }},
		{"layers", "composites", func(sc, m O) { m["effects"] = []any{O{"kind": "mask", "scope": "effect"}} }},
		{"layers", "composites", func(sc, m O) {
			m["effects"] = []any{O{"kind": "glow", "enabled": false}, O{"kind": "mask", "scope": "effect"}}
		}},
		{"layers", "composites", func(sc, m O) { m["effects"] = []any{O{"kind": "mask", "maskId": "panel"}} }},
		{"layers", "composites", func(sc, m O) { m["effects"] = []any{O{"kind": "motionBlur", "samples": 10000.}} }},
		{"layers", "composites", func(sc, m O) { m["effects"] = []any{O{"kind": "blend", "mode": "multiply"}, O{"kind": "blur"}} }},
	} {
		t.Run(entry.name, func(t *testing.T) {
			d, err := NewExample(entry.name, "zh", "")
			if err != nil {
				t.Fatal(err)
			}
			sc := Obj(List(d["scenes"])[0])
			entry.change(sc, Obj(List(sc[entry.field])[0]))
			if _, err = Compile(d); err == nil {
				t.Fatal("invalid record accepted", entry.field)
			}
		})
	}
}

func TestComponentSliderCheckedAgainstModel(t *testing.T) {
	doc, err := NewExample("spring", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	c := Obj(List(doc["components"])[0])
	Find(c, "parameters", "damping")["max"] = 3.
	if _, err = Compile(doc); err == nil || FileError(err).Code != "INVALID_CONTROL" {
		t.Fatal(err)
	}
}
