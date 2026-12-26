package exporter

import (
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestVisualSamplingCoverage(t *testing.T) {
	for _, kind := range []string{"camera", "flow", "matrix"} {
		doc, err := store.NewExample(kind, "en", "")
		if err != nil {
			t.Fatal(err)
		}
		p, err := store.Compile(doc)
		if err != nil {
			t.Fatal(err)
		}
		d, err := PlanDelivery(p, "png", Options{States: "all", Visual: true})
		if err != nil {
			t.Fatal(err)
		}
		stops := slices.Clone(d.States)
		n, capped := d.VisualSamples()
		if len(stops) != n || capped {
			t.Fatal(n, capped)
		}
		for _, s := range stops {
			length := d.StepAt(s).Duration
			if length > 0 {
				for _, part := range []float64{.25, .5, .75} {
					if !slices.ContainsFunc(d.States, func(q Still) bool {
						return q.Index == s.Index && q.Position != nil && *q.Position == float64(length)*part
					}) {
						t.Fatal(kind, s.Index, part)
					}
				}
			}
		}
		if kind == "matrix" {
			for _, variant := range []string{"overview", "single", "pair"} {
				if !slices.ContainsFunc(d.States, func(q Still) bool { return q.Variant == variant }) {
					t.Fatal(variant)
				}
			}
		}
	}
}
func TestRouteFiltersRetainMergedStops(t *testing.T) {
	d, e := store.NewExample("flow", "en", "")
	if e != nil {
		t.Fatal(e)
	}
	scene := store.Find(d, "scenes", "scene")
	steps := store.List(scene["steps"])
	key := store.Obj(steps[1])["id"]
	d["routes"] = []any{store.O{"id": "condensed", "title": "Condensed", "slideIds": []any{"page"}, "stops": store.O{"scene": []any{key}}}}
	p, e := store.Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	delivery, e := PlanDelivery(p, "png", Options{Pages: "1", Route: "condensed", States: "final"})
	if e != nil {
		t.Fatal(e)
	}
	if len(delivery.States) != 1 || delivery.States[0].Step != 2 || len(delivery.StepAt(delivery.States[0]).Span) != 2 {
		t.Fatal("route filter lost its stops", delivery.States)
	}
}
