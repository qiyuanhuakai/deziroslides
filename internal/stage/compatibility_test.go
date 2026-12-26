package stage

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestRendererSelection(t *testing.T) {
	for _, kind := range store.Examples {
		plan := sample(t, kind)
		for _, pref := range []string{"stageAuto", "stageNative", "stageWeb"} {
			desc, r := Select(plan, pref)
			native := kind != "matrix" && pref != "stageWeb"
			if (desc.Backend == "mygo") != native || (r != nil) != native {
				t.Fatalf("%s %s: %+v", kind, pref, desc)
			}
			if !native && pref != "stageWeb" && len(desc.Reasons) == 0 {
				t.Fatal("missing explanation")
			}
		}
	}
}
func TestFallbackIncludesTrackAndBranches(t *testing.T) {
	plan := sample(t, "flow")
	plan.Steps[0].Tracks[0].Patch = store.O{"content": "<b>Caption</b>"}
	if c, _ := Select(plan, "stageNative"); c.Backend != "web" {
		t.Fatal("missed animation patch")
	}
	plan = sample(t, "flow")
	sub := sample(t, "camera")
	sub.Base.Elements["title"]["x-kind"] = "equation"
	store.Obj(plan.Doc["meta"])["x-subplans"] = store.O{"detail": sub}
	if c, _ := Select(plan, "stageAuto"); c.Backend != "web" {
		t.Fatal("missed branch")
	}
	plan = sample(t, "flow")
	store.Obj(plan.Base.Elements["title"]["style"])["shadow"] = "lg"
	if a, _ := Select(plan, "stageAuto"); a.Backend != "web" {
		t.Fatal(a)
	}
	if c, _ := Select(plan, "stageNative"); c.Backend != "mygo" || c.Reasons[0].Code != "stageRemoveShadow" {
		t.Fatal(c)
	}
}
