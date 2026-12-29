package exporter

import (
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTeachingStops(t *testing.T) {
	for _, name := range store.Lessons {
		t.Run(name, func(t *testing.T) {
			doc, err := store.NewExample(name, "zh", "")
			if err != nil {
				t.Fatal(err)
			}
			p, err := store.Compile(doc)
			if err != nil {
				t.Fatal(err)
			}
			makePlan := func(kind string, o Options) *Delivery {
				d, err := PlanDelivery(p, kind, o)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			editable := makePlan("pptx", Options{PPTXMode: "editable"})
			if name != "waves" && len(editable.States) != len(p.Stops) {
				t.Fatalf("expected %d authored stops, got %d", len(p.Stops), len(editable.States))
			}
			if !slices.Equal(editable.Disclosure()["limitedPages"].([]int), []int{1}) {
				t.Fatal(editable.Disclosure(), editable.Warnings)
			}
			for _, kind := range []string{"pptx", "pdf", "png"} {
				opts := Options{States: "final"}
				if kind == "pptx" {
					opts.PPTXMode = "editable"
				}
				one := makePlan(kind, opts)
				if len(one.States) != 1 || one.Disclosure()["liveControls"] != 0 {
					t.Fatal(kind, one.Disclosure(), one.States)
				}
			}
			html := makePlan("html", Options{})
			counts := map[string]int{"sine": 2, "waves": 3, "linear": 4, "tangent": 2, "spring": 2, "vortex": 1}
			scope := html.Disclosure()
			if scope["liveControls"] != counts[name] || (len(scope["limitedPages"].([]int)) > 0) != (name == "layers") || scope["notes"] == true {
				t.Fatal(scope)
			}
			if name == "sortCompare" && scope["linkedScenes"] != 2 {
				t.Fatal(scope)
			}
		})
	}
}

func TestDisclosureSelectedHidden(t *testing.T) {
	doc := testBook(t)
	store.Find(doc, "slides", "B")["hidden"] = true
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{true, false} {
		d, err := PlanDelivery(p, "html", Options{IncludeHidden: include, Notes: include})
		if err != nil {
			t.Fatal(err)
		}
		scope := d.Disclosure()
		if (len(scope["hiddenPages"].([]int)) > 0) != include || scope["notes"] != include {
			t.Fatal(include, scope)
		}
	}
}
