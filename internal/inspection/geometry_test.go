package inspection

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestProjectionAndCoveredHandle(t *testing.T) {
	doc, e := store.NewExample("curve", "en", "")
	if e != nil {
		t.Fatal(e)
	}
	p, e := store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	for _, width := range []int{1280, 640} {
		d, e := exporter.PlanDelivery(p, "png", exporter.Options{Visual: true, Width: width, Height: 720, States: "base", MinProjected: 16})
		if e != nil {
			t.Fatal(e)
		}
		d.Observations = []stage.Observation{{Scene: "scene", Width: 1280, Height: 720, Items: []stage.Measurement{
			{ID: "boundary", Kind: "text", Size: 24, Projected: 15.999999, Box: stage.Box{250, 10, 44, 24}, Alpha: 1},
			{ID: "value", Kind: "text", Size: 24, Projected: 24, Box: stage.Box{10, 10, 40, 24}, Alpha: 1},
			{ID: "point30", Kind: "shape", Interactive: true, Keyboard: true, Box: stage.Box{90, 90, 10, 10}, Alpha: 1},
			{ID: "box", Kind: "shape", Z: 2, Opaque: true, Box: stage.Box{90, 90, 18, 18}, Alpha: 1},
		}}}
		out := O{}
		Report(p, d, nil, 18, out, 1, false)
		found := map[string]O{}
		for _, v := range store.List(store.Obj(out["layout"])["issues"]) {
			o := store.Obj(v)
			found[store.Str(o["code"])] = o
		}
		if found["BLOCKED_CONTROL"]["id"] != "point30" || found["KEYBOARD_TARGET"] != nil || found["FONT_TOO_SMALL"] != nil {
			t.Fatal(found)
		}
		x := found["PROJECTED_SMALL"]
		if width == 1280 && x != nil || width == 640 && (x["projectedPx"] != 12. || x["sizePx"] != 24.) {
			t.Fatal(width, x)
		}
	}
}

func TestCompareVisualEvidenceAndEndpointPadding(t *testing.T) {
	doc, err := store.NewExample("flow", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := store.Find(doc, "scenes", "scene")
	rel := store.Find(sc, "relations", "tag1")
	rel["sourceIds"] = []any{rel["sourceId"]}
	delete(rel, "sourceId")
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := exporter.PlanDelivery(p, "png", exporter.Options{Visual: true, Width: 1280, Height: 720, States: "base"})
	if err != nil {
		t.Fatal(err)
	}
	d.Observations = []stage.Observation{{Scene: "scene", View: "north", Width: 1280, Height: 720, Items: []stage.Measurement{
		{ID: "part1", Kind: "shape", Box: stage.Box{40, 40, 60, 20}, Alpha: 1},
		{ID: "part2", Kind: "shape", Box: stage.Box{440, 40, 60, 20}, Alpha: 1},
		{ID: "value1", Kind: "text", Box: stage.Box{900, 40, 100, 50}, Alpha: 1}},
		Links: []stage.Connection{
			{ID: "edge2", From: "part1", To: "part2", Ends: [4]float64{105, 50, 348, 52}},
			{ID: "valid", From: "part1", To: "part2", Ends: [4]float64{105, 50, 431, 50}},
			{ID: "offscreen", From: "part1", To: "hidden", Ends: [4]float64{800, 100, 1280, 52}}},
		Misses: [][2]string{{"old", "part1"}}}}
	out := O{}
	Report(p, d, nil, 0, out, 1, false)
	found := map[string]O{}
	for _, v := range store.List(store.Obj(out["layout"])["issues"]) {
		o := store.Obj(v)
		if o["view_id"] != "north" || o["suggestion"] == "" {
			t.Fatal(o)
		}
		found[store.Str(o["code"])] = o
	}
	if len(found) != 3 || found["CONNECTOR_GAP"]["id"] != "edge2" || found["CONNECTOR_GAP"]["other"] != "part2" || found["MORPH_MISMATCH"]["id"] != "part1" || found["CAPTION_GAP"]["other"] != "part1" {
		t.Fatal(found)
	}
}

func TestClockDrivenStop(t *testing.T) {
	for _, name := range []string{"sine", "linear", "tangent"} {
		for _, clock := range []bool{true, false} {
			doc, err := store.NewExample(name, "en", "")
			if err != nil {
				t.Fatal(err)
			}
			if !clock {
				scene := store.Find(doc, "scenes", "scene")
				delete(scene, "diagrams")
				delete(scene, "bindings")
			}
			plan, err := store.Compile(doc)
			if err != nil {
				t.Fatal(err)
			}
			d, err := exporter.PlanDelivery(plan, "png", exporter.Options{Visual: true, States: "all"})
			if err != nil {
				t.Fatal(err)
			}
			out := O{}
			Report(plan, d, nil, 0, out, len(d.States), false)
			empty := false
			for _, v := range store.List(store.Obj(out["layout"])["issues"]) {
				if store.Obj(v)["code"] == "EMPTY_STOP" {
					empty = true
				}
			}
			if empty == clock {
				t.Fatalf("%s clock=%v, empty=%v", name, clock, empty)
			}
		}
	}
}
