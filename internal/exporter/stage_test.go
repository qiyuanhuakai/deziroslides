package exporter

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"slices"
	"testing"
)

func TestComparisonPlan(t *testing.T) {
	data, e := os.ReadFile("../../examples/explore.deziro.json")
	if e != nil {
		t.Fatal(e)
	}
	d, e := store.Parse(data)
	if e != nil {
		t.Fatal(e)
	}
	p, e := store.Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	progress := .58
	stage := Options{Stage: "motion", Progress: &progress, Mode: "pair", ViewIDs: []string{"view0", "view3"}}
	plan, e := PlanDelivery(p, "png", stage)
	if e != nil || len(plan.States) != 1 || plan.States[0].Scene != "matrix" {
		t.Fatal(e, plan)
	}
	if !slices.ContainsFunc(plan.Warnings, func(p store.Problem) bool { return p.Code == "STATIC_INTERACTION" }) {
		t.Fatal("missing interactive output warning", plan.Warnings)
	}
	for _, mode := range []string{"row", "focus", "summary"} {
		stage.Mode = mode
		if _, err := PlanDelivery(p, "png", stage); err != nil {
			t.Fatal(mode, err)
		}
	}
	for code, invalid := range map[string]Options{
		"UNKNOWN_CAMERA_VIEW": {NamedView: "deleted"},
		"INVALID_CAMERA":      {NamedView: "saved", Camera: store.O{"zoom": 1.}},
		"STAGE_CONFLICT":      {Stage: "gone"},
		"INVALID_COMPARISON":  {Mode: "six"},
		"DANGLING_VIEW":       {Stage: "motion", Mode: "single", ViewIDs: []string{"gone"}},
		"INVALID_PROGRESS":    {Progress: &progress},
	} {
		_, e = PlanDelivery(p, "png", invalid)
		if e == nil || e.(*store.Problem).Code != code {
			t.Fatalf("expected %s, got %v", code, e)
		}
	}
}

func TestPreciseViewAndSpeakerStops(t *testing.T) {
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	sc["namedViews"] = []any{
		store.O{"id": "closeup", "title": "Detail", "camera": store.O{"x": 500., "y": 300., "zoom": 2.}},
		store.O{"id": "draft", "title": "My notes", "camera": store.O{"x": 1., "y": 1., "zoom": 1.}, "x-private": true},
	}
	sc["steps"] = []any{
		store.O{"id": "arrive", "ops": []any{}, "enter": true, "minDurationMs": 420.},
		store.O{"id": "hold", "ops": []any{}, "minDurationMs": 280.},
	}
	p, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string][]int{"base": {0}, "final": {2}, "all": {1, 2}, "1.0": {0}} {
		job, e := PlanDelivery(p, "pdf", Options{States: k})
		if e != nil || len(job.States) != len(want) {
			t.Fatal(k, e, job)
		}
		for i, j := range want {
			if job.States[i].Step != j {
				t.Fatal(k, job.States)
			}
		}
	}
	ms := 210.5
	opts := Options{SceneID: "s1", States: "arrive", NamedView: "closeup", Position: &ms}
	job, err := PlanDelivery(p, "png", opts)
	if err != nil || len(job.States) != 1 || job.States[0].Index != 1 || *job.Options.Position != 210.5 {
		t.Fatal(err, job)
	}
	if _, err = PlanDelivery(p, "html", opts); err == nil {
		t.Fatal("time override on interactive plan")
	}
	opts.NamedView = "draft"
	if _, err = PlanDelivery(p, "png", opts); err == nil {
		t.Fatal("private camera available in delivery")
	}
}
