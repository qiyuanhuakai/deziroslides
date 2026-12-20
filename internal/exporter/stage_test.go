package exporter

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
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
	for code, invalid := range map[string]Options{
		"STAGE_CONFLICT":     {Stage: "gone"},
		"INVALID_COMPARISON": {Mode: "six"},
		"DANGLING_VIEW":      {Stage: "motion", Mode: "single", ViewIDs: []string{"gone"}},
		"INVALID_PROGRESS":   {Progress: &progress},
	} {
		_, e = PlanDelivery(p, "png", invalid)
		if e == nil || e.(*store.Problem).Code != code {
			t.Fatalf("expected %s, got %v", code, e)
		}
	}
}
